// Package api expone el Sistema de Gestión de E-commerce como servicios web
// REST que intercambian datos en formato JSON (Unidad 4 - Servicios Web y
// Serialización de Datos).
//
// Organización del paquete:
//   - servidor.go:   struct Servidor, registro de rutas y middleware.
//   - respuestas.go: lectura/escritura de JSON y traducción de errores a
//     códigos HTTP.
//   - dto.go:        DTOs (Data Transfer Objects) con etiquetas json.
//   - productos.go, carritos.go, ordenes.go, eventos.go: handlers de cada
//     recurso.
//
// Concurrencia: net/http atiende cada solicitud en su propia goroutine, así
// que los handlers se ejecutan en paralelo. Los handlers no guardan estado
// propio; todo el estado compartido vive en tienda.Tienda, cuyos
// componentes están protegidos con mutex.
package api

import (
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/eventos"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/tienda"
)

// FuenteEventos es lo que necesita la API para mostrar la actividad
// reciente del bus de eventos (lo implementa eventos.Auditoria).
type FuenteEventos interface {
	Recientes(n int) []eventos.Evento
	ConteoPorTipo() map[eventos.Tipo]int
}

// Servidor agrupa las dependencias que necesitan los handlers HTTP. Sus
// campos son privados: se construye con NewServidor.
type Servidor struct {
	tienda  *tienda.Tienda
	eventos FuenteEventos
	logger  *log.Logger
}

// NewServidor construye un Servidor sobre la tienda indicada. fuente puede
// ser nil (GET /api/eventos responderá una lista vacía); en ese caso debe
// pasarse un nil literal, no un *eventos.Auditoria nil, porque una interfaz
// que guarda un puntero nil no es igual a nil. Si logger es nil se usa el
// logger estándar de Go.
func NewServidor(t *tienda.Tienda, fuente FuenteEventos, logger *log.Logger) *Servidor {
	if logger == nil {
		logger = log.Default()
	}
	return &Servidor{tienda: t, eventos: fuente, logger: logger}
}

// Handler registra todas las rutas de la API y retorna el http.Handler
// listo para usarse en un http.Server. Usa los patrones de enrutamiento de
// net/http (Go 1.22+): "MÉTODO /ruta/{parametro}".
func (s *Servidor) Handler() http.Handler {
	mux := http.NewServeMux()

	// 1. Estado del servicio
	mux.HandleFunc("GET /api/health", s.health)

	// 2-7. Catálogo de productos
	mux.HandleFunc("GET /api/productos", s.listarProductos)
	mux.HandleFunc("GET /api/productos/{id}", s.obtenerProducto)
	mux.HandleFunc("POST /api/productos", s.crearProducto)
	mux.HandleFunc("PATCH /api/productos/{id}", s.actualizarProducto)
	mux.HandleFunc("DELETE /api/productos/{id}", s.eliminarProducto)
	mux.HandleFunc("GET /api/categorias", s.listarCategorias)

	// 8-12. Carritos de compra y checkout
	mux.HandleFunc("POST /api/carritos", s.crearCarrito)
	mux.HandleFunc("GET /api/carritos/{id}", s.obtenerCarrito)
	mux.HandleFunc("POST /api/carritos/{id}/items", s.agregarItem)
	mux.HandleFunc("PUT /api/carritos/{id}/cupon", s.aplicarCupon)
	mux.HandleFunc("POST /api/carritos/{id}/checkout", s.checkout)

	// 13-14. Órdenes y reportes
	mux.HandleFunc("GET /api/ordenes", s.listarOrdenes)
	mux.HandleFunc("GET /api/ordenes/{id}", s.obtenerOrden)
	mux.HandleFunc("GET /api/reportes/ingresos", s.reporteIngresos)

	// 15. Actividad del bus de eventos (canales y goroutines)
	mux.HandleFunc("GET /api/eventos", s.listarEventos)

	// Cualquier otra ruta bajo /api/ responde en JSON (en lugar del texto
	// plano por defecto de net/http): 405 si la ruta existe con otro método
	// y 404 si no existe, para que los clientes siempre reciban el mismo
	// formato de error.
	mux.HandleFunc("/api/", s.rutaNoEncontrada(mux))

	// Los middleware envuelven al mux como capas: primero se recupera de
	// cualquier panic y luego se registra cada solicitud en el log.
	return s.registrarSolicitudes(s.recuperarPanic(mux))
}

// health responde si el servicio está en línea, con un resumen del estado.
func (s *Servidor) health(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, HealthDTO{
		Estado:          "ok",
		Hora:            time.Now(),
		Productos:       len(s.tienda.GetInventario().ListarTodos()),
		OrdenesEmitidas: s.tienda.GetHistorial().CantidadOrdenes(),
	})
}

// rutaNoEncontrada responde en JSON a las solicitudes que no coinciden con
// ningún servicio:
//   - 405 Method Not Allowed, con el encabezado Allow, si la ruta existe
//     pero con otros métodos (por ejemplo PUT /api/productos);
//   - 404 Not Found si la ruta no existe.
//
// Corrección: antes respondía siempre 404, porque este atrapa-todo "/api/"
// (que acepta cualquier método) le ganaba al 405 automático de net/http.
func (s *Servidor) rutaNoEncontrada(mux *http.ServeMux) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if permitidos := metodosPermitidos(mux, r); len(permitidos) > 0 {
			lista := strings.Join(permitidos, ", ")
			w.Header().Set("Allow", lista)
			escribirJSON(w, http.StatusMethodNotAllowed, ErrorDTO{
				Error: fmt.Sprintf("método %s no permitido para %s (usa %s)", r.Method, r.URL.Path, lista),
			})
			return
		}
		escribirJSON(w, http.StatusNotFound, ErrorDTO{
			Error: "no existe el servicio " + r.Method + " " + r.URL.Path,
		})
	}
}

// metodosPermitidos pregunta al enrutador qué servicio atendería la misma
// ruta con cada método HTTP, y retorna los métodos que tienen un servicio
// propio (en orden alfabético).
func metodosPermitidos(mux *http.ServeMux, r *http.Request) []string {
	var permitidos []string
	for _, metodo := range []string{http.MethodDelete, http.MethodGet, http.MethodPatch, http.MethodPost, http.MethodPut} {
		if metodo == r.Method {
			continue
		}
		prueba := r.Clone(r.Context())
		prueba.Method = metodo
		if _, patron := mux.Handler(prueba); patron != "" && patron != "/api/" {
			permitidos = append(permitidos, metodo)
		}
	}
	return permitidos
}

// grabadorEstado envuelve un http.ResponseWriter para recordar el código de
// estado HTTP que escribió el handler (http.ResponseWriter no lo expone).
type grabadorEstado struct {
	http.ResponseWriter
	estado int
}

func (g *grabadorEstado) WriteHeader(codigo int) {
	g.estado = codigo
	g.ResponseWriter.WriteHeader(codigo)
}

// registrarSolicitudes es un middleware que escribe en el log el método, la
// ruta, el código de respuesta y la duración de cada solicitud.
func (s *Servidor) registrarSolicitudes(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		grabador := &grabadorEstado{ResponseWriter: w, estado: http.StatusOK}
		siguiente.ServeHTTP(grabador, r)
		s.logger.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), grabador.estado, time.Since(inicio).Round(time.Microsecond))
	})
}

// recuperarPanic es un middleware que captura cualquier panic ocurrido en un
// handler y responde HTTP 500 en JSON, en lugar de cortar la conexión. Así
// un error inesperado en una solicitud no afecta a las demás.
func (s *Servidor) recuperarPanic(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Printf("PANIC en %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				escribirJSON(w, http.StatusInternalServerError, ErrorDTO{Error: "error interno del servidor"})
			}
		}()
		siguiente.ServeHTTP(w, r)
	})
}

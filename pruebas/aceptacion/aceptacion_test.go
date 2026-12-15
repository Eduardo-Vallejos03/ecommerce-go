package aceptacion

// Historias de usuario HU1–HU9 (ver doc.go).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/aplicacion"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/simulador"
)

// ---------- infraestructura de las historias ----------

type tienda struct {
	t   *testing.T
	url string
}

// abrirTienda levanta la aplicación completa en un servidor de prueba.
func abrirTienda(t *testing.T) *tienda {
	t.Helper()
	app, err := aplicacion.Nueva(aplicacion.Config{Logger: log.New(io.Discard, "", 0), DemoraCorreo: -1})
	if err != nil {
		t.Fatal(err)
	}
	servidor := httptest.NewServer(app.Handler())
	t.Cleanup(func() {
		servidor.Close()
		app.Cerrar()
	})
	return &tienda{t: t, url: servidor.URL}
}

// paso imprime un paso de la historia (visible con go test -v).
func (s *tienda) paso(formato string, args ...any) {
	s.t.Helper()
	s.t.Logf("  "+formato, args...)
}

// llamar hace una solicitud y decodifica la respuesta JSON en destino.
func (s *tienda) llamar(metodo, ruta string, cuerpo any, destino any) int {
	s.t.Helper()
	var lector io.Reader
	if cuerpo != nil {
		datos, _ := json.Marshal(cuerpo)
		lector = strings.NewReader(string(datos))
	}
	solicitud, _ := http.NewRequest(metodo, s.url+ruta, lector)
	solicitud.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(solicitud)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	if destino != nil {
		_ = json.NewDecoder(resp.Body).Decode(destino)
	}
	return resp.StatusCode
}

type producto struct {
	ID        string  `json:"id"`
	Nombre    string  `json:"nombre"`
	Categoria string  `json:"categoria"`
	Precio    float64 `json:"precio"`
	Stock     int     `json:"stock"`
}

type carrito struct {
	ID    string `json:"id"`
	Items []struct {
		Nombre   string  `json:"nombre"`
		Cantidad int     `json:"cantidad"`
		Subtotal float64 `json:"subtotal"`
	} `json:"items"`
	Cupon     string  `json:"cupon"`
	Subtotal  float64 `json:"subtotal"`
	Descuento float64 `json:"descuento"`
	IVA       float64 `json:"iva"`
	Total     float64 `json:"total"`
}

type orden struct {
	ID          string  `json:"id"`
	Total       float64 `json:"total"`
	MetodoPago  string  `json:"metodo_pago"`
	Comprobante string  `json:"comprobante"`
	Items       []any   `json:"items"`
}

type errorAPI struct {
	Error string `json:"error"`
}

func (s *tienda) buscar(nombre string) producto {
	s.t.Helper()
	var lista []producto
	s.llamar("GET", "/api/productos", nil, &lista)
	for _, p := range lista {
		if strings.HasPrefix(p.Nombre, nombre) {
			return p
		}
	}
	s.t.Fatalf("no existe el producto %q", nombre)
	return producto{}
}

func (s *tienda) nuevoCarrito() string {
	s.t.Helper()
	var c carrito
	if estado := s.llamar("POST", "/api/carritos", nil, &c); estado != 201 {
		s.t.Fatalf("no se pudo crear el carrito: HTTP %d", estado)
	}
	return c.ID
}

func (s *tienda) agregar(carritoID, productoID string, cantidad int, destino any) int {
	s.t.Helper()
	return s.llamar("POST", "/api/carritos/"+carritoID+"/items", map[string]any{"producto_id": productoID, "cantidad": cantidad}, destino)
}

func comprobar(t *testing.T, condicion bool, formato string, args ...any) {
	t.Helper()
	if !condicion {
		t.Errorf("NO SE CUMPLE: "+formato, args...)
	}
}

// ==================== Historias de usuario ====================

// HU1: Como cliente quiero ver el catálogo y filtrarlo por categoría para
// encontrar rápidamente lo que busco.
func TestHU1_ExplorarCatalogo(t *testing.T) {
	s := abrirTienda(t)

	s.paso("Dado que la tienda tiene su catálogo inicial")
	var todos []producto
	s.llamar("GET", "/api/productos", nil, &todos)

	s.paso("Cuando consulto el catálogo completo")
	comprobar(t, len(todos) == 7, "deberían verse 7 productos, se ven %d", len(todos))

	s.paso("Y filtro por la categoría \"Tecnología\"")
	var tecnologia []producto
	s.llamar("GET", "/api/productos?categoria=Tecnolog%C3%ADa", nil, &tecnologia)

	s.paso("Entonces veo solo los 3 productos de esa categoría, cada uno con precio y stock")
	comprobar(t, len(tecnologia) == 3, "se esperaban 3 productos de tecnología, hay %d", len(tecnologia))
	for _, p := range tecnologia {
		comprobar(t, p.Categoria == "Tecnología" && p.Precio > 0 && p.Stock > 0, "producto incompleto o de otra categoría: %+v", p)
	}

	s.paso("Y la lista de categorías indica cuántos productos tiene cada una")
	var categorias []struct {
		Nombre    string `json:"nombre"`
		Productos int    `json:"productos"`
	}
	s.llamar("GET", "/api/categorias", nil, &categorias)
	comprobar(t, fmt.Sprint(categorias) == "[{Alimentos 2} {Ropa 2} {Tecnología 3}]", "categorías: %v", categorias)
}

// HU2: Como cliente quiero armar mi carrito sin poder pedir más unidades de
// las que hay en stock.
func TestHU2_CarritoRespetaElStock(t *testing.T) {
	s := abrirTienda(t)
	laptop := s.buscar("Laptop")

	s.paso("Dado que la laptop tiene %d unidades en stock", laptop.Stock)
	id := s.nuevoCarrito()

	s.paso("Cuando agrego 8 laptops y luego 8 más")
	s.agregar(id, laptop.ID, 8, nil)
	var e errorAPI
	estado := s.agregar(id, laptop.ID, 8, &e)

	s.paso("Entonces la segunda solicitud se rechaza (409) explicando cuántas ya tengo")
	comprobar(t, estado == 409 && strings.Contains(e.Error, "ya tienes 8"), "HTTP %d, mensaje %q", estado, e.Error)

	s.paso("Cuando agrego 2 más")
	var c carrito
	estado = s.agregar(id, laptop.ID, 2, &c)

	s.paso("Entonces se acumulan en una sola línea de 10 unidades")
	comprobar(t, estado == 200 && len(c.Items) == 1 && c.Items[0].Cantidad == 10, "HTTP %d, carrito %+v", estado, c.Items)
}

// HU3: Como cliente quiero aplicar un cupón de descuento y ver el total con
// el IVA del 15 % antes de pagar.
func TestHU3_CuponEIVA(t *testing.T) {
	s := abrirTienda(t)

	s.paso("Dado un carrito con 1 laptop ($850) y 3 cafés ($8.75 c/u)")
	id := s.nuevoCarrito()
	s.agregar(id, s.buscar("Laptop").ID, 1, nil)
	s.agregar(id, s.buscar("Café").ID, 3, nil)

	s.paso("Cuando aplico el cupón \"DESC10\" (en mayúsculas)")
	var c carrito
	s.llamar("PUT", "/api/carritos/"+id+"/cupon", map[string]string{"codigo": "DESC10"}, &c)

	s.paso("Entonces veo subtotal $876.25, descuento $87.63, IVA $118.29 y total $906.91")
	comprobar(t, c.Cupon == "desc10" && c.Subtotal == 876.25 && c.Descuento == 87.63 && c.IVA == 118.29 && c.Total == 906.91, "carrito: %+v", c)

	s.paso("Y si intento un cupón inexistente, se rechaza (400) sin perder el cupón vigente")
	var e errorAPI
	estado := s.llamar("PUT", "/api/carritos/"+id+"/cupon", map[string]string{"codigo": "GRATIS"}, &e)
	s.llamar("GET", "/api/carritos/"+id, nil, &c)
	comprobar(t, estado == 400 && c.Cupon == "desc10", "HTTP %d, cupón vigente %q", estado, c.Cupon)
}

// HU4: Como cliente quiero pagar con tarjeta o con transferencia y recibir
// una orden con su comprobante.
func TestHU4_PagarYRecibirOrden(t *testing.T) {
	s := abrirTienda(t)
	for _, caso := range []struct {
		metodo string
		pago   map[string]any
		clave  string
	}{
		{"Tarjeta", map[string]any{"tipo": "tarjeta", "numero": "4111111111111111", "cupo": 5000}, "terminada en 1111"},
		{"Transferencia", map[string]any{"tipo": "transferencia", "cuenta": "2200123456", "saldo": 5000}, "cuenta 2200123456"},
	} {
		s.paso("Dado un carrito con 2 camisetas")
		id := s.nuevoCarrito()
		camiseta := s.buscar("Camiseta")
		s.agregar(id, camiseta.ID, 2, nil)

		s.paso("Cuando pago con %s", caso.metodo)
		var o orden
		estado := s.llamar("POST", "/api/carritos/"+id+"/checkout", caso.pago, &o)

		s.paso("Entonces recibo la orden (201) con total $41.40 y comprobante \"…%s…\"", caso.clave)
		comprobar(t, estado == 201 && o.Total == 41.40 && o.MetodoPago == caso.metodo && strings.Contains(o.Comprobante, caso.clave), "HTTP %d, orden %+v", estado, o)

		s.paso("Y la orden aparece en el historial y el stock bajó en 2")
		var consultada orden
		s.llamar("GET", "/api/ordenes/"+o.ID, nil, &consultada)
		despues := s.buscar("Camiseta")
		comprobar(t, consultada.ID == o.ID && despues.Stock == camiseta.Stock-2, "orden %q, stock %d → %d", consultada.ID, camiseta.Stock, despues.Stock)
	}
}

// HU5: Como cliente, si mi pago es rechazado, no quiero que se me cobre ni
// perder mi carrito, para poder intentar con otro medio de pago.
func TestHU5_PagoRechazado(t *testing.T) {
	s := abrirTienda(t)
	laptop := s.buscar("Laptop")

	s.paso("Dado un carrito con 2 laptops (total $1955.00)")
	id := s.nuevoCarrito()
	s.agregar(id, laptop.ID, 2, nil)

	s.paso("Cuando pago con una tarjeta de cupo $100")
	var e errorAPI
	estado := s.llamar("POST", "/api/carritos/"+id+"/checkout", map[string]any{"tipo": "tarjeta", "numero": "4111", "cupo": 100}, &e)

	s.paso("Entonces el pago se rechaza (402), el stock no cambia y el carrito se conserva")
	var c carrito
	s.llamar("GET", "/api/carritos/"+id, nil, &c)
	comprobar(t, estado == 402 && strings.Contains(e.Error, "cupo insuficiente"), "HTTP %d, mensaje %q", estado, e.Error)
	comprobar(t, s.buscar("Laptop").Stock == laptop.Stock && len(c.Items) == 1, "stock %d, ítems %d", s.buscar("Laptop").Stock, len(c.Items))

	s.paso("Cuando reintento por transferencia con saldo suficiente")
	var o orden
	estado = s.llamar("POST", "/api/carritos/"+id+"/checkout", map[string]any{"tipo": "transferencia", "cuenta": "2200", "saldo": 5000}, &o)

	s.paso("Entonces la compra se completa (201)")
	comprobar(t, estado == 201 && o.Total == 1955, "HTTP %d, orden %+v", estado, o)
}

// HU6: Como administrador quiero crear, actualizar y eliminar productos,
// y que el sistema rechace datos inválidos.
func TestHU6_AdministrarInventario(t *testing.T) {
	s := abrirTienda(t)

	s.paso("Cuando creo el producto \"Audífonos\" a $29.99 con 25 unidades")
	var p producto
	estado := s.llamar("POST", "/api/productos", map[string]any{"nombre": "Audífonos", "categoria": "Tecnología", "precio": 29.99, "stock": 25}, &p)
	comprobar(t, estado == 201 && p.ID != "", "HTTP %d, producto %+v", estado, p)

	s.paso("Y le cambio el precio a $24.99")
	s.llamar("PATCH", "/api/productos/"+p.ID, map[string]any{"precio": 24.99}, &p)
	comprobar(t, p.Precio == 24.99 && p.Stock == 25, "producto %+v", p)

	s.paso("Entonces los clientes lo ven en el catálogo con el nuevo precio")
	comprobar(t, s.buscar("Audífonos").Precio == 24.99, "precio en el catálogo: %v", s.buscar("Audífonos").Precio)

	s.paso("Cuando intento datos inválidos (precio negativo, stock negativo, nombre vacío)")
	for _, invalido := range []map[string]any{
		{"nombre": "X", "categoria": "Y", "precio": -1, "stock": 1},
		{"nombre": "X", "categoria": "Y", "precio": 1, "stock": -1},
		{"nombre": "", "categoria": "Y", "precio": 1, "stock": 1},
	} {
		estado := s.llamar("POST", "/api/productos", invalido, nil)
		comprobar(t, estado == 400, "datos inválidos %v → HTTP %d, se esperaba 400", invalido, estado)
	}

	s.paso("Y elimino el producto")
	estado = s.llamar("DELETE", "/api/productos/"+p.ID, nil, nil)

	s.paso("Entonces responde 204 y ya no se puede consultar (404)")
	comprobar(t, estado == 204 && s.llamar("GET", "/api/productos/"+p.ID, nil, nil) == 404, "eliminar → HTTP %d", estado)
}

// HU7: Como administrador quiero ver un reporte de ventas y la actividad
// reciente de la tienda para tomar decisiones.
func TestHU7_ReporteYActividad(t *testing.T) {
	s := abrirTienda(t)

	s.paso("Dado que un cliente compra 6 laptops y otro 2 mouses por transferencia")
	id := s.nuevoCarrito()
	s.agregar(id, s.buscar("Laptop").ID, 6, nil)
	s.llamar("POST", "/api/carritos/"+id+"/checkout", map[string]any{"tipo": "tarjeta", "numero": "4111", "cupo": 10000}, nil)
	id = s.nuevoCarrito()
	s.agregar(id, s.buscar("Mouse").ID, 2, nil)
	s.llamar("POST", "/api/carritos/"+id+"/checkout", map[string]any{"tipo": "transferencia", "cuenta": "1", "saldo": 100}, nil)

	s.paso("Cuando consulto el reporte de ingresos")
	var r struct {
		TotalOrdenes     int                `json:"total_ordenes"`
		UnidadesVendidas int                `json:"unidades_vendidas"`
		IngresosTotales  float64            `json:"ingresos_totales"`
		PorMetodo        map[string]float64 `json:"ingresos_por_metodo_pago"`
	}
	s.llamar("GET", "/api/reportes/ingresos", nil, &r)

	s.paso("Entonces veo 2 órdenes, 8 unidades y $5900.65 desglosados por método de pago")
	comprobar(t, r.TotalOrdenes == 2 && r.UnidadesVendidas == 8 && r.IngresosTotales == 5900.65, "reporte %+v", r)
	comprobar(t, r.PorMetodo["Tarjeta"] == 5865 && r.PorMetodo["Transferencia"] == 35.65, "por método %v", r.PorMetodo)

	s.paso("Y en la actividad reciente aparece la alerta de que quedan 4 laptops")
	var actividad struct {
		Recientes []struct {
			Tipo    string `json:"tipo"`
			Detalle string `json:"detalle"`
		} `json:"recientes"`
	}
	encontrada := false
	for limite := time.Now().Add(2 * time.Second); !encontrada && time.Now().Before(limite); time.Sleep(10 * time.Millisecond) {
		s.llamar("GET", "/api/eventos", nil, &actividad)
		for _, e := range actividad.Recientes {
			encontrada = encontrada || (e.Tipo == "stock_bajo" && strings.Contains(e.Detalle, "quedan 4 unidades de Laptop"))
		}
	}
	comprobar(t, encontrada, "no apareció la alerta de stock en la actividad: %+v", actividad.Recientes)
}

// HU8: Como dueño de la tienda quiero que, aunque muchos clientes compren
// al mismo tiempo, nunca se venda más de lo que hay en stock ni se cobre a
// quien no recibe el producto.
func TestHU8_CompraMasivaConcurrente(t *testing.T) {
	s := abrirTienda(t)

	s.paso("Dado un producto con 15 unidades")
	s.paso("Cuando 300 clientes intentan comprarlo al mismo tiempo (una goroutine por cliente)")
	r, err := simulador.Ejecutar(context.Background(), simulador.Config{URL: s.url, Clientes: 300, Stock: 15, Precio: 25})
	if err != nil {
		t.Fatal(err)
	}

	s.paso("Entonces se venden exactamente 15 (201) y los otros %d reciben 409 sin cobro", r.SinStockAlAgregar+r.SinStockEnCheckout)
	comprobar(t, r.Correcto(), "resultado incorrecto: %+v", r)
	comprobar(t, r.Exitosas == 15 && r.StockFinal == 0 && r.Errores == 0, "exitosas %d, stock final %d, errores %d", r.Exitosas, r.StockFinal, r.Errores)

	s.paso("Y el historial registra exactamente 15 órdenes")
	var ordenes []orden
	s.llamar("GET", "/api/ordenes", nil, &ordenes)
	comprobar(t, len(ordenes) == 15, "el historial tiene %d órdenes", len(ordenes))
	s.paso("(300 clientes atendidos en %s, %.0f solicitudes/s)", r.Duracion.Round(time.Millisecond), r.Rendimiento())
}

// HU9: Como usuario quiero usar la tienda desde el navegador, sin instalar
// nada más que el servidor.
func TestHU9_InterfazWeb(t *testing.T) {
	s := abrirTienda(t)

	s.paso("Cuando abro la página principal en el navegador")
	resp, err := http.Get(s.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	s.paso("Entonces recibo la interfaz (HTML) con sus pestañas y su script")
	comprobar(t, resp.StatusCode == 200 && strings.Contains(resp.Header.Get("Content-Type"), "text/html"), "HTTP %d, %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	for _, parte := range []string{"Tienda", "Órdenes", "Reportes", "Administración", "Concurrencia", "app.js"} {
		comprobar(t, strings.Contains(string(html), parte), "la página no contiene %q", parte)
	}

	s.paso("Y el script de la interfaz usa los servicios web de la API")
	resp, _ = http.Get(s.url + "/app.js")
	js, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, servicio := range []string{"/api/productos", "/api/carritos", "/api/ordenes", "/api/reportes/ingresos", "/api/eventos"} {
		comprobar(t, strings.Contains(string(js), servicio), "app.js no usa %s", servicio)
	}
}

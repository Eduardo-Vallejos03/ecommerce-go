package simulador

// Pruebas del simulador contra un servidor HTTP real (la aplicación
// completa en httptest) y contra servidores que fallan.

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/aplicacion"
)

func servidorTienda(t *testing.T) string {
	t.Helper()
	app, err := aplicacion.Nueva(aplicacion.Config{Logger: log.New(io.Discard, "", 0), DemoraCorreo: -1})
	if err != nil {
		t.Fatal(err)
	}
	servidor := httptest.NewServer(app.Handler())
	t.Cleanup(func() { servidor.Close(); app.Cerrar() })
	return servidor.URL
}

func TestEjecutar_ContraLaTienda(t *testing.T) {
	url := servidorTienda(t)
	casos := []struct{ clientes, stock, esperadas int }{
		{100, 10, 10}, // más clientes que stock
		{20, 50, 20},  // más stock que clientes: todos compran
		{30, 0, 0},    // sin stock: nadie compra
	}
	for _, c := range casos {
		r, err := Ejecutar(context.Background(), Config{URL: url + "/", Clientes: c.clientes, Stock: c.stock, Precio: 10})
		if err != nil {
			t.Fatal(err)
		}
		if !r.Correcto() || r.Exitosas != c.esperadas || r.StockFinal != c.stock-c.esperadas {
			t.Errorf("%d clientes / stock %d: %+v", c.clientes, c.stock, r)
		}
		if r.Solicitudes < 2*c.clientes || r.Duracion <= 0 || r.LatenciaMax < r.LatenciaP50 || !strings.HasPrefix(r.ProductoNombre, "Simulación") {
			t.Errorf("métricas inconsistentes: %+v", r)
		}
	}
}

func TestEjecutar_ServidorNoDisponible(t *testing.T) {
	servidor := httptest.NewServer(http.NotFoundHandler())
	url := servidor.URL
	servidor.Close() // nadie escucha en esa dirección
	if _, err := Ejecutar(context.Background(), Config{URL: url, Clientes: 5, Stock: 1, Precio: 1}); err == nil || !strings.Contains(err.Error(), "no se pudo conectar") {
		t.Errorf("error = %v", err)
	}
}

func TestEjecutar_ServidorQueRechaza(t *testing.T) {
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"falla"}`, http.StatusInternalServerError)
	}))
	defer servidor.Close()
	if _, err := Ejecutar(context.Background(), Config{URL: servidor.URL, Clientes: 5, Stock: 1, Precio: 1}); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("error = %v", err)
	}
}

// Si los servicios del carrito fallan, cada cliente se cuenta como error y
// el resultado NO es correcto.
func TestEjecutar_ErroresDeLosClientes(t *testing.T) {
	url := servidorTienda(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/items") {
			http.Error(w, "falla", http.StatusServiceUnavailable)
			return
		}
		destino, _ := http.NewRequest(r.Method, url+r.URL.Path, r.Body)
		destino.Header = r.Header
		resp, err := http.DefaultClient.Do(destino)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxy.Close()

	r, err := Ejecutar(context.Background(), Config{URL: proxy.URL, Clientes: 8, Stock: 3, Precio: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.Correcto() || r.Errores != 8 || len(r.MuestraErrores) != 5 || !strings.Contains(r.MuestraErrores[0], "HTTP 503") {
		t.Errorf("se esperaban 8 errores con muestra de 5: %+v", r)
	}
}

// Cancelar el context (Ctrl+C) interrumpe la simulación.
func TestEjecutar_Cancelado(t *testing.T) {
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	if _, err := Ejecutar(ctx, Config{URL: servidorTienda(t), Clientes: 5, Stock: 1, Precio: 1}); err == nil {
		t.Error("una simulación con el context cancelado debería fallar")
	}
}

package aplicacion_test

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/aplicacion"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

func nuevaApp(t *testing.T) *aplicacion.Aplicacion {
	t.Helper()
	app, err := aplicacion.Nueva(aplicacion.Config{Logger: log.New(io.Discard, "", 0), DemoraCorreo: -1})
	if err != nil {
		t.Fatal(err)
	}
	return app
}

// La interfaz web (archivos incrustados con go:embed) y la API se sirven
// desde el mismo handler.
func TestSirveInterfazWebYAPI(t *testing.T) {
	app := nuevaApp(t)
	defer app.Cerrar()
	servidor := httptest.NewServer(app.Handler())
	defer servidor.Close()

	casos := []struct {
		ruta, tipo, contiene string
		estado               int
	}{
		{"/", "text/html", "Tienda Go", 200},
		{"/app.js", "javascript", "/api/carritos", 200},
		{"/estilos.css", "text/css", "--marca", 200},
		{"/api/health", "application/json", `"estado": "ok"`, 200},
		{"/no-existe.png", "", "", 404},
	}
	for _, c := range casos {
		resp, err := http.Get(servidor.URL + c.ruta)
		if err != nil {
			t.Fatal(err)
		}
		cuerpo, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.estado {
			t.Errorf("GET %s: HTTP %d, se esperaba %d", c.ruta, resp.StatusCode, c.estado)
			continue
		}
		if c.estado == 200 && (!strings.Contains(resp.Header.Get("Content-Type"), c.tipo) || !strings.Contains(string(cuerpo), c.contiene)) {
			t.Errorf("GET %s: Content-Type %q, ¿contiene %q? %v", c.ruta, resp.Header.Get("Content-Type"), c.contiene, strings.Contains(string(cuerpo), c.contiene))
		}
	}
}

// Cerrar detiene el bus de eventos y reporta lo que procesó: una compra
// que agota un producto publica 2 eventos (orden + stock) y envía 2
// correos simulados.
func TestCerrarReportaLaActividadDelBus(t *testing.T) {
	app := nuevaApp(t)
	tnd := app.GetTienda()
	producto := tnd.GetInventario().FiltrarPorCategoria("Tecnología")[0] // Laptop, stock 10

	c := carrito.NewCarrito()
	if err := c.AgregarItem(producto, 10); err != nil {
		t.Fatal(err)
	}
	pago, _ := ordenes.NewPagoTarjeta("4111", 1e6)
	if _, err := tnd.Checkout(c, pago); err != nil {
		t.Fatal(err)
	}

	resumen := app.Cerrar()
	if resumen.EventosPublicados != 2 || resumen.CorreosEnviados != 2 || resumen.Descartados != 0 {
		t.Errorf("resumen = %+v, se esperaba 2 eventos, 2 correos y 0 descartados", resumen)
	}
	if n := len(app.GetAuditoria().Recientes(0)); n != 2 {
		t.Errorf("la auditoría registró %d eventos, se esperaban 2", n)
	}
}

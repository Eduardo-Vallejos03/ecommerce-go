package ordenes

// Prueba interna (mismo paquete) para poder llamar a generarReporte con
// distintas cantidades de goroutines.

import (
	"math"
	"math/rand"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
)

// ordenesAleatorias genera n órdenes con productos, cantidades, cupones y
// métodos de pago al azar (semilla fija para que la prueba sea repetible).
func ordenesAleatorias(t *testing.T, n int) []*Orden {
	t.Helper()
	inv, err := catalogo.NewInventarioInicial()
	if err != nil {
		t.Fatal(err)
	}
	productos := inv.ListarTodos()
	r := rand.New(rand.NewSource(42))
	lista := make([]*Orden, 0, n)
	for range n {
		c := carrito.NewCarrito()
		for range 1 + r.Intn(3) {
			_ = c.AgregarItem(productos[r.Intn(len(productos))], 1+r.Intn(3))
		}
		_ = c.SetCupon([]string{"", "desc10", "desc20", "bienvenida"}[r.Intn(4)])
		var pago MetodoPago
		if r.Intn(2) == 0 {
			pago, _ = NewPagoTarjeta("4111", 1e9)
		} else {
			pago, _ = NewPagoTransferencia("2200", 1e9)
		}
		o, err := NewOrden(c, pago)
		if err != nil {
			t.Fatal(err)
		}
		lista = append(lista, o)
	}
	return lista
}

// reporteSecuencial es el cálculo original (sin goroutines), usado como
// referencia para validar la versión concurrente.
func reporteSecuencial(lista []*Orden) ReporteVentas {
	r := ReporteVentas{TotalOrdenes: len(lista), IngresosPorMetodoPago: map[string]float64{}, IngresosPorCategoria: map[string]float64{}}
	for _, o := range lista {
		r.IngresosTotales += o.total
		r.IngresosPorMetodoPago[o.metodoPago] += o.total
		for _, l := range o.items {
			r.UnidadesVendidas += l.cantidad
			r.IngresosPorCategoria[l.categoria] += l.subtotal
		}
	}
	return r
}

func cerca(a, b float64) bool { return math.Abs(a-b) < 0.005 }

// El reporte concurrente debe dar el mismo resultado que el secuencial sin
// importar cuántas goroutines se usen.
func TestGenerarReporte_IgualAlSecuencial(t *testing.T) {
	lista := ordenesAleatorias(t, 1500)
	esperado := reporteSecuencial(lista)

	for _, tramos := range []int{1, 2, 3, 4, 7, 8, 16, 1499, 1500, 10_000} {
		r := generarReporte(lista, tramos)
		if r.TotalOrdenes != esperado.TotalOrdenes || r.UnidadesVendidas != esperado.UnidadesVendidas {
			t.Fatalf("tramos=%d: órdenes/unidades = %d/%d, se esperaba %d/%d",
				tramos, r.TotalOrdenes, r.UnidadesVendidas, esperado.TotalOrdenes, esperado.UnidadesVendidas)
		}
		if !cerca(r.IngresosTotales, esperado.IngresosTotales) {
			t.Errorf("tramos=%d: ingresos %v, se esperaba %v", tramos, r.IngresosTotales, esperado.IngresosTotales)
		}
		for metodo, v := range esperado.IngresosPorMetodoPago {
			if !cerca(r.IngresosPorMetodoPago[metodo], v) {
				t.Errorf("tramos=%d: %s = %v, se esperaba %v", tramos, metodo, r.IngresosPorMetodoPago[metodo], v)
			}
		}
		for categoria, v := range esperado.IngresosPorCategoria {
			if !cerca(r.IngresosPorCategoria[categoria], v) {
				t.Errorf("tramos=%d: %s = %v, se esperaba %v", tramos, categoria, r.IngresosPorCategoria[categoria], v)
			}
		}
		if !cerca(r.TicketPromedio, esperado.IngresosTotales/float64(esperado.TotalOrdenes)) {
			t.Errorf("tramos=%d: ticket promedio %v", tramos, r.TicketPromedio)
		}
	}
}

func TestGenerarReporte_Vacio(t *testing.T) {
	for _, tramos := range []int{-1, 0, 1, 8} {
		r := generarReporte(nil, tramos)
		if r.TotalOrdenes != 0 || r.IngresosTotales != 0 || r.TicketPromedio != 0 {
			t.Errorf("tramos=%d: un historial vacío debería dar un reporte en cero: %+v", tramos, r)
		}
		// Maps vacíos (no nil) para que el JSON sea {} y no null.
		if r.IngresosPorMetodoPago == nil || r.IngresosPorCategoria == nil {
			t.Errorf("tramos=%d: los maps del reporte no deberían ser nil", tramos)
		}
	}
}

func TestGenerarReporte_DesdeHistorial(t *testing.T) {
	h := NewHistorialOrdenes()
	for _, o := range ordenesAleatorias(t, 10) {
		if err := h.RegistrarOrden(o); err != nil {
			t.Fatal(err)
		}
	}
	r := h.GenerarReporte()
	if r.TotalOrdenes != 10 || !cerca(r.IngresosTotales, h.CalcularIngresos()) {
		t.Errorf("reporte %+v no coincide con el historial (ingresos %v)", r, h.CalcularIngresos())
	}
	// El reporte es una copia: modificarlo no afecta al siguiente.
	r.IngresosPorMetodoPago["Tarjeta"] = -1
	if h.GenerarReporte().IngresosPorMetodoPago["Tarjeta"] == -1 {
		t.Error("modificar un reporte no debería afectar a los siguientes")
	}
}

func TestConversionCentavos(t *testing.T) {
	casos := map[float64]int64{0: 0, 0.01: 1, 0.1 + 0.2: 30, 906.91: 90691, 12.600000000000001: 1260}
	for dolares, centavos := range casos {
		if got := aCentavos(dolares); got != centavos {
			t.Errorf("aCentavos(%v) = %d, se esperaba %d", dolares, got, centavos)
		}
	}
	if aDolares(90691) != 906.91 {
		t.Errorf("aDolares(90691) = %v", aDolares(90691))
	}
}

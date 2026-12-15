package tienda_test

// Pruebas de CONCURRENCIA de la Tienda. Deben ejecutarse con el detector de
// carreras de Go:  go test -race ./...
// Muchas goroutines operan a la vez sobre la misma tienda; al final se
// verifican invariantes que solo se cumplen si la sincronización es
// correcta (stock nunca negativo, ventas = stock vendido, órdenes
// coherentes).

import (
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// 200 clientes compran a la vez 1 unidad de un producto con stock 30: deben
// venderse exactamente 30 y los demás deben recibir ErrStockInsuficiente.
func TestConcurrencia_NoSeVendeDeMas(t *testing.T) {
	const clientes, stock = 200, 30
	tnd, laptop, _, _ := escenario(t, stock, 5)

	var wg sync.WaitGroup
	var mu sync.Mutex
	exitosas, sinStock := 0, 0
	for range clientes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := tnd.CrearCarrito()
			err := tnd.ConCarrito(id, func(c *carrito.Carrito) error { return c.AgregarItem(laptop, 1) })
			if err == nil {
				pago, _ := ordenes.NewPagoTarjeta("4111", 1e6)
				_, err = tnd.CheckoutCarrito(id, pago)
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				exitosas++
			case errors.Is(err, catalogo.ErrStockInsuficiente):
				sinStock++
			default:
				t.Errorf("error inesperado: %v", err)
			}
		}()
	}
	wg.Wait()

	if exitosas != stock || laptop.GetStock() != 0 || exitosas+sinStock != clientes {
		t.Errorf("exitosas=%d sinStock=%d stockFinal=%d; se esperaba %d ventas y stock 0", exitosas, sinStock, laptop.GetStock(), stock)
	}
	if n := tnd.GetHistorial().CantidadOrdenes(); n != stock {
		t.Errorf("el historial tiene %d órdenes, se esperaban %d", n, stock)
	}
}

// Muchas solicitudes simultáneas sobre el MISMO carrito (como un doble clic
// repetido) no pierden actualizaciones: el mutex del carrito las serializa.
func TestConcurrencia_MismoCarrito(t *testing.T) {
	tnd, _, mouse, _ := escenario(t, 10, 1000)
	id := tnd.CrearCarrito()

	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := tnd.ConCarrito(id, func(c *carrito.Carrito) error { return c.AgregarItem(mouse, 1) }); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	_ = tnd.ConCarrito(id, func(c *carrito.Carrito) error {
		if items := c.GetItems(); len(items) != 1 || items[0].GetCantidad() != 100 {
			t.Errorf("se esperaba 1 línea con 100 unidades; hay %d líneas", len(items))
		}
		return nil
	})
}

// Si el administrador cambia el precio de un producto MIENTRAS se pagan
// órdenes, cada orden debe ser coherente consigo misma: el subtotal de
// cada línea = precio unitario × cantidad, la suma de las líneas = subtotal
// de la orden y el total cobrado corresponde a ese subtotal.
func TestConcurrencia_CambioDePrecioDuranteElCheckout(t *testing.T) {
	tnd, _, mouse, _ := escenario(t, 10, 100_000)

	detener := make(chan struct{})
	var admin sync.WaitGroup
	admin.Add(1)
	go func() { // el "administrador" alterna el precio sin parar
		defer admin.Done()
		for i := 0; ; i++ {
			select {
			case <-detener:
				return
			default:
				_ = mouse.SetPrecio([]float64{10, 20}[i%2])
			}
		}
	}()

	var wg sync.WaitGroup
	for range 300 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := carrito.NewCarrito()
			_ = c.AgregarItem(mouse, 3)
			pago, _ := ordenes.NewPagoTarjeta("4111", 1e6)
			if _, err := tnd.Checkout(c, pago); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(detener)
	admin.Wait()

	incoherentes := 0
	for _, o := range tnd.GetHistorial().GetOrdenes() {
		var suma float64
		for _, l := range o.GetItems() {
			if l.GetSubtotal() != l.GetPrecioUnitario()*float64(l.GetCantidad()) {
				incoherentes++
			}
			suma += l.GetSubtotal()
		}
		// Regla de la factura: el IVA se redondea por separado sobre la base
		// imponible y el total es base + IVA (no base × 1.15 redondeado una
		// sola vez, que puede diferir en un centavo: 46.5 × 1.15 = 53.475).
		base := redondear(o.GetSubtotal() - o.GetDescuento())
		if suma != o.GetSubtotal() || o.GetIVA() != redondear(base*0.15) || o.GetTotal() != redondear(base+o.GetIVA()) {
			incoherentes++
		}
	}
	if incoherentes > 0 {
		t.Errorf("%d de %d órdenes son incoherentes (líneas, subtotal y total no cuadran)", incoherentes, tnd.GetHistorial().CantidadOrdenes())
	}
}

func redondear(valor float64) float64 { return math.Round(valor*100) / 100 }

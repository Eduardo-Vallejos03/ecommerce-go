package tienda_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/eventos"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/tienda"
)

// publicadorFalso implementa eventos.Publicador guardando los eventos en
// memoria, para verificar qué publica la tienda sin levantar el bus real
// (gracias a que la Tienda depende de la interfaz y no del Bus concreto).
type publicadorFalso struct {
	mu      sync.Mutex
	eventos []eventos.Evento
}

func (p *publicadorFalso) Publicar(e eventos.Evento) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.eventos = append(p.eventos, e)
}

func (p *publicadorFalso) tipos() []eventos.Tipo {
	p.mu.Lock()
	defer p.mu.Unlock()
	tipos := make([]eventos.Tipo, len(p.eventos))
	for i, e := range p.eventos {
		tipos[i] = e.Tipo
	}
	return tipos
}

// escenario crea una tienda con dos productos y un publicador falso.
func escenario(t *testing.T, stockLaptop, stockMouse int) (*tienda.Tienda, *catalogo.Producto, *catalogo.Producto, *publicadorFalso) {
	t.Helper()
	inv := catalogo.NewInventario()
	laptop, _ := catalogo.NewProducto("Laptop", "Tecnología", 850, stockLaptop)
	mouse, _ := catalogo.NewProducto("Mouse", "Tecnología", 15.5, stockMouse)
	for _, p := range []*catalogo.Producto{laptop, mouse} {
		if err := inv.AgregarProducto(p); err != nil {
			t.Fatal(err)
		}
	}
	tnd, err := tienda.NewTienda(inv)
	if err != nil {
		t.Fatal(err)
	}
	pub := &publicadorFalso{}
	tnd.SetPublicadorEventos(pub)
	return tnd, laptop, mouse, pub
}

func tarjeta(t *testing.T, cupo float64) *ordenes.PagoTarjeta {
	t.Helper()
	p, err := ordenes.NewPagoTarjeta("4111111111111111", cupo)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNewTienda(t *testing.T) {
	if _, err := tienda.NewTienda(nil); err == nil {
		t.Error("una tienda sin inventario debería fallar")
	}
	tnd, _, _, _ := escenario(t, 1, 1)
	if tnd.GetInventario() == nil || tnd.GetHistorial() == nil {
		t.Error("la tienda debería exponer su inventario e historial")
	}
}

func TestCheckout_Exitoso(t *testing.T) {
	tnd, laptop, mouse, pub := escenario(t, 10, 6)
	c := carrito.NewCarrito()
	_ = c.AgregarItem(laptop, 2)
	_ = c.AgregarItem(mouse, 3)
	pago := tarjeta(t, 5000)

	orden, err := tnd.Checkout(c, pago)
	if err != nil {
		t.Fatal(err)
	}
	if laptop.GetStock() != 8 || mouse.GetStock() != 3 {
		t.Errorf("stock tras la compra: laptop=%d mouse=%d, se esperaba 8/3", laptop.GetStock(), mouse.GetStock())
	}
	if !c.EstaVacio() {
		t.Error("el carrito debería quedar vacío")
	}
	if tnd.GetHistorial().CantidadOrdenes() != 1 {
		t.Error("la orden debería registrarse en el historial")
	}
	if pago.GetCupoDisponible() != 5000-orden.GetTotal() {
		t.Errorf("se debió cobrar %v", orden.GetTotal())
	}
	// Evento de orden confirmada + stock bajo del mouse (quedan 3 ≤ 5).
	tipos := pub.tipos()
	if len(tipos) != 2 || tipos[0] != eventos.OrdenConfirmada || tipos[1] != eventos.StockBajo {
		t.Errorf("eventos publicados: %v", tipos)
	}
	if pub.eventos[0].Referencia != orden.GetID() || pub.eventos[0].Monto != orden.GetTotal() {
		t.Errorf("el evento de orden debería llevar su id y total: %+v", pub.eventos[0])
	}
	if !strings.Contains(pub.eventos[1].Detalle, "quedan 3 unidades de Mouse") {
		t.Errorf("detalle de stock bajo: %q", pub.eventos[1].Detalle)
	}
}

// Corrección del paso 1: si no hay stock suficiente, NO se cobra.
func TestCheckout_StockInsuficienteNoCobra(t *testing.T) {
	tnd, laptop, mouse, pub := escenario(t, 10, 5)
	c := carrito.NewCarrito()
	_ = c.AgregarItem(laptop, 1)
	_ = c.AgregarItem(mouse, 5)
	if err := mouse.SetStock(2); err != nil { // otro cliente compró mientras tanto
		t.Fatal(err)
	}
	pago := tarjeta(t, 5000)

	_, err := tnd.Checkout(c, pago)
	if !errors.Is(err, catalogo.ErrStockInsuficiente) {
		t.Fatalf("error %v, se esperaba ErrStockInsuficiente", err)
	}
	if pago.GetCupoDisponible() != 5000 {
		t.Errorf("se cobró sin stock: cupo restante %v", pago.GetCupoDisponible())
	}
	if laptop.GetStock() != 10 || mouse.GetStock() != 2 {
		t.Errorf("el stock cambió: laptop=%d mouse=%d (la reserva debe ser todo o nada)", laptop.GetStock(), mouse.GetStock())
	}
	if c.EstaVacio() || tnd.GetHistorial().CantidadOrdenes() != 0 || len(pub.tipos()) != 0 {
		t.Error("una compra fallida no debe vaciar el carrito, registrar órdenes ni publicar eventos")
	}
}

// Si el pago es rechazado, el stock reservado se devuelve al inventario.
func TestCheckout_PagoRechazadoLiberaElStock(t *testing.T) {
	tnd, laptop, _, pub := escenario(t, 10, 5)
	c := carrito.NewCarrito()
	_ = c.AgregarItem(laptop, 3)

	_, err := tnd.Checkout(c, tarjeta(t, 100))
	if !errors.Is(err, ordenes.ErrPagoRechazado) {
		t.Fatalf("error %v, se esperaba ErrPagoRechazado", err)
	}
	if laptop.GetStock() != 10 {
		t.Errorf("el stock reservado no se liberó: %d", laptop.GetStock())
	}
	if c.EstaVacio() {
		t.Error("el carrito debería conservarse para reintentar el pago")
	}
	if tipos := pub.tipos(); len(tipos) != 1 || tipos[0] != eventos.PagoRechazado {
		t.Errorf("eventos publicados: %v, se esperaba [pago_rechazado]", tipos)
	}
}

func TestCheckout_EntradasInvalidas(t *testing.T) {
	tnd, laptop, _, _ := escenario(t, 10, 5)
	if _, err := tnd.Checkout(carrito.NewCarrito(), tarjeta(t, 1)); err == nil {
		t.Error("checkout con carrito vacío debería fallar")
	}
	if _, err := tnd.Checkout(nil, tarjeta(t, 1)); err == nil {
		t.Error("checkout con carrito nil debería fallar")
	}
	c := carrito.NewCarrito()
	_ = c.AgregarItem(laptop, 1)
	if _, err := tnd.Checkout(c, nil); err == nil {
		t.Error("checkout sin método de pago debería fallar")
	}
}

// Si un producto del carrito se elimina del catálogo antes de pagar, el
// checkout debe rechazarse como un conflicto (el producto ya no está
// disponible), no como "no encontrado": el carrito sí existe, y la API
// respondería 404 haciendo creer al cliente que su carrito desapareció.
func TestCheckout_ProductoEliminadoEsConflicto(t *testing.T) {
	tnd, laptop, _, _ := escenario(t, 10, 5)
	c := carrito.NewCarrito()
	_ = c.AgregarItem(laptop, 1)
	if err := tnd.GetInventario().EliminarProducto(laptop.GetID()); err != nil {
		t.Fatal(err)
	}

	_, err := tnd.Checkout(c, tarjeta(t, 5000))
	if !errors.Is(err, tienda.ErrProductoNoDisponible) {
		t.Fatalf("error %v, se esperaba ErrProductoNoDisponible", err)
	}
	if errors.Is(err, catalogo.ErrProductoNoEncontrado) {
		t.Error("el error no debería confundirse con un recurso inexistente (404)")
	}
}

func TestAvisoDeStock(t *testing.T) {
	casos := []struct {
		stock, compra int
		detalle       string
	}{
		{7, 1, ""}, // quedan 6: sin aviso
		{7, 2, "quedan 5 unidades de Laptop"},
		{2, 1, "queda 1 unidad de Laptop"},
		{2, 2, "Laptop se agotó"},
	}
	for _, caso := range casos {
		tnd, laptop, _, pub := escenario(t, caso.stock, 5)
		c := carrito.NewCarrito()
		_ = c.AgregarItem(laptop, caso.compra)
		if _, err := tnd.Checkout(c, tarjeta(t, 1e6)); err != nil {
			t.Fatal(err)
		}
		var detalle string
		for _, e := range pub.eventos {
			if e.Tipo == eventos.StockBajo {
				detalle = e.Detalle
			}
		}
		if detalle != caso.detalle {
			t.Errorf("stock %d − %d: aviso %q, se esperaba %q", caso.stock, caso.compra, detalle, caso.detalle)
		}
	}
}

func TestTiendaSinPublicador(t *testing.T) {
	inv, _ := catalogo.NewInventarioInicial()
	tnd, _ := tienda.NewTienda(inv) // como la CLI: sin bus de eventos
	c := carrito.NewCarrito()
	_ = c.AgregarItem(inv.ListarTodos()[0], 1)
	if _, err := tnd.Checkout(c, tarjeta(t, 1e6)); err != nil {
		t.Fatalf("la tienda debe funcionar sin publicador de eventos: %v", err)
	}
}

func TestCarritosDelServidor(t *testing.T) {
	tnd, laptop, _, _ := escenario(t, 10, 5)

	id := tnd.CrearCarrito()
	if id == "" || id == tnd.CrearCarrito() {
		t.Fatal("cada carrito debería tener un id único")
	}
	err := tnd.ConCarrito(id, func(c *carrito.Carrito) error { return c.AgregarItem(laptop, 2) })
	if err != nil {
		t.Fatal(err)
	}
	// El error de fn se propaga a quien llama.
	errFn := errors.New("falla dentro de fn")
	if err := tnd.ConCarrito(id, func(*carrito.Carrito) error { return errFn }); !errors.Is(err, errFn) {
		t.Errorf("ConCarrito debería retornar el error de fn: %v", err)
	}
	if err := tnd.ConCarrito("no-existe", func(*carrito.Carrito) error { return nil }); !errors.Is(err, tienda.ErrCarritoNoEncontrado) {
		t.Errorf("error %v, se esperaba ErrCarritoNoEncontrado", err)
	}

	orden, err := tnd.CheckoutCarrito(id, tarjeta(t, 5000))
	if err != nil || orden.GetTotal() != 1955 {
		t.Fatalf("CheckoutCarrito: orden %v, err %v", orden, err)
	}
	if _, err := tnd.CheckoutCarrito(id, tarjeta(t, 5000)); err == nil {
		t.Error("pagar dos veces el mismo carrito (ya vacío) debería fallar")
	}
	if _, err := tnd.CheckoutCarrito("no-existe", tarjeta(t, 5000)); !errors.Is(err, tienda.ErrCarritoNoEncontrado) {
		t.Errorf("error %v, se esperaba ErrCarritoNoEncontrado", err)
	}
}

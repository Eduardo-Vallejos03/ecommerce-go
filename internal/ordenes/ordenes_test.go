package ordenes_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// carritoDeReferencia arma el carrito usado en todo el proyecto:
// 1 laptop ($850) + 3 cafés ($8.75) con cupón desc10 → total $906.91.
func carritoDeReferencia(t *testing.T) (*carrito.Carrito, *catalogo.Producto, *catalogo.Producto) {
	t.Helper()
	laptop, err := catalogo.NewProducto("Laptop", "Tecnología", 850, 10)
	if err != nil {
		t.Fatal(err)
	}
	cafe, err := catalogo.NewProducto("Café", "Alimentos", 8.75, 200)
	if err != nil {
		t.Fatal(err)
	}
	c := carrito.NewCarrito()
	if err := c.AgregarItem(laptop, 1); err != nil {
		t.Fatal(err)
	}
	if err := c.AgregarItem(cafe, 3); err != nil {
		t.Fatal(err)
	}
	if err := c.SetCupon("desc10"); err != nil {
		t.Fatal(err)
	}
	return c, laptop, cafe
}

func TestMetodosDePago_Constructores(t *testing.T) {
	if _, err := ordenes.NewPagoTarjeta(" ", 100); err == nil {
		t.Error("tarjeta sin número debería fallar")
	}
	if _, err := ordenes.NewPagoTarjeta("4111", -1); err == nil {
		t.Error("tarjeta con cupo negativo debería fallar")
	}
	if _, err := ordenes.NewPagoTransferencia("", 100); err == nil {
		t.Error("transferencia sin cuenta debería fallar")
	}
	if _, err := ordenes.NewPagoTransferencia("123", -1); err == nil {
		t.Error("transferencia con saldo negativo debería fallar")
	}
}

// Polimorfismo: la misma prueba se ejecuta con cada implementación de la
// interfaz MetodoPago.
func TestMetodoPago_Polimorfismo(t *testing.T) {
	tarjeta, _ := ordenes.NewPagoTarjeta("4111111111111111", 100)
	transferencia, _ := ordenes.NewPagoTransferencia("2200123456", 100)

	casos := []struct {
		pago        ordenes.MetodoPago
		nombre      string
		comprobante string
	}{
		{tarjeta, "Tarjeta", "terminada en 1111"},
		{transferencia, "Transferencia", "cuenta 2200123456"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if c.pago.Nombre() != c.nombre {
				t.Errorf("Nombre() = %q", c.pago.Nombre())
			}
			comprobante, err := c.pago.ProcesarPago(60)
			if err != nil || !strings.Contains(comprobante, c.comprobante) {
				t.Fatalf("ProcesarPago(60) = %q, %v", comprobante, err)
			}
			// Quedan $40: un segundo pago de $60 se rechaza.
			if _, err := c.pago.ProcesarPago(60); err == nil {
				t.Error("el segundo pago debería rechazarse por fondos insuficientes")
			}
			if _, err := c.pago.ProcesarPago(40); err != nil {
				t.Errorf("pagar exactamente el saldo restante debería aprobarse: %v", err)
			}
			if _, err := c.pago.ProcesarPago(0); err == nil {
				t.Error("un pago de $0 debería fallar")
			}
		})
	}
	if tarjeta.GetCupoDisponible() != 0 || transferencia.GetSaldo() != 0 {
		t.Errorf("fondos restantes: tarjeta=%v transferencia=%v, se esperaba 0", tarjeta.GetCupoDisponible(), transferencia.GetSaldo())
	}
}

func TestNewOrden(t *testing.T) {
	c, laptop, cafe := carritoDeReferencia(t)
	pago, _ := ordenes.NewPagoTarjeta("4111111111111111", 5000)

	orden, err := ordenes.NewOrden(c, pago)
	if err != nil {
		t.Fatal(err)
	}
	if orden.GetID() == "" || orden.GetFecha().IsZero() {
		t.Error("la orden debería tener id y fecha")
	}
	if orden.GetSubtotal() != 876.25 || orden.GetDescuento() != 87.63 || orden.GetIVA() != 118.29 || orden.GetTotal() != 906.91 {
		t.Errorf("totales = %v / %v / %v / %v", orden.GetSubtotal(), orden.GetDescuento(), orden.GetIVA(), orden.GetTotal())
	}
	if orden.GetMetodoPago() != "Tarjeta" || !strings.Contains(orden.GetComprobante(), "906.91") {
		t.Errorf("método %q, comprobante %q", orden.GetMetodoPago(), orden.GetComprobante())
	}
	if pago.GetCupoDisponible() != 5000-906.91 {
		t.Errorf("se debió cobrar $906.91; cupo restante %v", pago.GetCupoDisponible())
	}

	// La orden es una "foto" inmutable: cambiar después el precio del
	// producto no altera la orden (corrección del paso 1).
	if err := laptop.SetPrecio(1); err != nil {
		t.Fatal(err)
	}
	lineas := orden.GetItems()
	if len(lineas) != 2 || lineas[0].GetPrecioUnitario() != 850 || lineas[0].GetSubtotal() != 850 {
		t.Errorf("la orden cambió al modificar el producto: %+v", lineas)
	}
	if lineas[0].GetProductoID() != laptop.GetID() || lineas[1].GetProductoID() != cafe.GetID() {
		t.Error("cada línea debería conservar el id de su producto")
	}
	if lineas[1].GetNombre() != "Café" || lineas[1].GetCategoria() != "Alimentos" || lineas[1].GetCantidad() != 3 || lineas[1].GetSubtotal() != 26.25 {
		t.Errorf("línea del café incorrecta: %+v", lineas[1])
	}
	// Y la suma de las líneas coincide con el subtotal cobrado.
	if suma := lineas[0].GetSubtotal() + lineas[1].GetSubtotal(); suma != orden.GetSubtotal() {
		t.Errorf("las líneas suman %v pero el subtotal es %v", suma, orden.GetSubtotal())
	}
}

func TestNewOrden_PagoRechazado(t *testing.T) {
	c, _, _ := carritoDeReferencia(t)
	pago, _ := ordenes.NewPagoTransferencia("2200123456", 100)

	orden, err := ordenes.NewOrden(c, pago)
	if orden != nil {
		t.Error("no debería generarse una orden si el pago falla")
	}
	if !errors.Is(err, ordenes.ErrPagoRechazado) {
		t.Fatalf("error %v, se esperaba ErrPagoRechazado", err)
	}
	if !strings.Contains(err.Error(), "saldo insuficiente") {
		t.Errorf("el error debería conservar la causa: %q", err)
	}
	if pago.GetSaldo() != 100 {
		t.Errorf("un pago rechazado no debería descontar saldo: %v", pago.GetSaldo())
	}
}

func TestNewOrden_DatosInvalidos(t *testing.T) {
	pago, _ := ordenes.NewPagoTarjeta("4111", 5000)
	if _, err := ordenes.NewOrden(nil, pago); err == nil {
		t.Error("carrito nil debería fallar")
	}
	if _, err := ordenes.NewOrden(carrito.NewCarrito(), pago); err == nil {
		t.Error("carrito vacío debería fallar")
	}
	c, _, _ := carritoDeReferencia(t)
	if _, err := ordenes.NewOrden(c, nil); err == nil {
		t.Error("sin método de pago debería fallar")
	}
}

func TestOrden_GetItemsRetornaCopia(t *testing.T) {
	c, _, _ := carritoDeReferencia(t)
	pago, _ := ordenes.NewPagoTarjeta("4111", 5000)
	orden, _ := ordenes.NewOrden(c, pago)

	lineas := orden.GetItems()
	lineas[0] = ordenes.LineaOrden{}
	if orden.GetItems()[0].GetNombre() != "Laptop" {
		t.Error("modificar la copia no debería alterar la orden")
	}
	if !strings.Contains(orden.Resumir(), "Laptop x1") {
		t.Errorf("Resumir() = %q", orden.Resumir())
	}
}

func TestHistorialOrdenes(t *testing.T) {
	h := ordenes.NewHistorialOrdenes()
	if err := h.RegistrarOrden(nil); err == nil {
		t.Error("registrar nil debería fallar")
	}

	var registradas []*ordenes.Orden
	for range 3 {
		c, _, _ := carritoDeReferencia(t)
		pago, _ := ordenes.NewPagoTarjeta("4111", 5000)
		o, err := ordenes.NewOrden(c, pago)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.RegistrarOrden(o); err != nil {
			t.Fatal(err)
		}
		registradas = append(registradas, o)
	}

	if h.CantidadOrdenes() != 3 {
		t.Errorf("CantidadOrdenes() = %d", h.CantidadOrdenes())
	}
	if ingresos := h.CalcularIngresos(); ingresos < 2720.72 || ingresos > 2720.74 {
		t.Errorf("CalcularIngresos() = %v, se esperaba 2720.73", ingresos)
	}
	encontrada, err := h.BuscarPorID(registradas[1].GetID())
	if err != nil || encontrada != registradas[1] {
		t.Errorf("BuscarPorID: %v, %v", encontrada, err)
	}
	if _, err := h.BuscarPorID("no-existe"); !errors.Is(err, ordenes.ErrOrdenNoEncontrada) {
		t.Errorf("error %v, se esperaba ErrOrdenNoEncontrada", err)
	}
	copia := h.GetOrdenes()
	copia[0] = nil
	if h.GetOrdenes()[0] == nil {
		t.Error("GetOrdenes debería retornar una copia")
	}
}

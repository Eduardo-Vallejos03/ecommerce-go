package carrito_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
)

func nuevoProducto(t *testing.T, nombre string, precio float64, stock int) *catalogo.Producto {
	t.Helper()
	p, err := catalogo.NewProducto(nombre, "Pruebas", precio, stock)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNewItemCarrito(t *testing.T) {
	p := nuevoProducto(t, "Mouse", 15.5, 5)

	if _, err := carrito.NewItemCarrito(nil, 1); err == nil {
		t.Error("un ítem con producto nil debería fallar")
	}
	for _, cantidad := range []int{0, -3} {
		if _, err := carrito.NewItemCarrito(p, cantidad); err == nil {
			t.Errorf("cantidad %d debería fallar", cantidad)
		}
	}
	if _, err := carrito.NewItemCarrito(p, 6); !errors.Is(err, catalogo.ErrStockInsuficiente) {
		t.Errorf("pedir más que el stock: error %v, se esperaba ErrStockInsuficiente", err)
	}
	item, err := carrito.NewItemCarrito(p, 5)
	if err != nil || item.GetCantidad() != 5 || item.GetProducto() != p {
		t.Fatalf("ítem válido: %v, %v", item, err)
	}
	if err := item.SetCantidad(6); !errors.Is(err, catalogo.ErrStockInsuficiente) {
		t.Errorf("SetCantidad(6) con stock 5: error %v", err)
	}
	if err := item.SetCantidad(0); err == nil || item.GetCantidad() != 5 {
		t.Errorf("SetCantidad(0) debería fallar sin cambiar la cantidad: err=%v cantidad=%d", err, item.GetCantidad())
	}
}

// El subtotal de una línea es dinero: debe estar redondeado a centavos.
// 4.20 × 3 en punto flotante da 12.600000000000001, que se veía así en el
// JSON de la API.
func TestSubtotal_RedondeadoACentavos(t *testing.T) {
	casos := []struct {
		precio   float64
		cantidad int
		esperado float64
	}{
		{4.20, 3, 12.60},
		{0.10, 3, 0.30},
		{8.75, 3, 26.25},
		{19.99, 7, 139.93},
	}
	for _, c := range casos {
		item, err := carrito.NewItemCarrito(nuevoProducto(t, "X", c.precio, 100), c.cantidad)
		if err != nil {
			t.Fatal(err)
		}
		if got := item.Subtotal(); got != c.esperado {
			t.Errorf("%.2f × %d = %v, se esperaba %v", c.precio, c.cantidad, got, c.esperado)
		}
	}
}

func TestAgregarItem_AcumulaYValidaElTotal(t *testing.T) {
	cafe := nuevoProducto(t, "Café", 8.75, 10)
	c := carrito.NewCarrito()

	if err := c.AgregarItem(cafe, 8); err != nil {
		t.Fatal(err)
	}
	// Corrección del paso 1: antes se aceptaba 8 + 8 = 16 con stock 10.
	err := c.AgregarItem(cafe, 8)
	if !errors.Is(err, catalogo.ErrStockInsuficiente) {
		t.Fatalf("8 + 8 con stock 10: error %v, se esperaba ErrStockInsuficiente", err)
	}
	if !strings.Contains(err.Error(), "ya tienes 8") {
		t.Errorf("el mensaje debería explicar lo que ya hay en el carrito: %q", err)
	}
	if err := c.AgregarItem(cafe, 2); err != nil {
		t.Fatal(err)
	}
	items := c.GetItems()
	if len(items) != 1 || items[0].GetCantidad() != 10 {
		t.Fatalf("se esperaba una sola línea con 10 unidades, hay %d líneas", len(items))
	}

	if err := c.AgregarItem(nil, 1); err == nil {
		t.Error("agregar nil debería fallar")
	}
	if err := c.AgregarItem(cafe, 0); err == nil {
		t.Error("agregar cantidad 0 debería fallar")
	}
}

func TestGetItems_RetornaCopia(t *testing.T) {
	c := carrito.NewCarrito()
	if err := c.AgregarItem(nuevoProducto(t, "Café", 8.75, 10), 1); err != nil {
		t.Fatal(err)
	}
	copia := c.GetItems()
	copia[0] = nil
	_ = append(copia, nil)
	if c.GetItems()[0] == nil || len(c.GetItems()) != 1 {
		t.Error("modificar el slice retornado no debería alterar el carrito (encapsulación)")
	}
}

func TestSetCupon(t *testing.T) {
	c := carrito.NewCarrito()
	for _, codigo := range []string{"desc10", "DESC20", "  Bienvenida  ", ""} {
		if err := c.SetCupon(codigo); err != nil {
			t.Errorf("SetCupon(%q): %v", codigo, err)
		}
	}
	if err := c.SetCupon("desc20"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetCupon("GRATIS"); err == nil {
		t.Error("un cupón inexistente debería fallar")
	}
	if c.GetCupon() != "desc20" {
		t.Errorf("un cupón inválido no debería reemplazar al vigente; cupón = %q", c.GetCupon())
	}
}

// Caso de referencia usado en todo el proyecto: 1 laptop + 3 cafés con
// cupón desc10 = $906.91.
func TestCalcularTotal(t *testing.T) {
	laptop := nuevoProducto(t, "Laptop", 850, 10)
	cafe := nuevoProducto(t, "Café", 8.75, 200)

	casos := []struct {
		cupon                           string
		subtotal, descuento, iva, total float64
	}{
		{"", 876.25, 0, 131.44, 1007.69},
		{"desc10", 876.25, 87.63, 118.29, 906.91},
		{"desc20", 876.25, 175.25, 105.15, 806.15},
		{"bienvenida", 876.25, 43.81, 124.87, 957.31},
	}
	for _, caso := range casos {
		t.Run("cupón "+caso.cupon, func(t *testing.T) {
			c := carrito.NewCarrito()
			_ = c.AgregarItem(laptop, 1)
			_ = c.AgregarItem(cafe, 3)
			if err := c.SetCupon(caso.cupon); err != nil {
				t.Fatal(err)
			}
			subtotal, descuento, iva, total := c.CalcularTotal()
			if subtotal != caso.subtotal || descuento != caso.descuento || iva != caso.iva || total != caso.total {
				t.Errorf("CalcularTotal() = %v / %v / %v / %v, se esperaba %v / %v / %v / %v",
					subtotal, descuento, iva, total, caso.subtotal, caso.descuento, caso.iva, caso.total)
			}
			// Coherencia contable: total = subtotal − descuento + IVA.
			if diferencia := total - (subtotal - descuento + iva); diferencia > 0.005 || diferencia < -0.005 {
				t.Errorf("el total no cuadra: %v ≠ %v − %v + %v", total, subtotal, descuento, iva)
			}
		})
	}
}

func TestVaciarCarrito(t *testing.T) {
	c := carrito.NewCarrito()
	if !c.EstaVacio() {
		t.Fatal("un carrito nuevo debería estar vacío")
	}
	_ = c.AgregarItem(nuevoProducto(t, "Café", 8.75, 10), 2)
	_ = c.SetCupon("desc10")
	c.VaciarCarrito()
	if !c.EstaVacio() || c.GetCupon() != "" {
		t.Error("VaciarCarrito debería quitar los ítems y el cupón")
	}
	if _, _, _, total := c.CalcularTotal(); total != 0 {
		t.Errorf("el total de un carrito vacío debería ser 0, es %v", total)
	}
}

func TestResumir(t *testing.T) {
	c := carrito.NewCarrito()
	_ = c.AgregarItem(nuevoProducto(t, "Café", 8.75, 10), 2)
	_ = c.SetCupon("desc10")
	resumen := c.Resumir()
	for _, parte := range []string{"1 ítem", "desc10", "$17.50", "Total"} {
		if !strings.Contains(resumen, parte) {
			t.Errorf("Resumir() = %q, debería contener %q", resumen, parte)
		}
	}
}

// La cotización calcula todo a partir de una sola lectura de precios y sus
// cifras cuadran entre sí y con CalcularTotal.
func TestCotizar(t *testing.T) {
	laptop := nuevoProducto(t, "Laptop", 850, 10)
	cafe := nuevoProducto(t, "Café", 8.75, 200)
	c := carrito.NewCarrito()
	_ = c.AgregarItem(laptop, 1)
	_ = c.AgregarItem(cafe, 3)
	_ = c.SetCupon("desc10")

	cot := c.Cotizar()
	if len(cot.Lineas) != 2 || cot.Lineas[1].PrecioUnitario != 8.75 || cot.Lineas[1].Subtotal != 26.25 || cot.Lineas[1].Producto != cafe {
		t.Fatalf("líneas: %+v", cot.Lineas)
	}
	if cot.Cupon != "desc10" || cot.Subtotal != 876.25 || cot.Descuento != 87.63 || cot.IVA != 118.29 || cot.Total != 906.91 {
		t.Errorf("cotización: %+v", cot)
	}
	if c.CalcularSubtotal() != cot.Subtotal {
		t.Errorf("CalcularSubtotal() = %v, se esperaba %v", c.CalcularSubtotal(), cot.Subtotal)
	}
	subtotal, descuento, iva, total := c.CalcularTotal()
	if subtotal != cot.Subtotal || descuento != cot.Descuento || iva != cot.IVA || total != cot.Total {
		t.Error("CalcularTotal debería coincidir con Cotizar")
	}
	// La cotización es una foto: cambiar el precio después no la altera.
	_ = cafe.SetPrecio(100)
	if cot.Lineas[1].PrecioUnitario != 8.75 || cot.Total != 906.91 {
		t.Error("una cotización ya emitida no debería cambiar")
	}
}

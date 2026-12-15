// Package carrito gestiona el carrito de compras del cliente: agregar
// ítems, calcular subtotales, aplicar cupones de descuento y el IVA (15%).
// Los structs ItemCarrito y Carrito encapsulan sus atributos (privados) y se
// manipulan exclusivamente mediante métodos públicos (Unidades 2.1 y 2.2).
package carrito

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
)

// ivaPorcentaje es el Impuesto al Valor Agregado vigente que se aplica sobre
// la base imponible (subtotal ya descontado) en cada checkout.
const ivaPorcentaje = 0.15

// ItemCarrito representa una línea del carrito de compras: el producto
// seleccionado y la cantidad solicitada. Sus atributos son privados y se
// exponen mediante Getters.
type ItemCarrito struct {
	producto *catalogo.Producto
	cantidad int
}

// NewItemCarrito construye un ItemCarrito validando que el producto exista,
// que la cantidad sea positiva y que haya stock suficiente en el catálogo
// para cubrirla (regla de negocio heredada del AA1).
func NewItemCarrito(producto *catalogo.Producto, cantidad int) (*ItemCarrito, error) {
	if producto == nil {
		return nil, errors.New("el producto no puede ser nulo")
	}
	if cantidad <= 0 {
		return nil, fmt.Errorf("la cantidad (%d) debe ser mayor a 0", cantidad)
	}
	if producto.GetStock() < cantidad {
		return nil, fmt.Errorf("%w para %q: disponible %d, solicitado %d",
			catalogo.ErrStockInsuficiente, producto.GetNombre(), producto.GetStock(), cantidad)
	}
	return &ItemCarrito{producto: producto, cantidad: cantidad}, nil
}

// GetProducto retorna el producto asociado a esta línea del carrito.
func (i *ItemCarrito) GetProducto() *catalogo.Producto { return i.producto }

// GetCantidad retorna la cantidad solicitada de este producto.
func (i *ItemCarrito) GetCantidad() int { return i.cantidad }

// SetCantidad ajusta la cantidad de un ítem ya agregado, validando que la
// nueva cantidad sea positiva y no supere el stock disponible del producto.
func (i *ItemCarrito) SetCantidad(nuevaCantidad int) error {
	if nuevaCantidad <= 0 {
		return fmt.Errorf("la cantidad (%d) debe ser mayor a 0", nuevaCantidad)
	}
	if i.producto.GetStock() < nuevaCantidad {
		return fmt.Errorf("%w para %q: disponible %d", catalogo.ErrStockInsuficiente, i.producto.GetNombre(), i.producto.GetStock())
	}
	i.cantidad = nuevaCantidad
	return nil
}

// Subtotal calcula el importe de la línea: precio unitario * cantidad.
func (i *ItemCarrito) Subtotal() float64 {
	// Se redondea a centavos: en punto flotante 4.20 × 3 = 12.600000000000001,
	// y ese valor se veía tal cual en el JSON de la API.
	return redondear(i.producto.GetPrecio() * float64(i.cantidad))
}

// Carrito agrupa los ítems seleccionados por el cliente y el cupón de
// descuento aplicado, si lo hubiera. Los ítems se almacenan en un slice para
// conservar el orden de selección (Unidad 2.1 - Estructuras de Datos).
//
// Concurrencia: un Carrito NO es seguro para uso concurrente por sí solo.
// En el servidor web, la Tienda guarda cada carrito junto a su propio
// sync.Mutex y serializa todas las operaciones sobre él (ver
// tienda.ConCarrito), de modo que dos solicitudes simultáneas sobre el
// mismo carrito se ejecutan una después de la otra.
type Carrito struct {
	items []*ItemCarrito
	cupon string
}

// NewCarrito crea un carrito vacío, sin cupón aplicado.
func NewCarrito() *Carrito {
	return &Carrito{items: make([]*ItemCarrito, 0)}
}

// AgregarItem añade un producto al carrito. Si el producto ya estaba en el
// carrito, ACUMULA la cantidad en la misma línea en lugar de crear una línea
// duplicada, y valida el total acumulado contra el stock disponible.
//
// Corrección de bug: antes cada llamada creaba una línea nueva validada solo
// contra su propia cantidad, por lo que con stock 10 se podían agregar 8 + 8
// unidades del mismo producto y cobrar 16.
func (c *Carrito) AgregarItem(producto *catalogo.Producto, cantidad int) error {
	if producto == nil {
		return errors.New("el producto no puede ser nulo")
	}
	if cantidad <= 0 {
		return fmt.Errorf("la cantidad (%d) debe ser mayor a 0", cantidad)
	}

	// Búsqueda lineal en el slice: si el producto ya existe se acumula.
	for _, item := range c.items {
		if item.producto.GetID() == producto.GetID() {
			total := item.cantidad + cantidad
			if total > producto.GetStock() {
				return fmt.Errorf("%w para %q: disponible %d, ya tienes %d en el carrito y solicitas %d más",
					catalogo.ErrStockInsuficiente, producto.GetNombre(), producto.GetStock(), item.cantidad, cantidad)
			}
			return item.SetCantidad(total)
		}
	}

	// Producto nuevo en el carrito: el constructor valida cantidad y stock.
	item, err := NewItemCarrito(producto, cantidad)
	if err != nil {
		return err
	}
	c.items = append(c.items, item)
	return nil
}

// GetItems retorna una copia del slice de ítems del carrito, evitando que
// quien llama pueda mutar el estado interno directamente (encapsulación).
func (c *Carrito) GetItems() []*ItemCarrito {
	return slices.Clone(c.items)
}

// GetCupon retorna el código de cupón actualmente aplicado ("" si ninguno).
func (c *Carrito) GetCupon() string { return c.cupon }

// SetCupon normaliza y valida el código de cupón ingresado mediante un
// switch (Unidad 1.2 - condicionales). Un código vacío significa "sin cupón".
func (c *Carrito) SetCupon(codigo string) error {
	codigoNormalizado := strings.ToLower(strings.TrimSpace(codigo))
	switch codigoNormalizado {
	case "", "desc10", "desc20", "bienvenida":
		c.cupon = codigoNormalizado
		return nil
	default:
		return fmt.Errorf("el cupón %q no es válido (usa desc10, desc20, bienvenida o déjalo vacío)", codigo)
	}
}

// EstaVacio indica si el carrito no contiene ítems; se usa para validar que
// no se finalice una compra ni un checkout sin productos seleccionados.
func (c *Carrito) EstaVacio() bool {
	return len(c.items) == 0
}

// CalcularSubtotal recorre (for) los ítems del carrito acumulando el
// subtotal de cada línea (precio * cantidad).
func (c *Carrito) CalcularSubtotal() float64 {
	var subtotal float64
	for _, item := range c.items {
		subtotal += item.Subtotal()
	}
	return subtotal
}

// CalcularDescuento aplica, mediante un switch, el porcentaje de descuento
// correspondiente al cupón activo sobre el subtotal recibido.
func (c *Carrito) CalcularDescuento(subtotal float64) float64 {
	switch c.cupon {
	case "desc10":
		return subtotal * 0.10
	case "desc20":
		return subtotal * 0.20
	case "bienvenida":
		return subtotal * 0.05
	default:
		return 0
	}
}

// CalcularIVA calcula el Impuesto al Valor Agregado (15%) sobre la base
// imponible recibida (subtotal ya descontado el cupón).
func (c *Carrito) CalcularIVA(baseImponible float64) float64 {
	return baseImponible * ivaPorcentaje
}

// LineaCotizada es una línea del carrito con el precio "congelado" en el
// momento de cotizar.
type LineaCotizada struct {
	Producto       *catalogo.Producto
	PrecioUnitario float64
	Cantidad       int
	Subtotal       float64
}

// Cotizacion es una "fotografía" coherente del carrito: todas sus cifras se
// calculan a partir de UNA sola lectura del precio de cada producto. Es un
// objeto valor (se retorna por copia), por eso sus campos son públicos.
type Cotizacion struct {
	Lineas    []LineaCotizada
	Cupon     string
	Subtotal  float64
	Descuento float64
	IVA       float64
	Total     float64
}

// Cotizar lee el precio de cada producto una única vez y calcula con esos
// valores las líneas, el subtotal, el descuento, el IVA y el total.
//
// Corrección de un error de concurrencia: antes el checkout leía el precio
// por separado para el total, para el precio unitario y para el subtotal de
// cada línea. Cada lectura estaba protegida por el mutex del producto (no
// había carrera de datos), pero si un administrador cambiaba el precio entre
// una lectura y otra, la orden quedaba incoherente: se cobraba un total
// calculado con un precio y las líneas mostraban otro.
//
// Cada monto se redondea a centavos en el momento en que se calcula (como en
// una factura real), de modo que total = (subtotal - descuento) + iva se
// cumple exactamente.
func (c *Carrito) Cotizar() Cotizacion {
	cotizacion := Cotizacion{Cupon: c.cupon, Lineas: make([]LineaCotizada, 0, len(c.items))}
	var subtotal float64
	for _, item := range c.items {
		precio := item.producto.GetPrecio() // la ÚNICA lectura del precio
		linea := LineaCotizada{
			Producto:       item.producto,
			PrecioUnitario: precio,
			Cantidad:       item.cantidad,
			Subtotal:       redondear(precio * float64(item.cantidad)),
		}
		cotizacion.Lineas = append(cotizacion.Lineas, linea)
		subtotal += linea.Subtotal
	}
	cotizacion.Subtotal = redondear(subtotal)
	cotizacion.Descuento = redondear(c.CalcularDescuento(cotizacion.Subtotal))
	baseImponible := redondear(cotizacion.Subtotal - cotizacion.Descuento)
	cotizacion.IVA = redondear(c.CalcularIVA(baseImponible))
	cotizacion.Total = redondear(baseImponible + cotizacion.IVA)
	return cotizacion
}

// CalcularTotal retorna subtotal, descuento del cupón, IVA y monto final a
// cobrar, tomados de una cotización coherente del carrito (ver Cotizar).
func (c *Carrito) CalcularTotal() (subtotal, descuento, iva, total float64) {
	cotizacion := c.Cotizar()
	return cotizacion.Subtotal, cotizacion.Descuento, cotizacion.IVA, cotizacion.Total
}

// redondear lleva un monto monetario a 2 decimales (centavos).
func redondear(valor float64) float64 {
	return math.Round(valor*100) / 100
}

// VaciarCarrito limpia los ítems y el cupón aplicado; se usa justo después
// de concretar una compra para dejar el carrito listo para una nueva venta.
func (c *Carrito) VaciarCarrito() {
	c.items = make([]*ItemCarrito, 0)
	c.cupon = ""
}

// Resumir implementa la interfaz Mostrable (definida en cmd/cli),
// retornando una descripción legible en consola del estado actual del
// carrito: cantidad de ítems, cupón aplicado y montos calculados.
func (c *Carrito) Resumir() string {
	subtotal, descuento, iva, total := c.CalcularTotal()
	var sb strings.Builder
	fmt.Fprintf(&sb, "Carrito con %d ítem(s)", len(c.items))
	if c.cupon != "" {
		fmt.Fprintf(&sb, " | Cupón: %s", c.cupon)
	}
	fmt.Fprintf(&sb, " | Subtotal: $%.2f | Descuento: $%.2f | IVA(15%%): $%.2f | Total: $%.2f",
		subtotal, descuento, iva, total)
	return sb.String()
}

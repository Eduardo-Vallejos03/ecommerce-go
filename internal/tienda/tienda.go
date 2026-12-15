// Package tienda es la capa de servicio del sistema de e-commerce. El
// struct Tienda compone (composición en lugar de herencia) el Inventario y
// el HistorialOrdenes, y coordina las operaciones que involucran a varios
// paquetes a la vez, como el checkout.
//
// Centralizar el checkout aquí permite que la interfaz de consola
// (cmd/cli) y los servicios web (API REST) reutilicen exactamente la
// misma regla de negocio, en lugar de duplicarla en cada interfaz.
//
// Además, la Tienda administra los carritos de compra abiertos de todos los
// clientes del servidor web, cada uno protegido por su propio mutex.
package tienda

import (
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// ErrCarritoNoEncontrado se retorna cuando se solicita un carrito cuyo id no
// existe. Es un error "centinela": quien llama puede detectarlo con
// errors.Is (por ejemplo, el servidor web lo traduce a HTTP 404).
var ErrCarritoNoEncontrado = errors.New("carrito no encontrado")

// entradaCarrito asocia un carrito con el mutex que serializa las
// operaciones sobre él. Se guarda por puntero en el map para que el mutex
// nunca se copie.
type entradaCarrito struct {
	mu      sync.Mutex
	carrito *carrito.Carrito
}

// Tienda agrupa el inventario de productos, el historial de órdenes emitidas
// y los carritos abiertos. Sus atributos son privados y se exponen mediante
// Getters y métodos (encapsulación).
type Tienda struct {
	inventario *catalogo.Inventario
	historial  *ordenes.HistorialOrdenes

	// muCarritos protege solo el map (crear o buscar carritos). Las
	// operaciones dentro de cada carrito usan el mutex de su entrada, de modo
	// que clientes distintos no se bloquean entre sí.
	muCarritos sync.RWMutex
	carritos   map[string]*entradaCarrito
}

// NewTienda construye una Tienda sobre el inventario recibido, con un
// historial de órdenes vacío. Retorna error si el inventario es nulo.
func NewTienda(inventario *catalogo.Inventario) (*Tienda, error) {
	if inventario == nil {
		return nil, errors.New("el inventario de la tienda no puede ser nulo")
	}
	return &Tienda{
		inventario: inventario,
		historial:  ordenes.NewHistorialOrdenes(),
		carritos:   make(map[string]*entradaCarrito),
	}, nil
}

// GetInventario retorna el inventario de productos de la tienda.
func (t *Tienda) GetInventario() *catalogo.Inventario { return t.inventario }

// GetHistorial retorna el historial de órdenes emitidas por la tienda.
func (t *Tienda) GetHistorial() *ordenes.HistorialOrdenes { return t.historial }

// Checkout cierra la compra de un carrito de forma ATÓMICA: o se completa
// todo (stock descontado + pago cobrado + orden registrada) o no cambia
// nada. Sigue el patrón "reservar → cobrar → liberar o confirmar":
//
//  1. Reservar: descuenta del inventario el stock de TODOS los ítems en una
//     sola operación todo-o-nada (DescontarStockLote). Si algún producto no
//     tiene stock suficiente, la compra se rechaza sin cobrar nada.
//  2. Cobrar: genera la Orden, que procesa el pago mediante la interfaz
//     MetodoPago (polimorfismo: tarjeta, transferencia, etc.).
//  3. Liberar: si el pago es rechazado, devuelve al inventario el stock
//     reservado (ReponerStockLote) para que otros clientes puedan comprarlo.
//  4. Confirmar: si el pago se aprueba, registra la orden en el historial
//     y vacía el carrito.
//
// Corrección de bug: antes el checkout cobraba primero y descontaba el stock
// después, producto por producto; si el stock no alcanzaba, el cliente ya
// había pagado por unidades que no se le podían entregar.
func (t *Tienda) Checkout(c *carrito.Carrito, pago ordenes.MetodoPago) (*ordenes.Orden, error) {
	if c == nil || c.EstaVacio() {
		return nil, errors.New("no se puede finalizar una compra con el carrito vacío")
	}
	if pago == nil {
		return nil, errors.New("debe seleccionarse un método de pago")
	}

	// Se agrupan las cantidades por id de producto (map) para reservar todo
	// el carrito en una única operación.
	cantidades := make(map[string]int)
	for _, item := range c.GetItems() {
		cantidades[item.GetProducto().GetID()] += item.GetCantidad()
	}

	// 1. Reservar el stock.
	if err := t.inventario.DescontarStockLote(cantidades); err != nil {
		return nil, fmt.Errorf("no se pudo reservar el stock: %w", err)
	}

	// 2. Cobrar (NewOrden procesa el pago de forma polimórfica).
	orden, err := ordenes.NewOrden(c, pago)
	if err != nil {
		// 3. Liberar el stock reservado porque el pago no se concretó.
		if errReponer := t.inventario.ReponerStockLote(cantidades); errReponer != nil {
			return nil, errors.Join(err, fmt.Errorf("además no se pudo reponer el stock: %w", errReponer))
		}
		return nil, err
	}

	// 4. Confirmar: registrar la orden y dejar el carrito listo para otra compra.
	if err := t.historial.RegistrarOrden(orden); err != nil {
		return nil, fmt.Errorf("el pago fue aprobado pero no se pudo registrar la orden: %w", err)
	}
	c.VaciarCarrito()
	return orden, nil
}

// CrearCarrito abre un carrito vacío para un nuevo cliente y retorna su
// identificador único (UUID v4).
func (t *Tienda) CrearCarrito() string {
	id := uuid.NewString()
	t.muCarritos.Lock()
	defer t.muCarritos.Unlock()
	t.carritos[id] = &entradaCarrito{carrito: carrito.NewCarrito()}
	return id
}

// ConCarrito ejecuta fn sobre el carrito indicado mientras mantiene tomado
// el mutex de ese carrito (patrón "monitor"). Es la única forma de acceder a
// un carrito del servidor: así, si llegan dos solicitudes simultáneas para el
// mismo carrito (por ejemplo, un doble clic en "agregar"), la segunda espera
// a que termine la primera y nunca ven el carrito a medio modificar.
//
// fn no debe guardar el puntero al carrito para usarlo después de retornar,
// porque fuera de ConCarrito ya no está protegido.
func (t *Tienda) ConCarrito(id string, fn func(c *carrito.Carrito) error) error {
	entrada, err := t.buscarCarrito(id)
	if err != nil {
		return err
	}
	entrada.mu.Lock()
	defer entrada.mu.Unlock()
	return fn(entrada.carrito)
}

// CheckoutCarrito cierra la compra del carrito indicado con el método de
// pago recibido. Mantiene bloqueado el carrito durante todo el checkout para
// que no se le agreguen ítems mientras se cobra.
func (t *Tienda) CheckoutCarrito(id string, pago ordenes.MetodoPago) (*ordenes.Orden, error) {
	var orden *ordenes.Orden
	err := t.ConCarrito(id, func(c *carrito.Carrito) error {
		var errCheckout error
		orden, errCheckout = t.Checkout(c, pago)
		return errCheckout
	})
	return orden, err
}

// buscarCarrito obtiene la entrada de un carrito por su id, protegiendo la
// lectura del map con el candado de lectura de muCarritos.
func (t *Tienda) buscarCarrito(id string) (*entradaCarrito, error) {
	t.muCarritos.RLock()
	defer t.muCarritos.RUnlock()
	entrada, existe := t.carritos[id]
	if !existe {
		return nil, fmt.Errorf("%w: %s", ErrCarritoNoEncontrado, id)
	}
	return entrada, nil
}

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
// clientes del servidor web, cada uno protegido por su propio mutex, y
// publica eventos (orden confirmada, pago rechazado, stock bajo) en un bus
// asíncrono (internal/eventos) para que otros componentes reaccionen sin
// retrasar la compra.
package tienda

import (
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/eventos"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// UmbralStockBajo es la cantidad de unidades a partir de la cual, tras una
// venta, se publica un evento de stock bajo.
const UmbralStockBajo = 5

// ErrCarritoNoEncontrado se retorna cuando se solicita un carrito cuyo id no
// existe. Es un error "centinela": quien llama puede detectarlo con
// errors.Is (por ejemplo, el servidor web lo traduce a HTTP 404).
var ErrCarritoNoEncontrado = errors.New("carrito no encontrado")

// ErrProductoNoDisponible se retorna cuando un producto del carrito se
// eliminó del catálogo antes de pagar. Es un conflicto (HTTP 409), no un
// "no encontrado" (404): el carrito sí existe.
var ErrProductoNoDisponible = errors.New("producto no disponible")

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

	// publicador recibe los eventos de la tienda. Es opcional: si es nil
	// (por ejemplo, en la interfaz de consola) no se publica nada.
	publicador eventos.Publicador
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

// SetPublicadorEventos conecta la tienda con un bus de eventos. Debe
// llamarse al configurar la tienda, antes de empezar a atender solicitudes,
// porque el campo no está protegido por un mutex.
func (t *Tienda) SetPublicadorEventos(p eventos.Publicador) { t.publicador = p }

// publicar envía un evento al bus si la tienda tiene uno conectado. Publicar
// no bloquea, así que puede llamarse mientras se tiene tomado el mutex de un
// carrito sin retrasar a los demás clientes.
func (t *Tienda) publicar(e eventos.Evento) {
	if t.publicador != nil {
		t.publicador.Publicar(e)
	}
}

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
// Al final publica eventos en el bus (orden confirmada o pago rechazado, y
// stock bajo) que se procesan en segundo plano, en otras goroutines.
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
		if errors.Is(err, catalogo.ErrProductoNoEncontrado) {
			// Se usa %v (y no %w) para la causa a propósito: así el error
			// deja de "ser" ErrProductoNoEncontrado y la API no responde 404.
			return nil, fmt.Errorf("%w: un producto del carrito ya no está en el catálogo (%v)", ErrProductoNoDisponible, err)
		}
		return nil, fmt.Errorf("no se pudo reservar el stock: %w", err)
	}

	// 2. Cobrar (NewOrden procesa el pago de forma polimórfica).
	orden, err := ordenes.NewOrden(c, pago)
	if err != nil {
		if errors.Is(err, ordenes.ErrPagoRechazado) {
			_, _, _, total := c.CalcularTotal()
			t.publicar(eventos.Evento{Tipo: eventos.PagoRechazado, Monto: total,
				Detalle: fmt.Sprintf("pago con %s rechazado por $%.2f", pago.Nombre(), total)})
		}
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

	t.publicar(eventos.Evento{Tipo: eventos.OrdenConfirmada, Referencia: orden.GetID(), Monto: orden.GetTotal(),
		Detalle: fmt.Sprintf("orden %s confirmada por $%.2f (%s)", orden.GetID()[:8], orden.GetTotal(), orden.GetMetodoPago())})
	t.avisarStockBajo(cantidades)
	return orden, nil
}

// avisarStockBajo publica un evento por cada producto vendido que quedó con
// UmbralStockBajo unidades o menos.
func (t *Tienda) avisarStockBajo(cantidades map[string]int) {
	for id := range cantidades {
		p, err := t.inventario.BuscarPorID(id)
		if err != nil {
			continue // el producto pudo eliminarse justo después de la venta
		}
		if stock := p.GetStock(); stock <= UmbralStockBajo {
			var detalle string
			switch stock {
			case 0:
				detalle = fmt.Sprintf("%s se agotó", p.GetNombre())
			case 1:
				detalle = fmt.Sprintf("queda 1 unidad de %s", p.GetNombre())
			default:
				detalle = fmt.Sprintf("quedan %d unidades de %s", stock, p.GetNombre())
			}
			t.publicar(eventos.Evento{Tipo: eventos.StockBajo, Referencia: id, Detalle: detalle})
		}
	}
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

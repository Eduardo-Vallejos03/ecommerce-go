// Package tienda es la capa de servicio del sistema de e-commerce. El
// struct Tienda compone (composición en lugar de herencia) el Inventario y
// el HistorialOrdenes, y coordina las operaciones que involucran a varios
// paquetes a la vez, como el checkout.
//
// Centralizar el checkout aquí permite que la interfaz de consola
// (cmd/cli) y los servicios web (API REST) reutilicen exactamente la
// misma regla de negocio, en lugar de duplicarla en cada interfaz.
package tienda

import (
	"errors"
	"fmt"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// Tienda agrupa el inventario de productos y el historial de órdenes
// emitidas. Sus atributos son privados y se exponen mediante Getters.
type Tienda struct {
	inventario *catalogo.Inventario
	historial  *ordenes.HistorialOrdenes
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

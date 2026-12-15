// Package ordenes implementa el checkout (cierre de compra) y el historial
// de órdenes emitidas. Introduce polimorfismo mediante la interfaz
// MetodoPago, que permite cobrar el total de una orden con distintas
// estrategias (tarjeta, transferencia) sin que NewOrden conozca los
// detalles internos de cada una (Unidad 3.2 - Interfaces y Polimorfismo).
package ordenes

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
)

// Errores centinela del paquete ordenes, detectables con errors.Is (el
// servidor web traduce ErrPagoRechazado a HTTP 402 y ErrOrdenNoEncontrada a
// HTTP 404).
var (
	ErrPagoRechazado     = errors.New("pago rechazado")
	ErrOrdenNoEncontrada = errors.New("orden no encontrada")
)

// MetodoPago define el contrato que debe cumplir cualquier forma de pago
// soportada por el sistema. Nombre() identifica el método y ProcesarPago()
// ejecuta la validación/cobro del monto total de la orden. Cualquier struct
// que implemente ambos métodos puede usarse de forma intercambiable en
// NewOrden, demostrando polimorfismo.
type MetodoPago interface {
	Nombre() string
	ProcesarPago(monto float64) (string, error)
}

// PagoTarjeta modela un pago con tarjeta de crédito/débito. Encapsula el
// número de tarjeta y el cupo disponible para validar el cobro.
type PagoTarjeta struct {
	numero         string
	cupoDisponible float64
}

// NewPagoTarjeta construye un método de pago con tarjeta, validando que el
// número no esté vacío y que el cupo disponible no sea negativo.
func NewPagoTarjeta(numero string, cupoDisponible float64) (*PagoTarjeta, error) {
	if strings.TrimSpace(numero) == "" {
		return nil, errors.New("el número de tarjeta no puede estar vacío")
	}
	if cupoDisponible < 0 {
		return nil, errors.New("el cupo disponible no puede ser negativo")
	}
	return &PagoTarjeta{numero: strings.TrimSpace(numero), cupoDisponible: cupoDisponible}, nil
}

// Nombre identifica este método de pago (implementa MetodoPago).
func (t *PagoTarjeta) Nombre() string { return "Tarjeta" }

// GetCupoDisponible retorna el cupo restante disponible en la tarjeta.
func (t *PagoTarjeta) GetCupoDisponible() float64 { return t.cupoDisponible }

// ProcesarPago valida que el cupo disponible cubra el monto de la orden y,
// de ser así, lo descuenta y retorna un comprobante de aprobación
// (implementa MetodoPago).
func (t *PagoTarjeta) ProcesarPago(monto float64) (string, error) {
	if monto <= 0 {
		return "", errors.New("el monto a pagar debe ser mayor a 0")
	}
	if monto > t.cupoDisponible {
		return "", fmt.Errorf("cupo insuficiente en la tarjeta: disponible $%.2f, requerido $%.2f", t.cupoDisponible, monto)
	}
	t.cupoDisponible -= monto

	ultimosDigitos := t.numero
	if len(t.numero) > 4 {
		ultimosDigitos = t.numero[len(t.numero)-4:]
	}
	return fmt.Sprintf("Pago con tarjeta terminada en %s aprobado por $%.2f", ultimosDigitos, monto), nil
}

// PagoTransferencia modela un pago por transferencia bancaria, validando el
// saldo disponible en la cuenta de origen antes de aprobar el cobro.
type PagoTransferencia struct {
	cuenta string
	saldo  float64
}

// NewPagoTransferencia construye un método de pago por transferencia,
// validando que la cuenta no esté vacía y que el saldo no sea negativo.
func NewPagoTransferencia(cuenta string, saldo float64) (*PagoTransferencia, error) {
	if strings.TrimSpace(cuenta) == "" {
		return nil, errors.New("el número de cuenta no puede estar vacío")
	}
	if saldo < 0 {
		return nil, errors.New("el saldo no puede ser negativo")
	}
	return &PagoTransferencia{cuenta: strings.TrimSpace(cuenta), saldo: saldo}, nil
}

// Nombre identifica este método de pago (implementa MetodoPago).
func (t *PagoTransferencia) Nombre() string { return "Transferencia" }

// GetSaldo retorna el saldo restante disponible en la cuenta.
func (t *PagoTransferencia) GetSaldo() float64 { return t.saldo }

// ProcesarPago valida que el saldo de la cuenta cubra el monto de la orden
// y, de ser así, lo descuenta y retorna un comprobante de aprobación
// (implementa MetodoPago).
func (t *PagoTransferencia) ProcesarPago(monto float64) (string, error) {
	if monto <= 0 {
		return "", errors.New("el monto a pagar debe ser mayor a 0")
	}
	if monto > t.saldo {
		return "", fmt.Errorf("saldo insuficiente en la cuenta: disponible $%.2f, requerido $%.2f", t.saldo, monto)
	}
	t.saldo -= monto
	return fmt.Sprintf("Transferencia desde la cuenta %s confirmada por $%.2f", t.cuenta, monto), nil
}

// LineaOrden es una "fotografía" inmutable de un ítem en el momento exacto
// de la compra: guarda copias del id, nombre, categoría y precio unitario
// del producto, en lugar de un puntero a él.
//
// Corrección de bug: antes la Orden guardaba punteros a los ítems del
// carrito (y estos a *catalogo.Producto), por lo que si el administrador
// cambiaba el precio de un producto después de la venta, el detalle de las
// órdenes ya emitidas también cambiaba. Una factura no debe cambiar nunca.
type LineaOrden struct {
	productoID     string
	nombre         string
	categoria      string
	precioUnitario float64
	cantidad       int
	subtotal       float64
}

// GetProductoID retorna el id del producto vendido en esta línea.
func (l LineaOrden) GetProductoID() string { return l.productoID }

// GetNombre retorna el nombre del producto tal como era al momento de la venta.
func (l LineaOrden) GetNombre() string { return l.nombre }

// GetCategoria retorna la categoría del producto al momento de la venta.
func (l LineaOrden) GetCategoria() string { return l.categoria }

// GetPrecioUnitario retorna el precio unitario cobrado (sin IVA).
func (l LineaOrden) GetPrecioUnitario() float64 { return l.precioUnitario }

// GetCantidad retorna las unidades vendidas en esta línea.
func (l LineaOrden) GetCantidad() int { return l.cantidad }

// GetSubtotal retorna precio unitario * cantidad de esta línea.
func (l LineaOrden) GetSubtotal() float64 { return l.subtotal }

// Orden representa el comprobante de una compra finalizada: ítems
// adquiridos, montos calculados en el carrito y el comprobante emitido por
// el MetodoPago utilizado en el checkout.
type Orden struct {
	id          string
	fecha       time.Time
	items       []LineaOrden
	subtotal    float64
	descuento   float64
	iva         float64
	total       float64
	metodoPago  string
	comprobante string
}

// NewOrden cierra una compra: valida que el carrito no esté vacío y que se
// haya indicado un método de pago, calcula los montos finales, procesa el
// cobro mediante el MetodoPago recibido (polimorfismo: puede ser
// *PagoTarjeta, *PagoTransferencia o cualquier otro tipo que implemente la
// interfaz) y, solo si el pago se aprueba, construye la Orden con un UUID v4
// propio y la fecha/hora actual.
func NewOrden(c *carrito.Carrito, pago MetodoPago) (*Orden, error) {
	if c == nil || c.EstaVacio() {
		return nil, errors.New("no se puede generar una orden con el carrito vacío")
	}
	if pago == nil {
		return nil, errors.New("debe seleccionarse un método de pago")
	}

	// Se toma la "fotografía" del carrito ANTES de cobrar: Cotizar lee el
	// precio de cada producto una sola vez y calcula con esos valores las
	// líneas y los totales, así lo cobrado coincide siempre con el detalle
	// aunque un precio cambie en paralelo. Los datos se copian por valor
	// para que la orden no dependa del catálogo.
	cotizacion := c.Cotizar()
	lineas := make([]LineaOrden, 0, len(cotizacion.Lineas))
	for _, l := range cotizacion.Lineas {
		lineas = append(lineas, LineaOrden{
			productoID:     l.Producto.GetID(),
			nombre:         l.Producto.GetNombre(),
			categoria:      l.Producto.GetCategoria(),
			precioUnitario: l.PrecioUnitario,
			cantidad:       l.Cantidad,
			subtotal:       l.Subtotal,
		})
	}

	comprobante, err := pago.ProcesarPago(cotizacion.Total)
	if err != nil {
		// Se envuelven dos errores a la vez (Go 1.20+): el centinela
		// ErrPagoRechazado y el motivo concreto del método de pago.
		return nil, fmt.Errorf("%w (%s): %w", ErrPagoRechazado, pago.Nombre(), err)
	}

	return &Orden{
		id:          uuid.NewString(),
		fecha:       time.Now(),
		items:       lineas,
		subtotal:    cotizacion.Subtotal,
		descuento:   cotizacion.Descuento,
		iva:         cotizacion.IVA,
		total:       cotizacion.Total,
		metodoPago:  pago.Nombre(),
		comprobante: comprobante,
	}, nil
}

// GetID retorna el identificador único (UUID v4) de la orden.
func (o *Orden) GetID() string { return o.id }

// GetFecha retorna la fecha y hora de emisión de la orden.
func (o *Orden) GetFecha() time.Time { return o.fecha }

// GetItems retorna una copia de las líneas de la orden. Como LineaOrden se
// copia por valor y sus campos son privados, quien llama no puede alterar
// el detalle de la orden (encapsulación).
func (o *Orden) GetItems() []LineaOrden { return slices.Clone(o.items) }

// GetSubtotal retorna el subtotal (antes de descuento e IVA) de la orden.
func (o *Orden) GetSubtotal() float64 { return o.subtotal }

// GetDescuento retorna el monto descontado por el cupón aplicado.
func (o *Orden) GetDescuento() float64 { return o.descuento }

// GetIVA retorna el monto de IVA (15%) cobrado en la orden.
func (o *Orden) GetIVA() float64 { return o.iva }

// GetTotal retorna el monto final cobrado en la orden.
func (o *Orden) GetTotal() float64 { return o.total }

// GetMetodoPago retorna el nombre del método de pago usado en el checkout.
func (o *Orden) GetMetodoPago() string { return o.metodoPago }

// GetComprobante retorna el texto de comprobante emitido por el MetodoPago.
func (o *Orden) GetComprobante() string { return o.comprobante }

// Resumir implementa la interfaz Mostrable (definida en cmd/cli),
// retornando una descripción legible en consola de la orden emitida.
func (o *Orden) Resumir() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Orden %s | Fecha: %s | Método: %s\n", o.id, o.fecha.Format("2006-01-02 15:04:05"), o.metodoPago)
	for _, l := range o.items {
		fmt.Fprintf(&sb, "       - %s x%d @ $%.2f = $%.2f\n", l.nombre, l.cantidad, l.precioUnitario, l.subtotal)
	}
	fmt.Fprintf(&sb, "     Subtotal: $%.2f | Descuento: $%.2f | IVA(15%%): $%.2f | Total: $%.2f\n",
		o.subtotal, o.descuento, o.iva, o.total)
	fmt.Fprintf(&sb, "     Comprobante: %s", o.comprobante)
	return sb.String()
}

// HistorialOrdenes almacena, en un slice, todas las órdenes emitidas durante
// la ejecución del programa y permite calcular los ingresos totales
// acumulados (Unidad 2.1 - Estructuras de Datos).
//
// Concurrencia: varias compras pueden confirmarse al mismo tiempo y hacer
// append sobre el mismo slice, lo cual sin protección es una condición de
// carrera. Por eso el slice está protegido por un sync.RWMutex: muchas
// lecturas simultáneas (consultar historial o ingresos) y una sola
// escritura a la vez (registrar una orden). Las Orden no tienen setters y
// nunca cambian después de crearse, por lo que pueden leerse sin candado.
type HistorialOrdenes struct {
	mu      sync.RWMutex
	ordenes []*Orden
}

// NewHistorialOrdenes crea un historial de órdenes vacío.
func NewHistorialOrdenes() *HistorialOrdenes {
	return &HistorialOrdenes{ordenes: make([]*Orden, 0)}
}

// RegistrarOrden valida que la orden no sea nula y la añade al historial.
func (h *HistorialOrdenes) RegistrarOrden(o *Orden) error {
	if o == nil {
		return errors.New("no se puede registrar una orden nula en el historial")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ordenes = append(h.ordenes, o)
	return nil
}

// GetOrdenes retorna una copia del slice de órdenes registradas.
func (h *HistorialOrdenes) GetOrdenes() []*Orden {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.ordenes)
}

// BuscarPorID retorna la orden con el id indicado o ErrOrdenNoEncontrada.
// Recorre el slice con un for (el historial suele consultarse completo y
// las búsquedas por id son poco frecuentes).
func (h *HistorialOrdenes) BuscarPorID(id string) (*Orden, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, o := range h.ordenes {
		if o.id == id {
			return o, nil
		}
	}
	return nil, fmt.Errorf("%w: no existe una orden con el id %s", ErrOrdenNoEncontrada, id)
}

// CantidadOrdenes retorna el número de órdenes registradas en el historial.
func (h *HistorialOrdenes) CantidadOrdenes() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.ordenes)
}

// CalcularIngresos suma, iterando (for) sobre el historial, el total
// cobrado en cada orden emitida.
func (h *HistorialOrdenes) CalcularIngresos() float64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var ingresos float64
	for _, o := range h.ordenes {
		ingresos += o.total
	}
	return ingresos
}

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
	"time"

	"github.com/google/uuid"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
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

// Orden representa el comprobante de una compra finalizada: ítems
// adquiridos, montos calculados en el carrito y el comprobante emitido por
// el MetodoPago utilizado en el checkout.
type Orden struct {
	id          string
	fecha       time.Time
	items       []*carrito.ItemCarrito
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

	subtotal, descuento, iva, total := c.CalcularTotal()

	comprobante, err := pago.ProcesarPago(total)
	if err != nil {
		return nil, fmt.Errorf("pago rechazado (%s): %w", pago.Nombre(), err)
	}

	return &Orden{
		id:          uuid.NewString(),
		fecha:       time.Now(),
		items:       c.GetItems(),
		subtotal:    subtotal,
		descuento:   descuento,
		iva:         iva,
		total:       total,
		metodoPago:  pago.Nombre(),
		comprobante: comprobante,
	}, nil
}

// GetID retorna el identificador único (UUID v4) de la orden.
func (o *Orden) GetID() string { return o.id }

// GetFecha retorna la fecha y hora de emisión de la orden.
func (o *Orden) GetFecha() time.Time { return o.fecha }

// GetItems retorna una copia de los ítems adquiridos en esta orden.
func (o *Orden) GetItems() []*carrito.ItemCarrito { return slices.Clone(o.items) }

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

// Resumir implementa la interfaz Mostrable (definida en cmd/main.go),
// retornando una descripción legible en consola de la orden emitida.
func (o *Orden) Resumir() string {
	return fmt.Sprintf("Orden %s | Fecha: %s | Ítems: %d | Método: %s | Total: $%.2f\n     Comprobante: %s",
		o.id, o.fecha.Format("2006-01-02 15:04:05"), len(o.items), o.metodoPago, o.total, o.comprobante)
}

// HistorialOrdenes almacena, en un slice, todas las órdenes emitidas durante
// la ejecución del programa y permite calcular los ingresos totales
// acumulados (Unidad 2.1 - Estructuras de Datos).
type HistorialOrdenes struct {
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
	h.ordenes = append(h.ordenes, o)
	return nil
}

// GetOrdenes retorna una copia del slice de órdenes registradas.
func (h *HistorialOrdenes) GetOrdenes() []*Orden { return slices.Clone(h.ordenes) }

// CantidadOrdenes retorna el número de órdenes registradas en el historial.
func (h *HistorialOrdenes) CantidadOrdenes() int { return len(h.ordenes) }

// CalcularIngresos suma, iterando (for) sobre el historial, el total
// cobrado en cada orden emitida.
func (h *HistorialOrdenes) CalcularIngresos() float64 {
	var ingresos float64
	for _, o := range h.ordenes {
		ingresos += o.total
	}
	return ingresos
}

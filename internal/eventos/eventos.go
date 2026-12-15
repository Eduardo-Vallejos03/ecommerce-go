// Package eventos implementa un bus de eventos asíncrono basado en canales
// (chan) y goroutines.
//
// Cuando la tienda confirma una orden, rechaza un pago o detecta stock bajo,
// publica un Evento en el bus. El bus lo entrega a cada Suscriptor (auditoría,
// notificador de correo, etc.) a través de un canal propio, y cada suscriptor
// lo procesa en su PROPIA goroutine. Así:
//
//   - La solicitud HTTP del cliente no espera a que se envíe el correo o se
//     escriba la auditoría: publica el evento y responde de inmediato.
//   - Un suscriptor lento (el correo) no retrasa a los demás (la auditoría).
//   - Agregar un nuevo suscriptor no obliga a modificar la Tienda: basta con
//     implementar la interfaz Suscriptor (principio abierto/cerrado).
//
// El bus se detiene de forma ordenada con un context: al cancelarlo, cada
// goroutine termina de procesar los eventos que quedaban en su canal y
// recién entonces finaliza.
package eventos

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// Tipo identifica la clase de evento.
type Tipo string

// Tipos de evento que publica la tienda.
const (
	OrdenConfirmada Tipo = "orden_confirmada"
	PagoRechazado   Tipo = "pago_rechazado"
	StockBajo       Tipo = "stock_bajo"
)

// Evento describe algo que ocurrió en la tienda. Es un "objeto valor": se
// copia al enviarse por el canal (cada goroutine recibe su propia copia), por
// lo que puede tener campos públicos sin riesgo de que una goroutine
// modifique el evento que está leyendo otra.
type Evento struct {
	Tipo  Tipo
	Fecha time.Time
	// Referencia es el id del objeto involucrado (orden o producto).
	Referencia string
	// Detalle es una descripción legible del evento.
	Detalle string
	// Monto es el valor monetario asociado (total de la orden), si aplica.
	Monto float64
}

// Suscriptor es la interfaz que implementa cualquier componente que quiera
// reaccionar a los eventos de la tienda (polimorfismo: el bus no sabe qué
// hace cada suscriptor, solo que tiene un nombre y procesa eventos).
type Suscriptor interface {
	Nombre() string
	Procesar(e Evento) error
}

// Publicador es lo único que necesita conocer quien genera eventos (la
// Tienda). Depender de esta interfaz pequeña, y no del Bus concreto,
// permite usar otro mecanismo en las pruebas.
type Publicador interface {
	Publicar(e Evento)
}

// suscripcion une un suscriptor con el canal por el que recibe sus eventos.
type suscripcion struct {
	suscriptor Suscriptor
	canal      chan Evento
}

// Bus distribuye los eventos publicados a todos los suscriptores. Es seguro
// para uso concurrente: muchas goroutines (una por solicitud HTTP) pueden
// llamar a Publicar al mismo tiempo.
type Bus struct {
	logger        *log.Logger
	suscripciones []*suscripcion
	wg            sync.WaitGroup // espera a que terminen las goroutines de los suscriptores
	iniciado      atomic.Bool

	// Contadores atómicos: se incrementan desde muchas goroutines sin mutex.
	publicados  atomic.Int64
	descartados atomic.Int64
}

// NewBus crea un bus con un canal con búfer de la capacidad indicada para
// cada suscriptor. El búfer absorbe ráfagas de eventos (por ejemplo, muchas
// compras simultáneas) mientras los suscriptores los procesan.
func NewBus(capacidad int, logger *log.Logger, suscriptores ...Suscriptor) (*Bus, error) {
	if capacidad <= 0 {
		return nil, errors.New("la capacidad del bus de eventos debe ser mayor a 0")
	}
	if len(suscriptores) == 0 {
		return nil, errors.New("el bus de eventos necesita al menos un suscriptor")
	}
	if logger == nil {
		logger = log.Default()
	}
	b := &Bus{logger: logger}
	for _, s := range suscriptores {
		if s == nil {
			return nil, errors.New("un suscriptor del bus de eventos es nulo")
		}
		b.suscripciones = append(b.suscripciones, &suscripcion{suscriptor: s, canal: make(chan Evento, capacidad)})
	}
	return b, nil
}

// Iniciar lanza una goroutine por suscriptor. Las goroutines se ejecutan
// hasta que se cancela ctx; después se puede llamar a Esperar para
// asegurarse de que terminaron. Solo puede llamarse una vez.
func (b *Bus) Iniciar(ctx context.Context) error {
	if !b.iniciado.CompareAndSwap(false, true) {
		return errors.New("el bus de eventos ya fue iniciado")
	}
	for _, s := range b.suscripciones {
		b.wg.Add(1) // se suma ANTES de lanzar la goroutine para que Esperar no termine antes de tiempo
		go b.atender(ctx, s)
	}
	return nil
}

// Publicar envía el evento al canal de cada suscriptor SIN BLOQUEAR a quien
// lo llama. Si el canal de un suscriptor está lleno (porque está muy
// atrasado), el evento se descarta para ese suscriptor y se cuenta, en lugar
// de dejar esperando la compra del cliente.
func (b *Bus) Publicar(e Evento) {
	if e.Fecha.IsZero() {
		e.Fecha = time.Now()
	}
	b.publicados.Add(1)
	for _, s := range b.suscripciones {
		// select con default = envío no bloqueante.
		select {
		case s.canal <- e:
		default:
			b.descartados.Add(1)
			b.logger.Printf("[eventos] canal de %q lleno: se descartó el evento %s", s.suscriptor.Nombre(), e.Tipo)
		}
	}
}

// Esperar bloquea hasta que todas las goroutines de los suscriptores hayan
// terminado (lo que ocurre después de cancelar el context de Iniciar).
func (b *Bus) Esperar() {
	b.wg.Wait()
}

// Publicados retorna cuántos eventos se han publicado en el bus.
func (b *Bus) Publicados() int64 { return b.publicados.Load() }

// Descartados retorna cuántas entregas se descartaron por canales llenos.
func (b *Bus) Descartados() int64 { return b.descartados.Load() }

// atender es el cuerpo de la goroutine de un suscriptor: recibe eventos de
// su canal y los procesa uno por uno, hasta que se cancela el context.
func (b *Bus) atender(ctx context.Context, s *suscripcion) {
	defer b.wg.Done()
	for {
		// select espera a lo que ocurra primero: un evento nuevo o la
		// cancelación del context.
		select {
		case e := <-s.canal:
			b.entregar(s, e)
		case <-ctx.Done():
			// Apagado ordenado: antes de salir se procesan los eventos que
			// ya estaban en el canal, para no perder ninguno.
			for {
				select {
				case e := <-s.canal:
					b.entregar(s, e)
				default:
					return
				}
			}
		}
	}
}

// entregar llama al suscriptor protegiendo al bus: si el suscriptor retorna
// un error o entra en pánico, se registra en el log y la goroutine sigue
// atendiendo los siguientes eventos.
func (b *Bus) entregar(s *suscripcion, e Evento) {
	defer func() {
		if r := recover(); r != nil {
			b.logger.Printf("[eventos] pánico en el suscriptor %q: %v", s.suscriptor.Nombre(), r)
		}
	}()
	if err := s.suscriptor.Procesar(e); err != nil {
		b.logger.Printf("[eventos] el suscriptor %q falló con %s: %v", s.suscriptor.Nombre(), e.Tipo, err)
	}
}

// ====================================================================
// Suscriptores
// ====================================================================

// Auditoria registra cada evento en el log del servidor y conserva los más
// recientes en memoria para consultarlos desde la API (GET /api/eventos).
type Auditoria struct {
	logger    *log.Logger
	capacidad int

	// mu protege recientes y porTipo: Procesar los escribe desde la
	// goroutine del bus mientras los handlers HTTP los leen desde las suyas.
	mu        sync.RWMutex
	recientes []Evento
	porTipo   map[Tipo]int
}

// NewAuditoria crea una auditoría que conserva los últimos `capacidad`
// eventos.
func NewAuditoria(logger *log.Logger, capacidad int) *Auditoria {
	if logger == nil {
		logger = log.Default()
	}
	if capacidad <= 0 {
		capacidad = 50
	}
	return &Auditoria{logger: logger, capacidad: capacidad, porTipo: make(map[Tipo]int)}
}

// Nombre identifica al suscriptor en los mensajes del bus.
func (a *Auditoria) Nombre() string { return "auditoría" }

// Procesar escribe el evento en el log y lo guarda en el historial reciente.
func (a *Auditoria) Procesar(e Evento) error {
	a.logger.Printf("[auditoría] %s · %s", e.Tipo, e.Detalle)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.recientes = append(a.recientes, e)
	if len(a.recientes) > a.capacidad {
		// Se descarta el más antiguo para no crecer sin límite.
		a.recientes = a.recientes[len(a.recientes)-a.capacidad:]
	}
	a.porTipo[e.Tipo]++
	return nil
}

// Recientes retorna hasta n eventos, del más nuevo al más antiguo. Retorna
// una copia, para que quien la reciba no comparta memoria con la auditoría.
func (a *Auditoria) Recientes(n int) []Evento {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if n <= 0 || n > len(a.recientes) {
		n = len(a.recientes)
	}
	copia := make([]Evento, 0, n)
	for i := len(a.recientes) - 1; i >= len(a.recientes)-n; i-- {
		copia = append(copia, a.recientes[i])
	}
	return copia
}

// ConteoPorTipo retorna una copia de cuántos eventos de cada tipo se han
// procesado.
func (a *Auditoria) ConteoPorTipo() map[Tipo]int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	copia := make(map[Tipo]int, len(a.porTipo))
	for tipo, n := range a.porTipo {
		copia[tipo] = n
	}
	return copia
}

// NotificadorCorreo simula el envío de correos: confirma las compras al
// cliente y avisa al administrador cuando un producto se queda sin stock.
// La demora simula la latencia de un servidor de correo real; como corre en
// su propia goroutine, esa demora nunca la sufre el cliente que compra.
type NotificadorCorreo struct {
	logger   *log.Logger
	demora   time.Duration
	enviados atomic.Int64
}

// NewNotificadorCorreo crea el notificador con la demora simulada indicada.
func NewNotificadorCorreo(logger *log.Logger, demora time.Duration) *NotificadorCorreo {
	if logger == nil {
		logger = log.Default()
	}
	return &NotificadorCorreo{logger: logger, demora: demora}
}

// Nombre identifica al suscriptor en los mensajes del bus.
func (n *NotificadorCorreo) Nombre() string { return "correo" }

// Procesar "envía" un correo para las órdenes confirmadas y el stock bajo;
// ignora los demás eventos.
func (n *NotificadorCorreo) Procesar(e Evento) error {
	var mensaje string
	switch e.Tipo {
	case OrdenConfirmada:
		mensaje = fmt.Sprintf("al cliente: confirmación de la orden %s por $%.2f", corto(e.Referencia), e.Monto)
	case StockBajo:
		mensaje = "al administrador: " + e.Detalle
	default:
		return nil
	}
	time.Sleep(n.demora) // latencia simulada del servidor de correo
	n.enviados.Add(1)
	n.logger.Printf("[correo simulado] enviado %s", mensaje)
	return nil
}

// Enviados retorna cuántos correos simulados se han enviado.
func (n *NotificadorCorreo) Enviados() int64 { return n.enviados.Load() }

// corto acorta un UUID a sus primeros 8 caracteres para los mensajes.
func corto(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

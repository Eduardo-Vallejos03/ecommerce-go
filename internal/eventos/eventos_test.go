package eventos_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/eventos"
)

// grabador es un suscriptor de prueba que guarda los eventos recibidos.
// Opcionalmente se bloquea hasta que se cierre `liberar`, para simular un
// suscriptor lento, o falla/entra en pánico con ciertos eventos.
type grabador struct {
	nombre  string
	liberar chan struct{}

	mu        sync.Mutex
	recibidos []eventos.Evento
}

func (g *grabador) Nombre() string { return g.nombre }

func (g *grabador) Procesar(e eventos.Evento) error {
	if g.liberar != nil {
		<-g.liberar
	}
	g.mu.Lock()
	g.recibidos = append(g.recibidos, e)
	g.mu.Unlock()
	switch e.Detalle {
	case "fallar":
		return errors.New("falla simulada")
	case "panico":
		panic("pánico simulado")
	}
	return nil
}

func (g *grabador) cantidad() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.recibidos)
}

func loggerDescartado() *log.Logger { return log.New(io.Discard, "", 0) }

// esperarHasta reintenta la condición hasta que se cumpla o pase el plazo
// (el bus es asíncrono, así que los eventos llegan "un poco después").
func esperarHasta(t *testing.T, condicion func() bool) {
	t.Helper()
	limite := time.Now().Add(2 * time.Second)
	for !condicion() {
		if time.Now().After(limite) {
			t.Fatal("la condición no se cumplió en 2 segundos")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestNewBus_Validaciones(t *testing.T) {
	g := &grabador{nombre: "g"}
	if _, err := eventos.NewBus(0, nil, g); err == nil {
		t.Error("capacidad 0 debería fallar")
	}
	if _, err := eventos.NewBus(10, nil); err == nil {
		t.Error("un bus sin suscriptores debería fallar")
	}
	if _, err := eventos.NewBus(10, nil, g, nil); err == nil {
		t.Error("un suscriptor nil debería fallar")
	}
	bus, err := eventos.NewBus(10, nil, g)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	if err := bus.Iniciar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := bus.Iniciar(ctx); err == nil {
		t.Error("iniciar dos veces debería fallar")
	}
}

func TestBus_EntregaATodosLosSuscriptores(t *testing.T) {
	a, b := &grabador{nombre: "a"}, &grabador{nombre: "b"}
	bus, _ := eventos.NewBus(100, loggerDescartado(), a, b)
	ctx, cancelar := context.WithCancel(context.Background())
	_ = bus.Iniciar(ctx)

	for range 20 {
		bus.Publicar(eventos.Evento{Tipo: eventos.OrdenConfirmada, Detalle: "ok"})
	}
	cancelar()
	bus.Esperar()

	if a.cantidad() != 20 || b.cantidad() != 20 {
		t.Errorf("recibidos a=%d b=%d, se esperaba 20 cada uno", a.cantidad(), b.cantidad())
	}
	if bus.Publicados() != 20 || bus.Descartados() != 0 {
		t.Errorf("publicados=%d descartados=%d", bus.Publicados(), bus.Descartados())
	}
	if a.recibidos[0].Fecha.IsZero() {
		t.Error("Publicar debería completar la fecha del evento")
	}
}

// Publicar no debe bloquear a quien compra aunque un suscriptor esté
// atascado: cuando su canal se llena, los eventos se descartan para ese
// suscriptor (y se cuentan), mientras los demás siguen recibiendo todo.
func TestBus_PublicarNoBloqueaConSuscriptorLento(t *testing.T) {
	lento := &grabador{nombre: "lento", liberar: make(chan struct{})}
	rapido := &grabador{nombre: "rápido"}
	bus, _ := eventos.NewBus(5, loggerDescartado(), lento, rapido)
	ctx, cancelar := context.WithCancel(context.Background())
	_ = bus.Iniciar(ctx)

	listo := make(chan struct{})
	go func() {
		for range 50 {
			bus.Publicar(eventos.Evento{Tipo: eventos.OrdenConfirmada})
			time.Sleep(time.Millisecond) // le da tiempo al suscriptor rápido
		}
		close(listo)
	}()
	select {
	case <-listo:
	case <-time.After(2 * time.Second):
		t.Fatal("Publicar se bloqueó por culpa del suscriptor lento")
	}

	close(lento.liberar)
	cancelar()
	bus.Esperar()

	if rapido.cantidad() != 50 {
		t.Errorf("el suscriptor rápido recibió %d de 50", rapido.cantidad())
	}
	// El lento tiene un canal de 5 y estaba bloqueado con 1 evento en mano:
	// recibió como mucho 6 y el resto se descartó.
	if lento.cantidad() > 6 || bus.Descartados() != int64(50-lento.cantidad()) {
		t.Errorf("lento recibió %d, descartados %d", lento.cantidad(), bus.Descartados())
	}
}

// Al cancelar el context, cada goroutine procesa lo que quedaba en su canal
// antes de terminar: no se pierden eventos en un apagado ordenado.
func TestBus_ApagadoOrdenadoProcesaPendientes(t *testing.T) {
	g := &grabador{nombre: "g", liberar: make(chan struct{})}
	bus, _ := eventos.NewBus(100, loggerDescartado(), g)
	ctx, cancelar := context.WithCancel(context.Background())
	_ = bus.Iniciar(ctx)

	for range 30 {
		bus.Publicar(eventos.Evento{Tipo: eventos.StockBajo})
	}
	cancelar() // se cancela con 30 eventos pendientes
	close(g.liberar)
	bus.Esperar()

	if g.cantidad() != 30 {
		t.Errorf("se procesaron %d de 30 eventos pendientes", g.cantidad())
	}
}

// Un suscriptor que falla o entra en pánico no detiene al bus.
func TestBus_SobreviveAErroresYPanicos(t *testing.T) {
	var log bytes.Buffer
	g := &grabador{nombre: "frágil"}
	bus, _ := eventos.NewBus(10, newLogger(&log), g)
	ctx, cancelar := context.WithCancel(context.Background())
	_ = bus.Iniciar(ctx)

	for _, detalle := range []string{"fallar", "panico", "ok"} {
		bus.Publicar(eventos.Evento{Tipo: eventos.PagoRechazado, Detalle: detalle})
	}
	cancelar()
	bus.Esperar()

	if g.cantidad() != 3 {
		t.Errorf("se procesaron %d de 3 eventos", g.cantidad())
	}
	for _, texto := range []string{"falla simulada", "pánico en el suscriptor"} {
		if !strings.Contains(log.String(), texto) {
			t.Errorf("el log debería registrar %q:\n%s", texto, log.String())
		}
	}
}

// La interfaz pública es segura para muchas goroutines publicando a la vez.
func TestBus_PublicacionConcurrente(t *testing.T) {
	g := &grabador{nombre: "g"}
	bus, _ := eventos.NewBus(10_000, loggerDescartado(), g)
	ctx, cancelar := context.WithCancel(context.Background())
	_ = bus.Iniciar(ctx)

	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				bus.Publicar(eventos.Evento{Tipo: eventos.OrdenConfirmada})
			}
		}()
	}
	wg.Wait()
	cancelar()
	bus.Esperar()
	if g.cantidad() != 5000 || bus.Publicados() != 5000 {
		t.Errorf("recibidos %d, publicados %d; se esperaba 5000", g.cantidad(), bus.Publicados())
	}
}

func newLogger(w io.Writer) *log.Logger { return log.New(w, "", 0) }

func TestAuditoria(t *testing.T) {
	var salida bytes.Buffer
	a := eventos.NewAuditoria(newLogger(&salida), 3)
	if a.Nombre() == "" {
		t.Error("la auditoría debería tener nombre")
	}
	tipos := []eventos.Tipo{eventos.OrdenConfirmada, eventos.PagoRechazado, eventos.OrdenConfirmada, eventos.StockBajo, eventos.OrdenConfirmada}
	for i, tipo := range tipos {
		_ = a.Procesar(eventos.Evento{Tipo: tipo, Detalle: string(rune('A' + i))})
	}

	recientes := a.Recientes(10)
	if len(recientes) != 3 {
		t.Fatalf("debería conservar solo los últimos 3 eventos, tiene %d", len(recientes))
	}
	if recientes[0].Detalle != "E" || recientes[2].Detalle != "C" {
		t.Errorf("orden incorrecto (se esperaba del más nuevo al más antiguo): %v", recientes)
	}
	if len(a.Recientes(1)) != 1 || a.Recientes(1)[0].Detalle != "E" {
		t.Error("Recientes(1) debería retornar solo el más nuevo")
	}
	conteo := a.ConteoPorTipo()
	if conteo[eventos.OrdenConfirmada] != 3 || conteo[eventos.PagoRechazado] != 1 || conteo[eventos.StockBajo] != 1 {
		t.Errorf("ConteoPorTipo() = %v", conteo)
	}
	conteo[eventos.OrdenConfirmada] = 99
	if a.ConteoPorTipo()[eventos.OrdenConfirmada] != 3 {
		t.Error("ConteoPorTipo debería retornar una copia")
	}
	if strings.Count(salida.String(), "[auditoría]") != 5 {
		t.Errorf("cada evento debería escribirse en el log:\n%s", salida.String())
	}
}

func TestNotificadorCorreo(t *testing.T) {
	var salida bytes.Buffer
	n := eventos.NewNotificadorCorreo(newLogger(&salida), 0)
	if n.Nombre() == "" {
		t.Error("el notificador debería tener nombre")
	}
	_ = n.Procesar(eventos.Evento{Tipo: eventos.OrdenConfirmada, Referencia: "1234567890ab", Monto: 906.91})
	_ = n.Procesar(eventos.Evento{Tipo: eventos.StockBajo, Detalle: "quedan 2 unidades de Laptop"})
	_ = n.Procesar(eventos.Evento{Tipo: eventos.PagoRechazado}) // no envía correo

	if n.Enviados() != 2 {
		t.Errorf("Enviados() = %d, se esperaba 2", n.Enviados())
	}
	for _, texto := range []string{"orden 12345678 por $906.91", "al administrador: quedan 2 unidades de Laptop"} {
		if !strings.Contains(salida.String(), texto) {
			t.Errorf("el log debería contener %q:\n%s", texto, salida.String())
		}
	}
}

// El suscriptor de correo con demora no retrasa a la auditoría: cada uno
// corre en su propia goroutine.
func TestBus_SuscriptorLentoNoRetrasaAOtros(t *testing.T) {
	auditoria := eventos.NewAuditoria(loggerDescartado(), 50)
	correo := eventos.NewNotificadorCorreo(loggerDescartado(), 100*time.Millisecond)
	bus, _ := eventos.NewBus(100, loggerDescartado(), auditoria, correo)
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	_ = bus.Iniciar(ctx)

	inicio := time.Now()
	for range 10 {
		bus.Publicar(eventos.Evento{Tipo: eventos.OrdenConfirmada})
	}
	esperarHasta(t, func() bool { return len(auditoria.Recientes(0)) == 10 })
	if transcurrido := time.Since(inicio); transcurrido > 500*time.Millisecond {
		t.Errorf("la auditoría tardó %v: el correo lento (10 × 100 ms) la está retrasando", transcurrido)
	}
	if correo.Enviados() == 10 {
		t.Error("el correo no debería haber terminado todavía (10 × 100 ms)")
	}
}

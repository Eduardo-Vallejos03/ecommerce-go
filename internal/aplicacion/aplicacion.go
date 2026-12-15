// Package aplicacion arma la aplicación web completa: la tienda con su
// catálogo inicial, el bus de eventos con sus suscriptores, los servicios
// web REST y la interfaz gráfica.
//
// Tenerlo en un solo lugar permite que el servidor (cmd/server), el
// simulador en modo local (cmd/simulador) y las pruebas de aceptación usen
// exactamente la misma configuración, sin duplicarla.
package aplicacion

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/api"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/eventos"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/tienda"
	"github.com/Eduardo-Vallejos03/ecommerce-go/web"
)

// Config agrupa los parámetros configurables de la aplicación. Los valores
// cero se reemplazan por valores por defecto razonables.
type Config struct {
	// Logger recibe el log de solicitudes y de eventos (por defecto, el
	// logger estándar de Go).
	Logger *log.Logger
	// DemoraCorreo simula la latencia del servidor de correo (por defecto
	// 50 ms). Un valor negativo la desactiva.
	DemoraCorreo time.Duration
	// CapacidadEventos es el búfer del canal de cada suscriptor del bus
	// (por defecto 1024).
	CapacidadEventos int
}

// Aplicacion contiene los componentes de la aplicación ya conectados.
type Aplicacion struct {
	tienda     *tienda.Tienda
	bus        *eventos.Bus
	auditoria  *eventos.Auditoria
	correo     *eventos.NotificadorCorreo
	handler    http.Handler
	detenerBus context.CancelFunc
}

// Resumen informa la actividad del bus de eventos al cerrar la aplicación.
type Resumen struct {
	EventosPublicados int64
	CorreosEnviados   int64
	Descartados       int64
}

// Nueva construye la aplicación y arranca las goroutines del bus de
// eventos. Debe cerrarse con Cerrar.
func Nueva(cfg Config) (*Aplicacion, error) {
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	if cfg.DemoraCorreo == 0 {
		cfg.DemoraCorreo = 50 * time.Millisecond
	}
	if cfg.DemoraCorreo < 0 {
		cfg.DemoraCorreo = 0
	}
	if cfg.CapacidadEventos <= 0 {
		cfg.CapacidadEventos = 1024
	}

	inventario, err := catalogo.NewInventarioInicial()
	if err != nil {
		return nil, fmt.Errorf("no se pudo cargar el catálogo inicial: %w", err)
	}
	miTienda, err := tienda.NewTienda(inventario)
	if err != nil {
		return nil, fmt.Errorf("no se pudo iniciar la tienda: %w", err)
	}

	// Bus de eventos: una goroutine por suscriptor. Usa su propio context
	// (cancelado en Cerrar) para que siga funcionando mientras el servidor
	// HTTP termina las compras en curso, que todavía publican eventos.
	auditoria := eventos.NewAuditoria(cfg.Logger, 50)
	correo := eventos.NewNotificadorCorreo(cfg.Logger, cfg.DemoraCorreo)
	bus, err := eventos.NewBus(cfg.CapacidadEventos, cfg.Logger, auditoria, correo)
	if err != nil {
		return nil, fmt.Errorf("no se pudo crear el bus de eventos: %w", err)
	}
	ctxBus, detenerBus := context.WithCancel(context.Background())
	if err := bus.Iniciar(ctxBus); err != nil {
		detenerBus()
		return nil, fmt.Errorf("no se pudo iniciar el bus de eventos: %w", err)
	}
	miTienda.SetPublicadorEventos(bus)

	// Enrutador raíz: /api/ va a los servicios web y todo lo demás a la
	// interfaz gráfica (archivos incrustados en el binario con go:embed).
	raiz := http.NewServeMux()
	raiz.Handle("/api/", api.NewServidor(miTienda, auditoria, cfg.Logger).Handler())
	raiz.Handle("/", web.Handler())

	return &Aplicacion{
		tienda:     miTienda,
		bus:        bus,
		auditoria:  auditoria,
		correo:     correo,
		handler:    raiz,
		detenerBus: detenerBus,
	}, nil
}

// Handler retorna el http.Handler de la aplicación (API + interfaz web).
func (a *Aplicacion) Handler() http.Handler { return a.handler }

// GetTienda retorna la tienda, para inspeccionar su estado (por ejemplo, en
// las pruebas).
func (a *Aplicacion) GetTienda() *tienda.Tienda { return a.tienda }

// GetAuditoria retorna el suscriptor de auditoría del bus de eventos.
func (a *Aplicacion) GetAuditoria() *eventos.Auditoria { return a.auditoria }

// Cerrar detiene el bus de eventos y espera a que sus goroutines terminen
// de procesar los eventos pendientes. Debe llamarse después de que el
// servidor HTTP dejó de atender solicitudes.
func (a *Aplicacion) Cerrar() Resumen {
	a.detenerBus()
	a.bus.Esperar()
	return Resumen{
		EventosPublicados: a.bus.Publicados(),
		CorreosEnviados:   a.correo.Enviados(),
		Descartados:       a.bus.Descartados(),
	}
}

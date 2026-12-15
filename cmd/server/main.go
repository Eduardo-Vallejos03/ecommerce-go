// Punto de entrada del servidor web (API REST JSON + interfaz gráfica) del
// Sistema de Gestión de E-commerce. Se ejecuta con:
//
//	go run ./cmd/server [-addr :8080]
//
// El paquete net/http atiende cada solicitud en su propia goroutine, por lo
// que muchas solicitudes se procesan de forma concurrente sobre la misma
// Tienda. Por eso el inventario, el historial y los carritos están
// protegidos con mutex (ver internal/catalogo, internal/ordenes e
// internal/tienda).
//
// Además, la aplicación arranca un bus de eventos (internal/eventos): cada
// suscriptor (auditoría y correo simulado) procesa en su propia goroutine
// los eventos que publica la tienda, comunicándose por canales.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/aplicacion"
)

func main() {
	addr := flag.String("addr", ":8080", "dirección y puerto donde escucha el servidor")
	flag.Parse()

	// internal/aplicacion arma la tienda, el bus de eventos, la API y la web.
	app, err := aplicacion.Nueva(aplicacion.Config{Logger: log.Default()})
	if err != nil {
		log.Fatalf("no se pudo iniciar la aplicación: %v", err)
	}

	servidor := &http.Server{
		Addr:              *addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// El servidor corre en una goroutine aparte para que la goroutine
	// principal pueda quedarse esperando la señal de apagado (Ctrl+C).
	errServidor := make(chan error, 1)
	go func() {
		host := *addr
		if strings.HasPrefix(host, ":") {
			host = "localhost" + host
		}
		log.Printf("Servidor de e-commerce escuchando en %s (interfaz web: http://%s)", *addr, host)
		if err := servidor.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errServidor <- err
		}
		close(errServidor)
	}()

	// Apagado ordenado: al recibir Ctrl+C (SIGINT) o SIGTERM se deja de
	// aceptar conexiones nuevas y se espera hasta 10 s a que terminen las
	// solicitudes en curso, para no cortar compras a la mitad.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errServidor:
		if err != nil {
			app.Cerrar()
			log.Fatalf("error del servidor: %v", err)
		}
	case <-ctx.Done():
		log.Println("Señal de apagado recibida, cerrando el servidor...")
		ctxApagado, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelar()
		if err := servidor.Shutdown(ctxApagado); err != nil {
			log.Printf("apagado forzado: %v", err)
		}
		// Ya no llegan compras: se detiene el bus y se espera a que sus
		// goroutines terminen de procesar los eventos pendientes.
		resumen := app.Cerrar()
		log.Printf("Bus de eventos detenido: %d eventos publicados, %d correos simulados enviados, %d descartados.",
			resumen.EventosPublicados, resumen.CorreosEnviados, resumen.Descartados)
		log.Println("Servidor detenido correctamente.")
	}
}

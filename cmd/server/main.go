// Punto de entrada del servidor web (API REST JSON) del Sistema de Gestión
// de E-commerce. Se ejecuta con: go run ./cmd/server [-addr :8080]
//
// El paquete net/http atiende cada solicitud en su propia goroutine, por lo
// que muchas solicitudes se procesan de forma concurrente sobre la misma
// Tienda. Por eso el inventario, el historial y los carritos están
// protegidos con mutex (ver internal/catalogo, internal/ordenes e
// internal/tienda).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/tienda"
)

func main() {
	addr := flag.String("addr", ":8080", "dirección y puerto donde escucha el servidor")
	flag.Parse()

	inventario, err := catalogo.NewInventarioInicial()
	if err != nil {
		log.Fatalf("no se pudo cargar el catálogo inicial: %v", err)
	}
	miTienda, err := tienda.NewTienda(inventario)
	if err != nil {
		log.Fatalf("no se pudo iniciar la tienda: %v", err)
	}

	// Las rutas de los servicios web se registran en el paso 3
	// (internal/api). Por ahora solo se expone el chequeo de salud.
	_ = miTienda
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]string{"estado": "ok"})
	})

	servidor := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// El servidor corre en una goroutine aparte para que la goroutine
	// principal pueda quedarse esperando la señal de apagado (Ctrl+C).
	errServidor := make(chan error, 1)
	go func() {
		log.Printf("Servidor de e-commerce escuchando en %s", *addr)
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
			log.Fatalf("error del servidor: %v", err)
		}
	case <-ctx.Done():
		log.Println("Señal de apagado recibida, cerrando el servidor...")
		ctxApagado, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelar()
		if err := servidor.Shutdown(ctxApagado); err != nil {
			log.Printf("apagado forzado: %v", err)
		}
		log.Println("Servidor detenido correctamente.")
	}
}

// Simulador de compras concurrentes. Lanza muchos clientes al mismo tiempo
// (una goroutine por cliente) contra el servidor de e-commerce, todos
// intentando comprar un producto con stock limitado, y verifica que se
// vendan exactamente las unidades disponibles.
//
// Uso:
//
//	go run ./cmd/simulador                          # contra http://localhost:8080
//	go run ./cmd/simulador -clientes 500 -stock 25  # otra configuración
//	go run ./cmd/simulador -local                   # levanta su propio servidor en memoria
//
// Retorna código de salida 1 si el resultado no es correcto.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"os/signal"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/aplicacion"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/simulador"
)

func main() {
	url := flag.String("url", "http://localhost:8080", "URL base del servidor")
	local := flag.Bool("local", false, "levantar un servidor en memoria en lugar de usar -url")
	clientes := flag.Int("clientes", 100, "cantidad de clientes simultáneos (goroutines)")
	stock := flag.Int("stock", 10, "unidades disponibles del producto en disputa")
	precio := flag.Float64("precio", 25, "precio del producto en disputa")
	flag.Parse()

	// Ctrl+C cancela el context y con él las solicitudes en curso.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var app *aplicacion.Aplicacion
	if *local {
		var err error
		app, err = aplicacion.Nueva(aplicacion.Config{Logger: log.New(io.Discard, "", 0)})
		if err != nil {
			log.Fatalf("no se pudo iniciar el servidor local: %v", err)
		}
		servidor := httptest.NewServer(app.Handler())
		defer servidor.Close()
		*url = servidor.URL
	}

	fmt.Println("=== Simulador de compras concurrentes ===")
	fmt.Printf("Servidor:              %s%s\n", *url, map[bool]string{true: " (en memoria)", false: ""}[*local])
	fmt.Printf("Clientes simultáneos:  %d (una goroutine por cliente)\n", *clientes)
	fmt.Printf("Stock disponible:      %d unidades a $%.2f\n\n", *stock, *precio)

	r, err := simulador.Ejecutar(ctx, simulador.Config{URL: *url, Clientes: *clientes, Stock: *stock, Precio: *precio})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		if !*local {
			fmt.Fprintln(os.Stderr, "¿Está corriendo el servidor? Inícialo con: go run ./cmd/server   (o usa -local)")
		}
		os.Exit(1)
	}

	fmt.Printf("Producto en disputa:   %q\n\n", r.ProductoNombre)
	fmt.Println("Resultados")
	fmt.Printf("  Compras exitosas (201) ............... %d\n", r.Exitosas)
	fmt.Printf("  Sin stock al agregar al carrito (409)  %d\n", r.SinStockAlAgregar)
	fmt.Printf("  Sin stock al pagar (409, sin cobro) .. %d\n", r.SinStockEnCheckout)
	fmt.Printf("  Otros errores ........................ %d\n", r.Errores)
	fmt.Printf("  Stock final .......................... %d\n", r.StockFinal)
	fmt.Printf("  Tiempo total ......................... %s\n", r.Duracion.Round(1e5))
	fmt.Printf("  Latencia por cliente p50 / p95 / máx . %s / %s / %s\n",
		r.LatenciaP50.Round(1e4), r.LatenciaP95.Round(1e4), r.LatenciaMax.Round(1e4))
	fmt.Printf("  Rendimiento .......................... %.0f solicitudes/s (%d solicitudes)\n\n", r.Rendimiento(), r.Solicitudes)
	for _, e := range r.MuestraErrores {
		fmt.Printf("  error: %s\n", e)
	}

	if app != nil {
		resumen := app.Cerrar()
		fmt.Printf("Bus de eventos: %d eventos publicados, %d correos simulados enviados.\n\n", resumen.EventosPublicados, resumen.CorreosEnviados)
	}

	if r.Correcto() {
		fmt.Printf("✔ CORRECTO: se vendieron exactamente %d unidades de %d disponibles, con %d clientes compitiendo.\n", r.Exitosas, r.StockInicial, r.Clientes)
		fmt.Println("  Nadie compró sin stock y nadie pagó por un producto que no recibió.")
		return
	}
	fmt.Printf("✘ INCORRECTO: %d ventas (esperadas %d), stock final %d.\n", r.Exitosas, r.Esperadas(), r.StockFinal)
	os.Exit(1)
}

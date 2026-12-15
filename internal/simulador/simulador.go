// Package simulador lanza muchas compras simultáneas contra el servidor de
// e-commerce para demostrar que la gestión concurrente de solicitudes es
// correcta: con N clientes compitiendo por un producto con stock limitado,
// se venden exactamente las unidades disponibles, nunca más.
//
// Cada cliente es una goroutine que recorre el flujo completo de compra a
// través de los servicios web (crear carrito → agregar 1 unidad → pagar).
// Los resultados vuelven por un canal y se cuentan en la goroutine
// principal, por lo que no hace falta ningún mutex para los contadores.
package simulador

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Límites de los parámetros de la simulación.
const (
	MaxClientes = 5000
	MaxStock    = 1_000_000
)

// Config son los parámetros de una simulación.
type Config struct {
	// URL base del servidor, por ejemplo http://localhost:8080.
	URL string
	// Clientes es la cantidad de compradores simultáneos (goroutines).
	Clientes int
	// Stock es la cantidad de unidades del producto en disputa.
	Stock int
	// Precio del producto en disputa.
	Precio float64
	// Cliente HTTP a usar; si es nil se crea uno con un pool de conexiones
	// del tamaño de la simulación.
	Cliente *http.Client
}

// Resultado resume una simulación. Es un objeto valor con campos públicos.
type Resultado struct {
	ProductoID     string
	ProductoNombre string
	Clientes       int
	StockInicial   int
	StockFinal     int

	// Exitosas: clientes cuyo checkout respondió 201 (pagaron y recibieron
	// el producto).
	Exitosas int
	// SinStockAlAgregar: clientes que recibieron 409 al agregar el producto
	// al carrito porque ya no quedaban unidades.
	SinStockAlAgregar int
	// SinStockEnCheckout: clientes que alcanzaron a agregar el producto,
	// pero cuando pagaron otros ya habían comprado las últimas unidades. La
	// reserva atómica del checkout los rechaza con 409 SIN cobrarles.
	SinStockEnCheckout int
	// Errores: cualquier otra respuesta o fallo de red.
	Errores int
	// MuestraErrores guarda los primeros mensajes de error para depurar.
	MuestraErrores []string

	Solicitudes int
	Duracion    time.Duration
	LatenciaP50 time.Duration
	LatenciaP95 time.Duration
	LatenciaMax time.Duration
}

// Esperadas es la cantidad de ventas correctas: tantas como unidades haya,
// pero nunca más que la cantidad de clientes.
func (r Resultado) Esperadas() int { return min(r.StockInicial, r.Clientes) }

// Correcto indica si la simulación cumplió las reglas de negocio: se vendió
// exactamente lo esperado, el stock final cuadra con las ventas y no hubo
// errores inesperados.
func (r Resultado) Correcto() bool {
	return r.Exitosas == r.Esperadas() &&
		r.StockFinal == r.StockInicial-r.Exitosas &&
		r.Exitosas+r.SinStockAlAgregar+r.SinStockEnCheckout+r.Errores == r.Clientes &&
		r.Errores == 0
}

// Rendimiento retorna las solicitudes HTTP atendidas por segundo.
func (r Resultado) Rendimiento() float64 {
	if r.Duracion <= 0 {
		return 0
	}
	return float64(r.Solicitudes) / r.Duracion.Seconds()
}

// Tipos de desenlace de un cliente.
type desenlace int

const (
	compro desenlace = iota
	sinStockAlAgregar
	sinStockEnCheckout
	fallo
)

// resultadoCliente es lo que cada goroutine envía por el canal.
type resultadoCliente struct {
	desenlace   desenlace
	solicitudes int
	latencia    time.Duration
	err         error
}

// Ejecutar crea un producto con el stock indicado y lanza cfg.Clientes
// compradores concurrentes. Respeta ctx: si se cancela (por ejemplo con
// Ctrl+C), las solicitudes en curso se interrumpen.
func Ejecutar(ctx context.Context, cfg Config) (Resultado, error) {
	if err := validar(cfg); err != nil {
		return Resultado{}, err
	}
	cliente := cfg.Cliente
	if cliente == nil {
		cliente = nuevoClienteHTTP(cfg.Clientes)
	}
	s := &sesion{base: strings.TrimRight(cfg.URL, "/"), http: cliente}

	// 1. Crear el producto en disputa.
	var producto struct {
		ID     string `json:"id"`
		Nombre string `json:"nombre"`
	}
	nombre := "Simulación " + time.Now().Format("15:04:05.000")
	codigo, err := s.pedir(ctx, http.MethodPost, "/api/productos",
		map[string]any{"nombre": nombre, "categoria": "Simulación", "precio": cfg.Precio, "stock": cfg.Stock}, &producto)
	if err != nil {
		return Resultado{}, fmt.Errorf("no se pudo conectar con el servidor %s: %w", s.base, err)
	}
	if codigo != http.StatusCreated {
		return Resultado{}, fmt.Errorf("el servidor no creó el producto de la simulación (HTTP %d)", codigo)
	}

	// 2. Lanzar una goroutine por cliente. Todas esperan en el canal
	// `largada` y arrancan a la vez cuando se cierra (cerrar un canal
	// despierta a TODAS las goroutines que lo esperan): así compiten de
	// verdad por el stock en el mismo instante.
	largada := make(chan struct{})
	resultados := make(chan resultadoCliente, cfg.Clientes) // con búfer: nadie se bloquea al reportar
	var wg sync.WaitGroup
	for range cfg.Clientes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-largada
			resultados <- s.comprar(ctx, producto.ID)
		}()
	}

	inicio := time.Now()
	close(largada)

	// Cuando todos los clientes terminan se cierra el canal de resultados.
	go func() {
		wg.Wait()
		close(resultados)
	}()

	// 3. Contar los resultados a medida que llegan (solo esta goroutine
	// escribe en r, por eso no necesita mutex).
	r := Resultado{ProductoID: producto.ID, ProductoNombre: producto.Nombre, Clientes: cfg.Clientes, StockInicial: cfg.Stock}
	latencias := make([]time.Duration, 0, cfg.Clientes)
	for rc := range resultados {
		r.Solicitudes += rc.solicitudes
		latencias = append(latencias, rc.latencia)
		switch rc.desenlace {
		case compro:
			r.Exitosas++
		case sinStockAlAgregar:
			r.SinStockAlAgregar++
		case sinStockEnCheckout:
			r.SinStockEnCheckout++
		default:
			r.Errores++
			if len(r.MuestraErrores) < 5 && rc.err != nil {
				r.MuestraErrores = append(r.MuestraErrores, rc.err.Error())
			}
		}
	}
	r.Duracion = time.Since(inicio)
	r.LatenciaP50, r.LatenciaP95, r.LatenciaMax = percentiles(latencias)

	// 4. Consultar el stock final del producto.
	var final struct {
		Stock int `json:"stock"`
	}
	if codigo, err := s.pedir(ctx, http.MethodGet, "/api/productos/"+producto.ID, nil, &final); err != nil || codigo != http.StatusOK {
		return r, fmt.Errorf("no se pudo consultar el stock final (HTTP %d): %v", codigo, err)
	}
	r.StockFinal = final.Stock
	return r, nil
}

func validar(cfg Config) error {
	switch {
	case strings.TrimSpace(cfg.URL) == "":
		return errors.New("debe indicarse la URL del servidor")
	case cfg.Clientes < 1 || cfg.Clientes > MaxClientes:
		return fmt.Errorf("la cantidad de clientes debe estar entre 1 y %d", MaxClientes)
	case cfg.Stock < 0 || cfg.Stock > MaxStock:
		return fmt.Errorf("el stock debe estar entre 0 y %d", MaxStock)
	case cfg.Precio <= 0:
		return errors.New("el precio debe ser mayor a 0")
	}
	return nil
}

// nuevoClienteHTTP crea un cliente cuyo pool de conexiones admite una
// conexión por cliente simulado (por defecto Go reutiliza solo 2 por
// servidor, y las demás se abrirían y cerrarían en cada solicitud).
func nuevoClienteHTTP(clientes int) *http.Client {
	transporte := http.DefaultTransport.(*http.Transport).Clone()
	transporte.MaxIdleConns = clientes
	transporte.MaxIdleConnsPerHost = clientes
	return &http.Client{Transport: transporte, Timeout: 30 * time.Second}
}

// sesion agrupa la URL del servidor y el cliente HTTP compartido por todas
// las goroutines (http.Client es seguro para uso concurrente).
type sesion struct {
	base string
	http *http.Client
}

// comprar es el flujo de un cliente: crear carrito → agregar 1 unidad →
// pagar con tarjeta.
func (s *sesion) comprar(ctx context.Context, productoID string) resultadoCliente {
	inicio := time.Now()
	rc := resultadoCliente{desenlace: fallo}

	var carrito struct {
		ID string `json:"id"`
	}
	rc.solicitudes++
	codigo, err := s.pedir(ctx, http.MethodPost, "/api/carritos", nil, &carrito)
	if err != nil || codigo != http.StatusCreated {
		rc.err = fmt.Errorf("crear carrito: HTTP %d %v", codigo, err)
		rc.latencia = time.Since(inicio)
		return rc
	}

	rc.solicitudes++
	codigo, err = s.pedir(ctx, http.MethodPost, "/api/carritos/"+carrito.ID+"/items",
		map[string]any{"producto_id": productoID, "cantidad": 1}, nil)
	switch {
	case err != nil:
		rc.err = fmt.Errorf("agregar al carrito: %w", err)
	case codigo == http.StatusConflict:
		rc.desenlace = sinStockAlAgregar
	case codigo != http.StatusOK:
		rc.err = fmt.Errorf("agregar al carrito: HTTP %d", codigo)
	default:
		rc.solicitudes++
		codigo, err = s.pedir(ctx, http.MethodPost, "/api/carritos/"+carrito.ID+"/checkout",
			map[string]any{"tipo": "tarjeta", "numero": "4111111111111111", "cupo": 1_000_000_000}, nil)
		switch {
		case err != nil:
			rc.err = fmt.Errorf("checkout: %w", err)
		case codigo == http.StatusCreated:
			rc.desenlace = compro
		case codigo == http.StatusConflict:
			rc.desenlace = sinStockEnCheckout
		default:
			rc.err = fmt.Errorf("checkout: HTTP %d", codigo)
		}
	}
	rc.latencia = time.Since(inicio)
	return rc
}

// pedir envía una solicitud con cuerpo JSON (si cuerpo no es nil) y
// decodifica la respuesta en destino (si no es nil). Retorna el código HTTP.
func (s *sesion) pedir(ctx context.Context, metodo, ruta string, cuerpo, destino any) (int, error) {
	var lector io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return 0, err
		}
		lector = bytes.NewReader(datos)
	}
	solicitud, err := http.NewRequestWithContext(ctx, metodo, s.base+ruta, lector)
	if err != nil {
		return 0, err
	}
	if cuerpo != nil {
		solicitud.Header.Set("Content-Type", "application/json")
	}
	respuesta, err := s.http.Do(solicitud)
	if err != nil {
		return 0, err
	}
	defer respuesta.Body.Close()
	if destino != nil && respuesta.StatusCode < 300 {
		if err := json.NewDecoder(respuesta.Body).Decode(destino); err != nil {
			return respuesta.StatusCode, fmt.Errorf("respuesta JSON inválida: %w", err)
		}
	} else {
		// Se lee el cuerpo completo para que la conexión pueda reutilizarse.
		_, _ = io.Copy(io.Discard, respuesta.Body)
	}
	return respuesta.StatusCode, nil
}

// percentiles calcula la mediana (p50), el percentil 95 y el máximo.
func percentiles(latencias []time.Duration) (p50, p95, maximo time.Duration) {
	if len(latencias) == 0 {
		return 0, 0, 0
	}
	ordenadas := slices.Clone(latencias)
	slices.Sort(ordenadas)
	indice := func(p float64) int { return min(len(ordenadas)-1, int(p*float64(len(ordenadas)))) }
	return ordenadas[indice(0.50)], ordenadas[indice(0.95)], ordenadas[len(ordenadas)-1]
}

package api

import (
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// Los DTOs (Data Transfer Objects) definen la forma exacta del JSON que
// entra y sale de la API.
//
// ¿Por qué no serializar directamente Producto, Carrito u Orden? Porque sus
// campos son privados (encapsulación) y encoding/json solo puede leer y
// escribir campos exportados. En lugar de romper la encapsulación haciendo
// públicos los campos del dominio, cada DTO se arma a partir de los Getters
// y las etiquetas `json:"..."` controlan los nombres en el JSON.
// Las solicitudes (Solicitud...) se deserializan en DTOs y luego pasan por
// los constructores y Setters del dominio, que validan las reglas de
// negocio.

// ---------- Respuestas generales ----------

// ErrorDTO es el cuerpo de toda respuesta de error: {"error": "mensaje"}.
type ErrorDTO struct {
	Error string `json:"error"`
}

// HealthDTO es la respuesta de GET /api/health.
type HealthDTO struct {
	Estado          string    `json:"estado"`
	Hora            time.Time `json:"hora"`
	Productos       int       `json:"productos"`
	OrdenesEmitidas int       `json:"ordenes_emitidas"`
}

// ---------- Productos ----------

// ProductoDTO representa un producto del catálogo en JSON.
type ProductoDTO struct {
	ID        string  `json:"id"`
	Nombre    string  `json:"nombre"`
	Categoria string  `json:"categoria"`
	Precio    float64 `json:"precio"`
	Stock     int     `json:"stock"`
}

// SolicitudCrearProducto es el cuerpo de POST /api/productos.
type SolicitudCrearProducto struct {
	Nombre    string  `json:"nombre"`
	Categoria string  `json:"categoria"`
	Precio    float64 `json:"precio"`
	Stock     int     `json:"stock"`
}

// SolicitudActualizarProducto es el cuerpo de PATCH /api/productos/{id}.
// Los campos son punteros para distinguir "no enviado" (nil) de "enviado
// con valor 0": así se puede actualizar solo el precio o solo el stock.
type SolicitudActualizarProducto struct {
	Precio *float64 `json:"precio,omitempty"`
	Stock  *int     `json:"stock,omitempty"`
}

// CategoriaDTO representa una categoría y cuántos productos tiene.
type CategoriaDTO struct {
	Nombre    string `json:"nombre"`
	Productos int    `json:"productos"`
}

// ---------- Carritos ----------

// ItemCarritoDTO representa una línea del carrito.
type ItemCarritoDTO struct {
	ProductoID     string  `json:"producto_id"`
	Nombre         string  `json:"nombre"`
	PrecioUnitario float64 `json:"precio_unitario"`
	Cantidad       int     `json:"cantidad"`
	Subtotal       float64 `json:"subtotal"`
}

// CarritoDTO representa un carrito con sus totales calculados.
type CarritoDTO struct {
	ID    string           `json:"id"`
	Items []ItemCarritoDTO `json:"items"`
	// Cupon se envía siempre (también vacío, ""): con omitempty, un
	// cliente que actualiza su copia del carrito con cada respuesta nunca se
	// enteraba de que el cupón se había quitado.
	Cupon     string  `json:"cupon"`
	Subtotal  float64 `json:"subtotal"`
	Descuento float64 `json:"descuento"`
	IVA       float64 `json:"iva"`
	Total     float64 `json:"total"`
}

// SolicitudAgregarItem es el cuerpo de POST /api/carritos/{id}/items.
type SolicitudAgregarItem struct {
	ProductoID string `json:"producto_id"`
	Cantidad   int    `json:"cantidad"`
}

// SolicitudCupon es el cuerpo de PUT /api/carritos/{id}/cupon. Un código
// vacío quita el cupón aplicado.
type SolicitudCupon struct {
	Codigo string `json:"codigo"`
}

// SolicitudCheckout es el cuerpo de POST /api/carritos/{id}/checkout. El
// campo Tipo decide qué implementación de la interfaz ordenes.MetodoPago se
// construye (polimorfismo):
//
//	{"tipo": "tarjeta",       "numero": "4111...", "cupo": 1000}
//	{"tipo": "transferencia", "cuenta": "220...",  "saldo": 1000}
type SolicitudCheckout struct {
	Tipo   string  `json:"tipo"`
	Numero string  `json:"numero,omitempty"`
	Cupo   float64 `json:"cupo,omitempty"`
	Cuenta string  `json:"cuenta,omitempty"`
	Saldo  float64 `json:"saldo,omitempty"`
}

// ---------- Órdenes y reportes ----------

// LineaOrdenDTO representa una línea (copia inmutable) de una orden.
type LineaOrdenDTO struct {
	ProductoID     string  `json:"producto_id"`
	Nombre         string  `json:"nombre"`
	Categoria      string  `json:"categoria"`
	PrecioUnitario float64 `json:"precio_unitario"`
	Cantidad       int     `json:"cantidad"`
	Subtotal       float64 `json:"subtotal"`
}

// OrdenDTO representa una orden emitida.
type OrdenDTO struct {
	ID          string          `json:"id"`
	Fecha       time.Time       `json:"fecha"`
	Items       []LineaOrdenDTO `json:"items"`
	Subtotal    float64         `json:"subtotal"`
	Descuento   float64         `json:"descuento"`
	IVA         float64         `json:"iva"`
	Total       float64         `json:"total"`
	MetodoPago  string          `json:"metodo_pago"`
	Comprobante string          `json:"comprobante"`
}

// ReporteIngresosDTO es la respuesta de GET /api/reportes/ingresos.
type ReporteIngresosDTO struct {
	TotalOrdenes          int                `json:"total_ordenes"`
	UnidadesVendidas      int                `json:"unidades_vendidas"`
	IngresosTotales       float64            `json:"ingresos_totales"`
	TicketPromedio        float64            `json:"ticket_promedio"`
	IngresosPorMetodoPago map[string]float64 `json:"ingresos_por_metodo_pago"`
	IngresosPorCategoria  map[string]float64 `json:"ingresos_por_categoria"`
}

// ---------- Eventos ----------

// EventoDTO representa un evento procesado por el bus de eventos.
type EventoDTO struct {
	Tipo       string    `json:"tipo"`
	Fecha      time.Time `json:"fecha"`
	Referencia string    `json:"referencia,omitempty"`
	Detalle    string    `json:"detalle"`
	Monto      float64   `json:"monto,omitempty"`
}

// ActividadDTO es la respuesta de GET /api/eventos.
type ActividadDTO struct {
	TotalProcesados int            `json:"total_procesados"`
	PorTipo         map[string]int `json:"por_tipo"`
	Recientes       []EventoDTO    `json:"recientes"`
}

// ---------- Conversión dominio -> DTO ----------

func nuevoProductoDTO(p *catalogo.Producto) ProductoDTO {
	return ProductoDTO{
		ID:        p.GetID(),
		Nombre:    p.GetNombre(),
		Categoria: p.GetCategoria(),
		Precio:    p.GetPrecio(),
		Stock:     p.GetStock(),
	}
}

func nuevosProductosDTO(productos []*catalogo.Producto) []ProductoDTO {
	// Se inicializa con make para que un resultado vacío se serialice como
	// [] y no como null.
	lista := make([]ProductoDTO, 0, len(productos))
	for _, p := range productos {
		lista = append(lista, nuevoProductoDTO(p))
	}
	return lista
}

// nuevoCarritoDTO debe llamarse dentro de tienda.ConCarrito, mientras el
// carrito está bloqueado, para obtener una vista consistente.
func nuevoCarritoDTO(id string, c *carrito.Carrito) CarritoDTO {
	// Una sola cotización: las líneas y los totales que ve el cliente salen
	// de la misma lectura de precios y siempre cuadran entre sí.
	cotizacion := c.Cotizar()
	items := make([]ItemCarritoDTO, 0, len(cotizacion.Lineas))
	for _, l := range cotizacion.Lineas {
		items = append(items, ItemCarritoDTO{
			ProductoID:     l.Producto.GetID(),
			Nombre:         l.Producto.GetNombre(),
			PrecioUnitario: l.PrecioUnitario,
			Cantidad:       l.Cantidad,
			Subtotal:       l.Subtotal,
		})
	}
	return CarritoDTO{
		ID:        id,
		Items:     items,
		Cupon:     cotizacion.Cupon,
		Subtotal:  cotizacion.Subtotal,
		Descuento: cotizacion.Descuento,
		IVA:       cotizacion.IVA,
		Total:     cotizacion.Total,
	}
}

func nuevaOrdenDTO(o *ordenes.Orden) OrdenDTO {
	lineas := make([]LineaOrdenDTO, 0)
	for _, l := range o.GetItems() {
		lineas = append(lineas, LineaOrdenDTO{
			ProductoID:     l.GetProductoID(),
			Nombre:         l.GetNombre(),
			Categoria:      l.GetCategoria(),
			PrecioUnitario: l.GetPrecioUnitario(),
			Cantidad:       l.GetCantidad(),
			Subtotal:       l.GetSubtotal(),
		})
	}
	return OrdenDTO{
		ID:          o.GetID(),
		Fecha:       o.GetFecha(),
		Items:       lineas,
		Subtotal:    o.GetSubtotal(),
		Descuento:   o.GetDescuento(),
		IVA:         o.GetIVA(),
		Total:       o.GetTotal(),
		MetodoPago:  o.GetMetodoPago(),
		Comprobante: o.GetComprobante(),
	}
}

func nuevoReporteDTO(r ordenes.ReporteVentas) ReporteIngresosDTO {
	return ReporteIngresosDTO{
		TotalOrdenes:          r.TotalOrdenes,
		UnidadesVendidas:      r.UnidadesVendidas,
		IngresosTotales:       r.IngresosTotales,
		TicketPromedio:        r.TicketPromedio,
		IngresosPorMetodoPago: r.IngresosPorMetodoPago,
		IngresosPorCategoria:  r.IngresosPorCategoria,
	}
}

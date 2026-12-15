package ordenes

import "math"

// ReporteVentas resume las ventas registradas en el historial. Es un
// "objeto valor" de solo lectura: se retorna por valor (copia) y sus maps se
// crean nuevos en cada reporte, por lo que modificarlo no afecta al
// historial. Por eso sus campos son públicos, a diferencia de las entidades
// del dominio.
type ReporteVentas struct {
	TotalOrdenes     int
	UnidadesVendidas int
	IngresosTotales  float64
	TicketPromedio   float64
	// IngresosPorMetodoPago: total cobrado por "Tarjeta", "Transferencia", etc.
	IngresosPorMetodoPago map[string]float64
	// IngresosPorCategoria: suma de subtotales (sin IVA ni descuento) por
	// categoría de producto.
	IngresosPorCategoria map[string]float64
}

// GenerarReporte calcula las métricas de ventas a partir de una copia del
// historial (tomada con el candado de lectura), de modo que los cálculos se
// hacen sin bloquear el registro de nuevas órdenes.
func (h *HistorialOrdenes) GenerarReporte() ReporteVentas {
	ordenes := h.GetOrdenes()

	reporte := ReporteVentas{
		TotalOrdenes:          len(ordenes),
		IngresosPorMetodoPago: make(map[string]float64),
		IngresosPorCategoria:  make(map[string]float64),
	}
	for _, o := range ordenes {
		reporte.IngresosTotales += o.total
		reporte.IngresosPorMetodoPago[o.metodoPago] += o.total
		for _, l := range o.items {
			reporte.UnidadesVendidas += l.cantidad
			reporte.IngresosPorCategoria[l.categoria] += l.subtotal
		}
	}

	if reporte.TotalOrdenes > 0 {
		reporte.TicketPromedio = reporte.IngresosTotales / float64(reporte.TotalOrdenes)
	}
	reporte.IngresosTotales = redondear(reporte.IngresosTotales)
	reporte.TicketPromedio = redondear(reporte.TicketPromedio)
	for k, v := range reporte.IngresosPorMetodoPago {
		reporte.IngresosPorMetodoPago[k] = redondear(v)
	}
	for k, v := range reporte.IngresosPorCategoria {
		reporte.IngresosPorCategoria[k] = redondear(v)
	}
	return reporte
}

// redondear lleva un monto monetario a 2 decimales (centavos).
func redondear(valor float64) float64 {
	return math.Round(valor*100) / 100
}

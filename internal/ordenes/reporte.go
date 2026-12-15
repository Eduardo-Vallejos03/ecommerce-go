package ordenes

import (
	"math"
	"runtime"
	"sync"
)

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

// resumenParcial acumula las métricas de un tramo de órdenes. Los montos se
// guardan en CENTAVOS enteros (int64): así la suma da exactamente el mismo
// resultado sin importar en qué orden terminen las goroutines (con float64,
// sumar en distinto orden puede variar el último decimal).
type resumenParcial struct {
	ordenes      int
	unidades     int
	centavos     int64
	porMetodo    map[string]int64
	porCategoria map[string]int64
}

func nuevoResumenParcial() resumenParcial {
	return resumenParcial{porMetodo: make(map[string]int64), porCategoria: make(map[string]int64)}
}

// GenerarReporte calcula las métricas de ventas de forma CONCURRENTE con el
// patrón "fan-out / fan-in":
//
//  1. Toma una copia del historial (con el candado de lectura), para no
//     bloquear el registro de nuevas órdenes mientras se calcula.
//  2. Fan-out: divide las órdenes en tramos y lanza una goroutine por tramo;
//     cada una calcula un resumen parcial sin compartir memoria con las
//     demás (no necesita mutex).
//  3. Cada goroutine envía su resultado por un canal; un sync.WaitGroup
//     indica cuándo terminaron todas para cerrar el canal.
//  4. Fan-in: la goroutine que llamó combina los resultados parciales a
//     medida que llegan por el canal.
func (h *HistorialOrdenes) GenerarReporte() ReporteVentas {
	return generarReporte(h.GetOrdenes(), runtime.NumCPU())
}

// generarReporte divide las órdenes en hasta `tramos` partes y las procesa
// en paralelo. Está separada de GenerarReporte para poder probarla con
// distintas cantidades de tramos.
func generarReporte(ordenes []*Orden, tramos int) ReporteVentas {
	if tramos > len(ordenes) {
		tramos = len(ordenes) // no tiene sentido una goroutine sin órdenes
	}
	if tramos < 1 {
		tramos = 1
	}
	tamano := (len(ordenes) + tramos - 1) / tramos // división redondeada hacia arriba

	// Canal con búfer para todos los resultados: ninguna goroutine se queda
	// bloqueada esperando a que se lea su resultado.
	resultados := make(chan resumenParcial, tramos)
	var wg sync.WaitGroup

	// 2. Fan-out: una goroutine por tramo.
	for inicio := 0; inicio < len(ordenes); inicio += tamano {
		fin := min(inicio+tamano, len(ordenes))
		wg.Add(1)
		go func(tramo []*Orden) {
			defer wg.Done()
			resultados <- resumirTramo(tramo)
		}(ordenes[inicio:fin])
	}

	// 3. Cuando todas las goroutines terminan, se cierra el canal para que
	// el bucle `range` de abajo sepa que no llegarán más resultados.
	go func() {
		wg.Wait()
		close(resultados)
	}()

	// 4. Fan-in: combinar los resultados parciales.
	total := nuevoResumenParcial()
	for parcial := range resultados {
		total.ordenes += parcial.ordenes
		total.unidades += parcial.unidades
		total.centavos += parcial.centavos
		for metodo, c := range parcial.porMetodo {
			total.porMetodo[metodo] += c
		}
		for categoria, c := range parcial.porCategoria {
			total.porCategoria[categoria] += c
		}
	}

	reporte := ReporteVentas{
		TotalOrdenes:          total.ordenes,
		UnidadesVendidas:      total.unidades,
		IngresosTotales:       aDolares(total.centavos),
		IngresosPorMetodoPago: make(map[string]float64, len(total.porMetodo)),
		IngresosPorCategoria:  make(map[string]float64, len(total.porCategoria)),
	}
	if total.ordenes > 0 {
		reporte.TicketPromedio = redondear(reporte.IngresosTotales / float64(total.ordenes))
	}
	for metodo, c := range total.porMetodo {
		reporte.IngresosPorMetodoPago[metodo] = aDolares(c)
	}
	for categoria, c := range total.porCategoria {
		reporte.IngresosPorCategoria[categoria] = aDolares(c)
	}
	return reporte
}

// resumirTramo calcula las métricas de un grupo de órdenes. Solo lee las
// órdenes, que son inmutables, por lo que varias goroutines pueden
// ejecutarla a la vez sin sincronización.
func resumirTramo(tramo []*Orden) resumenParcial {
	r := nuevoResumenParcial()
	for _, o := range tramo {
		r.ordenes++
		r.centavos += aCentavos(o.total)
		r.porMetodo[o.metodoPago] += aCentavos(o.total)
		for _, l := range o.items {
			r.unidades += l.cantidad
			r.porCategoria[l.categoria] += aCentavos(l.subtotal)
		}
	}
	return r
}

// aCentavos convierte un monto en dólares a centavos enteros.
func aCentavos(valor float64) int64 { return int64(math.Round(valor * 100)) }

// aDolares convierte centavos enteros a dólares.
func aDolares(centavos int64) float64 { return float64(centavos) / 100 }

// redondear lleva un monto monetario a 2 decimales (centavos).
func redondear(valor float64) float64 {
	return math.Round(valor*100) / 100
}

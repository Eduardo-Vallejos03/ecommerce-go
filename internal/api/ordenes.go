package api

import "net/http"

// listarOrdenes atiende GET /api/ordenes: todas las órdenes emitidas, en el
// orden en que se registraron.
func (s *Servidor) listarOrdenes(w http.ResponseWriter, r *http.Request) {
	ordenesRegistradas := s.tienda.GetHistorial().GetOrdenes()

	lista := make([]OrdenDTO, 0, len(ordenesRegistradas))
	for _, o := range ordenesRegistradas {
		lista = append(lista, nuevaOrdenDTO(o))
	}
	escribirJSON(w, http.StatusOK, lista)
}

// obtenerOrden atiende GET /api/ordenes/{id}.
func (s *Servidor) obtenerOrden(w http.ResponseWriter, r *http.Request) {
	orden, err := s.tienda.GetHistorial().BuscarPorID(r.PathValue("id"))
	if err != nil {
		escribirError(w, err) // 404
		return
	}
	escribirJSON(w, http.StatusOK, nuevaOrdenDTO(orden))
}

// reporteIngresos atiende GET /api/reportes/ingresos: total de órdenes,
// unidades vendidas, ingresos, ticket promedio y desglose por método de
// pago y por categoría.
func (s *Servidor) reporteIngresos(w http.ResponseWriter, r *http.Request) {
	escribirJSON(w, http.StatusOK, nuevoReporteDTO(s.tienda.GetHistorial().GenerarReporte()))
}

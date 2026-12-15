package api

import (
	"fmt"
	"net/http"
	"strconv"
)

// limiteEventos es la cantidad de eventos recientes que se retornan si el
// cliente no indica ?limite=N.
const limiteEventos = 20

// listarEventos atiende GET /api/eventos[?limite=N]: la actividad reciente
// del bus de eventos (órdenes confirmadas, pagos rechazados y alertas de
// stock), procesada en segundo plano por las goroutines de los suscriptores.
//
// Como el bus es asíncrono, un evento puede tardar unos milisegundos en
// aparecer aquí después de la compra que lo generó.
func (s *Servidor) listarEventos(w http.ResponseWriter, r *http.Request) {
	limite := limiteEventos
	if texto := r.URL.Query().Get("limite"); texto != "" {
		n, err := strconv.Atoi(texto)
		if err != nil || n <= 0 {
			escribirError(w, fmt.Errorf("el parámetro limite debe ser un entero positivo, se recibió %q", texto)) // 400
			return
		}
		limite = n
	}

	actividad := ActividadDTO{PorTipo: map[string]int{}, Recientes: []EventoDTO{}}
	if s.eventos != nil {
		for tipo, n := range s.eventos.ConteoPorTipo() {
			actividad.PorTipo[string(tipo)] = n
			actividad.TotalProcesados += n
		}
		for _, e := range s.eventos.Recientes(limite) {
			actividad.Recientes = append(actividad.Recientes, EventoDTO{
				Tipo: string(e.Tipo), Fecha: e.Fecha, Referencia: e.Referencia, Detalle: e.Detalle, Monto: e.Monto,
			})
		}
	}
	escribirJSON(w, http.StatusOK, actividad)
}

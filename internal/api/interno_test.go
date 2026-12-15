package api

// Pruebas internas (mismo paquete) de piezas que no se pueden provocar
// desde afuera con datos válidos: la recuperación ante un panic, la
// serialización fallida y el log de solicitudes.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/tienda"
)

func nuevoServidorDePrueba(t *testing.T, salida *bytes.Buffer) *Servidor {
	t.Helper()
	inv, err := catalogo.NewInventarioInicial()
	if err != nil {
		t.Fatal(err)
	}
	tnd, err := tienda.NewTienda(inv)
	if err != nil {
		t.Fatal(err)
	}
	return NewServidor(tnd, nil, log.New(salida, "", 0))
}

// Un panic en un handler responde 500 en JSON y queda en el log, en lugar
// de cortar la conexión.
func TestRecuperarPanic(t *testing.T) {
	var salida bytes.Buffer
	s := nuevoServidorDePrueba(t, &salida)
	handler := s.recuperarPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("algo salió muy mal")
	}))

	grabador := httptest.NewRecorder()
	handler.ServeHTTP(grabador, httptest.NewRequest("GET", "/api/x", nil))

	if grabador.Code != http.StatusInternalServerError {
		t.Errorf("HTTP %d, se esperaba 500", grabador.Code)
	}
	var e ErrorDTO
	if err := json.Unmarshal(grabador.Body.Bytes(), &e); err != nil || e.Error != "error interno del servidor" {
		t.Errorf("cuerpo %q (err %v)", grabador.Body.String(), err)
	}
	if !strings.Contains(salida.String(), "PANIC en GET /api/x: algo salió muy mal") {
		t.Errorf("el panic debería registrarse en el log:\n%s", salida.String())
	}
}

// Bug #11: si el valor no se puede serializar (por ejemplo +Inf), se
// responde 500 con un error en JSON y no "200 OK" con el cuerpo vacío.
func TestEscribirJSON_SerializacionFallida(t *testing.T) {
	grabador := httptest.NewRecorder()
	escribirJSON(grabador, http.StatusOK, map[string]float64{"total": math.Inf(1)})

	if grabador.Code != http.StatusInternalServerError {
		t.Errorf("HTTP %d, se esperaba 500", grabador.Code)
	}
	var e ErrorDTO
	if err := json.Unmarshal(grabador.Body.Bytes(), &e); err != nil || !strings.Contains(e.Error, "error interno") {
		t.Errorf("cuerpo %q no es un error JSON válido (err %v)", grabador.Body.String(), err)
	}
}

// Cada error del dominio se traduce al código HTTP correcto, incluso si
// llega envuelto con más contexto (errors.Is recorre la cadena).
func TestEstadoHTTP(t *testing.T) {
	casos := []struct {
		err    error
		estado int
	}{
		{catalogo.ErrProductoNoEncontrado, 404},
		{fmt.Errorf("contexto: %w", tienda.ErrCarritoNoEncontrado), 404},
		{ordenes.ErrOrdenNoEncontrada, 404},
		{fmt.Errorf("no se pudo reservar: %w", catalogo.ErrStockInsuficiente), 409},
		{tienda.ErrProductoNoDisponible, 409},
		{fmt.Errorf("%w (Tarjeta): cupo insuficiente", ordenes.ErrPagoRechazado), 402},
		{errors.New("el precio debe ser mayor a 0"), 400},
	}
	for _, c := range casos {
		if got := estadoHTTP(c.err); got != c.estado {
			t.Errorf("estadoHTTP(%q) = %d, se esperaba %d", c.err, got, c.estado)
		}
	}
}

// El middleware registra método, ruta, código y duración de cada solicitud.
func TestRegistrarSolicitudes(t *testing.T) {
	var salida bytes.Buffer
	s := nuevoServidorDePrueba(t, &salida)
	handler := s.Handler()

	for _, ruta := range []string{"/api/health", "/api/productos/no-existe"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", ruta, nil))
	}
	for _, linea := range []string{"GET /api/health -> 200", "GET /api/productos/no-existe -> 404"} {
		if !strings.Contains(salida.String(), linea) {
			t.Errorf("el log debería contener %q:\n%s", linea, salida.String())
		}
	}
}

// Sin fuente de eventos (nil), GET /api/eventos responde una lista vacía.
func TestEventosSinFuente(t *testing.T) {
	var salida bytes.Buffer
	grabador := httptest.NewRecorder()
	nuevoServidorDePrueba(t, &salida).Handler().ServeHTTP(grabador, httptest.NewRequest("GET", "/api/eventos", nil))
	if grabador.Code != 200 || !strings.Contains(grabador.Body.String(), `"recientes": []`) {
		t.Errorf("HTTP %d, cuerpo %s", grabador.Code, grabador.Body.String())
	}
}

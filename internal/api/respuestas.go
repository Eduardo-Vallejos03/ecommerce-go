package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/tienda"
)

// tamanoMaximoCuerpo limita el cuerpo de las solicitudes a 1 MB para que un
// cliente no pueda agotar la memoria del servidor enviando un JSON enorme.
const tamanoMaximoCuerpo = 1 << 20

// escribirJSON serializa valor a JSON (encoding/json) y lo envía con el
// código de estado indicado.
func escribirJSON(w http.ResponseWriter, estado int, valor any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(estado)
	codificador := json.NewEncoder(w)
	codificador.SetIndent("", "  ")
	if err := codificador.Encode(valor); err != nil {
		// Los encabezados ya se enviaron, solo queda registrar el problema.
		log.Printf("error al serializar la respuesta JSON: %v", err)
	}
}

// escribirError responde un error de negocio en formato JSON
// {"error": "..."}, eligiendo el código HTTP según el tipo de error.
func escribirError(w http.ResponseWriter, err error) {
	escribirJSON(w, estadoHTTP(err), ErrorDTO{Error: err.Error()})
}

// estadoHTTP traduce un error del dominio al código de estado HTTP adecuado.
// Usa errors.Is, que recorre toda la cadena de errores envueltos con %w, así
// que funciona aunque el error haya pasado por varias capas (por ejemplo,
// tienda.Checkout envuelve el error de stock del catálogo).
func estadoHTTP(err error) int {
	switch {
	case errors.Is(err, catalogo.ErrProductoNoEncontrado),
		errors.Is(err, tienda.ErrCarritoNoEncontrado),
		errors.Is(err, ordenes.ErrOrdenNoEncontrada):
		return http.StatusNotFound // 404
	case errors.Is(err, catalogo.ErrStockInsuficiente):
		return http.StatusConflict // 409
	case errors.Is(err, ordenes.ErrPagoRechazado):
		return http.StatusPaymentRequired // 402
	default:
		// El resto son validaciones de negocio sobre los datos enviados por
		// el cliente (precio <= 0, cupón inválido, carrito vacío, etc.).
		return http.StatusBadRequest // 400
	}
}

// leerJSON deserializa el cuerpo de la solicitud en destino. Es estricto
// para detectar errores del cliente cuanto antes:
//   - rechaza cuerpos de más de 1 MB,
//   - rechaza campos desconocidos (por ejemplo "precioo" mal escrito),
//   - rechaza datos sobrantes después del objeto JSON.
func leerJSON(w http.ResponseWriter, r *http.Request, destino any) error {
	r.Body = http.MaxBytesReader(w, r.Body, tamanoMaximoCuerpo)
	decodificador := json.NewDecoder(r.Body)
	decodificador.DisallowUnknownFields()

	if err := decodificador.Decode(destino); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("JSON inválido: el cuerpo de la solicitud está vacío")
		}
		return fmt.Errorf("JSON inválido: %v", err)
	}
	if decodificador.More() {
		return errors.New("JSON inválido: el cuerpo debe contener un único objeto JSON")
	}
	return nil
}

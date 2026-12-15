package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// crearCarrito atiende POST /api/carritos: abre un carrito vacío y retorna
// su id. Cada cliente trabaja con su propio carrito, por lo que muchos
// clientes pueden comprar en paralelo.
func (s *Servidor) crearCarrito(w http.ResponseWriter, r *http.Request) {
	id := s.tienda.CrearCarrito()

	var respuesta CarritoDTO
	err := s.tienda.ConCarrito(id, func(c *carrito.Carrito) error {
		respuesta = nuevoCarritoDTO(id, c)
		return nil
	})
	if err != nil {
		escribirError(w, err)
		return
	}
	w.Header().Set("Location", "/api/carritos/"+id)
	escribirJSON(w, http.StatusCreated, respuesta)
}

// obtenerCarrito atiende GET /api/carritos/{id}: ítems y totales con IVA.
func (s *Servidor) obtenerCarrito(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var respuesta CarritoDTO
	err := s.tienda.ConCarrito(id, func(c *carrito.Carrito) error {
		respuesta = nuevoCarritoDTO(id, c)
		return nil
	})
	if err != nil {
		escribirError(w, err) // 404 si el carrito no existe
		return
	}
	escribirJSON(w, http.StatusOK, respuesta)
}

// agregarItem atiende POST /api/carritos/{id}/items. Si el producto ya está
// en el carrito, se acumula la cantidad (validando el stock disponible).
func (s *Servidor) agregarItem(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var solicitud SolicitudAgregarItem
	if err := leerJSON(w, r, &solicitud); err != nil {
		escribirError(w, err)
		return
	}
	producto, err := s.tienda.GetInventario().BuscarPorID(solicitud.ProductoID)
	if err != nil {
		escribirError(w, err) // 404 si el producto no existe
		return
	}

	// Toda la operación (agregar + armar la respuesta) ocurre con el
	// carrito bloqueado, para que otra solicitud simultánea sobre el mismo
	// carrito no lo vea a medio modificar.
	var respuesta CarritoDTO
	err = s.tienda.ConCarrito(id, func(c *carrito.Carrito) error {
		if err := c.AgregarItem(producto, solicitud.Cantidad); err != nil {
			return err // 409 si no hay stock, 400 si la cantidad es inválida
		}
		respuesta = nuevoCarritoDTO(id, c)
		return nil
	})
	if err != nil {
		escribirError(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, respuesta)
}

// aplicarCupon atiende PUT /api/carritos/{id}/cupon con {"codigo": "desc10"}.
// Un código vacío quita el cupón.
func (s *Servidor) aplicarCupon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var solicitud SolicitudCupon
	if err := leerJSON(w, r, &solicitud); err != nil {
		escribirError(w, err)
		return
	}

	var respuesta CarritoDTO
	err := s.tienda.ConCarrito(id, func(c *carrito.Carrito) error {
		if err := c.SetCupon(solicitud.Codigo); err != nil {
			return err
		}
		respuesta = nuevoCarritoDTO(id, c)
		return nil
	})
	if err != nil {
		escribirError(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, respuesta)
}

// checkout atiende POST /api/carritos/{id}/checkout. Construye el método de
// pago solicitado y cierra la compra con el checkout atómico de la Tienda.
// Responde 201 Created con la orden emitida, 402 si el pago es rechazado o
// 409 si ya no hay stock suficiente.
func (s *Servidor) checkout(w http.ResponseWriter, r *http.Request) {
	var solicitud SolicitudCheckout
	if err := leerJSON(w, r, &solicitud); err != nil {
		escribirError(w, err)
		return
	}
	pago, err := crearMetodoPago(solicitud)
	if err != nil {
		escribirError(w, err)
		return
	}

	orden, err := s.tienda.CheckoutCarrito(r.PathValue("id"), pago)
	if err != nil {
		escribirError(w, err)
		return
	}
	w.Header().Set("Location", "/api/ordenes/"+orden.GetID())
	escribirJSON(w, http.StatusCreated, nuevaOrdenDTO(orden))
}

// crearMetodoPago es una "fábrica": según el campo tipo construye la
// implementación concreta de la interfaz ordenes.MetodoPago. El resto del
// checkout trabaja solo con la interfaz, sin saber qué tipo concreto
// recibió (polimorfismo, Unidad 3.2). Agregar un nuevo medio de pago solo
// requiere un nuevo case aquí y un struct que implemente la interfaz.
//
// Nota: ante un error se retorna un nil "puro" de forma explícita. Si se
// retornara directamente el *PagoTarjeta nil del constructor, la interfaz
// quedaría con un tipo pero sin valor ("nil con tipo"), y una comparación
// pago == nil daría false (una trampa clásica de las interfaces en Go).
func crearMetodoPago(solicitud SolicitudCheckout) (ordenes.MetodoPago, error) {
	switch strings.ToLower(strings.TrimSpace(solicitud.Tipo)) {
	case "tarjeta":
		tarjeta, err := ordenes.NewPagoTarjeta(solicitud.Numero, solicitud.Cupo)
		if err != nil {
			return nil, err
		}
		return tarjeta, nil
	case "transferencia":
		transferencia, err := ordenes.NewPagoTransferencia(solicitud.Cuenta, solicitud.Saldo)
		if err != nil {
			return nil, err
		}
		return transferencia, nil
	default:
		return nil, fmt.Errorf("tipo de pago %q no soportado (usa \"tarjeta\" o \"transferencia\")", solicitud.Tipo)
	}
}

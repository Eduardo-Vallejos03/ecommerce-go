package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
)

// listarProductos atiende GET /api/productos[?categoria=Ropa].
// Sin parámetros retorna todo el catálogo; con ?categoria= lo filtra (sin
// distinguir mayúsculas).
func (s *Servidor) listarProductos(w http.ResponseWriter, r *http.Request) {
	inventario := s.tienda.GetInventario()

	var productos []*catalogo.Producto
	if categoria := strings.TrimSpace(r.URL.Query().Get("categoria")); categoria != "" {
		productos = inventario.FiltrarPorCategoria(categoria)
	} else {
		productos = inventario.ListarTodos()
	}
	escribirJSON(w, http.StatusOK, nuevosProductosDTO(productos))
}

// obtenerProducto atiende GET /api/productos/{id}.
func (s *Servidor) obtenerProducto(w http.ResponseWriter, r *http.Request) {
	producto, err := s.tienda.GetInventario().BuscarPorID(r.PathValue("id"))
	if err != nil {
		escribirError(w, err) // 404
		return
	}
	escribirJSON(w, http.StatusOK, nuevoProductoDTO(producto))
}

// crearProducto atiende POST /api/productos. El JSON recibido pasa por el
// constructor NewProducto, que valida las reglas de negocio y genera el UUID.
// Responde 201 Created con el encabezado Location del nuevo recurso.
func (s *Servidor) crearProducto(w http.ResponseWriter, r *http.Request) {
	var solicitud SolicitudCrearProducto
	if err := leerJSON(w, r, &solicitud); err != nil {
		escribirError(w, err)
		return
	}

	producto, err := catalogo.NewProducto(solicitud.Nombre, solicitud.Categoria, solicitud.Precio, solicitud.Stock)
	if err != nil {
		escribirError(w, err) // 400: datos inválidos
		return
	}
	if err := s.tienda.GetInventario().AgregarProducto(producto); err != nil {
		escribirError(w, err)
		return
	}

	w.Header().Set("Location", "/api/productos/"+producto.GetID())
	escribirJSON(w, http.StatusCreated, nuevoProductoDTO(producto))
}

// actualizarProducto atiende PATCH /api/productos/{id}. Permite cambiar el
// precio y/o el stock; Producto.Actualizar valida ambos antes de aplicar
// cualquier cambio (nunca queda a medio actualizar).
func (s *Servidor) actualizarProducto(w http.ResponseWriter, r *http.Request) {
	producto, err := s.tienda.GetInventario().BuscarPorID(r.PathValue("id"))
	if err != nil {
		escribirError(w, err)
		return
	}

	var solicitud SolicitudActualizarProducto
	if err := leerJSON(w, r, &solicitud); err != nil {
		escribirError(w, err)
		return
	}
	if err := producto.Actualizar(solicitud.Precio, solicitud.Stock); err != nil {
		escribirError(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, nuevoProductoDTO(producto))
}

// eliminarProducto atiende DELETE /api/productos/{id}. Responde 204 No
// Content (sin cuerpo) si se eliminó.
func (s *Servidor) eliminarProducto(w http.ResponseWriter, r *http.Request) {
	if err := s.tienda.GetInventario().EliminarProducto(r.PathValue("id")); err != nil {
		escribirError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listarCategorias atiende GET /api/categorias: cada categoría con la
// cantidad de productos que contiene, ordenadas alfabéticamente.
func (s *Servidor) listarCategorias(w http.ResponseWriter, r *http.Request) {
	conteo := s.tienda.GetInventario().ContarPorCategoria()

	categorias := make([]CategoriaDTO, 0, len(conteo))
	for nombre, cantidad := range conteo {
		categorias = append(categorias, CategoriaDTO{Nombre: nombre, Productos: cantidad})
	}
	// El orden de un map es aleatorio: se ordena para una respuesta estable.
	slices.SortFunc(categorias, func(a, b CategoriaDTO) int {
		return strings.Compare(a.Nombre, b.Nombre)
	})
	escribirJSON(w, http.StatusOK, categorias)
}

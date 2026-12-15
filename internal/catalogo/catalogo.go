// Package catalogo gestiona el inventario de productos del sistema de
// e-commerce. Aplica encapsulación real de Go: los atributos de Producto e
// Inventario son privados (minúscula) y solo se exponen a otros paquetes
// mediante Getters y Setters públicos que validan las reglas de negocio
// (Unidades 2.2 y 3.1 - POO en Go).
package catalogo

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Producto representa un artículo del catálogo. Todos sus campos son
// privados (encapsulación): solo son accesibles desde otros paquetes a
// través de los Getters y Setters definidos más abajo.
type Producto struct {
	id        string
	nombre    string
	categoria string
	precio    float64
	stock     int
}

// NewProducto es el constructor de Producto. Genera un identificador único
// (UUID v4) con el paquete de terceros github.com/google/uuid y valida que
// los datos iniciales cumplan las reglas de negocio (nombre y categoría no
// vacíos, precio > 0, stock >= 0) antes de crear la instancia.
func NewProducto(nombre, categoria string, precio float64, stock int) (*Producto, error) {
	if strings.TrimSpace(nombre) == "" {
		return nil, errors.New("el nombre del producto no puede estar vacío")
	}
	if strings.TrimSpace(categoria) == "" {
		return nil, errors.New("la categoría del producto no puede estar vacía")
	}
	if precio <= 0 {
		return nil, errors.New("el precio debe ser mayor a 0")
	}
	if stock < 0 {
		return nil, errors.New("el stock no puede ser negativo")
	}

	return &Producto{
		id:        uuid.NewString(),
		nombre:    strings.TrimSpace(nombre),
		categoria: strings.TrimSpace(categoria),
		precio:    precio,
		stock:     stock,
	}, nil
}

// GetID retorna el identificador único (UUID v4) del producto.
func (p *Producto) GetID() string { return p.id }

// GetNombre retorna el nombre comercial del producto.
func (p *Producto) GetNombre() string { return p.nombre }

// GetCategoria retorna la categoría a la que pertenece el producto.
func (p *Producto) GetCategoria() string { return p.categoria }

// GetPrecio retorna el precio unitario sin IVA del producto.
func (p *Producto) GetPrecio() float64 { return p.precio }

// GetStock retorna la cantidad de unidades disponibles en inventario.
func (p *Producto) GetStock() int { return p.stock }

// SetPrecio actualiza el precio del producto validando la regla de negocio
// "el precio debe ser mayor a 0". Retorna un error de negocio si la
// validación falla, sin mutar el estado interno.
func (p *Producto) SetPrecio(nuevoPrecio float64) error {
	if nuevoPrecio <= 0 {
		return fmt.Errorf("precio inválido (%.2f): debe ser mayor a 0", nuevoPrecio)
	}
	p.precio = nuevoPrecio
	return nil
}

// SetStock reemplaza el stock disponible del producto validando la regla de
// negocio "el stock no puede ser negativo".
func (p *Producto) SetStock(nuevoStock int) error {
	if nuevoStock < 0 {
		return fmt.Errorf("stock inválido (%d): no puede ser negativo", nuevoStock)
	}
	p.stock = nuevoStock
	return nil
}

// Resumir implementa la interfaz Mostrable (definida en cmd/main.go) para
// permitir imprimir cualquier Producto de forma polimórfica en consola.
func (p *Producto) Resumir() string {
	return fmt.Sprintf("%s | Categoría: %s | Precio: $%.2f | Stock: %d unidades (id: %s)",
		p.nombre, p.categoria, p.precio, p.stock, p.id)
}

// Inventario administra la colección de productos disponibles mediante un
// map[string]*Producto indexado por UUID, lo que permite búsquedas directas
// O(1) por identificador y actualización de stock sin recorrer slices
// completos (Unidad 2.1 - Estructuras de Datos).
type Inventario struct {
	productos map[string]*Producto
}

// NewInventario construye un Inventario vacío listo para recibir productos.
func NewInventario() *Inventario {
	return &Inventario{productos: make(map[string]*Producto)}
}

// AgregarProducto registra un nuevo producto en el inventario. Retorna error
// si el producto es nulo o si ya existe un producto con el mismo ID.
func (inv *Inventario) AgregarProducto(p *Producto) error {
	if p == nil {
		return errors.New("el producto no puede ser nulo")
	}
	if _, existe := inv.productos[p.id]; existe {
		return fmt.Errorf("ya existe un producto registrado con el id %s", p.id)
	}
	inv.productos[p.id] = p
	return nil
}

// BuscarPorID retorna el producto cuyo identificador coincide con id,
// aprovechando el acceso directo del map interno del Inventario.
func (inv *Inventario) BuscarPorID(id string) (*Producto, error) {
	p, existe := inv.productos[id]
	if !existe {
		return nil, fmt.Errorf("no existe un producto con el id %s", id)
	}
	return p, nil
}

// ListarTodos retorna un slice con todos los productos del inventario,
// ordenado por nombre para una salida de consola predecible. Recorre el map
// interno con un bucle for (Unidad 1.3 - flujo iterativo).
func (inv *Inventario) ListarTodos() []*Producto {
	lista := make([]*Producto, 0, len(inv.productos))
	for _, p := range inv.productos {
		lista = append(lista, p)
	}
	slices.SortFunc(lista, func(a, b *Producto) int {
		return strings.Compare(a.nombre, b.nombre)
	})
	return lista
}

// FiltrarPorCategoria recorre el catálogo y retorna, en un nuevo slice, solo
// los productos cuya categoría coincide (sin distinguir mayúsculas) con la
// categoría solicitada (Unidad 1.2 - condicionales + Unidad 2.1 - slices).
func (inv *Inventario) FiltrarPorCategoria(categoria string) []*Producto {
	categoriaNormalizada := strings.ToLower(strings.TrimSpace(categoria))
	resultado := make([]*Producto, 0)
	for _, p := range inv.ListarTodos() {
		if strings.ToLower(p.categoria) == categoriaNormalizada {
			resultado = append(resultado, p)
		}
	}
	return resultado
}

// DescontarStock reduce el stock de un producto tras confirmarse una compra.
// Valida que el producto exista y que haya stock suficiente antes de mutar
// el valor; si cualquiera de las validaciones falla retorna un error de
// negocio y no modifica el inventario.
func (inv *Inventario) DescontarStock(id string, cantidad int) error {
	if cantidad <= 0 {
		return errors.New("la cantidad a descontar debe ser mayor a 0")
	}
	p, err := inv.BuscarPorID(id)
	if err != nil {
		return err
	}
	if p.stock < cantidad {
		return fmt.Errorf("stock insuficiente para %q: disponible %d, solicitado %d", p.nombre, p.stock, cantidad)
	}
	p.stock -= cantidad
	return nil
}

// DescontarStockLote descuenta en una sola operación "todo o nada" las
// cantidades de varios productos (clave: id del producto, valor: unidades).
// Se usa en el checkout para reservar el stock de todo el carrito antes de
// cobrar.
//
// Funciona en dos fases para que el inventario nunca quede a medias:
//  1. Validación: comprueba que cada producto exista, que la cantidad sea
//     positiva y que haya stock suficiente, SIN modificar nada.
//  2. Aplicación: solo si todas las validaciones pasaron, descuenta las
//     unidades de cada producto.
//
// Así, si un solo producto del lote no tiene stock, ningún otro se descuenta
// (corrige el bug en que se cobraba la compra completa aunque parte del
// stock no pudiera descontarse).
func (inv *Inventario) DescontarStockLote(cantidades map[string]int) error {
	if len(cantidades) == 0 {
		return errors.New("no hay productos para descontar del inventario")
	}

	// Los ids se recorren ordenados para que, si hay varios errores, siempre
	// se reporte el mismo (el orden de un map en Go es aleatorio).
	ids := slices.Sorted(maps.Keys(cantidades))

	// Fase 1: validar todo el lote sin mutar el inventario.
	for _, id := range ids {
		cantidad := cantidades[id]
		if cantidad <= 0 {
			return fmt.Errorf("la cantidad a descontar del producto %s debe ser mayor a 0", id)
		}
		p, err := inv.BuscarPorID(id)
		if err != nil {
			return err
		}
		if p.stock < cantidad {
			return fmt.Errorf("stock insuficiente para %q: disponible %d, solicitado %d", p.nombre, p.stock, cantidad)
		}
	}

	// Fase 2: todas las validaciones pasaron, se aplica el descuento.
	for _, id := range ids {
		inv.productos[id].stock -= cantidades[id]
	}
	return nil
}

// ReponerStockLote devuelve al inventario las unidades de un lote
// previamente descontado con DescontarStockLote. Es la operación de
// compensación del checkout: si el pago es rechazado, el stock reservado
// se libera para que otros clientes puedan comprarlo.
func (inv *Inventario) ReponerStockLote(cantidades map[string]int) error {
	ids := slices.Sorted(maps.Keys(cantidades))

	// Se valida todo el lote antes de reponer para mantener la misma
	// garantía "todo o nada" que DescontarStockLote.
	for _, id := range ids {
		if cantidades[id] <= 0 {
			return fmt.Errorf("la cantidad a reponer del producto %s debe ser mayor a 0", id)
		}
		if _, err := inv.BuscarPorID(id); err != nil {
			return err
		}
	}
	for _, id := range ids {
		inv.productos[id].stock += cantidades[id]
	}
	return nil
}

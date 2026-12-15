// Package catalogo gestiona el inventario de productos del sistema de
// e-commerce. Aplica encapsulación real de Go: los atributos de Producto e
// Inventario son privados (minúscula) y solo se exponen a otros paquetes
// mediante Getters y Setters públicos que validan las reglas de negocio
// (Unidades 2.2 y 3.1 - POO en Go).
//
// Concurrencia (Unidad 4): el catálogo es compartido por todas las
// solicitudes HTTP, y cada solicitud corre en su propia goroutine. Para
// evitar condiciones de carrera se usan dos niveles de bloqueo:
//
//   - Cada Producto tiene su propio sync.RWMutex que protege sus campos
//     mutables (precio y stock). id, nombre y categoría nunca cambian después
//     del constructor, por lo que se pueden leer sin bloqueo.
//   - El Inventario tiene un sync.RWMutex que protege el map de productos y
//     garantiza que las operaciones por lote (reservar o reponer el stock de
//     todo un carrito) se ejecuten de forma atómica.
//
// Regla para evitar interbloqueos (deadlocks): siempre se toma primero el
// candado del Inventario y después el de los productos, y los productos se
// bloquean en orden ascendente de id. Ningún método de Producto intenta
// tomar el candado del Inventario.
package catalogo

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"
)

// Errores centinela del catálogo. Se envuelven con fmt.Errorf("%w ...") para
// añadir detalle, y quien llama puede detectarlos con errors.Is sin
// depender del texto del mensaje (por ejemplo, el servidor web traduce
// ErrProductoNoEncontrado a HTTP 404 y ErrStockInsuficiente a HTTP 409).
var (
	ErrProductoNoEncontrado = errors.New("producto no encontrado")
	ErrStockInsuficiente    = errors.New("stock insuficiente")
)

// Límites de negocio. Sin un máximo, un precio absurdo (por ejemplo 1e308)
// hace que precio × cantidad dé +Inf, que no se puede serializar a JSON:
// el carrito quedaba inservible y la API respondía con el cuerpo vacío.
const (
	PrecioMaximo = 1_000_000.0
	StockMaximo  = 1_000_000
)

// validarPrecio exige 0 < precio ≤ PrecioMaximo. Se escribe como "si NO
// está en el rango" porque NaN hace falsa cualquier comparación: con
// "precio <= 0" un NaN pasaría la validación.
func validarPrecio(precio float64) error {
	if !(precio > 0 && precio <= PrecioMaximo) {
		return fmt.Errorf("precio inválido (%s): el precio debe ser mayor a 0 y como máximo %.0f", formatearMonto(precio), PrecioMaximo)
	}
	return nil
}

// formatearMonto muestra un monto con 2 decimales, salvo valores enormes o
// especiales (1e308, NaN, +Inf), que se muestran en notación científica
// para que el mensaje de error siga siendo legible.
func formatearMonto(valor float64) string {
	if math.IsNaN(valor) || math.IsInf(valor, 0) || math.Abs(valor) >= 1e12 {
		return fmt.Sprintf("%g", valor)
	}
	return fmt.Sprintf("%.2f", valor)
}

// validarStock exige 0 ≤ stock ≤ StockMaximo.
func validarStock(stock int) error {
	if stock < 0 || stock > StockMaximo {
		return fmt.Errorf("stock inválido (%d): el stock no puede ser negativo ni mayor a %d", stock, StockMaximo)
	}
	return nil
}

// Producto representa un artículo del catálogo. Todos sus campos son
// privados (encapsulación): solo son accesibles desde otros paquetes a
// través de los Getters y Setters definidos más abajo.
type Producto struct {
	id        string
	nombre    string
	categoria string

	// mu protege precio y stock, los únicos campos que cambian después de
	// construir el producto. RWMutex permite muchas lecturas simultáneas
	// (por ejemplo, varios clientes listando el catálogo) y una sola
	// escritura a la vez.
	mu     sync.RWMutex
	precio float64
	stock  int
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
	if err := validarPrecio(precio); err != nil {
		return nil, err
	}
	if err := validarStock(stock); err != nil {
		return nil, err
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
func (p *Producto) GetPrecio() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.precio
}

// GetStock retorna la cantidad de unidades disponibles en inventario.
func (p *Producto) GetStock() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.stock
}

// SetPrecio actualiza el precio del producto validando la regla de negocio
// "el precio debe ser mayor a 0". Retorna un error de negocio si la
// validación falla, sin mutar el estado interno.
func (p *Producto) SetPrecio(nuevoPrecio float64) error {
	if err := validarPrecio(nuevoPrecio); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.precio = nuevoPrecio
	return nil
}

// SetStock reemplaza el stock disponible del producto validando la regla de
// negocio "el stock no puede ser negativo".
func (p *Producto) SetStock(nuevoStock int) error {
	if err := validarStock(nuevoStock); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stock = nuevoStock
	return nil
}

// Actualizar modifica el precio y/o el stock en una sola operación atómica.
// Un parámetro nil significa "no cambiar ese campo". Primero valida TODOS
// los valores recibidos y solo después aplica los cambios, por lo que si un
// valor es inválido el producto queda intacto (nunca a medio actualizar).
// Lo usa el servicio web PATCH /api/productos/{id}.
func (p *Producto) Actualizar(nuevoPrecio *float64, nuevoStock *int) error {
	if nuevoPrecio == nil && nuevoStock == nil {
		return errors.New("debe indicarse al menos un campo a actualizar (precio o stock)")
	}
	if nuevoPrecio != nil {
		if err := validarPrecio(*nuevoPrecio); err != nil {
			return err
		}
	}
	if nuevoStock != nil {
		if err := validarStock(*nuevoStock); err != nil {
			return err
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if nuevoPrecio != nil {
		p.precio = *nuevoPrecio
	}
	if nuevoStock != nil {
		p.stock = *nuevoStock
	}
	return nil
}

// Resumir implementa la interfaz Mostrable (definida en cmd/cli) para
// permitir imprimir cualquier Producto de forma polimórfica en consola.
func (p *Producto) Resumir() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return fmt.Sprintf("%s | Categoría: %s | Precio: $%.2f | Stock: %d unidades (id: %s)",
		p.nombre, p.categoria, p.precio, p.stock, p.id)
}

// Inventario administra la colección de productos disponibles mediante un
// map[string]*Producto indexado por UUID, lo que permite búsquedas directas
// O(1) por identificador y actualización de stock sin recorrer slices
// completos (Unidad 2.1 - Estructuras de Datos).
//
// Es seguro para uso concurrente: todos sus métodos públicos toman el
// candado mu antes de acceder al map.
type Inventario struct {
	mu        sync.RWMutex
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
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if _, existe := inv.productos[p.id]; existe {
		return fmt.Errorf("ya existe un producto registrado con el id %s", p.id)
	}
	inv.productos[p.id] = p
	return nil
}

// BuscarPorID retorna el producto cuyo identificador coincide con id,
// aprovechando el acceso directo del map interno del Inventario.
func (inv *Inventario) BuscarPorID(id string) (*Producto, error) {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.buscar(id)
}

// buscar es la versión interna (sin candado) de BuscarPorID. Solo debe
// llamarse cuando quien llama ya tiene tomado inv.mu; los sync.RWMutex de Go
// no son reentrantes, y volver a bloquearlo desde el mismo método
// provocaría un interbloqueo.
func (inv *Inventario) buscar(id string) (*Producto, error) {
	p, existe := inv.productos[id]
	if !existe {
		return nil, fmt.Errorf("%w: no existe un producto con el id %s", ErrProductoNoEncontrado, id)
	}
	return p, nil
}

// ListarTodos retorna un slice con todos los productos del inventario,
// ordenado por nombre para una salida predecible. Recorre el map interno con
// un bucle for (Unidad 1.3 - flujo iterativo). El slice retornado es nuevo,
// así que quien llama puede recorrerlo sin mantener el candado.
func (inv *Inventario) ListarTodos() []*Producto {
	inv.mu.RLock()
	lista := make([]*Producto, 0, len(inv.productos))
	for _, p := range inv.productos {
		lista = append(lista, p)
	}
	inv.mu.RUnlock()

	// El ordenamiento usa solo el nombre (inmutable), por eso puede hacerse
	// fuera del candado.
	// Se ordena por nombre y, si dos productos se llaman igual, por id. Sin
	// ese desempate el orden dependía del recorrido del map (que en Go es
	// aleatorio) y el catálogo "saltaba" entre una consulta y otra.
	slices.SortFunc(lista, func(a, b *Producto) int {
		if c := strings.Compare(a.nombre, b.nombre); c != 0 {
			return c
		}
		return strings.Compare(a.id, b.id)
	})
	return lista
}

// EliminarProducto quita un producto del inventario. Retorna
// ErrProductoNoEncontrado si el id no existe. Los carritos que ya
// contenían el producto no podrán completar el checkout, porque la reserva
// de stock fallará al no encontrarlo.
func (inv *Inventario) EliminarProducto(id string) error {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if _, err := inv.buscar(id); err != nil {
		return err
	}
	delete(inv.productos, id)
	return nil
}

// ContarPorCategoria retorna un map con la cantidad de productos de cada
// categoría (Unidad 2.1 - maps). Se usa en el servicio GET /api/categorias.
func (inv *Inventario) ContarPorCategoria() map[string]int {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	conteo := make(map[string]int)
	for _, p := range inv.productos {
		conteo[p.categoria]++
	}
	return conteo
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

// DescontarStock reduce el stock de un solo producto. Es un atajo de
// DescontarStockLote con un lote de un único elemento, por lo que comparte
// sus mismas validaciones y garantías de concurrencia.
func (inv *Inventario) DescontarStock(id string, cantidad int) error {
	return inv.DescontarStockLote(map[string]int{id: cantidad})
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
// Concurrencia: durante las dos fases se mantienen tomados el candado del
// Inventario y el de cada producto involucrado. Así, si dos clientes compran
// la última unidad al mismo tiempo, uno de ellos espera, y cuando le toca el
// turno la validación ya ve el stock actualizado: nunca se vende de más.
func (inv *Inventario) DescontarStockLote(cantidades map[string]int) error {
	if len(cantidades) == 0 {
		return errors.New("no hay productos para descontar del inventario")
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()

	productos, err := inv.bloquearLote(cantidades)
	if err != nil {
		return err
	}
	defer desbloquear(productos)

	// Fase 1: validar todo el lote sin mutar el inventario.
	for _, p := range productos {
		if p.stock < cantidades[p.id] {
			return fmt.Errorf("%w para %q: disponible %d, solicitado %d", ErrStockInsuficiente, p.nombre, p.stock, cantidades[p.id])
		}
	}

	// Fase 2: todas las validaciones pasaron, se aplica el descuento.
	for _, p := range productos {
		p.stock -= cantidades[p.id]
	}
	return nil
}

// ReponerStockLote devuelve al inventario las unidades de un lote
// previamente descontado con DescontarStockLote. Es la operación de
// compensación del checkout: si el pago es rechazado, el stock reservado
// se libera para que otros clientes puedan comprarlo.
func (inv *Inventario) ReponerStockLote(cantidades map[string]int) error {
	if len(cantidades) == 0 {
		return errors.New("no hay productos para reponer en el inventario")
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()

	productos, err := inv.bloquearLote(cantidades)
	if err != nil {
		return err
	}
	defer desbloquear(productos)

	for _, p := range productos {
		p.stock += cantidades[p.id]
	}
	return nil
}

// bloquearLote valida que todas las cantidades sean positivas y que todos
// los productos existan, y luego toma el candado de escritura de cada
// producto en orden ascendente de id (orden fijo = sin interbloqueos).
// Debe llamarse con inv.mu ya tomado. Si retorna error, no deja ningún
// producto bloqueado; si tiene éxito, quien llama debe liberar los
// productos con desbloquear.
func (inv *Inventario) bloquearLote(cantidades map[string]int) ([]*Producto, error) {
	// Los ids se recorren ordenados para que el orden de bloqueo y los
	// mensajes de error sean siempre los mismos (el orden de un map en Go es
	// aleatorio).
	ids := slices.Sorted(maps.Keys(cantidades))

	productos := make([]*Producto, 0, len(ids))
	for _, id := range ids {
		if cantidades[id] <= 0 {
			return nil, fmt.Errorf("la cantidad del producto %s debe ser mayor a 0", id)
		}
		p, err := inv.buscar(id)
		if err != nil {
			return nil, err
		}
		productos = append(productos, p)
	}

	for _, p := range productos {
		p.mu.Lock()
	}
	return productos, nil
}

// desbloquear libera los candados tomados por bloquearLote.
func desbloquear(productos []*Producto) {
	for _, p := range productos {
		p.mu.Unlock()
	}
}

// NewInventarioInicial crea un Inventario precargado con los productos base
// de la tienda (equivalente, en POO, al ObtenerCatalogoInicial() del AA1).
// Lo comparten la interfaz de consola y el servidor web para que ambos
// arranquen con el mismo catálogo.
func NewInventarioInicial() (*Inventario, error) {
	inventario := NewInventario()

	productosBase := []struct {
		nombre    string
		categoria string
		precio    float64
		stock     int
	}{
		{"Laptop Lenovo ThinkPad", "Tecnología", 850.00, 10},
		{"Mouse Inalámbrico", "Tecnología", 15.50, 50},
		{"Teclado Mecánico", "Tecnología", 45.00, 30},
		{"Camiseta Deportiva", "Ropa", 18.00, 100},
		{"Pantalón Jean", "Ropa", 32.00, 60},
		{"Café Premium 500g", "Alimentos", 8.75, 200},
		{"Chocolate Artesanal", "Alimentos", 4.20, 150},
	}

	// Cada producto pasa por el constructor NewProducto, que valida los
	// datos antes de insertarlos.
	for _, pb := range productosBase {
		producto, err := NewProducto(pb.nombre, pb.categoria, pb.precio, pb.stock)
		if err != nil {
			return nil, fmt.Errorf("producto base %q inválido: %w", pb.nombre, err)
		}
		if err := inventario.AgregarProducto(producto); err != nil {
			return nil, err
		}
	}
	return inventario, nil
}

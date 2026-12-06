// Punto de entrada de la aplicación CLI del Sistema de Gestión de
// E-commerce. Orquesta el ciclo principal (for) y el menú de opciones
// (switch), conectando los paquetes internal/catalogo, internal/carrito e
// internal/ordenes, y demuestra el polimorfismo de la interfaz Mostrable.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/carrito"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/ordenes"
)

// Mostrable es la interfaz que deben cumplir los tipos que se pueden
// imprimir en consola como un resumen de una sola llamada. Producto
// (internal/catalogo), Carrito (internal/carrito) y Orden
// (internal/ordenes) la implementan cada uno con su propio formato interno.
// Gracias a la implementación implícita de interfaces en Go, ninguno de
// esos paquetes necesita importar este, y mostrarDetalle puede imprimir
// cualquiera de los tres sin saber de qué tipo concreto se trata
// (Unidad 3.2 - Interfaces y Polimorfismo).
type Mostrable interface {
	Resumir() string
}

// mostrarDetalle imprime en consola el resumen de cualquier valor que
// implemente Mostrable, sin importar su tipo concreto (polimorfismo).
func mostrarDetalle(m Mostrable) {
	fmt.Println("   ", m.Resumir())
}

func main() {
	lector := bufio.NewReader(os.Stdin)

	inventario := construirCatalogoInicial()
	miCarrito := carrito.NewCarrito()
	historial := ordenes.NewHistorialOrdenes()

	// Ciclo principal del programa: se repite hasta que el usuario elige
	// la opción de salir (Unidad 1.3 - flujo iterativo).
	for {
		mostrarMenu()
		opcion := leerEntero(lector, "Elige una opción: ")

		// Menú principal por consola (Unidad 1.2 - condicionales con switch).
		switch opcion {
		case 1:
			listarCatalogo(inventario)
		case 2:
			filtrarPorCategoria(lector, inventario)
		case 3:
			agregarAlCarrito(lector, inventario, miCarrito)
		case 4:
			verCarritoYCupon(lector, miCarrito)
		case 5:
			finalizarCompra(lector, inventario, miCarrito, historial)
		case 6:
			verHistorial(historial)
		case 7:
			administrarProducto(lector, inventario)
		case 0:
			fmt.Println("\n¡Gracias por usar el Sistema de Gestión de E-commerce! Hasta pronto.")
			return
		default:
			fmt.Println("Opción no válida. Intenta nuevamente.")
		}
	}
}

// construirCatalogoInicial crea el Inventario y lo precarga con productos
// base en memoria (equivalente, en POO, al ObtenerCatalogoInicial() del
// AA1). Cada producto se crea mediante el constructor NewProducto, que
// valida los datos antes de insertarlos.
func construirCatalogoInicial() *catalogo.Inventario {
	inventario := catalogo.NewInventario()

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

	for _, pb := range productosBase {
		producto, err := catalogo.NewProducto(pb.nombre, pb.categoria, pb.precio, pb.stock)
		if err != nil {
			// No debería ocurrir con datos base válidos, pero se reporta sin
			// detener el programa (el CLI nunca debe hacer panic).
			fmt.Println("Error al crear producto base:", err)
			continue
		}
		if err := inventario.AgregarProducto(producto); err != nil {
			fmt.Println("Error al registrar producto base:", err)
		}
	}

	return inventario
}

// mostrarMenu imprime las opciones disponibles del menú principal.
func mostrarMenu() {
	fmt.Println()
	fmt.Println("==========================================")
	fmt.Println(" SISTEMA DE GESTIÓN DE E-COMMERCE (CLI)")
	fmt.Println("==========================================")
	fmt.Println("1. Listar catálogo completo")
	fmt.Println("2. Filtrar productos por categoría")
	fmt.Println("3. Agregar producto al carrito")
	fmt.Println("4. Ver carrito y aplicar cupón de descuento")
	fmt.Println("5. Finalizar compra (checkout)")
	fmt.Println("6. Ver historial de órdenes e ingresos totales")
	fmt.Println("7. Administrar producto (precio/stock)")
	fmt.Println("0. Salir")
	fmt.Println("------------------------------------------")
}

// leerLinea solicita un texto al usuario y retorna la línea ingresada sin
// espacios ni saltos de línea sobrantes.
func leerLinea(lector *bufio.Reader, prompt string) string {
	fmt.Print(prompt)
	texto, _ := lector.ReadString('\n')
	return strings.TrimSpace(texto)
}

// leerEntero solicita un número entero y vuelve a preguntar si la entrada
// no es válida, evitando que strconv.Atoi provoque un cierre abrupto del
// programa (el CLI siempre debe poder recuperarse de una entrada inválida).
func leerEntero(lector *bufio.Reader, prompt string) int {
	for {
		texto := leerLinea(lector, prompt)
		numero, err := strconv.Atoi(texto)
		if err != nil {
			fmt.Println("Por favor ingresa un número entero válido.")
			continue
		}
		return numero
	}
}

// leerFloat solicita un número decimal, reintentando ante entradas
// inválidas (misma lógica defensiva que leerEntero, usando ParseFloat).
func leerFloat(lector *bufio.Reader, prompt string) float64 {
	for {
		texto := leerLinea(lector, prompt)
		numero, err := strconv.ParseFloat(texto, 64)
		if err != nil {
			fmt.Println("Por favor ingresa un número decimal válido (ej. 10.50).")
			continue
		}
		return numero
	}
}

// listarCatalogo imprime, mediante mostrarDetalle, el resumen de todos los
// productos del inventario (Resumir() de Producto a través de Mostrable).
func listarCatalogo(inventario *catalogo.Inventario) {
	productos := inventario.ListarTodos()
	if len(productos) == 0 {
		fmt.Println("El catálogo está vacío.")
		return
	}
	fmt.Println("\nCatálogo completo:")
	for i, p := range productos {
		fmt.Printf("%d)", i+1)
		mostrarDetalle(p)
	}
}

// filtrarPorCategoria solicita una categoría y muestra, usando slices, el
// subconjunto de productos que pertenecen a ella.
func filtrarPorCategoria(lector *bufio.Reader, inventario *catalogo.Inventario) {
	categoria := leerLinea(lector, "Ingresa la categoría a filtrar (ej. Tecnología): ")
	resultado := inventario.FiltrarPorCategoria(categoria)
	if len(resultado) == 0 {
		fmt.Printf("No se encontraron productos en la categoría %q.\n", categoria)
		return
	}
	fmt.Printf("\nProductos en la categoría %q:\n", categoria)
	for i, p := range resultado {
		fmt.Printf("%d)", i+1)
		mostrarDetalle(p)
	}
}

// seleccionarProducto lista el catálogo completo y permite elegir un
// producto por su número de listado, devolviendo el *catalogo.Producto
// correspondiente o un error si la selección no es válida. Se reutiliza en
// las opciones de "agregar al carrito" y "administrar producto".
func seleccionarProducto(lector *bufio.Reader, inventario *catalogo.Inventario) (*catalogo.Producto, error) {
	productos := inventario.ListarTodos()
	if len(productos) == 0 {
		return nil, fmt.Errorf("el catálogo está vacío")
	}
	for i, p := range productos {
		fmt.Printf("%d)", i+1)
		mostrarDetalle(p)
	}
	indice := leerEntero(lector, "Selecciona el número del producto: ")
	if indice < 1 || indice > len(productos) {
		return nil, fmt.Errorf("selección fuera de rango (1-%d)", len(productos))
	}
	return productos[indice-1], nil
}

// agregarAlCarrito selecciona un producto del catálogo y lo añade al
// carrito validando cantidad y stock disponible (Carrito.AgregarItem).
func agregarAlCarrito(lector *bufio.Reader, inventario *catalogo.Inventario, c *carrito.Carrito) {
	producto, err := seleccionarProducto(lector, inventario)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}
	cantidad := leerEntero(lector, "Cantidad a agregar: ")
	if err := c.AgregarItem(producto, cantidad); err != nil {
		fmt.Println("No se pudo agregar el producto:", err)
		return
	}
	fmt.Printf("%q agregado al carrito (x%d).\n", producto.GetNombre(), cantidad)
}

// verCarritoYCupon muestra el contenido actual del carrito (usando
// Mostrable) y permite aplicar o cambiar un cupón de descuento.
func verCarritoYCupon(lector *bufio.Reader, c *carrito.Carrito) {
	if c.EstaVacio() {
		fmt.Println("El carrito está vacío.")
		return
	}

	fmt.Println("\nContenido del carrito:")
	for i, item := range c.GetItems() {
		fmt.Printf("%d) %s x%d = $%.2f\n", i+1, item.GetProducto().GetNombre(), item.GetCantidad(), item.Subtotal())
	}
	mostrarDetalle(c)

	respuesta := leerLinea(lector, "¿Deseas aplicar/cambiar un cupón? (s/n): ")
	if strings.ToLower(respuesta) != "s" {
		return
	}

	codigo := leerLinea(lector, "Código de cupón (desc10, desc20, bienvenida o vacío para ninguno): ")
	if err := c.SetCupon(codigo); err != nil {
		fmt.Println("Error:", err)
		return
	}
	fmt.Println("Cupón actualizado correctamente.")
	mostrarDetalle(c)
}

// finalizarCompra cierra la compra: pide un método de pago (demostrando
// polimorfismo con la interfaz ordenes.MetodoPago), genera la Orden,
// descuenta el stock vendido del inventario y registra la orden en el
// historial. El carrito solo se vacía si todo el proceso fue exitoso.
func finalizarCompra(lector *bufio.Reader, inventario *catalogo.Inventario, c *carrito.Carrito, historial *ordenes.HistorialOrdenes) {
	if c.EstaVacio() {
		fmt.Println("No puedes finalizar una compra con el carrito vacío.")
		return
	}

	fmt.Println("\nSelecciona el método de pago:")
	fmt.Println("1) Tarjeta")
	fmt.Println("2) Transferencia")
	opcion := leerEntero(lector, "Opción: ")

	// metodo se declara como la interfaz MetodoPago: el mismo código de
	// checkout funciona sin cambios sin importar el struct concreto que se
	// asigne a continuación (polimorfismo).
	var metodo ordenes.MetodoPago
	var err error

	switch opcion {
	case 1:
		numero := leerLinea(lector, "Número de tarjeta: ")
		cupo := leerFloat(lector, "Cupo disponible en la tarjeta: ")
		metodo, err = ordenes.NewPagoTarjeta(numero, cupo)
	case 2:
		cuenta := leerLinea(lector, "Número de cuenta: ")
		saldo := leerFloat(lector, "Saldo disponible en la cuenta: ")
		metodo, err = ordenes.NewPagoTransferencia(cuenta, saldo)
	default:
		fmt.Println("Método de pago no válido.")
		return
	}
	if err != nil {
		fmt.Println("Error al configurar el método de pago:", err)
		return
	}

	orden, err := ordenes.NewOrden(c, metodo)
	if err != nil {
		fmt.Println("No se pudo finalizar la compra:", err)
		return
	}

	// Solo se descuenta el stock del catálogo tras aprobarse el pago.
	for _, item := range orden.GetItems() {
		if err := inventario.DescontarStock(item.GetProducto().GetID(), item.GetCantidad()); err != nil {
			fmt.Println("Advertencia al actualizar inventario:", err)
		}
	}

	if err := historial.RegistrarOrden(orden); err != nil {
		fmt.Println("Error al registrar la orden en el historial:", err)
		return
	}

	c.VaciarCarrito()

	fmt.Println("\n¡Compra finalizada con éxito!")
	mostrarDetalle(orden)
}

// verHistorial lista, mediante Mostrable, todas las órdenes emitidas y
// calcula los ingresos totales acumulados (HistorialOrdenes.CalcularIngresos).
func verHistorial(historial *ordenes.HistorialOrdenes) {
	ordenesRegistradas := historial.GetOrdenes()
	if len(ordenesRegistradas) == 0 {
		fmt.Println("Aún no se han registrado órdenes.")
		return
	}
	fmt.Printf("\nHistorial de órdenes (%d):\n", len(ordenesRegistradas))
	for i, o := range ordenesRegistradas {
		fmt.Printf("%d)", i+1)
		mostrarDetalle(o)
	}
	fmt.Printf("\nIngresos totales acumulados: $%.2f\n", historial.CalcularIngresos())
}

// administrarProducto permite actualizar el precio o el stock de un
// producto existente usando sus Setters, lo que facilita probar en consola
// las validaciones de negocio (precio > 0, stock >= 0) sin que el programa
// falle: cualquier valor inválido retorna un error que se imprime y se
// puede reintentar.
func administrarProducto(lector *bufio.Reader, inventario *catalogo.Inventario) {
	producto, err := seleccionarProducto(lector, inventario)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("\n¿Qué deseas actualizar?")
	fmt.Println("1) Precio")
	fmt.Println("2) Stock")
	opcion := leerEntero(lector, "Opción: ")

	switch opcion {
	case 1:
		nuevoPrecio := leerFloat(lector, "Nuevo precio (debe ser mayor a 0): ")
		if err := producto.SetPrecio(nuevoPrecio); err != nil {
			fmt.Println("Validación fallida:", err)
			return
		}
		fmt.Println("Precio actualizado correctamente.")
	case 2:
		nuevoStock := leerEntero(lector, "Nuevo stock (debe ser 0 o mayor): ")
		if err := producto.SetStock(nuevoStock); err != nil {
			fmt.Println("Validación fallida:", err)
			return
		}
		fmt.Println("Stock actualizado correctamente.")
	default:
		fmt.Println("Opción no válida.")
		return
	}
	mostrarDetalle(producto)
}

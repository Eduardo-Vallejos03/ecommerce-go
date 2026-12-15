package catalogo_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
)

// nuevoProducto es un ayudante que crea un producto válido o detiene la
// prueba si el constructor falla.
func nuevoProducto(t *testing.T, nombre, categoria string, precio float64, stock int) *catalogo.Producto {
	t.Helper()
	p, err := catalogo.NewProducto(nombre, categoria, precio, stock)
	if err != nil {
		t.Fatalf("NewProducto(%q) retornó error inesperado: %v", nombre, err)
	}
	return p
}

func ptr[T any](v T) *T { return &v }

func TestNewProducto_Valido(t *testing.T) {
	p := nuevoProducto(t, "  Laptop  ", " Tecnología ", 850, 10)

	if p.GetID() == "" {
		t.Error("el producto debería tener un id generado")
	}
	if p.GetNombre() != "Laptop" || p.GetCategoria() != "Tecnología" {
		t.Errorf("nombre/categoría sin recortar: %q / %q", p.GetNombre(), p.GetCategoria())
	}
	if p.GetPrecio() != 850 || p.GetStock() != 10 {
		t.Errorf("precio/stock = %v/%v, se esperaba 850/10", p.GetPrecio(), p.GetStock())
	}
	otro := nuevoProducto(t, "Laptop", "Tecnología", 850, 10)
	if p.GetID() == otro.GetID() {
		t.Error("dos productos no deberían compartir id")
	}
}

func TestNewProducto_Invalido(t *testing.T) {
	casos := []struct {
		nombre, categoria string
		precio            float64
		stock             int
		mensaje           string
	}{
		{"", "Ropa", 10, 1, "nombre"},
		{"   ", "Ropa", 10, 1, "nombre"},
		{"Camisa", "", 10, 1, "categoría"},
		{"Camisa", "Ropa", 0, 1, "precio"},
		{"Camisa", "Ropa", -5, 1, "precio"},
		{"Camisa", "Ropa", 10, -1, "stock"},
		// Un precio o stock absurdamente grande desborda los cálculos
		// (precio × cantidad = +Inf) y rompe la serialización JSON.
		{"Camisa", "Ropa", 1e308, 1, "precio"},
		{"Camisa", "Ropa", catalogo.PrecioMaximo + 0.01, 1, "precio"},
		{"Camisa", "Ropa", 10, catalogo.StockMaximo + 1, "stock"},
		// NaN no es mayor ni menor que nada: una validación "precio <= 0"
		// lo deja pasar (la CLI lo acepta porque strconv.ParseFloat("NaN")
		// es válido).
		{"Camisa", "Ropa", math.NaN(), 1, "precio"},
		{"Camisa", "Ropa", math.Inf(1), 1, "precio"},
	}
	for _, c := range casos {
		t.Run(c.mensaje, func(t *testing.T) {
			p, err := catalogo.NewProducto(c.nombre, c.categoria, c.precio, c.stock)
			if err == nil {
				t.Fatalf("se esperaba error para %+v, se obtuvo producto %v", c, p)
			}
			if !strings.Contains(err.Error(), c.mensaje) {
				t.Errorf("el error %q debería mencionar %q", err, c.mensaje)
			}
		})
	}
}

func TestSetters_ValidanAntesDeModificar(t *testing.T) {
	p := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 50)

	if err := p.SetPrecio(-1); err == nil {
		t.Error("SetPrecio(-1) debería fallar")
	}
	if err := p.SetStock(-1); err == nil {
		t.Error("SetStock(-1) debería fallar")
	}
	for _, precio := range []float64{math.NaN(), math.Inf(1), catalogo.PrecioMaximo * 2} {
		if err := p.SetPrecio(precio); err == nil {
			t.Errorf("SetPrecio(%v) debería fallar", precio)
		}
		if err := p.Actualizar(&precio, nil); err == nil {
			t.Errorf("Actualizar(precio=%v) debería fallar", precio)
		}
	}
	if err := p.SetStock(catalogo.StockMaximo + 1); err == nil {
		t.Error("SetStock por encima del máximo debería fallar")
	}
	if p.GetPrecio() != 15.5 || p.GetStock() != 50 {
		t.Fatalf("un setter inválido modificó el producto: %v/%v", p.GetPrecio(), p.GetStock())
	}
	if err := p.SetPrecio(20); err != nil || p.GetPrecio() != 20 {
		t.Errorf("SetPrecio(20): err=%v precio=%v", err, p.GetPrecio())
	}
	if err := p.SetStock(0); err != nil || p.GetStock() != 0 {
		t.Errorf("SetStock(0): err=%v stock=%v", err, p.GetStock())
	}
}

func TestActualizar(t *testing.T) {
	t.Run("ambos campos", func(t *testing.T) {
		p := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 50)
		if err := p.Actualizar(ptr(19.99), ptr(7)); err != nil {
			t.Fatal(err)
		}
		if p.GetPrecio() != 19.99 || p.GetStock() != 7 {
			t.Errorf("precio/stock = %v/%v", p.GetPrecio(), p.GetStock())
		}
	})
	t.Run("solo un campo", func(t *testing.T) {
		p := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 50)
		if err := p.Actualizar(nil, ptr(3)); err != nil {
			t.Fatal(err)
		}
		if p.GetPrecio() != 15.5 || p.GetStock() != 3 {
			t.Errorf("precio/stock = %v/%v", p.GetPrecio(), p.GetStock())
		}
	})
	t.Run("todo o nada", func(t *testing.T) {
		p := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 50)
		// El precio es válido pero el stock no: no debe cambiar NADA.
		if err := p.Actualizar(ptr(99.0), ptr(-1)); err == nil {
			t.Fatal("se esperaba error por stock negativo")
		}
		if p.GetPrecio() != 15.5 || p.GetStock() != 50 {
			t.Errorf("una actualización inválida cambió el producto: %v/%v", p.GetPrecio(), p.GetStock())
		}
	})
	t.Run("sin campos", func(t *testing.T) {
		p := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 50)
		if err := p.Actualizar(nil, nil); err == nil {
			t.Error("se esperaba error si no se indica ningún campo")
		}
	})
}

func TestResumir_ImplementaMostrable(t *testing.T) {
	p := nuevoProducto(t, "Café", "Alimentos", 8.75, 200)
	resumen := p.Resumir()
	for _, parte := range []string{"Café", "Alimentos", "$8.75", "200"} {
		if !strings.Contains(resumen, parte) {
			t.Errorf("Resumir() = %q, debería contener %q", resumen, parte)
		}
	}
}

func TestInventario_AgregarBuscarEliminar(t *testing.T) {
	inv := catalogo.NewInventario()
	p := nuevoProducto(t, "Teclado", "Tecnología", 45, 30)

	if err := inv.AgregarProducto(p); err != nil {
		t.Fatal(err)
	}
	if err := inv.AgregarProducto(p); err == nil {
		t.Error("agregar dos veces el mismo producto debería fallar")
	}
	if err := inv.AgregarProducto(nil); err == nil {
		t.Error("agregar un producto nil debería fallar")
	}

	encontrado, err := inv.BuscarPorID(p.GetID())
	if err != nil || encontrado != p {
		t.Fatalf("BuscarPorID: %v, %v", encontrado, err)
	}
	if _, err := inv.BuscarPorID("no-existe"); !errors.Is(err, catalogo.ErrProductoNoEncontrado) {
		t.Errorf("BuscarPorID inexistente: error %v, se esperaba ErrProductoNoEncontrado", err)
	}

	if err := inv.EliminarProducto(p.GetID()); err != nil {
		t.Fatal(err)
	}
	if err := inv.EliminarProducto(p.GetID()); !errors.Is(err, catalogo.ErrProductoNoEncontrado) {
		t.Errorf("eliminar dos veces: error %v, se esperaba ErrProductoNoEncontrado", err)
	}
	if len(inv.ListarTodos()) != 0 {
		t.Error("el inventario debería quedar vacío")
	}
}

func TestInventario_ListarFiltrarContar(t *testing.T) {
	inv, err := catalogo.NewInventarioInicial()
	if err != nil {
		t.Fatal(err)
	}

	lista := inv.ListarTodos()
	if len(lista) != 7 {
		t.Fatalf("el catálogo inicial debería tener 7 productos, tiene %d", len(lista))
	}
	for i := 1; i < len(lista); i++ {
		if lista[i-1].GetNombre() > lista[i].GetNombre() {
			t.Errorf("ListarTodos no está ordenado por nombre: %q antes de %q", lista[i-1].GetNombre(), lista[i].GetNombre())
		}
	}

	// El filtro ignora mayúsculas, tildes en mayúscula y espacios.
	for _, categoria := range []string{"Tecnología", "TECNOLOGÍA", "  tecnología "} {
		if n := len(inv.FiltrarPorCategoria(categoria)); n != 3 {
			t.Errorf("FiltrarPorCategoria(%q) = %d productos, se esperaban 3", categoria, n)
		}
	}
	if n := len(inv.FiltrarPorCategoria("Juguetes")); n != 0 {
		t.Errorf("una categoría inexistente debería retornar 0 productos, retornó %d", n)
	}

	conteo := inv.ContarPorCategoria()
	esperado := map[string]int{"Tecnología": 3, "Ropa": 2, "Alimentos": 2}
	for categoria, n := range esperado {
		if conteo[categoria] != n {
			t.Errorf("ContarPorCategoria()[%q] = %d, se esperaba %d", categoria, conteo[categoria], n)
		}
	}
}

// Dos productos con el mismo nombre deben listarse siempre en el mismo
// orden; si no, la tienda y la API muestran el catálogo "saltando" entre
// una consulta y otra.
func TestListarTodos_OrdenDeterminista(t *testing.T) {
	inv := catalogo.NewInventario()
	for range 5 {
		if err := inv.AgregarProducto(nuevoProducto(t, "Producto repetido", "Pruebas", 1, 1)); err != nil {
			t.Fatal(err)
		}
	}
	primera := ids(inv.ListarTodos())
	for i := range 50 {
		if otra := ids(inv.ListarTodos()); strings.Join(otra, ",") != strings.Join(primera, ",") {
			t.Fatalf("en la consulta %d el orden cambió:\n%v\n%v", i+2, primera, otra)
		}
	}
}

func ids(productos []*catalogo.Producto) []string {
	salida := make([]string, len(productos))
	for i, p := range productos {
		salida[i] = p.GetID()
	}
	return salida
}

func TestDescontarStockLote_TodoONada(t *testing.T) {
	inv := catalogo.NewInventario()
	laptop := nuevoProducto(t, "Laptop", "Tecnología", 850, 10)
	mouse := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 2)
	for _, p := range []*catalogo.Producto{laptop, mouse} {
		if err := inv.AgregarProducto(p); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("un producto sin stock suficiente cancela todo el lote", func(t *testing.T) {
		err := inv.DescontarStockLote(map[string]int{laptop.GetID(): 3, mouse.GetID(): 5})
		if !errors.Is(err, catalogo.ErrStockInsuficiente) {
			t.Fatalf("error %v, se esperaba ErrStockInsuficiente", err)
		}
		if laptop.GetStock() != 10 || mouse.GetStock() != 2 {
			t.Errorf("el lote fallido modificó el stock: laptop=%d mouse=%d", laptop.GetStock(), mouse.GetStock())
		}
	})
	t.Run("lote válido descuenta todos", func(t *testing.T) {
		if err := inv.DescontarStockLote(map[string]int{laptop.GetID(): 3, mouse.GetID(): 2}); err != nil {
			t.Fatal(err)
		}
		if laptop.GetStock() != 7 || mouse.GetStock() != 0 {
			t.Errorf("stock tras descontar: laptop=%d mouse=%d, se esperaba 7/0", laptop.GetStock(), mouse.GetStock())
		}
	})
	t.Run("reponer devuelve el stock", func(t *testing.T) {
		if err := inv.ReponerStockLote(map[string]int{laptop.GetID(): 3, mouse.GetID(): 2}); err != nil {
			t.Fatal(err)
		}
		if laptop.GetStock() != 10 || mouse.GetStock() != 2 {
			t.Errorf("stock tras reponer: laptop=%d mouse=%d, se esperaba 10/2", laptop.GetStock(), mouse.GetStock())
		}
	})
	t.Run("errores de entrada", func(t *testing.T) {
		casos := map[string]map[string]int{
			"lote vacío":          {},
			"cantidad cero":       {laptop.GetID(): 0},
			"cantidad negativa":   {laptop.GetID(): -1},
			"producto inexiste":   {"no-existe": 1},
			"mezcla con inválido": {laptop.GetID(): 1, "no-existe": 1},
		}
		for nombre, lote := range casos {
			if err := inv.DescontarStockLote(lote); err == nil {
				t.Errorf("%s: se esperaba error", nombre)
			}
			if err := inv.ReponerStockLote(lote); err == nil {
				t.Errorf("%s (reponer): se esperaba error", nombre)
			}
		}
		if laptop.GetStock() != 10 {
			t.Errorf("un lote inválido modificó el stock de la laptop: %d", laptop.GetStock())
		}
	})
	t.Run("DescontarStock de un solo producto", func(t *testing.T) {
		if err := inv.DescontarStock(laptop.GetID(), 11); !errors.Is(err, catalogo.ErrStockInsuficiente) {
			t.Errorf("error %v, se esperaba ErrStockInsuficiente", err)
		}
		if err := inv.DescontarStock(laptop.GetID(), 10); err != nil || laptop.GetStock() != 0 {
			t.Errorf("err=%v stock=%d", err, laptop.GetStock())
		}
	})
}

// El mensaje de error debe ser legible incluso con valores extremos (antes
// 1e308 se imprimía como un número de 309 dígitos).
func TestMensajeDePrecioInvalidoLegible(t *testing.T) {
	casos := map[float64]string{1e308: "(1e+308)", 2_000_000: "(2000000.00)", -5: "(-5.00)", math.NaN(): "(NaN)", math.Inf(1): "(+Inf)"}
	for precio, esperado := range casos {
		_, err := catalogo.NewProducto("X", "Y", precio, 1)
		if err == nil || !strings.Contains(err.Error(), esperado) || len(err.Error()) > 120 {
			t.Errorf("precio %v: mensaje %q, se esperaba que contenga %q y sea corto", precio, err, esperado)
		}
	}
}

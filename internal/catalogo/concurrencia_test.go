package catalogo_test

// Pruebas de CONCURRENCIA del inventario (ejecutar con go test -race).

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/catalogo"
)

// 100 goroutines descuentan 1 unidad de un producto con stock 50: deben
// tener éxito exactamente 50 y el stock nunca debe quedar negativo.
func TestConcurrencia_DescontarStock(t *testing.T) {
	inv := catalogo.NewInventario()
	p := nuevoProducto(t, "Mouse", "Tecnología", 15.5, 50)
	_ = inv.AgregarProducto(p)

	var exitosas, rechazadas atomic.Int64
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := inv.DescontarStock(p.GetID(), 1)
			switch {
			case err == nil:
				exitosas.Add(1)
			case errors.Is(err, catalogo.ErrStockInsuficiente):
				rechazadas.Add(1)
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if exitosas.Load() != 50 || rechazadas.Load() != 50 || p.GetStock() != 0 {
		t.Errorf("exitosas=%d rechazadas=%d stock=%d", exitosas.Load(), rechazadas.Load(), p.GetStock())
	}
}

// Lotes con los mismos productos pedidos en distinto orden ({A,B} y {B,A})
// podrían bloquearse mutuamente (deadlock) si cada goroutine tomara los
// candados en el orden en que llegan. El inventario los toma siempre en
// orden de id, así que deben terminar todos.
func TestConcurrencia_LotesSinDeadlock(t *testing.T) {
	inv := catalogo.NewInventario()
	a := nuevoProducto(t, "A", "X", 1, 1000)
	b := nuevoProducto(t, "B", "X", 1, 1000)
	_ = inv.AgregarProducto(a)
	_ = inv.AgregarProducto(b)

	terminado := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for i := range 200 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				lote := map[string]int{a.GetID(): 1, b.GetID(): 2}
				if err := inv.DescontarStockLote(lote); err != nil {
					t.Error(err)
					return
				}
				if i%2 == 0 { // la mitad devuelve lo reservado (como un pago rechazado)
					if err := inv.ReponerStockLote(lote); err != nil {
						t.Error(err)
					}
				}
			}()
		}
		wg.Wait()
		close(terminado)
	}()

	select {
	case <-terminado:
	case <-time.After(5 * time.Second):
		t.Fatal("posible deadlock: las operaciones no terminaron en 5 segundos")
	}
	if a.GetStock() != 1000-100 || b.GetStock() != 1000-200 {
		t.Errorf("stock final A=%d B=%d, se esperaba 900 y 800", a.GetStock(), b.GetStock())
	}
}

// Lectores (listar, consultar precio) y escritores (cambiar precio, agregar
// y eliminar productos) al mismo tiempo: el RWMutex debe evitar carreras de
// datos (lo verifica go test -race).
func TestConcurrencia_LectoresYEscritores(t *testing.T) {
	inv, err := catalogo.NewInventarioInicial()
	if err != nil {
		t.Fatal(err)
	}
	producto := inv.ListarTodos()[0]

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(3)
		go func() {
			defer wg.Done()
			for _, p := range inv.ListarTodos() {
				_ = p.GetPrecio() + float64(p.GetStock())
			}
			_ = inv.ContarPorCategoria()
			_ = inv.FiltrarPorCategoria("Ropa")
		}()
		go func() {
			defer wg.Done()
			_ = producto.SetPrecio(float64(i + 1))
			_ = producto.Resumir()
		}()
		go func() {
			defer wg.Done()
			p := nuevoProducto(t, "Temporal", "X", 1, 1)
			_ = inv.AgregarProducto(p)
			_ = inv.EliminarProducto(p.GetID())
		}()
	}
	wg.Wait()
	if n := len(inv.ListarTodos()); n != 7 {
		t.Errorf("deberían quedar los 7 productos iniciales, hay %d", n)
	}
}

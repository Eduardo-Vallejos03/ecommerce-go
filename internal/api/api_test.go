package api_test

// Pruebas de INTEGRACIÓN de los servicios web: se levanta la aplicación
// completa (tienda + bus de eventos + API) en un servidor HTTP de prueba
// (net/http/httptest) y se la recorre con solicitudes HTTP reales, como lo
// haría un cliente. Así se prueban juntos el enrutamiento, la
// deserialización y validación del JSON, la lógica de negocio, la
// traducción de errores a códigos HTTP y la serialización de la respuesta.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/api"
	"github.com/Eduardo-Vallejos03/ecommerce-go/internal/aplicacion"
)

// cliente es un ayudante para hacer solicitudes al servidor de prueba.
type cliente struct {
	t   *testing.T
	url string
}

// respuesta guarda lo recibido para poder verificarlo.
type respuesta struct {
	estado     int
	encabezado http.Header
	cuerpo     []byte
}

// nuevoCliente levanta una aplicación nueva (catálogo inicial, sin
// órdenes) en un servidor de prueba que se cierra al terminar la prueba.
func nuevoCliente(t *testing.T) *cliente {
	t.Helper()
	app, err := aplicacion.Nueva(aplicacion.Config{Logger: log.New(io.Discard, "", 0), DemoraCorreo: -1})
	if err != nil {
		t.Fatal(err)
	}
	servidor := httptest.NewServer(app.Handler())
	t.Cleanup(func() {
		servidor.Close()
		app.Cerrar()
	})
	return &cliente{t: t, url: servidor.URL}
}

// pedir envía la solicitud con cuerpo (texto JSON tal cual, para poder
// probar también JSON mal formado).
func (c *cliente) pedir(metodo, ruta, cuerpo string) respuesta {
	c.t.Helper()
	var lector io.Reader
	if cuerpo != "" {
		lector = strings.NewReader(cuerpo)
	}
	solicitud, err := http.NewRequest(metodo, c.url+ruta, lector)
	if err != nil {
		c.t.Fatal(err)
	}
	if cuerpo != "" {
		solicitud.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(solicitud)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	datos, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return respuesta{estado: resp.StatusCode, encabezado: resp.Header, cuerpo: datos}
}

// esperar verifica el código de estado y decodifica el JSON en destino
// (si no es nil).
func (r respuesta) esperar(t *testing.T, estado int, destino any) {
	t.Helper()
	if r.estado != estado {
		t.Fatalf("HTTP %d, se esperaba %d. Cuerpo: %s", r.estado, estado, r.cuerpo)
	}
	if estado == http.StatusNoContent {
		return
	}
	if ct := r.encabezado.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, se esperaba application/json", ct)
	}
	if destino != nil {
		if err := json.Unmarshal(r.cuerpo, destino); err != nil {
			t.Fatalf("respuesta JSON inválida: %v\n%s", err, r.cuerpo)
		}
	}
}

// esperarError verifica un error de la API: código, JSON {"error": ...} y
// que el mensaje contenga el texto indicado.
func (r respuesta) esperarError(t *testing.T, estado int, contiene string) {
	t.Helper()
	var e api.ErrorDTO
	r.esperar(t, estado, &e)
	if !strings.Contains(e.Error, contiene) {
		t.Errorf("mensaje de error %q, debería contener %q", e.Error, contiene)
	}
}

// ---------- ayudantes de flujo ----------

func (c *cliente) productoPorNombre(prefijo string) api.ProductoDTO {
	c.t.Helper()
	var productos []api.ProductoDTO
	c.pedir("GET", "/api/productos", "").esperar(c.t, 200, &productos)
	for _, p := range productos {
		if strings.HasPrefix(p.Nombre, prefijo) {
			return p
		}
	}
	c.t.Fatalf("no existe un producto que empiece con %q", prefijo)
	return api.ProductoDTO{}
}

func (c *cliente) crearProducto(nombre string, precio float64, stock int) api.ProductoDTO {
	c.t.Helper()
	var p api.ProductoDTO
	c.pedir("POST", "/api/productos", fmt.Sprintf(`{"nombre":%q,"categoria":"Pruebas","precio":%v,"stock":%d}`, nombre, precio, stock)).
		esperar(c.t, 201, &p)
	return p
}

func (c *cliente) crearCarrito() string {
	c.t.Helper()
	var carrito api.CarritoDTO
	c.pedir("POST", "/api/carritos", "").esperar(c.t, 201, &carrito)
	return carrito.ID
}

func (c *cliente) agregar(carritoID, productoID string, cantidad int) respuesta {
	c.t.Helper()
	return c.pedir("POST", "/api/carritos/"+carritoID+"/items", fmt.Sprintf(`{"producto_id":%q,"cantidad":%d}`, productoID, cantidad))
}

const pagoTarjeta = `{"tipo":"tarjeta","numero":"4111111111111111","cupo":5000}`

// ==================== 1. Estado del servicio ====================

func TestHealth(t *testing.T) {
	c := nuevoCliente(t)
	var salud api.HealthDTO
	c.pedir("GET", "/api/health", "").esperar(t, 200, &salud)
	if salud.Estado != "ok" || salud.Productos != 7 || salud.OrdenesEmitidas != 0 || salud.Hora.IsZero() {
		t.Errorf("health = %+v", salud)
	}
}

// ==================== 2-7. Catálogo ====================

func TestListarYFiltrarProductos(t *testing.T) {
	c := nuevoCliente(t)

	var todos []api.ProductoDTO
	c.pedir("GET", "/api/productos", "").esperar(t, 200, &todos)
	if len(todos) != 7 || todos[0].Nombre != "Café Premium 500g" {
		t.Fatalf("se esperaban 7 productos ordenados por nombre, llegaron %d (primero %q)", len(todos), todos[0].Nombre)
	}

	var ropa []api.ProductoDTO
	c.pedir("GET", "/api/productos?categoria=ROPA", "").esperar(t, 200, &ropa)
	if len(ropa) != 2 {
		t.Errorf("filtro por categoría: %d productos, se esperaban 2", len(ropa))
	}

	// Una categoría sin productos debe responder [] y no null.
	r := c.pedir("GET", "/api/productos?categoria=Juguetes", "")
	r.esperar(t, 200, nil)
	if strings.TrimSpace(string(r.cuerpo)) != "[]" {
		t.Errorf("una lista vacía debería serializarse como [], llegó %s", r.cuerpo)
	}
}

func TestObtenerProducto(t *testing.T) {
	c := nuevoCliente(t)
	laptop := c.productoPorNombre("Laptop")

	var p api.ProductoDTO
	c.pedir("GET", "/api/productos/"+laptop.ID, "").esperar(t, 200, &p)
	if p != laptop {
		t.Errorf("detalle %+v distinto del listado %+v", p, laptop)
	}
	c.pedir("GET", "/api/productos/no-existe", "").esperarError(t, 404, "producto no encontrado")
}

func TestCrearProducto(t *testing.T) {
	c := nuevoCliente(t)

	r := c.pedir("POST", "/api/productos", `{"nombre":"Audífonos","categoria":"Tecnología","precio":29.99,"stock":25}`)
	var creado api.ProductoDTO
	r.esperar(t, 201, &creado)
	if creado.ID == "" || creado.Nombre != "Audífonos" || creado.Precio != 29.99 || creado.Stock != 25 {
		t.Errorf("producto creado: %+v", creado)
	}
	if r.encabezado.Get("Location") != "/api/productos/"+creado.ID {
		t.Errorf("Location = %q", r.encabezado.Get("Location"))
	}
	var leido api.ProductoDTO
	c.pedir("GET", "/api/productos/"+creado.ID, "").esperar(t, 200, &leido)
	if leido != creado {
		t.Error("el producto creado no se puede consultar")
	}
}

// Validación de datos y de JSON: todos responden 400 con un mensaje claro.
func TestCrearProducto_Errores400(t *testing.T) {
	c := nuevoCliente(t)
	casos := []struct{ nombre, cuerpo, contiene string }{
		{"precio negativo", `{"nombre":"X","categoria":"Y","precio":-5,"stock":1}`, "precio"},
		{"precio enorme (bug #9)", `{"nombre":"X","categoria":"Y","precio":1e308,"stock":1}`, "precio"},
		{"stock negativo", `{"nombre":"X","categoria":"Y","precio":5,"stock":-1}`, "stock"},
		{"nombre vacío", `{"nombre":"  ","categoria":"Y","precio":5,"stock":1}`, "nombre"},
		{"JSON mal formado", `{"nombre":"X",`, "JSON inválido"},
		{"tipo incorrecto", `{"nombre":"X","categoria":"Y","precio":"diez","stock":1}`, "JSON inválido"},
		{"campo desconocido", `{"nombre":"X","categoria":"Y","precio":5,"stock":1,"descuento":50}`, "unknown field"},
		{"cuerpo vacío", ``, "vacío"},
		{"dos objetos", `{"nombre":"X","categoria":"Y","precio":5,"stock":1}{}`, "único objeto"},
		{"cuerpo de más de 1 MB", `{"nombre":"` + strings.Repeat("a", 1<<20) + `"}`, "JSON inválido"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			c.pedir("POST", "/api/productos", caso.cuerpo).esperarError(t, 400, caso.contiene)
		})
	}
	var salud api.HealthDTO
	c.pedir("GET", "/api/health", "").esperar(t, 200, &salud)
	if salud.Productos != 7 {
		t.Errorf("las solicitudes inválidas no deberían crear productos: hay %d", salud.Productos)
	}
}

func TestActualizarProducto(t *testing.T) {
	c := nuevoCliente(t)
	mouse := c.productoPorNombre("Mouse")
	ruta := "/api/productos/" + mouse.ID

	var p api.ProductoDTO
	c.pedir("PATCH", ruta, `{"precio":19.99}`).esperar(t, 200, &p)
	if p.Precio != 19.99 || p.Stock != mouse.Stock {
		t.Errorf("actualización parcial: %+v", p)
	}
	c.pedir("PATCH", ruta, `{"stock":7}`).esperar(t, 200, &p)
	if p.Precio != 19.99 || p.Stock != 7 {
		t.Errorf("actualización de stock: %+v", p)
	}

	// Todo o nada: precio válido + stock inválido no cambia nada.
	c.pedir("PATCH", ruta, `{"precio":99,"stock":-1}`).esperarError(t, 400, "stock")
	c.pedir("PATCH", ruta, `{}`).esperarError(t, 400, "al menos un campo")
	c.pedir("PATCH", ruta, `{"precio":2000000}`).esperarError(t, 400, "máximo")
	c.pedir("GET", ruta, "").esperar(t, 200, &p)
	if p.Precio != 19.99 || p.Stock != 7 {
		t.Errorf("una actualización inválida modificó el producto: %+v", p)
	}
	c.pedir("PATCH", "/api/productos/no-existe", `{"stock":1}`).esperarError(t, 404, "no encontrado")
}

func TestEliminarProducto(t *testing.T) {
	c := nuevoCliente(t)
	teclado := c.productoPorNombre("Teclado")

	r := c.pedir("DELETE", "/api/productos/"+teclado.ID, "")
	r.esperar(t, 204, nil)
	if len(r.cuerpo) != 0 {
		t.Errorf("204 no debería tener cuerpo: %q", r.cuerpo)
	}
	c.pedir("GET", "/api/productos/"+teclado.ID, "").esperarError(t, 404, "no encontrado")
	c.pedir("DELETE", "/api/productos/"+teclado.ID, "").esperarError(t, 404, "no encontrado")
}

func TestCategorias(t *testing.T) {
	c := nuevoCliente(t)
	c.crearProducto("Pelota", 12, 5) // categoría nueva "Pruebas"

	var categorias []api.CategoriaDTO
	c.pedir("GET", "/api/categorias", "").esperar(t, 200, &categorias)
	esperado := []api.CategoriaDTO{{"Alimentos", 2}, {"Pruebas", 1}, {"Ropa", 2}, {"Tecnología", 3}}
	if fmt.Sprint(categorias) != fmt.Sprint(esperado) {
		t.Errorf("categorías = %v, se esperaba %v (ordenadas por nombre)", categorias, esperado)
	}
}

// ==================== 8-12. Carritos y checkout ====================

func TestCrearYObtenerCarrito(t *testing.T) {
	c := nuevoCliente(t)
	r := c.pedir("POST", "/api/carritos", "")
	var carrito api.CarritoDTO
	r.esperar(t, 201, &carrito)
	if carrito.ID == "" || len(carrito.Items) != 0 || carrito.Total != 0 {
		t.Errorf("carrito nuevo: %+v", carrito)
	}
	if r.encabezado.Get("Location") != "/api/carritos/"+carrito.ID {
		t.Errorf("Location = %q", r.encabezado.Get("Location"))
	}
	if !strings.Contains(string(r.cuerpo), `"items": []`) {
		t.Errorf("los ítems vacíos deberían serializarse como []: %s", r.cuerpo)
	}
	var leido api.CarritoDTO
	c.pedir("GET", "/api/carritos/"+carrito.ID, "").esperar(t, 200, &leido)
	if leido.ID != carrito.ID {
		t.Error("no se pudo consultar el carrito creado")
	}
	c.pedir("GET", "/api/carritos/no-existe", "").esperarError(t, 404, "carrito no encontrado")
}

func TestAgregarItems(t *testing.T) {
	c := nuevoCliente(t)
	id := c.crearCarrito()
	cafe := c.productoPorNombre("Café")
	chocolate := c.productoPorNombre("Chocolate")

	var carrito api.CarritoDTO
	c.agregar(id, cafe.ID, 2).esperar(t, 200, nil)
	c.agregar(id, cafe.ID, 1).esperar(t, 200, &carrito)
	if len(carrito.Items) != 1 || carrito.Items[0].Cantidad != 3 || carrito.Items[0].Subtotal != 26.25 {
		t.Fatalf("el café debería acumularse en una línea de 3 unidades: %+v", carrito.Items)
	}
	// Bug #8: 4.20 × 3 debe serializarse como 12.6, no 12.600000000000001.
	r := c.agregar(id, chocolate.ID, 3)
	r.esperar(t, 200, nil)
	if !strings.Contains(string(r.cuerpo), `"subtotal": 12.6`) || strings.Contains(string(r.cuerpo), "12.6000") {
		t.Errorf("el subtotal del chocolate debería ser exactamente 12.6:\n%s", r.cuerpo)
	}

	c.agregar(id, cafe.ID, 500).esperarError(t, 409, "stock insuficiente")
	c.agregar(id, "no-existe", 1).esperarError(t, 404, "producto no encontrado")
	c.agregar("no-existe", cafe.ID, 1).esperarError(t, 404, "carrito no encontrado")
	c.agregar(id, cafe.ID, 0).esperarError(t, 400, "mayor a 0")
	c.pedir("POST", "/api/carritos/"+id+"/items", `{"producto_id":`).esperarError(t, 400, "JSON inválido")
}

func TestAplicarCupon(t *testing.T) {
	c := nuevoCliente(t)
	id := c.crearCarrito()
	c.agregar(id, c.productoPorNombre("Laptop").ID, 1).esperar(t, 200, nil)
	c.agregar(id, c.productoPorNombre("Café").ID, 3).esperar(t, 200, nil)

	var carrito api.CarritoDTO
	c.pedir("PUT", "/api/carritos/"+id+"/cupon", `{"codigo":"DESC10"}`).esperar(t, 200, &carrito)
	if carrito.Cupon != "desc10" || carrito.Subtotal != 876.25 || carrito.Descuento != 87.63 || carrito.IVA != 118.29 || carrito.Total != 906.91 {
		t.Errorf("totales con desc10: %+v", carrito)
	}
	c.pedir("PUT", "/api/carritos/"+id+"/cupon", `{"codigo":"GRATIS"}`).esperarError(t, 400, "no es válido")
	// Se decodifica sobre la MISMA variable a propósito: así se comporta un
	// cliente que actualiza su copia con cada respuesta. Si "cupon" no
	// viniera en el JSON, conservaría el valor viejo "desc10".
	c.pedir("PUT", "/api/carritos/"+id+"/cupon", `{"codigo":""}`).esperar(t, 200, &carrito)
	if carrito.Cupon != "" || carrito.Total != 1007.69 {
		t.Errorf("al quitar el cupón: %+v", carrito)
	}
	c.pedir("PUT", "/api/carritos/no-existe/cupon", `{"codigo":"desc10"}`).esperarError(t, 404, "carrito no encontrado")
}

func TestCheckout_ConTarjetaYConsultaDeLaOrden(t *testing.T) {
	c := nuevoCliente(t)
	id := c.crearCarrito()
	laptop := c.productoPorNombre("Laptop")
	c.agregar(id, laptop.ID, 1).esperar(t, 200, nil)
	c.agregar(id, c.productoPorNombre("Café").ID, 3).esperar(t, 200, nil)
	c.pedir("PUT", "/api/carritos/"+id+"/cupon", `{"codigo":"desc10"}`).esperar(t, 200, nil)

	r := c.pedir("POST", "/api/carritos/"+id+"/checkout", pagoTarjeta)
	var orden api.OrdenDTO
	r.esperar(t, 201, &orden)
	if orden.Total != 906.91 || orden.MetodoPago != "Tarjeta" || len(orden.Items) != 2 || !strings.Contains(orden.Comprobante, "1111") {
		t.Errorf("orden: %+v", orden)
	}
	if r.encabezado.Get("Location") != "/api/ordenes/"+orden.ID {
		t.Errorf("Location = %q", r.encabezado.Get("Location"))
	}

	// Efectos: stock descontado, carrito vacío y orden consultable.
	var p api.ProductoDTO
	c.pedir("GET", "/api/productos/"+laptop.ID, "").esperar(t, 200, &p)
	if p.Stock != laptop.Stock-1 {
		t.Errorf("stock de la laptop = %d, se esperaba %d", p.Stock, laptop.Stock-1)
	}
	var carrito api.CarritoDTO
	c.pedir("GET", "/api/carritos/"+id, "").esperar(t, 200, &carrito)
	if len(carrito.Items) != 0 || carrito.Cupon != "" {
		t.Errorf("el carrito debería quedar vacío: %+v", carrito)
	}
	var leida api.OrdenDTO
	c.pedir("GET", "/api/ordenes/"+orden.ID, "").esperar(t, 200, &leida)
	if leida.ID != orden.ID || leida.Total != orden.Total {
		t.Errorf("orden consultada %+v distinta de la creada", leida)
	}
	// Pagar de nuevo el mismo carrito (vacío) es un error de validación.
	c.pedir("POST", "/api/carritos/"+id+"/checkout", pagoTarjeta).esperarError(t, 400, "vacío")
}

func TestCheckout_ConTransferencia(t *testing.T) {
	c := nuevoCliente(t)
	id := c.crearCarrito()
	c.agregar(id, c.productoPorNombre("Mouse").ID, 2).esperar(t, 200, nil)

	var orden api.OrdenDTO
	c.pedir("POST", "/api/carritos/"+id+"/checkout", `{"tipo":"transferencia","cuenta":"2200123456","saldo":100}`).esperar(t, 201, &orden)
	if orden.MetodoPago != "Transferencia" || orden.Total != 35.65 || !strings.Contains(orden.Comprobante, "2200123456") {
		t.Errorf("orden por transferencia: %+v", orden)
	}
}

func TestCheckout_Errores(t *testing.T) {
	c := nuevoCliente(t)
	laptop := c.productoPorNombre("Laptop")
	id := c.crearCarrito()
	c.agregar(id, laptop.ID, 2).esperar(t, 200, nil)
	ruta := "/api/carritos/" + id + "/checkout"

	t.Run("pago rechazado 402 sin tocar stock ni carrito", func(t *testing.T) {
		c.pedir("POST", ruta, `{"tipo":"tarjeta","numero":"4111","cupo":100}`).esperarError(t, 402, "pago rechazado")
		var p api.ProductoDTO
		c.pedir("GET", "/api/productos/"+laptop.ID, "").esperar(t, 200, &p)
		var carrito api.CarritoDTO
		c.pedir("GET", "/api/carritos/"+id, "").esperar(t, 200, &carrito)
		if p.Stock != laptop.Stock || len(carrito.Items) != 1 {
			t.Errorf("tras el pago rechazado: stock %d (antes %d), ítems %d", p.Stock, laptop.Stock, len(carrito.Items))
		}
	})
	t.Run("método de pago inválido 400", func(t *testing.T) {
		c.pedir("POST", ruta, `{"tipo":"bitcoin"}`).esperarError(t, 400, "no soportado")
		c.pedir("POST", ruta, `{"tipo":"tarjeta","numero":"","cupo":100}`).esperarError(t, 400, "número de tarjeta")
		c.pedir("POST", ruta, `{"tipo":"transferencia","cuenta":"123","saldo":-1}`).esperarError(t, 400, "saldo")
	})
	t.Run("carrito inexistente 404", func(t *testing.T) {
		c.pedir("POST", "/api/carritos/no-existe/checkout", pagoTarjeta).esperarError(t, 404, "carrito no encontrado")
	})
	t.Run("stock insuficiente al pagar 409", func(t *testing.T) {
		c.pedir("PATCH", "/api/productos/"+laptop.ID, `{"stock":1}`).esperar(t, 200, nil)
		c.pedir("POST", ruta, pagoTarjeta).esperarError(t, 409, "stock insuficiente")
	})
	t.Run("producto eliminado 409 (bug #13)", func(t *testing.T) {
		temporal := c.crearProducto("Temporal", 5, 5)
		otro := c.crearCarrito()
		c.agregar(otro, temporal.ID, 1).esperar(t, 200, nil)
		c.pedir("DELETE", "/api/productos/"+temporal.ID, "").esperar(t, 204, nil)
		c.pedir("POST", "/api/carritos/"+otro+"/checkout", pagoTarjeta).esperarError(t, 409, "producto no disponible")
	})
}

// ==================== 13-15. Órdenes, reportes y eventos ====================

func TestOrdenesYReporte(t *testing.T) {
	c := nuevoCliente(t)

	var vacias []api.OrdenDTO
	c.pedir("GET", "/api/ordenes", "").esperar(t, 200, &vacias)
	if len(vacias) != 0 {
		t.Fatalf("una tienda nueva no debería tener órdenes: %d", len(vacias))
	}
	var reporte api.ReporteIngresosDTO
	c.pedir("GET", "/api/reportes/ingresos", "").esperar(t, 200, &reporte)
	if reporte.TotalOrdenes != 0 || reporte.IngresosPorMetodoPago == nil {
		t.Errorf("reporte vacío: %+v", reporte)
	}

	// Orden 1: laptop + 3 cafés con desc10 por tarjeta ($906.91).
	id := c.crearCarrito()
	c.agregar(id, c.productoPorNombre("Laptop").ID, 1).esperar(t, 200, nil)
	c.agregar(id, c.productoPorNombre("Café").ID, 3).esperar(t, 200, nil)
	c.pedir("PUT", "/api/carritos/"+id+"/cupon", `{"codigo":"desc10"}`).esperar(t, 200, nil)
	c.pedir("POST", "/api/carritos/"+id+"/checkout", pagoTarjeta).esperar(t, 201, nil)
	// Orden 2: 2 mouses por transferencia ($35.65).
	id = c.crearCarrito()
	c.agregar(id, c.productoPorNombre("Mouse").ID, 2).esperar(t, 200, nil)
	c.pedir("POST", "/api/carritos/"+id+"/checkout", `{"tipo":"transferencia","cuenta":"1","saldo":100}`).esperar(t, 201, nil)

	var lista []api.OrdenDTO
	c.pedir("GET", "/api/ordenes", "").esperar(t, 200, &lista)
	if len(lista) != 2 || lista[0].Total != 906.91 || lista[1].Total != 35.65 {
		t.Fatalf("historial: %+v", lista)
	}
	c.pedir("GET", "/api/ordenes/no-existe", "").esperarError(t, 404, "orden no encontrada")

	c.pedir("GET", "/api/reportes/ingresos", "").esperar(t, 200, &reporte)
	esperado := api.ReporteIngresosDTO{
		TotalOrdenes: 2, UnidadesVendidas: 6, IngresosTotales: 942.56, TicketPromedio: 471.28,
		IngresosPorMetodoPago: map[string]float64{"Tarjeta": 906.91, "Transferencia": 35.65},
		IngresosPorCategoria:  map[string]float64{"Tecnología": 881, "Alimentos": 26.25},
	}
	if fmt.Sprint(reporte) != fmt.Sprint(esperado) {
		t.Errorf("reporte =\n%+v\nse esperaba\n%+v", reporte, esperado)
	}
	var salud api.HealthDTO
	c.pedir("GET", "/api/health", "").esperar(t, 200, &salud)
	if salud.OrdenesEmitidas != 2 {
		t.Errorf("health.ordenes_emitidas = %d", salud.OrdenesEmitidas)
	}
}

func TestEventos(t *testing.T) {
	c := nuevoCliente(t)

	var actividad api.ActividadDTO
	c.pedir("GET", "/api/eventos", "").esperar(t, 200, &actividad)
	if actividad.TotalProcesados != 0 || actividad.Recientes == nil {
		t.Fatalf("sin compras no debería haber eventos: %+v", actividad)
	}

	// Una compra que deja la laptop en 4 unidades (≤ 5) y un pago rechazado.
	laptop := c.productoPorNombre("Laptop")
	id := c.crearCarrito()
	c.agregar(id, laptop.ID, 6).esperar(t, 200, nil)
	c.pedir("POST", "/api/carritos/"+id+"/checkout", `{"tipo":"tarjeta","numero":"4111","cupo":100}`).esperar(t, 402, nil)
	c.pedir("POST", "/api/carritos/"+id+"/checkout", `{"tipo":"tarjeta","numero":"4111","cupo":10000}`).esperar(t, 201, nil)

	// El bus es asíncrono: se reintenta hasta que la auditoría procese los 3.
	limite := time.Now().Add(2 * time.Second)
	for actividad.TotalProcesados < 3 && time.Now().Before(limite) {
		time.Sleep(10 * time.Millisecond)
		c.pedir("GET", "/api/eventos", "").esperar(t, 200, &actividad)
	}
	if actividad.PorTipo["pago_rechazado"] != 1 || actividad.PorTipo["orden_confirmada"] != 1 || actividad.PorTipo["stock_bajo"] != 1 {
		t.Fatalf("eventos por tipo: %v", actividad.PorTipo)
	}
	if actividad.Recientes[0].Tipo != "stock_bajo" || !strings.Contains(actividad.Recientes[0].Detalle, "quedan 4 unidades") {
		t.Errorf("el más reciente debería ser el aviso de stock: %+v", actividad.Recientes[0])
	}

	c.pedir("GET", "/api/eventos?limite=1", "").esperar(t, 200, &actividad)
	if len(actividad.Recientes) != 1 || actividad.TotalProcesados != 3 {
		t.Errorf("con limite=1: %d recientes, %d procesados", len(actividad.Recientes), actividad.TotalProcesados)
	}
	for _, limite := range []string{"abc", "0", "-3"} {
		c.pedir("GET", "/api/eventos?limite="+limite, "").esperarError(t, 400, "entero positivo")
	}
}

// ==================== Rutas y métodos ====================

func TestRutaInexistente404JSON(t *testing.T) {
	c := nuevoCliente(t)
	c.pedir("GET", "/api/no-existe", "").esperarError(t, 404, "no existe el servicio GET /api/no-existe")
}

// Un método que la ruta no admite debe responder 405 (Method Not Allowed)
// con el encabezado Allow, no 404: la ruta sí existe.
func TestMetodoNoPermitido405(t *testing.T) {
	c := nuevoCliente(t)
	casos := []struct{ metodo, ruta, permitidos string }{
		{"PUT", "/api/productos", "GET, POST"},
		{"DELETE", "/api/carritos", "POST"},
		{"POST", "/api/health", "GET"},
		{"GET", "/api/carritos/abc/checkout", "POST"},
		{"POST", "/api/productos/abc", "DELETE, GET, PATCH"},
	}
	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			r := c.pedir(caso.metodo, caso.ruta, "")
			r.esperarError(t, 405, "no permitido")
			if allow := r.encabezado.Get("Allow"); !strings.Contains(allow, caso.permitidos) {
				t.Errorf("Allow = %q, se esperaba %q", allow, caso.permitidos)
			}
		})
	}
}

# Pruebas del Sistema de Gestión de E-commerce

Este documento resume cómo se probó el sistema, qué resultados se obtuvieron y qué errores se encontraron y corrigieron gracias a las pruebas.

## 1. Cómo ejecutar las pruebas

```bash
go test ./...                       # todas las pruebas (unitarias, integración, aceptación)
go test -race ./...                 # las mismas, con el detector de carreras de datos
go test -v ./pruebas/aceptacion/    # historias de usuario, paso a paso
go test -cover ./...                # cobertura por paquete

# Cobertura de toda la lógica (internal/...) ejercitada por todas las pruebas
go test -coverpkg=./internal/... -coverprofile=cobertura.out ./...
go tool cover -func=cobertura.out | tail -1
go tool cover -html=cobertura.out   # informe visual en el navegador

# Simulador de carga contra el servidor
go run ./cmd/server                 # en una terminal
go run ./cmd/simulador -clientes 300 -stock 20   # en otra (o: go run ./cmd/simulador -local)

# Prueba de la interfaz web con Chrome sin ventana (requiere Node.js y Google Chrome)
cd pruebas/interfaz && npm install && node prueba_ui.js http://localhost:8080 ./capturas
```

## 2. Estrategia: cuatro niveles de prueba

| Nivel | Qué verifica | Herramienta | Dónde |
|---|---|---|---|
| **Unitarias** | Cada clase por separado: constructores, validaciones, setters, cálculos, polimorfismo de `MetodoPago`, bus de eventos | `testing`, pruebas en tabla, dobles de prueba (publicador falso) | `internal/*/…_test.go` |
| **Integración** | Los 15 servicios web por HTTP real: enrutamiento + JSON + lógica + códigos de estado | `net/http/httptest` con la aplicación completa | `internal/api/api_test.go`, `internal/aplicacion` |
| **Aceptación** | 9 historias de usuario de punta a punta, en formato Dado / Cuando / Entonces | `testing` + `httptest` + simulador | `pruebas/aceptacion` |
| **Concurrencia** | Invariantes con muchas goroutines a la vez: no vender de más, sin deadlocks, órdenes coherentes | `go test -race`, `sync.WaitGroup`, simulador | `internal/*/concurrencia_test.go`, `cmd/simulador` |
| **Interfaz (E2E)** | Lo que el usuario ve en el navegador: pestañas, carrito, recibo, errores, demo de concurrencia | Chrome sin ventana (puppeteer-core) | `pruebas/interfaz/prueba_ui.js` |

Se aplicó **TDD** para los errores: primero se escribió la prueba con el comportamiento esperado y se ejecutó sobre el código sin cambios (en rojo). Luego se corrigió el código hasta que la prueba pasó. Cada corrección quedó cubierta por una prueba que impide que el error vuelva.

## 3. Resultados

### 3.1 Resumen

| Indicador | Resultado |
|---|---|
| Funciones de prueba en Go | **96** (142 casos contando subpruebas) |
| Resultado | **142 / 142 pasan** |
| Detector de carreras (`-race`) | **0 carreras de datos**, en 5 corridas consecutivas de la suite completa |
| Cobertura de la lógica (`internal/...`, todas las pruebas) | **96.0 %** |
| Cobertura total (incluye los `main` y los archivos web) | 75.3 % |
| Prueba de la interfaz en Chrome | **42 / 42** verificaciones |
| Tiempo de la suite completa con `-race` | ≈ 4 s |

### 3.2 Por paquete

| Paquete | Funciones | Casos | Cobertura |
|---|---|---|---|
| `internal/catalogo` | 13 | 33 | 98.7 % |
| `internal/carrito` | 9 | 13 | 98.7 % |
| `internal/ordenes` | 11 | 13 | 100.0 % |
| `internal/eventos` | 9 | 9 | 96.5 % |
| `internal/tienda` | 12 | 12 | 95.5 % |
| `internal/api` | 23 | 43 | 95.4 % |
| `internal/simulador` | 8 | 8 | 91.1 % |
| `internal/aplicacion` | 2 | 2 | 79.4 % |
| `pruebas/aceptacion` | 9 | 9 | (ejercita todos los paquetes) |

Lo que queda sin cubrir son ramas defensivas que no pueden ocurrir con datos válidos (por ejemplo, un error al cargar el catálogo inicial fijo) y los `main` de los comandos, que se verificaron ejecutándolos.

### 3.3 Simulador de compras concurrentes

Servidor real compilado con `-race`; cada cliente es una goroutine que crea su carrito, agrega 1 unidad y paga.

| Clientes simultáneos | Stock | Ventas esperadas | Ventas obtenidas | Stock final | Resultado |
|---|---|---|---|---|---|
| 100 | 10 | 10 | 10 | 0 | ✔ |
| 300 | 20 | 20 | 20 | 0 | ✔ |
| 500 | 25 | 25 | 25 | 0 | ✔ |
| 1000 | 37 | 37 | 37 | 0 | ✔ |
| 50 | 80 | 50 | 50 | 30 | ✔ |
| 200 | 0 | 0 | 0 | 0 | ✔ |

En todos los casos ningún cliente pagó sin recibir el producto: quienes llegaron tarde recibieron `409` antes de cobrarles, gracias a la reserva atómica del checkout.

### 3.4 Casos de prueba representativos

| # | Tipo | Caso | Resultado esperado | Resultado obtenido |
|---|---|---|---|---|
| 1 | Unitaria | Crear producto con precio −5, stock −1, nombre vacío, precio 1e308 o NaN | Error de validación, sin crear el producto | ✔ Error con mensaje claro |
| 2 | Unitaria | `Actualizar(precio válido, stock −1)` | No cambia nada (todo o nada) | ✔ Producto intacto |
| 3 | Unitaria | Agregar 8 + 8 laptops con stock 10 | Rechazo "ya tienes 8 en el carrito" | ✔ `ErrStockInsuficiente` |
| 4 | Unitaria | 1 laptop + 3 cafés con cupón desc10 | Subtotal 876.25, desc. 87.63, IVA 118.29, total 906.91 | ✔ Exacto |
| 5 | Unitaria | 4.20 × 3 | Subtotal 12.60 | ✔ (antes 12.600000000000001, bug #8) |
| 6 | Unitaria | Pago con tarjeta y transferencia (misma prueba, interfaz `MetodoPago`) | Aprueba hasta el cupo/saldo, luego rechaza | ✔ Polimorfismo verificado |
| 7 | Unitaria | Cambiar el precio después de emitir una orden | La orden conserva el precio original | ✔ Orden inmutable |
| 8 | Unitaria | Checkout con stock insuficiente | No se cobra, stock y carrito intactos | ✔ |
| 9 | Unitaria | Checkout con pago rechazado | Se libera el stock reservado, evento `pago_rechazado` | ✔ |
| 10 | Unitaria | Bus de eventos con un suscriptor bloqueado | `Publicar` no se bloquea; los demás reciben todo | ✔ |
| 11 | Unitaria | Cancelar el bus con 30 eventos pendientes | Los 30 se procesan antes de terminar | ✔ |
| 12 | Unitaria | Reporte concurrente dividido en 1 a 10 000 tramos (una goroutine por tramo) | Igual al cálculo secuencial | ✔ |
| 13 | Integración | `POST /api/productos` válido | 201 + `Location` + JSON del producto | ✔ |
| 14 | Integración | JSON mal formado, campo desconocido, cuerpo > 1 MB, dos objetos | 400 con error en JSON | ✔ |
| 15 | Integración | `DELETE /api/productos/{id}` | 204 sin cuerpo; luego 404 | ✔ |
| 16 | Integración | Checkout con cupo insuficiente | 402, stock y carrito intactos | ✔ |
| 17 | Integración | Checkout de un producto eliminado | 409 "producto no disponible" | ✔ (antes 404, bug #13) |
| 18 | Integración | `PUT /api/productos` (método no admitido) | 405 + `Allow: GET, POST` | ✔ (antes 404, bug #14) |
| 19 | Integración | Panic dentro de un handler | 500 en JSON, el servidor sigue funcionando | ✔ |
| 20 | Integración | Valor imposible de serializar (+Inf) | 500 en JSON (no 200 vacío) | ✔ (bug #11) |
| 21 | Aceptación | HU5: pago rechazado y reintento por transferencia | 402 sin cobro, luego 201 | ✔ |
| 22 | Aceptación | HU8: 300 clientes compran un producto con stock 15 | Exactamente 15 órdenes, stock 0 | ✔ |
| 23 | Concurrencia | 200 goroutines compran con stock 30 | 30 ventas, 170 rechazos, stock 0 | ✔ |
| 24 | Concurrencia | 200 lotes {A,B} y {B,A} cruzados | Terminan sin deadlock (< 5 s), stock exacto | ✔ |
| 25 | Concurrencia | 300 pagos mientras el precio cambia sin parar | Todas las órdenes coherentes | ✔ (antes 52–64 % incoherentes, bug #16) |
| 26 | Interfaz | Nombre de producto `<img src=x onerror=alert(1)>` | Se muestra como texto, no se ejecuta (XSS) | ✔ |
| 27 | Interfaz | Demo de concurrencia: 40 clientes, stock 5 | "Se vendieron exactamente 5 unidades de 5" | ✔ |

## 4. Errores encontrados y corregidos

Durante el desarrollo y las pruebas se encontraron **16 errores**. Todos están corregidos y cubiertos por una prueba.

| # | Detectado con | Error | Causa | Corrección |
|---|---|---|---|---|
| 1 | Prueba manual (CLI) | Con stock 10 se cobraron 8 + 8 = 16 laptops | El carrito no acumulaba el mismo producto | Acumular y validar el total |
| 2 | Revisión + CLI | Se cobraba antes de descontar el stock | Checkout no atómico | Reservar → cobrar → liberar o confirmar |
| 3 | Revisión + CLI | Cambiar un precio alteraba órdenes viejas | La orden guardaba punteros | `LineaOrden` con copia de los datos |
| 4 | Prueba de interfaz | Cambiar el `#` de la URL no cambiaba de pestaña | Solo se leía al cargar | Listener de `hashchange` |
| 5 | Prueba de interfaz | Campos de tarjeta y transferencia visibles a la vez | CSS `display:grid` le ganaba a `hidden` | Regla `[hidden]{display:none!important}` |
| 6 | Capturas de pantalla | Texto "null" en la demo de concurrencia | `replaceChildren(null)` lo vuelve texto | Spread condicional |
| 7 | Log del servidor | "quedan 1 unidades" | Concordancia de número | Mensajes para 0, 1 y N |
| 8 | Prueba unitaria | Subtotal `12.600000000000001` en el JSON | Punto flotante sin redondear | Redondeo a centavos |
| 9 | Prueba unitaria | Precio 1e308 dejaba el carrito inservible (200 con cuerpo vacío) | Sin máximo: precio × cantidad = +Inf | Precio y stock máximos |
| 10 | Revisión del #9 | NaN pasaba la validación de precio | `precio <= 0` es falso para NaN | Validar en positivo: `!(p > 0 && p <= máx)` |
| 11 | Demostración del #9 | La API respondía 200 vacío si fallaba el JSON | Enviaba el código antes de serializar | Serializar primero; 500 si falla |
| 12 | Prueba unitaria | El catálogo cambiaba de orden entre consultas | Recorrido aleatorio de los `map` | Desempate por id |
| 13 | Prueba unitaria | Producto eliminado → 404 en el checkout | El error "no encontrado" llegaba hasta la API | Error `ErrProductoNoDisponible` → 409 |
| 14 | Prueba de integración | Método no admitido → 404 | El atrapa-todo `/api/` ocultaba el 405 | 405 + encabezado `Allow` |
| 15 | Prueba de integración | Al quitar el cupón, un cliente conservaba el viejo | `omitempty` omitía el campo | Enviar siempre `"cupon"` |
| 16 | Prueba de concurrencia | Se cobraba un total y la orden mostraba otro si el precio cambiaba durante el pago | El precio se leía 3 veces por separado (carrera lógica) | `Carrito.Cotizar()`: una sola lectura |

### Lecciones aprendidas

- **"Sin carreras de datos" no significa "correcto"** (error #16). El detector `-race` no encontró nada porque cada lectura estaba protegida por un mutex. Sin embargo, tres operaciones atómicas seguidas no forman una operación atómica. Solo una prueba que verificaba la *coherencia del resultado* con muchas goroutines reveló el problema.
- **Las pruebas en rojo primero dan confianza.** Para el #16 se verificó en las dos direcciones: la prueba falla con el código anterior (52–59 %) y pasa con la corrección (30 de 30 corridas).
- **Una prueba también puede estar equivocada.** La primera versión de la prueba del #16 calculaba el IVA distinto que la tienda. Se depuró imprimiendo una orden concreta, en lugar de ajustar la prueba a ciegas.
- **Los valores extremos importan.** 1e308, NaN y cuerpos de más de 1 MB no los envía un usuario normal, pero sí un cliente con errores o un atacante. Tres de los errores (#9, #10 y #11) aparecieron así.

## 5. Limitaciones de las pruebas

- Los datos viven en memoria: no se prueban la persistencia ni la recuperación tras un reinicio, porque el sistema no los tiene (es una limitación del MVP).
- Los pagos son simulados: no se prueba la integración con una pasarela real.
- La carga máxima probada es de 1000 clientes simultáneos en una sola máquina. No hay pruebas de rendimiento sostenido (horas) ni distribuidas.
- La prueba de la interfaz requiere Node.js y Google Chrome, por eso no forma parte de `go test`.
- Las pruebas de concurrencia muestran la presencia de errores, no su ausencia: una corrida sin fallas no garantiza que nunca falle. Por eso se repiten varias veces con `-race`.

# Sistema de Gestión de E-commerce en Go

Tienda en línea con **interfaz web, 15 servicios web REST en JSON, consola (CLI) y un simulador de compras concurrentes**. Está escrita en Go aplicando **Programación Orientada a Objetos** y **concurrencia**, y se verificó con pruebas unitarias, de integración, de aceptación y de concurrencia.

| | |
|---|---|
| **Universidad** | Universidad Internacional del Ecuador (UIDE) |
| **Carrera** | Ingeniería en Desarrollo de Software |
| **Asignatura** | Programación Orientada a Objetos, paralelo 1-SIN-3A |
| **Docente** | Héctor Guillermo Avalos Silva |
| **Integrante** | Steven Eduardo Vallejos Paz (trabajo individual) |
| **Fecha** | 15 de diciembre de 2026 |
| **Entrega** | Proyecto final integrador (unidades 1 a 4) |

## Objetivo del programa

**Objetivo general:** desarrollar un sistema de gestión de e-commerce en Go que integre los contenidos de las cuatro unidades de la asignatura. Debe ofrecer servicios web en JSON y una interfaz web para administrar el catálogo, el carrito, los pagos y las órdenes. También debe atender a muchos clientes al mismo tiempo sin vender más unidades de las que hay en stock.

**Objetivos específicos:**
- Modelar el dominio (productos, inventario, carrito, órdenes, pagos) con clases encapsuladas, constructores con validación, interfaces y polimorfismo.
- Exponer las funcionalidades como **al menos 8 servicios web** (se implementaron 15) con serialización JSON y códigos HTTP correctos.
- Aplicar **concurrencia** en la gestión de solicitudes: exclusión mutua, checkout atómico, procesamiento de eventos en segundo plano con goroutines y canales, y reportes en paralelo.
- Verificar el sistema con pruebas **unitarias, de integración y de aceptación**, y documentar los errores encontrados.

## Funcionalidades principales

- **Catálogo:** listar, filtrar por categoría y consultar productos.
- **Carrito:** agregar productos sin superar el stock (las cantidades se acumulan) y aplicar cupones de descuento (`desc10`, `desc20`, `bienvenida`). El IVA del 15 % se calcula con montos redondeados a centavos.
- **Checkout atómico:** reservar el stock → cobrar → confirmar, o liberar la reserva si el pago falla. Nunca se cobra a quien no recibe el producto.
- **Pagos polimórficos:** tarjeta de crédito o transferencia, a través de la interfaz `MetodoPago`.
- **Órdenes:** historial con comprobante. Cada orden guarda una copia de los precios, que no cambia aunque luego cambie el catálogo.
- **Administración:** crear, actualizar y eliminar productos, con validación (precio y stock dentro de rangos, todo o nada).
- **Reportes:** ingresos, ticket promedio e ingresos por método de pago y por categoría, calculados en paralelo.
- **Actividad en segundo plano:** bus de eventos que registra auditoría, alertas de stock bajo y correos simulados, sin hacer esperar al cliente.
- **Interfaz web** incluida en el mismo binario (tienda, órdenes, reportes, administración y una demo de concurrencia), adaptada a celulares.
- **Simulador de carga:** cientos de clientes compran a la vez el mismo producto para demostrar que nunca se vende de más.
- **CLI** por consola: la versión original del AA2, que sigue funcionando.

## Evolución del proyecto

| Entrega | Unidades | Resultado |
|---|---|---|
| AA1 (15/11/2026) | U1: sintaxis, funciones, paquetes | Planeación de un MVP por consola con enfoque funcional |
| AA2 (06/12/2026) | U2 y U3: structs, slices, maps, encapsulación, errores, interfaces | CLI con clases, getters/setters, `MetodoPago` y `Mostrable` |
| Final | U4: concurrencia, servicios web, JSON, testing | Servidor web concurrente, 15 servicios, interfaz web, simulador y más de 140 casos de prueba |

### Cómo se cubren las 4 unidades

| Unidad | Dónde se aplica |
|---|---|
| **U1** Programación con Go | Paquetes `cmd/*` e `internal/*`, funciones, condicionales, ciclos, menú `for` + `switch` de la CLI |
| **U2** Estructuras de datos y objetos | `map[string]*Producto` en el inventario, slices de ítems y órdenes, structs con métodos y constructores `NewX` |
| **U3** POO | Campos privados con getters/setters que validan, errores centinela (`errors.Is`, `%w`), interfaces `MetodoPago`, `Mostrable`, `Suscriptor` y `Publicador`, composición en `Tienda` |
| **U4** Concurrencia, web y testing | `sync.RWMutex`, goroutines, canales, `context`, `sync/atomic`, `net/http`, `encoding/json`, `testing`, `httptest` y el detector `-race` |

## Arquitectura

```
ecommerce-go/
├── cmd/
│   ├── server/        servidor web (interfaz + API) con apagado ordenado
│   ├── cli/           interfaz de consola
│   └── simulador/     simulador de compras concurrentes
├── internal/
│   ├── catalogo/      Producto, Inventario (RWMutex, lotes con orden de bloqueo)
│   ├── carrito/       ItemCarrito, Carrito, Cotizacion (cupones, IVA)
│   ├── ordenes/       MetodoPago, PagoTarjeta, PagoTransferencia, Orden, HistorialOrdenes, reporte concurrente
│   ├── tienda/        Tienda: compone inventario + carritos + historial; checkout atómico
│   ├── eventos/       Bus de eventos (canales y goroutines), Auditoria, NotificadorCorreo
│   ├── api/           los 15 servicios web: rutas, DTO JSON, errores → códigos HTTP, middleware
│   ├── aplicacion/    arma todas las piezas (tienda + bus + API + web)
│   └── simulador/     lógica del simulador de carga
├── web/               interfaz web (HTML, CSS, JavaScript) incluida con //go:embed
├── pruebas/
│   ├── aceptacion/    9 historias de usuario de punta a punta
│   └── interfaz/      prueba de la interfaz en Chrome sin ventana
└── docs/
    ├── PRUEBAS.md     informe de pruebas, resultados y errores encontrados
    └── diagramas/     diagrama de clases (PNG y .drawio editable)
```

**Capas:** la interfaz web y los clientes HTTP llaman a la **API** (`internal/api`). La API traduce JSON ↔ objetos y errores ↔ códigos HTTP. La **lógica de negocio** vive en `tienda`, `catalogo`, `carrito` y `ordenes`, que no saben nada de HTTP. Por eso la misma lógica la usan también la CLI y las pruebas.

### Diagrama de clases

Está dividido en dos vistas para que se pueda leer. El archivo editable está en [`docs/diagramas/diagrama-clases.drawio`](docs/diagramas/diagrama-clases.drawio) y se abre en [draw.io](https://app.diagrams.net).

**Vista 1. Dominio (POO):** encapsulación, composición e interfaces `MetodoPago` y `Mostrable`.

![Diagrama de clases: dominio](docs/diagramas/diagrama-clases-1-dominio.png)

**Vista 2. Concurrencia y web:** aplicación, API, bus de eventos y simulador.

![Diagrama de clases: concurrencia y web](docs/diagramas/diagrama-clases-2-concurrencia-web.png)

### Concurrencia

| Problema | Solución |
|---|---|
| Muchos clientes compran el último producto a la vez | Cada producto e inventario tiene un `sync.RWMutex`. El checkout reserva todo el carrito en una sola operación atómica |
| Dos pagos bloquean los mismos productos en orden cruzado (deadlock) | Los productos de un lote se bloquean siempre en el mismo orden (por id) |
| El pago falla después de reservar | Se libera la reserva: patrón reservar → cobrar → confirmar o liberar |
| Un precio cambia mientras alguien paga | `Carrito.Cotizar()` lee cada precio una sola vez y de esa lectura salen las líneas y el total |
| Auditoría, alertas y correos no deben hacer esperar al cliente | Bus de eventos: un canal con búfer y una goroutine por suscriptor. Publicar nunca se bloquea y, al apagar, se procesa lo pendiente |
| Reportes sobre muchas órdenes | Se dividen en tramos, cada uno en su goroutine (fan-out/fan-in), y se suman en centavos `int64` |
| Cada solicitud HTTP corre en su propia goroutine | Todo el estado compartido está protegido; se verifica con `go test -race` |

## Servicios web (API REST, JSON)

Base: `http://localhost:8080/api`. Todas las respuestas son JSON; los errores tienen la forma `{"error": "mensaje"}`.

| # | Método y ruta | Descripción | Respuestas |
|---|---|---|---|
| 1 | `GET /api/health` | Estado del servidor | 200 |
| 2 | `GET /api/productos?categoria=` | Catálogo, opcionalmente filtrado | 200 |
| 3 | `GET /api/productos/{id}` | Detalle de un producto | 200, 404 |
| 4 | `POST /api/productos` | Crear producto | 201 + `Location`, 400 |
| 5 | `PATCH /api/productos/{id}` | Actualizar precio y/o stock | 200, 400, 404 |
| 6 | `DELETE /api/productos/{id}` | Eliminar producto | 204, 404 |
| 7 | `GET /api/categorias` | Categorías con su número de productos | 200 |
| 8 | `POST /api/carritos` | Crear carrito | 201 |
| 9 | `GET /api/carritos/{id}` | Ver carrito con totales | 200, 404 |
| 10 | `POST /api/carritos/{id}/items` | Agregar producto | 200, 400, 404, 409 |
| 11 | `PUT /api/carritos/{id}/cupon` | Aplicar o quitar cupón | 200, 400, 404 |
| 12 | `POST /api/carritos/{id}/checkout` | Pagar y generar la orden | 201, 400, 402, 404, 409 |
| 13 | `GET /api/ordenes` · `GET /api/ordenes/{id}` | Historial y detalle de órdenes | 200, 404 |
| 14 | `GET /api/reportes/ingresos` | Reporte de ventas (cálculo concurrente) | 200 |
| 15 | `GET /api/eventos?limite=` | Actividad reciente del bus de eventos | 200, 400 |

Códigos de error: `400` datos inválidos, `402` pago rechazado, `404` no existe, `405` método no admitido (con encabezado `Allow`), `409` sin stock o producto no disponible, `500` error interno. Son 15 servicios en 16 rutas (el servicio 13 tiene dos: historial y detalle).

### Ejemplos (respuestas reales del servidor)

**Agregar al carrito y aplicar un cupón**

```bash
curl -X POST localhost:8080/api/carritos
curl -X POST localhost:8080/api/carritos/{id}/items -d '{"producto_id": "…", "cantidad": 1}'
curl -X PUT  localhost:8080/api/carritos/{id}/cupon -d '{"codigo": "desc10"}'
```
```json
{
  "id": "a987085b-4d9f-4aa3-bb2b-649a4fa6d23f",
  "items": [
    { "producto_id": "1269ccbd-…", "nombre": "Laptop Lenovo ThinkPad", "precio_unitario": 850, "cantidad": 1, "subtotal": 850 }
  ],
  "cupon": "desc10",
  "subtotal": 850,
  "descuento": 85,
  "iva": 114.75,
  "total": 879.75
}
```

**Checkout con tarjeta** (`"tipo": "transferencia"` usa `cuenta` y `saldo`)

```bash
curl -X POST localhost:8080/api/carritos/{id}/checkout \
     -d '{"tipo": "tarjeta", "numero": "4111111111111111", "cupo": 2000}'
```
```json
{
  "id": "2391016e-afdc-4ebb-835b-76c8e33e0349",
  "fecha": "2026-12-14T21:32:16.402869-05:00",
  "items": [ { "nombre": "Laptop Lenovo ThinkPad", "categoria": "Tecnología", "precio_unitario": 850, "cantidad": 1, "subtotal": 850 } ],
  "subtotal": 850, "descuento": 85, "iva": 114.75, "total": 879.75,
  "metodo_pago": "Tarjeta",
  "comprobante": "Pago con tarjeta terminada en 1111 aprobado por $879.75"
}
```

**Error de stock (409)**

```json
{ "error": "stock insuficiente para \"Laptop Lenovo ThinkPad\": disponible 9, solicitado 50" }
```

**Reporte de ingresos**

```json
{
  "total_ordenes": 1,
  "unidades_vendidas": 1,
  "ingresos_totales": 879.75,
  "ticket_promedio": 879.75,
  "ingresos_por_metodo_pago": { "Tarjeta": 879.75 },
  "ingresos_por_categoria": { "Tecnología": 850 }
}
```

Los ingresos por categoría suman los subtotales de las líneas, sin descuento ni IVA.

## Cómo ejecutar

Requisito: **Go 1.27** o superior (`go.mod` declara 1.27.4). La única dependencia externa es `github.com/google/uuid`, que se descarga sola.

```bash
git clone https://github.com/Eduardo-Vallejos03/ecommerce-go.git
cd ecommerce-go

go run ./cmd/server                 # interfaz en http://localhost:8080 y API en /api/...
go run ./cmd/server -addr :9000     # en otro puerto

go run ./cmd/cli                    # versión de consola
```

### Simulador de compras concurrentes

```bash
# Con el servidor corriendo en otra terminal:
go run ./cmd/simulador -clientes 300 -stock 20

# Sin servidor aparte (levanta uno interno):
go run ./cmd/simulador -local -clientes 1000 -stock 37
```

Opciones: `-url` (por defecto `http://localhost:8080`), `-clientes`, `-stock`, `-precio`, `-local`. El simulador termina con `✔ CORRECTO` si se vendieron exactamente las unidades disponibles. Si no, termina con `✘` y código de salida 1.

La misma demostración está en la pestaña **Concurrencia** de la interfaz web.

## Pruebas

```bash
go test ./...                       # unitarias, integración y aceptación
go test -race ./...                 # con el detector de carreras de datos
go test -v ./pruebas/aceptacion/    # historias de usuario paso a paso (Dado / Cuando / Entonces)
go test -coverpkg=./internal/... -coverprofile=cobertura.out ./... && go tool cover -func=cobertura.out
```

| Indicador | Resultado |
|---|---|
| Casos de prueba | **142 / 142** pasan (96 funciones de prueba) |
| Carreras de datos (`-race`) | **0** |
| Cobertura de la lógica (`internal/...`) | **96.0 %** |
| Prueba de la interfaz en Chrome | **42 / 42** |
| Simulador: 1000 clientes con stock 37 | exactamente 37 ventas ✔ |
| Errores encontrados y corregidos | **16** |

El detalle de las pruebas, los resultados y los 16 errores está en [`docs/PRUEBAS.md`](docs/PRUEBAS.md).

## Decisiones técnicas

- **Solo la librería estándar para la web (`net/http`).** Desde Go 1.22 el enrutador admite métodos y parámetros (`GET /api/productos/{id}`), así que un framework no aportaba lo suficiente para justificar otra dependencia.
- **Mutex para el estado y canales para el trabajo en segundo plano.** El inventario es estado compartido, y un `RWMutex` lo protege de forma directa. Los eventos son mensajes, y para eso los canales son la herramienta natural.
- **Interfaz web incluida en el binario (`//go:embed`).** Un solo ejecutable, sin Node ni otro servidor. La interfaz usa JavaScript sin frameworks y solo consume la API pública.
- **Montos redondeados a centavos** en cada paso, como en una factura. Los reportes suman en centavos enteros (`int64`) para no acumular errores de punto flotante.

## Limitaciones

- Los datos viven **en memoria**: se pierden al reiniciar el servidor (no hay base de datos).
- **Sin autenticación:** cualquiera puede usar los servicios de administración.
- Los **pagos son simulados** (no hay pasarela real) y los correos se escriben en el log.
- Los carritos abandonados no expiran.
- El dinero usa `float64` redondeado. Un sistema real usaría un tipo decimal o centavos enteros en todo el modelo.

## Dependencias

- Librería estándar de Go: `net/http`, `encoding/json`, `sync`, `sync/atomic`, `context`, `errors`, `embed`, `log`, `flag`, `testing`, `net/http/httptest`, entre otras.
- [`github.com/google/uuid`](https://github.com/google/uuid) v1.6.0: identificadores únicos (UUID v4) para productos, carritos y órdenes.
- Solo para la prueba de la interfaz (opcional): Node.js, `puppeteer-core` y Google Chrome.

## Entregables

- Informe final (PDF): *se enlaza al publicarlo*
- Video demostrativo: *se enlaza al publicarlo*
- Presentación: *se enlaza al publicarla*

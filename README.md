# Sistema de Gestión de E-commerce (CLI en Go)

Proyecto desarrollado bajo el paradigma de **Programación Orientada a Objetos (POO) idiomática en Go** (Aprendizaje Autónomo 2). Evoluciona la planeación funcional del AA1 hacia una arquitectura basada en **clases (structs con encapsulación), constructores, getters/setters con validación, interfaces y polimorfismo**, manteniendo la ejecución 100% en memoria por consola (CLI).

## Arquitectura POO

Go no tiene la palabra clave `class`, pero sus equivalentes orientados a objetos son:

| Concepto POO | Equivalente en Go usado en este proyecto |
|---|---|
| Clase | `struct` con campos **privados** (minúscula) |
| Encapsulación | Campos privados + **Getters/Setters** públicos que validan reglas de negocio |
| Constructor | Función `NewX(...)` que valida los datos iniciales y retorna `(*X, error)` |
| Método | Función con receptor `func (x *X) Metodo()` |
| Interfaz / Polimorfismo | `type I interface { ... }` implementada implícitamente por varios structs |
| Herencia (no existe en Go) | Se resuelve con **composición** e **interfaces** |

### Paquetes

- **`cmd/main.go`**: Orquestador del CLI. Contiene el ciclo principal (`for`) y el menú (`switch`), la interfaz `Mostrable` y la función polimórfica `mostrarDetalle`.
- **`internal/catalogo`**: `Producto` e `Inventario`. El inventario usa `map[string]*Producto` para búsquedas O(1) por UUID.
- **`internal/carrito`**: `ItemCarrito` y `Carrito`. Calcula subtotal, aplica cupones (`switch`) y el IVA (15%).
- **`internal/ordenes`**: `Orden`, `HistorialOrdenes` y la interfaz `MetodoPago` con sus implementaciones `PagoTarjeta` y `PagoTransferencia`.

### Diagrama de clases (Mermaid)

```mermaid
classDiagram
    class Producto {
        -string id
        -string nombre
        -string categoria
        -float64 precio
        -int stock
        +GetID() string
        +GetNombre() string
        +GetCategoria() string
        +GetPrecio() float64
        +GetStock() int
        +SetPrecio(float64) error
        +SetStock(int) error
        +Resumir() string
    }

    class Inventario {
        -map~string,Producto~ productos
        +AgregarProducto(Producto) error
        +BuscarPorID(string) (Producto, error)
        +ListarTodos() []Producto
        +FiltrarPorCategoria(string) []Producto
        +DescontarStock(string, int) error
    }

    class ItemCarrito {
        -Producto producto
        -int cantidad
        +GetProducto() Producto
        +GetCantidad() int
        +SetCantidad(int) error
        +Subtotal() float64
    }

    class Carrito {
        -[]ItemCarrito items
        -string cupon
        +AgregarItem(Producto, int) error
        +GetItems() []ItemCarrito
        +SetCupon(string) error
        +EstaVacio() bool
        +CalcularSubtotal() float64
        +CalcularDescuento(float64) float64
        +CalcularIVA(float64) float64
        +CalcularTotal() (float64, float64, float64, float64)
        +VaciarCarrito()
        +Resumir() string
    }

    class MetodoPago {
        <<interface>>
        +Nombre() string
        +ProcesarPago(float64) (string, error)
    }

    class PagoTarjeta {
        -string numero
        -float64 cupoDisponible
        +Nombre() string
        +ProcesarPago(float64) (string, error)
    }

    class PagoTransferencia {
        -string cuenta
        -float64 saldo
        +Nombre() string
        +ProcesarPago(float64) (string, error)
    }

    class Orden {
        -string id
        -time.Time fecha
        -[]ItemCarrito items
        -float64 subtotal
        -float64 descuento
        -float64 iva
        -float64 total
        -string metodoPago
        -string comprobante
        +GetID() string
        +GetTotal() float64
        +Resumir() string
    }

    class HistorialOrdenes {
        -[]Orden ordenes
        +RegistrarOrden(Orden) error
        +GetOrdenes() []Orden
        +CalcularIngresos() float64
    }

    class Mostrable {
        <<interface>>
        +Resumir() string
    }

    Inventario "1" o-- "many" Producto : map[string]*Producto
    Carrito "1" o-- "many" ItemCarrito : []*ItemCarrito
    ItemCarrito --> Producto : referencia
    HistorialOrdenes "1" o-- "many" Orden : []*Orden
    Orden ..> Carrito : se genera a partir de
    Orden --> MetodoPago : usa (polimorfismo)
    PagoTarjeta ..|> MetodoPago : implementa
    PagoTransferencia ..|> MetodoPago : implementa
    Producto ..|> Mostrable : implementa
    Carrito ..|> Mostrable : implementa
    Orden ..|> Mostrable : implementa
```

## Conceptos aplicados por paquete

### `internal/catalogo`
- **`Producto`**: campos privados `id, nombre, categoria, precio, stock`. Constructor `NewProducto` valida nombre/categoría no vacíos, `precio > 0` y `stock >= 0`, y genera el `id` con `uuid.NewString()` (UUID v4).
- **`Inventario`**: encapsula un `map[string]*Producto` (Unidad 2.1) para búsqueda directa por UUID (`BuscarPorID`) y actualización de stock (`DescontarStock`), que valida stock suficiente antes de descontar.
- **`FiltrarPorCategoria`**: recorre el inventario con `for` y arma un nuevo `slice` (Unidad 1.3 + 2.1).

### `internal/carrito`
- **`ItemCarrito`**: línea del carrito (producto + cantidad). `NewItemCarrito` valida cantidad positiva y stock suficiente.
- **`Carrito`**: slice de ítems (`[]*ItemCarrito`) + cupón. `SetCupon` usa `switch` para validar los códigos permitidos (`desc10`, `desc20`, `bienvenida`). `CalcularTotal` compone subtotal, descuento y el **IVA del 15%**.

### `internal/ordenes`
- **`MetodoPago`** (interfaz): contrato `Nombre() string` y `ProcesarPago(monto float64) (string, error)`.
- **`PagoTarjeta`** y **`PagoTransferencia`**: dos implementaciones distintas de `MetodoPago` (polimorfismo). La primera valida cupo disponible; la segunda, saldo en cuenta.
- **`NewOrden(c *carrito.Carrito, pago MetodoPago)`**: recibe la interfaz `MetodoPago` como parámetro — el mismo código de checkout funciona sin cambios sin importar qué struct concreto se le pase.
- **`HistorialOrdenes`**: slice de `*Orden` + `CalcularIngresos()` que suma los totales históricos.

### `cmd/main.go`
- **`Mostrable`**: interfaz `Resumir() string` implementada por `Producto`, `Carrito` y `Orden` (cada uno en su propio paquete, sin necesidad de importar `main`, gracias a la implementación implícita de interfaces en Go). `mostrarDetalle(m Mostrable)` imprime cualquiera de los tres de forma polimórfica.
- Menú CLI (`for` + `switch`) con manejo defensivo de errores (`strconv.Atoi`/`ParseFloat` nunca provocan `panic`; toda entrada inválida se reintenta o se reporta como error de negocio).

## Dependencias

- Librería estándar de Go: `fmt`, `strings`, `strconv`, `bufio`, `os`, `time`, `errors`, `slices`.
- `github.com/google/uuid`: generación de identificadores únicos (UUID v4) para productos y órdenes, sin contadores globales mutables.

## Cómo ejecutar

Requiere Go 1.23 o superior.

```bash
go mod tidy    # descarga github.com/google/uuid (solo la primera vez)
go run ./cmd/cli      # interfaz de consola
go run ./cmd/server   # servidor web: interfaz en http://localhost:8080 y API REST en /api/...
```

### Menú disponible

1. Listar catálogo completo
2. Filtrar productos por categoría
3. Agregar producto al carrito
4. Ver carrito y aplicar cupón de descuento (`desc10`, `desc20`, `bienvenida`)
5. Finalizar compra (checkout) eligiendo método de pago: Tarjeta o Transferencia
6. Ver historial de órdenes e ingresos totales
7. Administrar producto (precio/stock) — útil para probar las validaciones de los Setters
0. Salir

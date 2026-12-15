// Cliente web de la Tienda Go. Toda la información se obtiene y se modifica
// llamando a los servicios web REST del servidor (/api/...) con fetch y JSON.
"use strict";

// ====================================================================
// Íconos (trazos SVG propios, sin dependencias externas)
// ====================================================================

const ICONOS = {
  bolsa: '<path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z"/><path d="M3 6h18"/><path d="M16 10a4 4 0 0 1-8 0"/>',
  carrito: '<circle cx="8" cy="21" r="1"/><circle cx="19" cy="21" r="1"/><path d="M2.05 2.05h2l2.66 12.42a2 2 0 0 0 2 1.58h9.78a2 2 0 0 0 1.95-1.57l1.65-7.43H5.12"/>',
  buscar: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  laptop: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M2 20h20"/>',
  camiseta: '<path d="M20.38 3.46 16 2a4 4 0 0 1-8 0L3.62 3.46a2 2 0 0 0-1.34 2.23l.58 3.47a1 1 0 0 0 .99.84H6v10c0 1.1.9 2 2 2h8a2 2 0 0 0 2-2V10h2.15a1 1 0 0 0 .99-.84l.58-3.47a2 2 0 0 0-1.34-2.23z"/>',
  cafe: '<path d="M17 8h1a4 4 0 1 1 0 8h-1"/><path d="M3 8h14v9a4 4 0 0 1-4 4H7a4 4 0 0 1-4-4Z"/><path d="M6 2v2"/><path d="M10 2v2"/><path d="M14 2v2"/>',
  etiqueta: '<path d="M12.59 2.59A2 2 0 0 0 11.17 2H4a2 2 0 0 0-2 2v7.17a2 2 0 0 0 .59 1.42l8.7 8.7a2.43 2.43 0 0 0 3.42 0l6.58-6.58a2.43 2.43 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r="1"/>',
  caja: '<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>',
  tarjeta: '<rect width="20" height="14" x="2" y="5" rx="2"/><path d="M2 10h20"/>',
  banco: '<path d="M3 22h18"/><path d="M6 18v-7"/><path d="M10 18v-7"/><path d="M14 18v-7"/><path d="M18 18v-7"/><path d="M12 2 20 7H4z"/>',
  candado: '<rect width="18" height="11" x="3" y="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
  verificado: '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
  alerta: '<circle cx="12" cy="12" r="10"/><path d="M12 8v4"/><path d="M12 16h.01"/>',
  tendencia: '<path d="m22 7-8.5 8.5-5-5L2 17"/><path d="M16 7h6v6"/>',
  recibo: '<path d="M4 2v20l2-1 2 1 2-1 2 1 2-1 2 1 2-1 2 1V2l-2 1-2-1-2 1-2-1-2 1-2-1-2 1Z"/><path d="M8 7h8"/><path d="M8 11h8"/><path d="M8 15h5"/>',
  rayo: '<path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z"/>',
  mas: '<path d="M5 12h14"/><path d="M12 5v14"/>',
  menos: '<path d="M5 12h14"/>',
  guardar: '<path d="M20 6 9 17l-5-5"/>',
  papelera: '<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>',
};

/** Crea un ícono SVG a partir del catálogo ICONOS (contenido fijo y confiable). */
function icono(nombre) {
  const plantilla = document.createElement("template");
  plantilla.innerHTML = `<svg class="icono" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONOS[nombre] || ICONOS.caja}</svg>`;
  return plantilla.content.firstElementChild;
}

// Reemplaza los marcadores <span data-icono="..."> del HTML por su SVG.
document.querySelectorAll("[data-icono]").forEach((marcador) => marcador.replaceWith(icono(marcador.dataset.icono)));

// Cada categoría tiene un ícono y un tono de color propios.
const ESTILO_CATEGORIA = {
  "tecnología": { icono: "laptop", tono: "indigo" },
  ropa: { icono: "camiseta", tono: "rosa" },
  alimentos: { icono: "cafe", tono: "ambar" },
  ofertas: { icono: "etiqueta", tono: "verde" },
};
const estiloCategoria = (nombre) => ESTILO_CATEGORIA[(nombre || "").toLowerCase()] || { icono: "caja", tono: "pizarra" };

// ====================================================================
// Utilidades
// ====================================================================

/**
 * Llama a un servicio web y retorna {estado, datos} sin lanzar errores por
 * códigos HTTP 4xx/5xx (se usa en la demo de concurrencia para contarlos).
 */
async function apiCrudo(metodo, ruta, cuerpo) {
  const opciones = { method: metodo, headers: {} };
  if (cuerpo !== undefined) {
    opciones.headers["Content-Type"] = "application/json";
    opciones.body = JSON.stringify(cuerpo); // serialización a JSON
  }
  const respuesta = await fetch(ruta, opciones);
  let datos = null;
  if (respuesta.status !== 204) {
    const texto = await respuesta.text();
    try {
      datos = texto ? JSON.parse(texto) : null; // deserialización desde JSON
    } catch {
      datos = { error: texto };
    }
  }
  return { estado: respuesta.status, datos };
}

/** Llama a un servicio web y lanza un Error (con .estado) si la respuesta no es 2xx. */
async function api(metodo, ruta, cuerpo) {
  const { estado, datos } = await apiCrudo(metodo, ruta, cuerpo);
  if (estado < 200 || estado >= 300) {
    const error = new Error((datos && datos.error) || `Error HTTP ${estado}`);
    error.estado = estado;
    throw error;
  }
  return datos;
}

/**
 * Crea un elemento del DOM. Los textos se asignan como nodos de texto (nunca
 * con innerHTML), así un nombre de producto como "<script>" se muestra como
 * texto y no se ejecuta (protección contra XSS).
 */
function h(etiqueta, atributos = {}, ...hijos) {
  const elemento = document.createElement(etiqueta);
  for (const [clave, valor] of Object.entries(atributos)) {
    if (valor === undefined || valor === null || valor === false) continue;
    if (clave === "clase") elemento.className = valor;
    else if (clave.startsWith("on")) elemento.addEventListener(clave.slice(2), valor);
    else if (clave in elemento && clave !== "list" && clave !== "style") elemento[clave] = valor;
    else elemento.setAttribute(clave, valor);
  }
  for (const hijo of hijos.flat()) {
    if (hijo === null || hijo === undefined || hijo === false) continue;
    elemento.append(hijo instanceof Node ? hijo : document.createTextNode(String(hijo)));
  }
  return elemento;
}

const $ = (selector) => document.querySelector(selector);
const formatoMoneda = new Intl.NumberFormat("es-EC", { style: "currency", currency: "USD" });
const dinero = (valor) => formatoMoneda.format(valor || 0);
const fecha = (iso) => new Date(iso).toLocaleString("es-EC", { dateStyle: "medium", timeStyle: "short" });
const corto = (id) => (id || "").slice(0, 8).toUpperCase();
const plural = (n, singular, pluralTexto) => `${n} ${n === 1 ? singular : pluralTexto}`;

/** Muestra un aviso temporal. Los errores incluyen el código HTTP recibido. */
function avisar(mensaje, error) {
  const titulo = error ? `Error ${error.estado || ""}`.trim() : "Listo";
  const aviso = h("div", { clase: "aviso" + (error ? " error" : ""), role: error ? "alert" : "status" },
    icono(error ? "alerta" : "verificado"),
    h("div", {}, h("strong", {}, titulo), mensaje));
  $("#avisos").append(aviso);
  setTimeout(() => aviso.remove(), error ? 6000 : 3000);
}

/** Ejecuta una acción asíncrona mostrando el mensaje de error de la API si falla. */
async function intentar(accion) {
  try {
    return await accion();
  } catch (error) {
    avisar(error.message, error);
  }
}

/** Como intentar, pero muestra un indicador de carga en el botón mientras dura la acción. */
async function conCarga(boton, accion) {
  boton.disabled = true;
  boton.classList.add("cargando");
  try {
    return await intentar(accion);
  } finally {
    boton.disabled = false;
    boton.classList.remove("cargando");
  }
}

/** Bloque de "estado vacío" con ícono, título y descripción. */
const vacio = (nombreIcono, titulo, descripcion) =>
  h("div", { clase: "vacio" }, icono(nombreIcono), h("strong", {}, titulo), descripcion ? h("p", {}, descripcion) : null);

const pastillaPago = (metodo) =>
  h("span", { clase: "pastilla-pago" }, icono(metodo === "Transferencia" ? "banco" : "tarjeta"), metodo);

// ====================================================================
// Estado de la interfaz
// ====================================================================

const estado = {
  carritoId: localStorage.getItem("carritoId"),
  carrito: null,
  categoria: "",
  busqueda: "",
  productos: [],
};

// ====================================================================
// Navegación por pestañas
// ====================================================================

const cargadoresVista = {
  tienda: () => Promise.all([cargarCategorias(), cargarProductos(), cargarCarrito()]),
  ordenes: cargarOrdenes,
  reportes: cargarReporte,
  admin: cargarInventario,
  concurrencia: async () => {},
};

function mostrarVista(nombre) {
  if (!(nombre in cargadoresVista)) nombre = "tienda";
  // La pestaña activa queda en la URL (#ordenes, #reportes...) para poder
  // enlazarla directamente o recargar la página sin perderla.
  history.replaceState(null, "", `#${nombre}`);
  document.querySelectorAll(".pestanas button").forEach((b) => b.classList.toggle("activa", b.dataset.vista === nombre));
  document.querySelectorAll(".vista").forEach((v) => v.classList.toggle("activa", v.id === `vista-${nombre}`));
  return intentar(cargadoresVista[nombre]);
}

document.querySelectorAll(".pestanas button").forEach((boton) => {
  boton.addEventListener("click", () => mostrarVista(boton.dataset.vista));
});

// Si el usuario cambia el #fragmento de la URL a mano (o usa un enlace), se
// muestra esa pestaña. replaceState (usado en mostrarVista) no dispara este
// evento, así que no hay recargas dobles.
window.addEventListener("hashchange", () => mostrarVista(location.hash.slice(1)));

// El botón del carrito del encabezado lleva a la tienda y enfoca el panel.
$("#boton-carrito").addEventListener("click", async () => {
  await mostrarVista("tienda");
  $("#panel-carrito").scrollIntoView({ behavior: "smooth", block: "start" });
});

// ====================================================================
// Estado del servicio — GET /api/health
// ====================================================================

async function cargarSalud() {
  const indicador = $("#estado-servicio");
  try {
    const salud = await api("GET", "/api/health");
    indicador.className = "estado ok";
    indicador.textContent = `En línea · ${plural(salud.productos, "producto", "productos")}`;
    const conteo = $("#ordenes-conteo");
    conteo.textContent = salud.ordenes_emitidas;
    conteo.hidden = salud.ordenes_emitidas === 0;
  } catch {
    indicador.className = "estado caido";
    indicador.textContent = "Servidor no disponible";
  }
}

// ====================================================================
// Catálogo — GET /api/categorias, GET /api/productos
// ====================================================================

async function cargarCategorias() {
  const categorias = await api("GET", "/api/categorias");
  const total = categorias.reduce((suma, c) => suma + c.productos, 0);
  const chip = (nombre, etiqueta, cantidad) =>
    h("button", {
      type: "button",
      clase: "chip" + (estado.categoria === nombre ? " activa" : ""),
      "aria-pressed": String(estado.categoria === nombre),
      onclick: () => { estado.categoria = nombre; intentar(() => Promise.all([cargarCategorias(), cargarProductos()])); },
    }, etiqueta, h("span", { clase: "chip-conteo" }, cantidad));

  $("#filtros").replaceChildren(
    chip("", "Todas", total),
    ...categorias.map((c) => chip(c.nombre, c.nombre, c.productos)),
  );
  $("#lista-categorias").replaceChildren(...categorias.map((c) => h("option", { value: c.nombre })));
}

async function cargarProductos() {
  const ruta = estado.categoria ? `/api/productos?categoria=${encodeURIComponent(estado.categoria)}` : "/api/productos";
  estado.productos = await api("GET", ruta);
  renderProductos();
}

/** Dibuja la grilla aplicando la búsqueda por nombre (filtro local, sin pedir de nuevo al servidor). */
function renderProductos() {
  const termino = estado.busqueda.trim().toLowerCase();
  const visibles = termino
    ? estado.productos.filter((p) => p.nombre.toLowerCase().includes(termino))
    : estado.productos;

  $("#conteo-productos").textContent = plural(visibles.length, "producto disponible", "productos disponibles")
    + (estado.categoria ? ` en ${estado.categoria}` : "");

  const grilla = $("#grilla-productos");
  if (visibles.length === 0) {
    grilla.replaceChildren(vacio("buscar", "No encontramos productos", "Prueba con otra búsqueda o categoría."));
    return;
  }
  grilla.replaceChildren(...visibles.map(tarjetaProducto));
}

$("#busqueda").addEventListener("input", (evento) => {
  estado.busqueda = evento.target.value;
  renderProductos();
});

/** Selector de cantidad con botones − / + (limitado entre 1 y el stock disponible). */
function selectorCantidad(maximo) {
  const entrada = h("input", { type: "number", min: 1, max: Math.max(1, maximo), value: 1, inputmode: "numeric", "aria-label": "Cantidad" });
  const ajustar = (delta) => {
    const valor = (Number(entrada.value) || 1) + delta;
    entrada.value = Math.min(Math.max(1, valor), Math.max(1, maximo));
  };
  const deshabilitado = maximo === 0;
  return {
    elemento: h("div", { clase: "selector-cantidad" },
      h("button", { type: "button", "aria-label": "Disminuir", disabled: deshabilitado, onclick: () => ajustar(-1) }, icono("menos")),
      entrada,
      h("button", { type: "button", "aria-label": "Aumentar", disabled: deshabilitado, onclick: () => ajustar(1) }, icono("mas")),
    ),
    valor: () => Number(entrada.value),
  };
}

function tarjetaProducto(p) {
  const estilo = estiloCategoria(p.categoria);
  const agotado = p.stock === 0;
  const insignia = agotado
    ? h("span", { clase: "insignia agotado" }, "Agotado")
    : h("span", { clase: "insignia " + (p.stock <= 5 ? "poco" : "disponible") }, p.stock <= 5 ? `¡Quedan ${p.stock}!` : `${p.stock} en stock`);
  const cantidad = selectorCantidad(p.stock);

  const botonAgregar = h("button", {
    type: "button", clase: "boton primario agregar", disabled: agotado,
    onclick: (e) => conCarga(e.currentTarget, () => agregarAlCarrito(p, cantidad.valor())),
  }, agotado ? "Sin stock" : "Agregar");

  return h("article", { clase: `producto tono-${estilo.tono}` + (agotado ? " agotado" : "") },
    h("div", { clase: "producto-imagen" }, icono(estilo.icono)),
    h("div", { clase: "producto-cuerpo" },
      h("span", { clase: "categoria" }, p.categoria),
      h("h3", { clase: "nombre" }, p.nombre),
      h("div", { clase: "fila-precio" }, h("span", { clase: "precio" }, dinero(p.precio)), insignia),
      h("div", { clase: "acciones" }, cantidad.elemento, botonAgregar),
    ),
  );
}

// ====================================================================
// Carrito — POST /api/carritos, GET /api/carritos/{id},
//           POST /api/carritos/{id}/items, PUT /api/carritos/{id}/cupon
// ====================================================================

/** Obtiene el carrito guardado; si no existe (p. ej. el servidor se reinició) crea uno nuevo. */
async function obtenerOCrearCarrito() {
  if (estado.carritoId) {
    const { estado: codigo, datos } = await apiCrudo("GET", `/api/carritos/${estado.carritoId}`);
    if (codigo === 200) return datos;
  }
  const nuevo = await api("POST", "/api/carritos");
  estado.carritoId = nuevo.id;
  localStorage.setItem("carritoId", nuevo.id);
  return nuevo;
}

async function cargarCarrito() {
  renderCarrito(await obtenerOCrearCarrito());
}

async function agregarAlCarrito(producto, cantidad) {
  await obtenerOCrearCarrito();
  const carrito = await api("POST", `/api/carritos/${estado.carritoId}/items`, { producto_id: producto.id, cantidad });
  renderCarrito(carrito);
  avisar(`${producto.nombre} × ${cantidad} agregado al carrito.`);
}

function renderCarrito(c) {
  estado.carrito = c;
  const unidades = c.items.reduce((suma, i) => suma + i.cantidad, 0);

  // Resumen en el encabezado
  const burbuja = $("#carrito-conteo");
  burbuja.textContent = unidades;
  burbuja.classList.toggle("vacia", unidades === 0);
  $("#carrito-total-encabezado").textContent = dinero(c.total);

  const contenedor = $("#carrito-items");
  if (c.items.length === 0) {
    contenedor.replaceChildren(vacio("carrito", "Tu carrito está vacío", "Agrega productos desde el catálogo."));
  } else {
    contenedor.replaceChildren(...c.items.map((i) =>
      h("div", { clase: "item-carrito" },
        h("div", { clase: "item-info" },
          h("div", { clase: "item-nombre" }, `${i.nombre} × ${i.cantidad}`),
          h("div", { clase: "item-detalle" }, `${dinero(i.precio_unitario)} c/u`),
        ),
        h("span", { clase: "item-subtotal" }, dinero(i.subtotal)),
      )));
  }
  $("#carrito-totales").replaceChildren(
    h("dt", {}, "Subtotal"), h("dd", {}, dinero(c.subtotal)),
    h("dt", {}, c.cupon ? `Descuento (${c.cupon})` : "Descuento"), h("dd", { clase: c.descuento ? "descuento" : "" }, "−" + dinero(c.descuento)),
    h("dt", {}, "IVA 15 %"), h("dd", {}, dinero(c.iva)),
    h("dt", { clase: "total" }, "Total"), h("dd", { clase: "total" }, dinero(c.total)),
  );
  $("#cupon").value = c.cupon || "";
  $("#carrito-id").textContent = `#${corto(c.id)}`;
  actualizarBotonPagar();
}

function actualizarBotonPagar() {
  const boton = $("#boton-pagar");
  const vacioCarrito = !estado.carrito || estado.carrito.items.length === 0;
  boton.disabled = vacioCarrito;
  boton.textContent = vacioCarrito ? "Pagar" : `Pagar ${dinero(estado.carrito.total)}`;
}

async function aplicarCupon(codigo) {
  await obtenerOCrearCarrito();
  const carrito = await api("PUT", `/api/carritos/${estado.carritoId}/cupon`, { codigo });
  renderCarrito(carrito);
  avisar(carrito.cupon ? `Cupón ${carrito.cupon} aplicado.` : "Cupón retirado.");
}

$("#form-cupon").addEventListener("submit", (evento) => {
  evento.preventDefault();
  conCarga(evento.target.querySelector("button[type=submit]"), () => aplicarCupon($("#cupon").value));
});
document.querySelectorAll(".sugerencia").forEach((boton) => {
  boton.addEventListener("click", () => intentar(() => aplicarCupon(boton.dataset.cupon)));
});

// ====================================================================
// Checkout — POST /api/carritos/{id}/checkout
// El campo "tipo" decide qué implementación de la interfaz MetodoPago
// construye el servidor (polimorfismo).
// ====================================================================

const formCheckout = $("#form-checkout");
formCheckout.querySelectorAll('input[name="tipo"]').forEach((radio) => {
  radio.addEventListener("change", () => {
    const tarjeta = formCheckout.tipo.value === "tarjeta";
    $("#campos-tarjeta").hidden = !tarjeta;
    $("#campos-transferencia").hidden = tarjeta;
  });
});

formCheckout.addEventListener("submit", async (evento) => {
  evento.preventDefault();
  const f = formCheckout;
  const cuerpo = f.tipo.value === "tarjeta"
    ? { tipo: "tarjeta", numero: f.numero.value, cupo: Number(f.cupo.value) }
    : { tipo: "transferencia", cuenta: f.cuenta.value, saldo: Number(f.saldo.value) };

  await conCarga($("#boton-pagar"), async () => {
    await obtenerOCrearCarrito();
    const orden = await api("POST", `/api/carritos/${estado.carritoId}/checkout`, cuerpo);
    mostrarRecibo(orden);
    await Promise.all([cargarCarrito(), cargarProductos(), cargarCategorias(), cargarSalud()]);
  });
  actualizarBotonPagar();
});

/** Tabla de líneas y totales de una orden (se usa en el recibo y en el detalle). */
function detalleFactura(o) {
  return [
    h("table", {},
      h("thead", {}, h("tr", {}, h("th", {}, "Producto"), h("th", { clase: "num" }, "Cant."), h("th", { clase: "num" }, "Precio"), h("th", { clase: "num" }, "Subtotal"))),
      h("tbody", {}, o.items.map((l) => h("tr", {},
        h("td", {}, l.nombre), h("td", { clase: "num" }, l.cantidad),
        h("td", { clase: "num" }, dinero(l.precio_unitario)), h("td", { clase: "num" }, dinero(l.subtotal)),
      ))),
    ),
    h("dl", { clase: "totales" },
      h("dt", {}, "Subtotal"), h("dd", {}, dinero(o.subtotal)),
      h("dt", {}, "Descuento"), h("dd", { clase: o.descuento ? "descuento" : "" }, "−" + dinero(o.descuento)),
      h("dt", {}, "IVA 15 %"), h("dd", {}, dinero(o.iva)),
      h("dt", { clase: "total" }, "Total"), h("dd", { clase: "total" }, dinero(o.total)),
    ),
    h("div", { clase: "comprobante" }, icono("verificado"), h("span", {}, o.comprobante)),
  ];
}

/** Muestra el recibo de la compra en un cuadro de diálogo modal. */
function mostrarRecibo(orden) {
  const dialogo = $("#dialogo-recibo");
  $("#recibo-contenido").replaceChildren(
    h("div", { clase: "recibo" },
      h("div", { clase: "recibo-exito" },
        icono("verificado"),
        h("h2", { id: "recibo-titulo" }, "¡Compra confirmada!"),
        h("p", { clase: "tenue" }, `Orden #${corto(orden.id)} · ${fecha(orden.fecha)}`),
      ),
      ...detalleFactura(orden),
      h("div", { clase: "recibo-acciones" },
        h("button", { type: "button", clase: "boton secundario", onclick: () => { dialogo.close(); mostrarVista("ordenes"); } }, "Ver mis órdenes"),
        h("button", { type: "button", clase: "boton primario", onclick: () => dialogo.close() }, "Seguir comprando"),
      ),
    ),
  );
  dialogo.showModal();
}

// ====================================================================
// Órdenes — GET /api/ordenes, GET /api/ordenes/{id}
// ====================================================================

async function cargarOrdenes() {
  const ordenes = await api("GET", "/api/ordenes");
  const contenedor = $("#lista-ordenes");
  $("#detalle-orden").replaceChildren(vacio("recibo", "Ninguna orden seleccionada", "Elige una orden del historial para ver su detalle."));
  if (ordenes.length === 0) {
    contenedor.replaceChildren(vacio("recibo", "Aún no hay órdenes", "Haz una compra en la pestaña Tienda."));
    return;
  }
  const filas = ordenes.slice().reverse().map((o) =>
    h("tr", { clase: "seleccionable", tabIndex: 0, onclick: (e) => verOrden(o.id, e.currentTarget), onkeydown: (e) => { if (e.key === "Enter") verOrden(o.id, e.currentTarget); } },
      h("td", { clase: "mono" }, `#${corto(o.id)}`),
      h("td", {}, fecha(o.fecha)),
      h("td", {}, pastillaPago(o.metodo_pago)),
      h("td", { clase: "num" }, h("strong", {}, dinero(o.total))),
    ));
  contenedor.replaceChildren(h("div", { clase: "tabla-desplazable" }, h("table", {},
    h("thead", {}, h("tr", {}, h("th", {}, "Orden"), h("th", {}, "Fecha"), h("th", {}, "Pago"), h("th", { clase: "num" }, "Total"))),
    h("tbody", {}, filas),
  )));
}

function verOrden(id, fila) {
  document.querySelectorAll("#lista-ordenes tr").forEach((tr) => tr.classList.remove("seleccionada"));
  fila.classList.add("seleccionada");
  intentar(async () => {
    const o = await api("GET", `/api/ordenes/${id}`);
    $("#detalle-orden").replaceChildren(
      h("div", { clase: "factura-cabecera" },
        h("div", {}, h("div", { clase: "etiqueta" }, "Orden"), h("div", { clase: "valor mono" }, o.id), h("div", { clase: "tenue pequeno" }, fecha(o.fecha))),
        pastillaPago(o.metodo_pago),
      ),
      ...detalleFactura(o),
    );
  });
}

// ====================================================================
// Reportes — GET /api/reportes/ingresos, GET /api/eventos
// (+ alertas de stock con GET /api/productos)
// ====================================================================

async function cargarReporte() {
  const [r, productos, actividad] = await Promise.all([
    api("GET", "/api/reportes/ingresos"), api("GET", "/api/productos"), api("GET", "/api/eventos?limite=8"),
  ]);

  const indicador = (nombreIcono, tono, etiqueta, valor) =>
    h("div", { clase: `panel indicador tono-${tono}` },
      h("span", { clase: "indicador-icono" }, icono(nombreIcono)),
      h("div", {}, h("div", { clase: "etiqueta" }, etiqueta), h("div", { clase: "valor" }, valor)));

  const barras = (titulo, datos, tonoPorClave) => {
    const entradas = Object.entries(datos).sort((a, b) => b[1] - a[1]);
    const total = entradas.reduce((suma, [, v]) => suma + v, 0);
    return h("div", { clase: "panel" },
      h("h2", {}, titulo),
      entradas.length === 0
        ? vacio("tendencia", "Sin ventas todavía")
        : entradas.map(([nombre, valor]) => {
          const porcentaje = total ? Math.round((valor / total) * 100) : 0;
          return h("div", { clase: `barra-dato tono-${tonoPorClave(nombre)}` },
            h("div", { clase: "barra-dato-fila" },
              h("span", {}, nombre),
              h("span", { clase: "monto" }, dinero(valor), h("span", { clase: "porcentaje" }, `${porcentaje} %`)),
            ),
            h("div", { clase: "pista" }, h("div", { clase: "relleno", style: `width:${porcentaje}%` })),
          );
        }),
    );
  };

  const stockBajo = productos.filter((p) => p.stock <= 5).sort((a, b) => a.stock - b.stock);
  const alertas = h("div", { clase: "panel" },
    h("h2", {}, "Alertas de inventario"),
    stockBajo.length === 0
      ? vacio("verificado", "Sin alertas", "Todos los productos tienen más de 5 unidades.")
      : stockBajo.map((p) => h("div", { clase: "alerta-stock" },
        h("span", {}, p.nombre),
        h("span", { clase: "insignia " + (p.stock === 0 ? "agotado" : "poco") }, p.stock === 0 ? "Agotado" : `Quedan ${p.stock}`),
      )),
  );

  // Eventos que el servidor procesó en segundo plano (bus de eventos con
  // canales y goroutines): órdenes confirmadas, pagos rechazados y stock bajo.
  const ESTILO_EVENTO = {
    orden_confirmada: { icono: "verificado", tono: "verde" },
    pago_rechazado: { icono: "alerta", tono: "rosa" },
    stock_bajo: { icono: "caja", tono: "ambar" },
  };
  const panelActividad = h("div", { clase: "panel" },
    h("h2", {}, "Actividad reciente", h("span", { clase: "tenue pequeno titulo-nota" }, `${actividad.total_procesados} eventos procesados`)),
    actividad.recientes.length === 0
      ? vacio("rayo", "Sin actividad", "Los eventos aparecen aquí al confirmar compras.")
      : actividad.recientes.map((e) => {
        const estilo = ESTILO_EVENTO[e.tipo] || { icono: "rayo", tono: "pizarra" };
        return h("div", { clase: `evento tono-${estilo.tono}` },
          h("span", { clase: "evento-icono" }, icono(estilo.icono)),
          h("span", { clase: "evento-detalle" }, e.detalle),
          h("span", { clase: "tenue pequeno" }, new Date(e.fecha).toLocaleTimeString("es-EC")));
      }),
  );

  $("#reporte").replaceChildren(
    h("div", { clase: "indicadores" },
      indicador("tendencia", "verde", "Ingresos totales", dinero(r.ingresos_totales)),
      indicador("recibo", "indigo", "Órdenes", r.total_ordenes),
      indicador("caja", "ambar", "Unidades vendidas", r.unidades_vendidas),
      indicador("etiqueta", "rosa", "Ticket promedio", dinero(r.ticket_promedio)),
    ),
    h("div", { clase: "dos-columnas" },
      barras("Ingresos por método de pago (con IVA)", r.ingresos_por_metodo_pago, (m) => (m === "Transferencia" ? "cielo" : "verde")),
      barras("Ventas por categoría (sin IVA ni descuentos)", r.ingresos_por_categoria, (c) => estiloCategoria(c).tono),
    ),
    h("div", { clase: "dos-columnas" }, panelActividad, alertas),
  );
}

// ====================================================================
// Administración — POST, PATCH y DELETE /api/productos
// ====================================================================

$("#form-producto").addEventListener("submit", (evento) => {
  evento.preventDefault();
  const f = evento.target;
  conCarga(f.querySelector("button[type=submit]"), async () => {
    const producto = await api("POST", "/api/productos", {
      nombre: f.nombre.value,
      categoria: f.categoria.value,
      precio: Number(f.precio.value),
      stock: Number(f.stock.value),
    });
    f.reset();
    avisar(`Producto "${producto.nombre}" creado.`);
    await Promise.all([cargarInventario(), cargarSalud()]);
  });
});

async function cargarInventario() {
  const [productos] = await Promise.all([api("GET", "/api/productos"), cargarCategorias()]);
  const filas = productos.map((p) => {
    const estilo = estiloCategoria(p.categoria);
    const precio = h("input", { type: "number", step: "0.01", value: p.precio, "aria-label": `Precio de ${p.nombre}` });
    const stock = h("input", { type: "number", step: "1", value: p.stock, "aria-label": `Stock de ${p.nombre}` });
    return h("tr", {},
      h("td", {}, p.nombre),
      h("td", {}, h("span", { clase: `insignia insignia-categoria tono-${estilo.tono}` }, p.categoria)),
      h("td", {}, precio),
      h("td", {}, stock),
      h("td", { clase: "acciones-tabla" },
        h("button", {
          type: "button", clase: "boton secundario", title: "Guardar cambios",
          onclick: (e) => conCarga(e.currentTarget, async () => {
            await api("PATCH", `/api/productos/${p.id}`, { precio: Number(precio.value), stock: Number(stock.value) });
            avisar(`"${p.nombre}" actualizado.`);
            await cargarInventario();
          }),
        }, icono("guardar"), "Guardar"), " ",
        h("button", {
          type: "button", clase: "boton peligro", title: "Eliminar producto",
          onclick: (e) => {
            if (!confirm(`¿Eliminar "${p.nombre}" del inventario?`)) return;
            conCarga(e.currentTarget, async () => {
              await api("DELETE", `/api/productos/${p.id}`);
              avisar(`"${p.nombre}" eliminado.`);
              await Promise.all([cargarInventario(), cargarSalud()]);
            });
          },
        }, icono("papelera"), "Eliminar"),
      ),
    );
  });
  $("#tabla-inventario").replaceChildren(h("table", {},
    h("thead", {}, h("tr", {}, h("th", {}, "Producto"), h("th", {}, "Categoría"), h("th", {}, "Precio ($)"), h("th", {}, "Stock"), h("th", { clase: "num" }, "Acciones"))),
    h("tbody", {}, filas),
  ));
}

// ====================================================================
// Demostración de concurrencia
// Lanza N "clientes" en paralelo con Promise.all. Cada uno hace el flujo
// completo: crear carrito → agregar 1 unidad → checkout.
// ====================================================================

$("#form-concurrencia").addEventListener("submit", (evento) => {
  evento.preventDefault();
  const f = evento.target;
  const stock = Number(f.stock.value);
  const clientes = Number(f.clientes.value);

  conCarga(f.querySelector("button[type=submit]"), async () => {
    $("#resultado-concurrencia").replaceChildren(h("p", { clase: "tenue" }, `Lanzando ${clientes} clientes al mismo tiempo…`));
    const producto = await api("POST", "/api/productos", {
      nombre: `Edición limitada ${new Date().toLocaleTimeString("es-EC")}`,
      categoria: "Ofertas", precio: 99.99, stock,
    });

    const unCliente = async () => {
      const carrito = await api("POST", "/api/carritos");
      const agregado = await apiCrudo("POST", `/api/carritos/${carrito.id}/items`, { producto_id: producto.id, cantidad: 1 });
      if (agregado.estado !== 200) return agregado.estado; // sin stock al agregar
      const pago = await apiCrudo("POST", `/api/carritos/${carrito.id}/checkout`, { tipo: "tarjeta", numero: "4111", cupo: 100000 });
      return pago.estado;
    };

    const inicio = performance.now();
    const codigos = await Promise.all(Array.from({ length: clientes }, unCliente));
    const milisegundos = Math.round(performance.now() - inicio);
    const final = await api("GET", `/api/productos/${producto.id}`);

    const exitosas = codigos.filter((c) => c === 201).length;
    const sinStock = codigos.filter((c) => c === 409).length;
    const otras = clientes - exitosas - sinStock;
    const esperado = Math.min(stock, clientes);
    const correcto = exitosas === esperado && final.stock === stock - esperado;

    const indicador = (nombreIcono, tono, etiqueta, valor) =>
      h("div", { clase: `panel indicador tono-${tono}` },
        h("span", { clase: "indicador-icono" }, icono(nombreIcono)),
        h("div", {}, h("div", { clase: "etiqueta" }, etiqueta), h("div", { clase: "valor" }, valor)));

    $("#resultado-concurrencia").replaceChildren(
      h("div", { clase: `veredicto ${correcto ? "bien" : "mal"}` },
        icono(correcto ? "verificado" : "alerta"),
        correcto
          ? `Se vendieron exactamente ${exitosas} unidades de ${stock} disponibles, con ${clientes} clientes compitiendo: no se vendió de más.`
          : `Resultado inesperado: ${exitosas} ventas con stock ${stock}.`),
      h("div", { clase: "indicadores" },
        indicador("verificado", "verde", "Compras exitosas (201)", exitosas),
        indicador("alerta", "ambar", "Rechazadas sin stock (409)", sinStock),
        indicador("caja", "indigo", "Stock final", final.stock),
        indicador("rayo", "cielo", "Tiempo total", `${milisegundos} ms`),
      ),
      // replaceChildren no ignora null (lo mostraría como texto "null"), por eso
      // el párrafo opcional se agrega con un spread condicional.
      ...(otras ? [h("p", { clase: "tenue" }, `${otras} solicitudes respondieron con otro código.`)] : []),
      h("div", { clase: "resultado-clientes", "aria-label": "Resultado por cliente" },
        codigos.map((c, i) => h("span", {
          clase: c === 201 ? "r-201" : c === 409 ? "r-409" : "r-otro",
          title: `Cliente ${i + 1}: HTTP ${c}`, style: `animation-delay:${Math.min(i * 12, 600)}ms`,
        }))),
      h("div", { clase: "leyenda" },
        h("span", {}, h("i", { clase: "r-201" }), "Compró"),
        h("span", {}, h("i", { clase: "r-409" }), "Sin stock"),
        h("span", {}, h("i", { clase: "r-otro" }), "Otro"),
      ),
    );
    await cargarSalud();
  });
});

// ====================================================================
// Inicio
// ====================================================================

cargarSalud();
setInterval(cargarSalud, 5000);
mostrarVista(location.hash.slice(1));

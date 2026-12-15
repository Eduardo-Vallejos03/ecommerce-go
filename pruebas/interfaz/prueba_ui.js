// Prueba de punta a punta (E2E) de la interfaz web: abre la tienda en
// Google Chrome sin ventana (puppeteer-core), recorre todas las pestañas como
// lo haría una persona y verifica lo que se ve en pantalla. Guarda capturas.
//
// Uso (con el servidor corriendo: go run ./cmd/server):
//   cd pruebas/interfaz && npm install
//   node prueba_ui.js http://localhost:8080 ./capturas
// Variable opcional CHROME_PATH con la ruta del ejecutable de Chrome.
const fs = require("fs");
const puppeteer = require("puppeteer-core");
const BASE = process.argv[2] || "http://localhost:8080";
const CAPT = process.argv[3] || "./capturas";
fs.mkdirSync(CAPT, { recursive: true });
const resultados = [];
const ok = (cond, desc) => { resultados.push(`${cond ? "PASA" : "FALLA"}  ${desc}`); };
const pausa = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  const navegador = await puppeteer.launch({
    executablePath: process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    headless: true, args: ["--no-first-run", "--no-default-browser-check"],
  });
  const p = await navegador.newPage();
  await p.setViewport({ width: 1366, height: 900, deviceScaleFactor: 1 });
  const erroresJS = [];
  p.on("pageerror", (e) => erroresJS.push(e.message));
  p.on("console", (m) => { if (m.type() === "error" && !m.text().includes("status of 4")) erroresJS.push(m.text()); });
  p.on("dialog", (d) => d.accept());

  const textoDe = (sel) => p.$eval(sel, (e) => e.textContent);
  const limpiarAvisos = () => p.evaluate(() => document.querySelectorAll(".aviso").forEach((a) => a.remove()));
  const avisoError = async (codigo) => {
    await p.waitForFunction((c) => [...document.querySelectorAll(".aviso.error")].some((a) => a.textContent.includes(c)), { timeout: 4000 }, String(codigo));
    const t = await p.$$eval(".aviso.error", (as) => as.map((a) => a.textContent).pop());
    await limpiarAvisos();
    return t;
  };
  const tarjeta = (nombre) => p.evaluateHandle((n) => [...document.querySelectorAll("article.producto")].find((a) => a.querySelector(".nombre").textContent === n), nombre);
  const agregar = async (nombre, cantidad) => {
    await p.evaluate((n, c) => {
      const t = [...document.querySelectorAll("article.producto")].find((a) => a.querySelector(".nombre").textContent === n);
      t.querySelector(".selector-cantidad input").value = c;
      t.querySelector("button.agregar").click();
    }, nombre, cantidad);
    await pausa(350);
  };
  const pestana = async (v) => { await p.click(`.pestanas button[data-vista="${v}"]`); await pausa(450); };
  const cerrarRecibo = async () => { await p.click("#dialogo-recibo .recibo-acciones .primario"); await pausa(300); };

  // 1. Carga inicial
  await p.goto(BASE, { waitUntil: "networkidle0" });
  await p.waitForSelector("article.producto");
  await pausa(300);
  ok((await p.$$("article.producto")).length === 7, "Tienda: se muestran los 7 productos del catálogo (GET /api/productos)");
  ok((await textoDe("#conteo-productos")).includes("7 productos"), "Encabezado del catálogo indica '7 productos disponibles'");
  ok((await textoDe("#estado-servicio")).includes("En línea"), "Encabezado: estado del servicio en línea (GET /api/health)");
  ok((await p.$$(".chip")).length === 4, "Filtros: chip 'Todas' + 3 categorías (GET /api/categorias)");
  ok(await p.$eval("#boton-pagar", (b) => b.disabled), "Botón Pagar deshabilitado con el carrito vacío");
  ok(await p.evaluate(() => getComputedStyle(document.querySelector("#campos-transferencia")).display === "none"), "Al inicio solo se ven los campos de tarjeta");
  await p.screenshot({ path: `${CAPT}/00_inicio.png` });

  // 2. Filtro, búsqueda y selector de cantidad
  await p.evaluate(() => [...document.querySelectorAll(".chip")].find((c) => c.textContent.startsWith("Ropa")).click());
  await pausa(400);
  ok((await p.$$("article.producto")).length === 2, "Filtro 'Ropa' muestra 2 productos (GET /api/productos?categoria=)");
  await p.evaluate(() => document.querySelector(".chip").click());
  await pausa(400);
  await p.type("#busqueda", "lap");
  ok((await p.$$("article.producto")).length === 1, "Buscador: 'lap' deja solo la laptop");
  await p.$eval("#busqueda", (e) => { e.value = "zzz"; e.dispatchEvent(new Event("input")); });
  ok((await textoDe("#grilla-productos")).includes("No encontramos productos"), "Buscador sin resultados muestra estado vacío");
  await p.$eval("#busqueda", (e) => { e.value = ""; e.dispatchEvent(new Event("input")); });
  const t = await tarjeta("Teclado Mecánico");
  const [menos, mas] = await t.$$(".selector-cantidad button");
  await mas.click(); await mas.click(); await menos.click(); await menos.click(); await menos.click();
  ok((await t.$eval(".selector-cantidad input", (i) => i.value)) === "1", "Selector de cantidad +/− no baja de 1");
  await mas.click(); await mas.click();
  ok((await t.$eval(".selector-cantidad input", (i) => i.value)) === "3", "Selector de cantidad: + + → 3");
  await t.$eval(".selector-cantidad input", (i) => (i.value = 1));

  // 3. Carrito: agregar y acumular
  await agregar("Laptop Lenovo ThinkPad", 1);
  await agregar("Café Premium 500g", 2);
  await agregar("Café Premium 500g", 1);
  const items = await p.$$eval(".item-carrito", (is) => is.map((i) => i.textContent));
  ok(items.length === 2 && items.some((x) => x.includes("Café Premium 500g × 3")), "Carrito acumula el café en una sola línea (× 3) (POST /items)");
  ok((await textoDe("#carrito-conteo")) === "4", "El encabezado muestra 4 unidades en el carrito");
  await agregar("Laptop Lenovo ThinkPad", 50);
  ok((await avisoError(409)).includes("stock insuficiente"), "Agregar 50 laptops muestra error 409 'stock insuficiente'");

  // 4. Cupón
  await p.$eval("#cupon", (e) => (e.value = "GRATIS"));
  await p.click("#form-cupon button[type=submit]"); await pausa(300);
  ok((await avisoError(400)).includes("no es válido"), "Cupón inválido muestra error 400");
  await p.click('.sugerencia[data-cupon="desc10"]'); await pausa(400);
  const totales = await textoDe("#carrito-totales");
  ok(totales.includes("Descuento (desc10)") && totales.includes("906,91"), "Cupón sugerido desc10 aplicado con un clic: total $906,91 (PUT /cupon)");
  ok((await textoDe("#boton-pagar")).includes("906,91"), "El botón muestra 'Pagar $906,91'");
  await limpiarAvisos();
  await p.screenshot({ path: `${CAPT}/01_tienda_carrito.png` });

  // 5. Checkout con tarjeta → recibo en diálogo
  await p.click("#boton-pagar");
  await p.waitForSelector("#dialogo-recibo[open]", { timeout: 4000 });
  await pausa(300);
  const recibo = await textoDe("#dialogo-recibo");
  ok(recibo.includes("¡Compra confirmada!") && recibo.includes("906,91") && recibo.includes("Café Premium 500g"), "Checkout con tarjeta: recibo modal con líneas y total $906,91 (POST /checkout → 201)");
  await limpiarAvisos();
  await p.screenshot({ path: `${CAPT}/02_recibo.png` });
  await cerrarRecibo();
  ok(!(await p.$("#dialogo-recibo[open]")), "El recibo se cierra con 'Seguir comprando'");
  ok((await textoDe("#carrito-items")).includes("vacío"), "Tras pagar, el carrito queda vacío");

  // 6. Transferencia (polimorfismo) y pago rechazado
  await agregar("Mouse Inalámbrico", 2);
  await p.click('.metodo input[value="transferencia"] + span');
  ok(await p.evaluate(() => getComputedStyle(document.querySelector("#campos-tarjeta")).display === "none" && getComputedStyle(document.querySelector("#campos-transferencia")).display !== "none"), "Al elegir Transferencia se ocultan los campos de tarjeta (visualmente)");
  await p.$eval('input[name="saldo"]', (e) => (e.value = "1"));
  await p.click("#boton-pagar");
  ok((await avisoError(402)).includes("saldo insuficiente"), "Transferencia sin saldo muestra error 402 'pago rechazado'");
  ok((await p.$$(".item-carrito")).length === 1, "Tras el pago rechazado el carrito se conserva");
  await p.$eval('input[name="saldo"]', (e) => (e.value = "5000"));
  await p.click("#boton-pagar");
  await p.waitForFunction(() => document.querySelector("#dialogo-recibo[open]")?.textContent.includes("Transferencia"), { timeout: 4000 });
  ok(true, "Checkout con transferencia aprobado");
  await cerrarRecibo();

  // 7. Órdenes
  await pestana("ordenes");
  ok((await p.$$("#lista-ordenes tbody tr")).length === 2, "Órdenes: el historial muestra 2 órdenes (GET /api/ordenes)");
  ok((await textoDe("#ordenes-conteo")) === "2", "La pestaña Órdenes muestra el contador 2");
  await p.click("#lista-ordenes tbody tr:last-child"); await pausa(400);
  const detalle = await textoDe("#detalle-orden");
  ok(detalle.includes("Café Premium 500g") && detalle.includes("906,91"), "Detalle de la orden con sus líneas (GET /api/ordenes/{id})");
  await limpiarAvisos();
  await p.screenshot({ path: `${CAPT}/03_ordenes.png` });

  // 8. Reportes
  await pestana("reportes");
  const reporte = await textoDe("#reporte");
  ok(reporte.includes("Tarjeta") && reporte.includes("Transferencia") && reporte.includes("Ingresos totales") && reporte.includes("%"), "Reportes: indicadores, porcentajes y desglose (GET /api/reportes/ingresos)");
  ok(reporte.includes("Alertas de inventario"), "Reportes: sección de alertas de inventario");
  ok(reporte.includes("Actividad reciente") && reporte.includes("confirmada por $906.91") && reporte.includes("pago con Transferencia rechazado"), "Reportes: actividad del bus de eventos (GET /api/eventos)");
  ok((await p.$$(".evento")).length === 3, "Actividad: 2 órdenes confirmadas + 1 pago rechazado");
  await p.screenshot({ path: `${CAPT}/04_reportes.png` });

  // 9. Administración: crear (con intento de XSS), editar y eliminar
  await pestana("admin");
  await p.type('#form-producto input[name="nombre"]', "<img src=x onerror=alert(1)>");
  await p.type('#form-producto input[name="categoria"]', "Pruebas");
  await p.type('#form-producto input[name="precio"]', "10");
  await p.type('#form-producto input[name="stock"]', "3");
  await p.click("#form-producto button[type=submit]"); await pausa(500);
  const filaXSS = await p.evaluate(() => [...document.querySelectorAll("#tabla-inventario tr")].some((tr) => tr.cells[0]?.textContent === "<img src=x onerror=alert(1)>"));
  ok(filaXSS && !(await p.$("#tabla-inventario img")), "Crear producto (POST): un nombre con HTML se muestra como texto, sin ejecutarse (XSS)");
  await p.type('#form-producto input[name="nombre"]', "Producto inválido");
  await p.type('#form-producto input[name="categoria"]', "Pruebas");
  await p.type('#form-producto input[name="precio"]', "-5");
  await p.type('#form-producto input[name="stock"]', "1");
  await p.click("#form-producto button[type=submit]");
  ok((await avisoError(400)).includes("precio debe ser mayor a 0"), "Crear producto con precio negativo muestra error 400");
  await p.$eval("#form-producto", (f) => f.reset());
  await p.evaluate(() => {
    const fila = [...document.querySelectorAll("#tabla-inventario tbody tr")].find((tr) => tr.cells[0].textContent.startsWith("Teclado"));
    fila.cells[3].querySelector("input").value = 7; fila.querySelector("button.secundario").click();
  });
  await pausa(500);
  const stockTeclado = await p.evaluate(() => [...document.querySelectorAll("#tabla-inventario tbody tr")].find((tr) => tr.cells[0].textContent.startsWith("Teclado")).cells[3].querySelector("input").value);
  ok(stockTeclado === "7", "Editar stock del teclado a 7 (PATCH /api/productos/{id})");
  await limpiarAvisos();
  await p.screenshot({ path: `${CAPT}/05_administracion.png` });
  await p.evaluate(() => [...document.querySelectorAll("#tabla-inventario tbody tr")].find((tr) => tr.cells[0].textContent.startsWith("<img")).querySelector("button.peligro").click());
  await pausa(500);
  ok(!(await p.evaluate(() => [...document.querySelectorAll("#tabla-inventario tr")].some((tr) => tr.cells[0]?.textContent.startsWith("<img")))), "Eliminar producto (DELETE /api/productos/{id})");

  // 10. Concurrencia
  await pestana("concurrencia");
  await p.click("#form-concurrencia button[type=submit]");
  await p.waitForFunction(() => document.querySelector("#resultado-concurrencia")?.textContent.includes("unidades de"), { timeout: 20000 });
  await pausa(900);
  const conc = await textoDe("#resultado-concurrencia");
  ok(conc.includes("exactamente 5 unidades de 5"), "Concurrencia: 40 clientes, stock 5 → exactamente 5 ventas");
  ok(!conc.includes("null") && !conc.includes("undefined"), "Resultado de concurrencia sin textos 'null'/'undefined'");
  await limpiarAvisos();
  await p.screenshot({ path: `${CAPT}/06_concurrencia.png`, fullPage: true });

  // 11. Tienda con stock agotado y enlace directo / 404 JSON
  await pestana("tienda");
  ok(await p.evaluate(() => [...document.querySelectorAll("article.producto.agotado")].some((a) => a.querySelector("button.agregar").disabled)), "Producto agotado se muestra en gris con 'Sin stock' deshabilitado");
  await p.goto(`${BASE}/#reportes`, { waitUntil: "networkidle0" });
  await p.evaluate(() => { location.hash = "#admin"; });
  await pausa(400);
  ok(await p.$eval("#vista-admin", (e) => e.classList.contains("activa")), "Cambiar el #fragmento de la URL cambia de pestaña");
  const r404 = await p.evaluate(async () => { const r = await fetch("/api/no-existe"); return { s: r.status, ct: r.headers.get("content-type"), b: await r.json() }; });
  ok(r404.s === 404 && r404.ct.includes("json") && r404.b.error.includes("no existe el servicio"), "Ruta inexistente /api/no-existe responde 404 en JSON");

  // 12. Vista móvil
  await p.setViewport({ width: 400, height: 850 });
  await p.goto(`${BASE}/#tienda`, { waitUntil: "networkidle0" });
  await pausa(500); // esperar a que termine la animación de entrada
  await p.screenshot({ path: `${CAPT}/07_movil.png` });
  ok(!(await p.evaluate(() => document.body.innerText.includes("null") || document.body.innerText.includes("undefined"))), "Ninguna vista muestra textos 'null'/'undefined'");

  ok(erroresJS.length === 0, `Sin errores de JavaScript en la consola${erroresJS.length ? ": " + erroresJS.join(" | ") : ""}`);
  await navegador.close();
  console.log(resultados.join("\n"));
  const pasaron = resultados.filter((r) => r.startsWith("PASA")).length;
  console.log(`\n${pasaron}/${resultados.length} verificaciones pasaron`);
  process.exit(pasaron === resultados.length ? 0 : 1);
})().catch((e) => { console.log(resultados.join("\n")); console.error("ERROR EN LA PRUEBA:", e.message); process.exit(1); });

import { statSync } from "node:fs";
import type { Page } from "@playwright/test";
import { test, expect } from "../fixtures";
import { unico } from "../helpers";

// Módulo Inserción laboral, recorrido completo con una oferta nueva por
// corrida: la empresa la publica, queda pendiente, el admin la aprueba, la
// participante la encuentra y se postula, y la empresa ve a la postulante.
// Las pruebas van en orden y comparten la oferta.

const id = unico();
const OFERTA = `[E2E] Oferta ${id}`;
const RAZON_SOCIAL = "Vivero E2E";
const CUIT = "30-99999999-7";

test.describe.configure({ mode: "serial" });

async function buscarOferta(page: Page, texto: string): Promise<void> {
  await page.goto("/dashboard/ofertas");
  const respuesta = page.waitForResponse((r) => r.url().includes("/api/") && r.request().method() === "GET" && /ofertas|offers/.test(r.url()));
  await page.locator("#searchJobs").fill(texto);
  await respuesta;
  // Admin y empresa tienen pestañas por estado (el admin entra a "Pendientes").
  const todas = page.getByRole("button", { name: /^Todas \(/ });
  if (await todas.count()) await todas.click();
}

const tarjeta = (page: Page) => page.locator("p-card", { hasText: OFERTA });

test.describe("Inserción laboral: de la oferta nueva a la postulación", () => {
  test("HU-38: la empresa tiene razón social y CUIT cargados para poder publicar", async ({ comoRol }) => {
    const page = await comoRol("empresa");
    await page.goto("/dashboard/mi-perfil");
    await page.getByRole("button", { name: "Editar Perfil" }).click();
    // isVisible() no espera: primero hay que esperar a que se abra el formulario.
    await expect(page.getByRole("button", { name: "Cancelar Edición" })).toBeVisible();
    const razonSocial = page.locator("#business_name");
    // Solo se pueden cargar una vez (mientras falten): en corridas siguientes ya están.
    if (await razonSocial.isVisible()) {
      await razonSocial.fill(RAZON_SOCIAL);
      await page.locator("#cuit").fill(CUIT);
      await page.getByRole("button", { name: "Guardar cambios" }).click();
      await expect(page.getByText("Perfil actualizado correctamente.")).toBeVisible();
    } else {
      await page.getByRole("button", { name: "Cancelar Edición" }).click();
    }
    await expect(page.getByText(RAZON_SOCIAL).first()).toBeVisible();
    await expect(page.getByText(CUIT).first()).toBeVisible();
  });

  test("HU-39 / HU-40: la empresa publica una oferta y queda pendiente de aprobación", async ({ comoRol }) => {
    const page = await comoRol("empresa");
    await page.goto("/dashboard/ofertas");
    await page.getByRole("button", { name: "Publicar oferta" }).first().click();
    const dialogo = page.getByRole("dialog");
    await dialogo.locator("#title").fill(OFERTA);
    await dialogo.locator("#location").fill("Alta Gracia");
    await dialogo.locator("#tipo_empleo").selectOption("Medio Tiempo");
    await dialogo.locator("#modalidad").selectOption("Presencial");
    await dialogo.locator("#salario").fill("A convenir");
    await dialogo.locator("#horario").fill("L a V de 8 a 12");
    await dialogo.locator("#vacantes").fill("2");
    const limite = new Date(Date.now() + 30 * 24 * 3600 * 1000).toISOString().slice(0, 10);
    await dialogo.locator("#fecha_limite").fill(limite);
    await dialogo.locator("#descripcion").fill("Tareas de vivero: riego, trasplante y armado de pedidos.");
    await dialogo.locator("#nuevoRequisito").fill("Ganas de aprender");
    await dialogo.locator("#nuevoRequisito").press("Enter");
    await expect(dialogo.getByRole("button", { name: "Quitar requisito Ganas de aprender" })).toBeVisible();
    await dialogo.getByRole("button", { name: "Publicar oferta" }).click();

    await expect(page.getByText("Oferta creada correctamente.")).toBeVisible();
    await buscarOferta(page, id);
    await expect(tarjeta(page)).toContainText("Pendiente");
  });

  test("HU-40: la participante no ve la oferta mientras está pendiente", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await buscarOferta(page, id);
    await expect(tarjeta(page)).toHaveCount(0);
  });

  test("HU-41: el administrador aprueba la oferta", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await buscarOferta(page, id);
    await tarjeta(page).getByRole("button", { name: "Aprobar" }).click();
    await expect(page.getByText("Oferta aprobada.")).toBeVisible();
    await buscarOferta(page, id);
    await expect(tarjeta(page)).toContainText("Activa");
  });

  test("HU-45 / HU-46: la participante encuentra la oferta por título y por empresa", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await buscarOferta(page, OFERTA);
    await expect(tarjeta(page)).toBeVisible();
    await expect(tarjeta(page)).toContainText(RAZON_SOCIAL);

    await buscarOferta(page, RAZON_SOCIAL);
    await expect(tarjeta(page)).toBeVisible();
  });

  test("La participante se postula y la oferta pasa a Mis postulaciones", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await buscarOferta(page, id);
    await tarjeta(page).getByRole("button", { name: "Postularme" }).click();
    await page.getByRole("alertdialog", { name: "Confirmar postulación" }).getByRole("button", { name: "Sí, postularme" }).click();
    await expect(page.getByText("Te has postulado correctamente.")).toBeVisible();

    await page.getByRole("button", { name: "Mis postulaciones" }).click();
    await expect(tarjeta(page)).toBeVisible();
  });

  test("La empresa ve a la participante entre los postulados", async ({ comoRol }) => {
    const page = await comoRol("empresa");
    await buscarOferta(page, id);
    await tarjeta(page).getByRole("button", { name: "Ver postulados" }).click();
    const dialogo = page.getByRole("dialog", { name: "Candidatos postulados" });
    await expect(dialogo).toContainText(/Paula Participante|Participante, Paula/);
  });

  test("HU-43: la participante genera su CV y lo descarga en PDF", async ({ comoRol }, testInfo) => {
    const page = await comoRol("participante");
    await page.goto("/dashboard/cv");
    const nombre = page.locator("#name");
    await expect(nombre).toBeVisible();
    if (!(await nombre.inputValue())) await nombre.fill("Paula Participante");
    await page.getByRole("button", { name: "Guardar y generar currículum" }).click();
    await expect(page.getByText("¡Currículum guardado y listo para descargar!")).toBeVisible({ timeout: 20_000 });

    const boton = page.getByRole("button", { name: "Descargar PDF" });
    await expect(boton).toBeEnabled({ timeout: 30_000 });
    const [descarga] = await Promise.all([page.waitForEvent("download"), boton.click()]);
    expect(descarga.suggestedFilename()).toMatch(/\.pdf$/);
    const ruta = testInfo.outputPath(descarga.suggestedFilename());
    await descarga.saveAs(ruta);
    expect(statSync(ruta).size, "el PDF no está vacío").toBeGreaterThan(1000);
  });

  test("HU-42: el administrador elimina la oferta y la participante deja de verla", async ({ comoRol }) => {
    const admin = await comoRol("admin");
    await buscarOferta(admin, id);
    await tarjeta(admin).getByRole("button", { name: "Eliminar" }).click();
    await admin.getByRole("alertdialog", { name: "Confirmar eliminación" }).getByRole("button", { name: "Sí", exact: true }).click();
    await expect(admin.getByText("Oferta eliminada correctamente.")).toBeVisible();

    // Baja lógica: para el admin queda registrada como "Eliminada".
    await buscarOferta(admin, id);
    await expect(tarjeta(admin)).toContainText("Eliminada");

    const participante = await comoRol("participante");
    await buscarOferta(participante, id);
    await expect(tarjeta(participante)).toHaveCount(0);
  });
});

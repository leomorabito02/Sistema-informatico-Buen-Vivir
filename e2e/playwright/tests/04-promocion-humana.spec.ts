import { statSync } from "node:fs";
import type { Page } from "@playwright/test";
import { test, expect } from "../fixtures";
import { clicYNavegar, crearParticipanteDePrueba, elegir, escribirFecha, hoyDMY, iniciarSesion, unico, type Persona } from "../helpers";

// Módulo Promoción Humana con una participante nueva por corrida (cada
// participante tiene una sola ficha): el voluntario la busca, le crea la
// ficha, la edita y registra avances; la participante ve solo los avances
// visibles; se exporta el PDF y la auditoría registra los cambios.

const id = unico();
const SITUACION = `[E2E] Situación inicial ${id}: busca terminar la secundaria.`;
const SITUACION_EDITADA = `[E2E] Situación actualizada ${id}: se anotó en el plan FinEs.`;
const AVANCE_VISIBLE = `[E2E] Avance visible ${id}: aprobó el primer módulo.`;
const AVANCE_INTERNO = `[E2E] Nota interna ${id}: hablar con la familia.`;

const AVANCE_FOTOS = `[E2E] Avance con fotos ${id}: terminó el taller.`;
const FOTO = {
  mimeType: "image/png",
  buffer: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64"),
};

let persona: Persona;
let fichaId = "";

test.describe.configure({ mode: "serial" });

test.beforeAll(async () => {
  persona = await crearParticipanteDePrueba();
});

async function abrirFicha(page: Page): Promise<void> {
  await page.goto("/dashboard/promocion-humana");
  await page.getByLabel("Buscar participante").fill(persona.apellido);
  await clicYNavegar(page, page.locator("li.result-item", { hasText: persona.apellido }).getByRole("link"), /\/participantes\//);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(persona.apellido);
}

async function registrarAvance(page: Page, texto: string, visible: boolean): Promise<void> {
  await page.getByRole("button", { name: "Registrar avance" }).click();
  const dialogo = page.getByRole("dialog", { name: "Registrar avance" });
  await escribirFecha(page, dialogo.locator("#hito-fecha"), hoyDMY());
  await dialogo.locator("#hito-descripcion").fill(texto);
  if (visible) await dialogo.getByText("Visible para el participante en su línea de tiempo").click();
  await dialogo.getByRole("button", { name: "Guardar avance" }).click();
  await expect(page.getByText("Avance registrado", { exact: true })).toBeVisible();
  await expect(page.getByText("Avance registrado", { exact: true })).toBeHidden();
}

test.describe("Promoción Humana: de la ficha nueva a la línea de tiempo", () => {
  test("HU-36: el voluntario encuentra a la participante por apellido y todavía no tiene ficha", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await page.goto("/dashboard/promocion-humana");
    await page.getByLabel("Buscar participante").fill(persona.apellido);
    const fila = page.locator("li.result-item", { hasText: persona.apellido });
    await expect(fila).toHaveCount(1);
    await expect(fila).toContainText("Sin ficha");
  });

  test("HU-29 / HU-31: el voluntario crea la ficha y se muestran los datos personales del perfil", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await abrirFicha(page);
    await page.locator("#situacion-actual").fill(SITUACION);
    const respuesta = page.waitForResponse((r) => /\/fichas$/.test(new URL(r.url()).pathname) && r.request().method() === "POST");
    await page.getByRole("button", { name: "Crear ficha" }).click();
    fichaId = (await (await respuesta).json()).id;

    await expect(page.getByText("Ficha creada", { exact: true })).toBeVisible();
    await expect(page.getByText(SITUACION)).toBeVisible();
    const datos = page.locator("p-card", { has: page.getByRole("heading", { name: "Datos personales" }) });
    await expect(datos).toContainText(persona.nombre);
    await expect(datos).toContainText(persona.apellido);
  });

  test("HU-30: el voluntario edita la situación base", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await abrirFicha(page);
    const situacion = page.locator("p-card", { has: page.getByRole("heading", { name: "Situación base" }) });
    await situacion.getByRole("button", { name: "Editar" }).click();
    await page.locator("#situacion-actual").fill(SITUACION_EDITADA);
    await situacion.getByRole("button", { name: "Guardar cambios" }).click();

    await expect(page.getByText("Cambios guardados", { exact: true })).toBeVisible();
    await expect(situacion).toContainText(SITUACION_EDITADA);
  });

  test("HU-32 / HU-33: el voluntario registra un avance visible y una nota interna", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await abrirFicha(page);
    await registrarAvance(page, AVANCE_VISIBLE, true);
    await registrarAvance(page, AVANCE_INTERNO, false);

    const linea = page.locator("ol.timeline");
    await expect(linea).toContainText(AVANCE_VISIBLE);
    await expect(linea).toContainText(AVANCE_INTERNO);
  });

  test("HU-34: la participante ve en Mi proceso solo el avance visible", async ({ page }) => {
    await iniciarSesion(page, persona.email, persona.password);
    await page.goto("/dashboard/mi-proceso");
    await expect(page.getByRole("heading", { level: 1, name: "Mi proceso" })).toBeVisible();
    await expect(page.getByText(AVANCE_VISIBLE)).toBeVisible();
    await expect(page.getByText(AVANCE_INTERNO)).toHaveCount(0);
  });

  test("HU-32: el voluntario suma fotos a un avance; no se acepta otro tipo de archivo", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await abrirFicha(page);
    await page.getByRole("button", { name: "Registrar avance" }).click();
    const dialogo = page.getByRole("dialog", { name: "Registrar avance" });
    await escribirFecha(page, dialogo.locator("#hito-fecha"), hoyDMY());
    await dialogo.locator("#hito-descripcion").fill(AVANCE_FOTOS);
    await dialogo.getByText("Visible para el participante en su línea de tiempo").click();

    const entrada = dialogo.locator('input[type="file"]');
    await entrada.setInputFiles({ name: "nota.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.4") });
    await expect(dialogo.getByText("Las fotos tienen que ser JPG, PNG o WEBP.")).toBeVisible();
    await entrada.setInputFiles([1, 2, 3, 4, 5, 6].map((n) => ({ ...FOTO, name: `foto${n}.png` })));
    await expect(dialogo.getByText("Cada avance admite hasta 5 fotos.")).toBeVisible();
    await entrada.setInputFiles([1, 2].map((n) => ({ ...FOTO, name: `foto${n}.png` })));
    await expect(dialogo.getByRole("img", { name: /^Foto nueva/ })).toHaveCount(2);

    await dialogo.getByRole("button", { name: "Guardar avance" }).click();
    await expect(page.getByText("Avance registrado", { exact: true })).toBeVisible();
    const item = page.locator("li.timeline-item", { hasText: AVANCE_FOTOS });
    await item.scrollIntoViewIfNeeded();
    await expect(item.locator("app-foto-avance img")).toHaveCount(2);
  });

  test("HU-32: el voluntario quita una de las fotos", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await abrirFicha(page);
    const item = page.locator("li.timeline-item", { hasText: AVANCE_FOTOS });
    await item.getByRole("button", { name: /^Editar avance/ }).click();
    const dialogo = page.getByRole("dialog", { name: "Editar avance" });
    await dialogo.getByRole("button", { name: "Quitar" }).first().click();
    await dialogo.getByRole("button", { name: "Guardar avance" }).click();
    await expect(page.getByText("Avance modificado", { exact: true })).toBeVisible();
    await item.scrollIntoViewIfNeeded();
    await expect(item.locator("app-foto-avance img")).toHaveCount(1);
  });

  test("HU-34: la participante ve la foto en Mi proceso", async ({ page }) => {
    await iniciarSesion(page, persona.email, persona.password);
    await page.goto("/dashboard/mi-proceso");
    await page.getByText(AVANCE_FOTOS).scrollIntoViewIfNeeded();
    const foto = page.locator("app-foto-avance img");
    await expect(foto).toHaveCount(1);
    expect(await foto.evaluate((img: HTMLImageElement) => img.decode().then(() => img.naturalWidth))).toBe(1);
  });

  test("HU-37: el voluntario exporta la ficha en PDF", async ({ comoRol }, testInfo) => {
    const page = await comoRol("voluntario");
    await abrirFicha(page);
    const [descarga] = await Promise.all([
      page.waitForEvent("download"),
      page.getByRole("button", { name: "Exportar PDF" }).click(),
    ]);
    expect(descarga.suggestedFilename()).toMatch(/^ficha-.*\.pdf$/);
    const ruta = testInfo.outputPath(descarga.suggestedFilename());
    await descarga.saveAs(ruta);
    expect(statSync(ruta).size, "el PDF no está vacío").toBeGreaterThan(1000);
  });

  test("HU-35: la auditoría registra la creación y los cambios de la ficha", async ({ comoRol }) => {
    expect(fichaId, "la prueba de creación guardó el id de la ficha").not.toBe("");
    const page = await comoRol("admin");
    await page.goto("/dashboard/auditoria");
    await elegir(page, page.locator('p-select[inputid="aud-modulo"]'), "Promoción Humana (fichas e hitos)");
    // Como mínimo, la creación y la edición de la ficha.
    const filas = page.locator("tbody tr", { hasText: fichaId });
    await expect(filas.first()).toBeVisible();
    expect(await filas.count()).toBeGreaterThanOrEqual(2);
  });
});

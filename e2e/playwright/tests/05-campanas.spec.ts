import type { Page } from "@playwright/test";
import { test, expect } from "../fixtures";
import { unico } from "../helpers";

// Módulo Campañas con una campaña nueva por corrida: el voluntario la crea
// como borrador (no se ve en la página pública), la edita y la publica; se
// ve sin sesión y se encuentra por título; al eliminarla deja de verse.

const id = unico();
const CAMPANA = `[E2E] Campaña ${id}`;
const TEXTO = "Juntamos tapitas para el hospital de niños.";
const TEXTO_EDITADO = "Juntamos tapitas y botellas para el hospital de niños.";
// PNG de 1x1 píxel: la imagen es obligatoria y se procesa en el navegador.
const PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
  "base64",
);

test.describe.configure({ mode: "serial" });

/** Gestión de campañas filtrada por el título de esta corrida. */
async function gestion(page: Page): Promise<void> {
  await page.goto("/dashboard/campanas");
  await page.getByLabel("Buscar por título").fill(id);
  await page.getByRole("button", { name: "Buscar" }).click();
}

/** Página pública (sin sesión) filtrada por el título de esta corrida. */
async function publico(page: Page): Promise<void> {
  await page.goto("/campanas-publico");
  await page.getByLabel("Buscar campañas por título").fill(id);
  await expect(page.getByText("Cargando campañas…")).toHaveCount(0);
}

test.describe("Campañas: del borrador a la página pública", () => {
  test("HU-47: el voluntario crea una campaña y queda como borrador", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await page.goto("/dashboard/campanas");
    await page.getByRole("button", { name: "Crear campaña" }).click();
    const dialogo = page.getByRole("dialog", { name: "Nueva campaña" });
    await dialogo.locator("label", { hasText: "Título" }).locator("input").fill(CAMPANA);
    await dialogo.locator("label", { hasText: "Texto" }).locator("textarea").fill(TEXTO);
    await dialogo.locator('input[type="file"]').setInputFiles({ name: "foto.png", mimeType: "image/png", buffer: PNG });
    await expect(dialogo.getByAltText("Vista previa de la imagen")).toBeVisible();
    await dialogo.locator('input[type="date"]').fill(new Date().toISOString().slice(0, 10));
    await dialogo.getByRole("button", { name: "Crear campaña" }).click();
    await expect(page.getByText("Listo", { exact: true })).toBeVisible();

    await gestion(page);
    await expect(page.getByRole("button", { name: `Publicar ${CAMPANA}` })).toBeVisible();
    await expect(page.getByText("Borrador").first()).toBeVisible();
  });

  test("HU-50: un borrador no aparece en la página pública", async ({ page }) => {
    await publico(page);
    await expect(page.getByLabel(`Ver detalle de ${CAMPANA}`)).toHaveCount(0);
  });

  test("HU-48 / HU-51: el voluntario la encuentra por título y la edita", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await gestion(page);
    await page.getByRole("button", { name: `Editar ${CAMPANA}` }).click();
    const dialogo = page.getByRole("dialog", { name: "Editar campaña" });
    await dialogo.locator("label", { hasText: "Texto" }).locator("textarea").fill(TEXTO_EDITADO);
    await dialogo.getByRole("button", { name: "Guardar cambios" }).click();
    await expect(page.getByText("Listo", { exact: true })).toBeVisible();
  });

  test("HU-49: el voluntario publica la campaña", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await gestion(page);
    await page.getByRole("button", { name: `Publicar ${CAMPANA}` }).click();
    await expect(page.getByText("Publicada", { exact: true }).first()).toBeVisible();
    await gestion(page);
    await expect(page.getByRole("button", { name: `Publicar ${CAMPANA}` })).toHaveCount(0);
  });

  test("HU-50 / HU-51: sin sesión, la campaña publicada se encuentra por título con el texto editado", async ({ page }) => {
    await publico(page);
    const tarjeta = page.getByLabel(`Ver detalle de ${CAMPANA}`);
    await expect(tarjeta).toBeVisible();
    await tarjeta.click();
    const detalle = page.getByRole("dialog", { name: CAMPANA });
    await expect(detalle).toBeVisible();
    await expect(detalle).toContainText(TEXTO_EDITADO);
  });

  test("El voluntario elimina la campaña y deja de verse en la página pública", async ({ comoRol, page }) => {
    const gestor = await comoRol("voluntario");
    await gestion(gestor);
    await gestor.getByRole("button", { name: `Eliminar ${CAMPANA}` }).click();
    await gestor.getByRole("alertdialog", { name: "Eliminar campaña" }).getByRole("button", { name: "Eliminar" }).click();
    await expect(gestor.getByText("Eliminada", { exact: true }).first()).toBeVisible();

    await publico(page);
    await expect(page.getByLabel(`Ver detalle de ${CAMPANA}`)).toHaveCount(0);
  });
});

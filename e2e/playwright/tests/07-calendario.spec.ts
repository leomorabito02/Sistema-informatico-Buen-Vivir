import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { test, expect } from "../fixtures";
import { dispararRecordatorios, unico } from "../helpers";

// Módulo Calendario: el docente crea un evento dentro de las próximas 24 horas
// con la participante y la empresa como invitadas; se controla quién lo ve, los
// avisos de cada cambio, el recordatorio y la cancelación.

const TITULO = `[E2E] Taller ${unico()}`;
const TITULO_EDITADO = `${TITULO} bis`;
const API = "http://localhost:18080/api/v1";

const TZ = "America/Argentina/Cordoba";
const inicio = new Date(Date.now() + 20 * 60 * 60 * 1000);
const partesEnTZ = (d: Date): Record<string, string> =>
  Object.fromEntries(
    new Intl.DateTimeFormat("en-CA", {
      timeZone: TZ,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    })
      .formatToParts(d)
      .map((p) => [p.type, p.value]),
  );
const ymd = (d: Date) => {
  const p = partesEnTZ(d);
  return `${p.year}-${p.month}-${p.day}`;
};
const campo = (d: Date) => {
  const p = partesEnTZ(d);
  return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
};
const enHoras = (h: number) => new Date(inicio.getTime() + h * 60 * 60 * 1000);
const diaHoy = () => String(Number(partesEnTZ(new Date()).day));

test.describe.configure({ mode: "serial" });

async function abrirDia(page: Page): Promise<void> {
  await page.goto(`/dashboard/calendario?fecha=${ymd(inicio)}`);
  await expect(page.getByRole("heading", { level: 1, name: "Calendario" })).toBeVisible();
  await expect(page.locator(".lista")).toHaveAttribute("aria-busy", "false");
}

const evento = (page: Page, titulo: string) =>
  page.locator("button.evento").filter({ has: page.getByText(titulo, { exact: true }) });

async function avisos(page: Page, titulo: string) {
  await page.goto("/dashboard/notificaciones");
  await expect(page.locator(".notification-title-btn").first()).toBeVisible();
  return page.locator(".notification-title-btn").getByText(titulo, { exact: true });
}

async function invitar(page: Page, buscar: string, nombre: string): Promise<void> {
  await page.locator("#ev-invitados").pressSequentially(buscar, { delay: 40 });
  await page.getByRole("option", { name: nombre }).first().click();
  await expect(page.locator("p-autocomplete .p-chip", { hasText: nombre })).toBeVisible();
}

/** Pedido a la API con la sesión de la página. Devuelve el código de respuesta. */
function pedir(page: Page, metodo: string, ruta: string, body?: unknown): Promise<number> {
  return page.evaluate(
    async ([url, method, datos]) =>
      (
        await fetch(url, {
          method,
          credentials: "include",
          headers: { "Content-Type": "application/json" },
          body: datos || undefined,
        })
      ).status,
    [API + ruta, metodo, body ? JSON.stringify(body) : ""] as const,
  );
}

test.describe("Calendario: de la invitación a la cancelación", () => {
  test("HU-64: el docente crea un evento; no se guarda incompleto ni con el fin antes del inicio", async ({ comoRol }) => {
    const page = await comoRol("docente");
    await abrirDia(page);
    await page.getByRole("button", { name: "Nuevo evento" }).click();
    const dialogo = page.getByRole("dialog", { name: "Nuevo evento" });
    await dialogo.getByRole("button", { name: "Guardar evento" }).click();
    await expect(dialogo.getByText("Escribí un título.")).toBeVisible();
    await expect(dialogo.getByText("Elegí al menos un invitado.")).toBeVisible();

    await dialogo.getByLabel("Título").fill(TITULO);
    await dialogo.getByLabel("Ubicación").fill("Salón principal");
    await dialogo.getByLabel("Descripción").fill("Traer cuaderno");
    await invitar(page, "Paula", "Paula Participante");
    await invitar(page, "Emilia", "Emilia Empresa");

    await dialogo.getByLabel("Inicio").fill(campo(inicio));
    await dialogo.getByLabel("Fin").fill(campo(enHoras(-1)));
    await dialogo.getByRole("button", { name: "Guardar evento" }).click();
    await expect(dialogo.getByText("El fin tiene que ser posterior al inicio.")).toBeVisible();

    await dialogo.getByLabel("Fin").fill(campo(enHoras(1)));
    await dialogo.getByRole("button", { name: "Guardar evento" }).click();
    await expect(page.getByText("Evento creado", { exact: true })).toBeVisible();
    await expect(evento(page, TITULO)).toBeVisible();
  });

  test("HU-64: el buscador de invitados no ofrece al docente externo", async ({ comoRol }) => {
    const page = await comoRol("docente");
    await abrirDia(page);
    await page.getByRole("button", { name: "Nuevo evento" }).click();
    // Al terminar de abrirse, el diálogo lleva el foco a su botón de cerrar.
    await expect(page.locator(".p-dialog-close-button")).toBeFocused();
    await page.locator("#ev-invitados").pressSequentially("Ernesto", { delay: 40 });
    await expect(page.getByText("No se encontraron usuarios")).toBeVisible();
  });

  for (const rol of ["participante", "empresa"] as const) {
    test(`HU-63 / HU-65: ${rol} recibe el aviso, ve el detalle y no puede crear ni editar`, async ({ comoRol }) => {
      const page = await comoRol(rol);
      await expect(await avisos(page, `Nuevo evento: ${TITULO}`)).toHaveCount(1);

      await abrirDia(page);
      await expect(page.getByRole("button", { name: "Nuevo evento" })).toHaveCount(0);
      await evento(page, TITULO).click();
      const detalle = page.getByRole("dialog", { name: TITULO });
      await expect(detalle).toContainText("Diana Docente");
      await expect(detalle).toContainText("Salón principal");
      await expect(detalle).toContainText("Traer cuaderno");
      await expect(detalle.getByRole("button", { name: "Editar" })).toHaveCount(0);
      await expect(detalle.getByRole("button", { name: "Eliminar" })).toHaveCount(0);
      expect(await pedir(page, "POST", "/calendar/events", { title: "x" })).toBe(403);
    });
  }

  test("HU-63: quien no creó el evento ni está invitado no lo ve, aunque sea administración", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await abrirDia(page);
    await expect(page.getByRole("button", { name: "Nuevo evento" })).toBeVisible();
    await expect(evento(page, TITULO)).toHaveCount(0);
  });

  test("HU-63: el docente externo no entra al calendario", async ({ comoRol }) => {
    const page = await comoRol("docente_externo");
    await page.goto("/dashboard/calendario");
    await expect(page).toHaveURL(/\/dashboard\/mis-contenidos/);
    const ahora = encodeURIComponent(new Date().toISOString());
    expect(await pedir(page, "GET", `/calendar/events?from=${ahora}&to=${ahora}`)).toBe(403);
    expect(await pedir(page, "GET", "/users/invitables?q=paula")).toBe(403);
  });

  test("HU-63: vistas de mes, semana y día, períodos y día actual resaltado", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await abrirDia(page);
    await page.getByRole("button", { name: "Semana", exact: true }).click();
    await expect(page.locator(".lista.semana .dia")).toHaveCount(7);
    await expect(evento(page, TITULO).first()).toBeVisible();
    await page.getByRole("button", { name: "Período siguiente" }).click();
    await expect(evento(page, TITULO)).toHaveCount(0);
    await page.getByRole("button", { name: "Período anterior" }).click();
    await expect(evento(page, TITULO).first()).toBeVisible();

    await page.getByRole("button", { name: "Mes", exact: true }).click();
    await page.getByRole("button", { name: "Hoy", exact: true }).click();
    await expect(page.locator(".mes .dia.hoy .numero")).toHaveText(diaHoy());
  });

  test("HU-63: en un celular el calendario no se sale de la pantalla", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await page.setViewportSize({ width: 375, height: 740 });
    await abrirDia(page);
    for (const vista of ["Día", "Semana", "Mes"]) {
      await page.getByRole("button", { name: vista, exact: true }).click();
      const sobra = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(sobra, `vista ${vista}`).toBeLessThanOrEqual(0);
    }
  });

  test("accesibilidad (WCAG 2.1 AA): calendario", async ({ comoRol }) => {
    const page = await comoRol("docente");
    await abrirDia(page);
    for (const vista of ["Día", "Mes"]) {
      await page.getByRole("button", { name: vista, exact: true }).click();
      await expect(page.locator(".page-container [aria-busy]")).toHaveAttribute("aria-busy", "false");
      const { violations } = await new AxeBuilder({
        page: page as unknown as ConstructorParameters<typeof AxeBuilder>[0]["page"],
      })
        .include("app-calendario")
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
        .analyze();
      const graves = violations.filter((v) => v.impact === "serious" || v.impact === "critical");
      expect(graves.map((v) => `${v.id}: ${v.help}`), `vista ${vista}`).toEqual([]);
    }
  });

  test("HU-65: el recordatorio llega una sola vez", async ({ comoRol }) => {
    dispararRecordatorios();
    dispararRecordatorios();
    const page = await comoRol("participante");
    await expect(await avisos(page, `Recordatorio: ${TITULO}`)).toHaveCount(1);
  });

  test("HU-65: la empresa desactiva los avisos del calendario en su configuración", async ({ comoRol }) => {
    const page = await comoRol("empresa");
    await page.goto("/dashboard/notificaciones");
    await page.getByRole("tab", { name: "Configuración de preferencias" }).click();
    await expect(page.locator(".pref-category-title", { hasText: "Calendario" })).toBeVisible();
    const tarjeta = page.locator(".preference-card", { hasText: "Calendario" });
    for (const interruptor of await tarjeta.getByRole("switch").all()) {
      if (await interruptor.isChecked()) await interruptor.locator("xpath=ancestor::p-toggleswitch").click();
    }
    await expect(tarjeta.getByText("Ninguna", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Guardar cambios" }).click();
    await expect(page.getByText("Configuración de notificaciones guardada con éxito.")).toBeVisible();
    await page.reload();
    await page.getByRole("tab", { name: "Configuración de preferencias" }).click();
    await expect(tarjeta.getByText("Ninguna", { exact: true })).toBeVisible();
  });

  test("HU-64 / HU-65: el docente edita el evento; se avisa a la participante y no a la empresa", async ({ comoRol }) => {
    const docente = await comoRol("docente");
    await abrirDia(docente);
    await evento(docente, TITULO).click();
    await docente.getByRole("dialog", { name: TITULO }).getByRole("button", { name: "Editar" }).click();
    const dialogo = docente.getByRole("dialog", { name: "Editar evento" });
    await expect(dialogo.locator(".p-chip")).toHaveCount(2);
    await dialogo.getByLabel("Título").fill(TITULO_EDITADO);
    await dialogo.getByRole("button", { name: "Guardar evento" }).click();
    await expect(docente.getByText("Evento modificado", { exact: true })).toBeVisible();

    const participante = await comoRol("participante");
    await expect(await avisos(participante, `Evento modificado: ${TITULO_EDITADO}`)).toHaveCount(1);
    await abrirDia(participante);
    await expect(evento(participante, TITULO_EDITADO)).toBeVisible();

    const empresa = await comoRol("empresa");
    await expect(await avisos(empresa, `Evento modificado: ${TITULO_EDITADO}`)).toHaveCount(0);
    // Se vuelven a activar para no condicionar otras corridas.
    const todo = { category: "calendar", email_enabled: true, push_enabled: true, in_app_enabled: true };
    expect(await pedir(empresa, "POST", "/notifications/preferences", todo)).toBe(200);
  });

  test("HU-64 / HU-65: el docente elimina el evento; desaparece y se avisa la cancelación", async ({ comoRol }) => {
    const docente = await comoRol("docente");
    await abrirDia(docente);
    await evento(docente, TITULO_EDITADO).click();
    await docente.getByRole("dialog", { name: TITULO_EDITADO }).getByRole("button", { name: "Eliminar" }).click();
    await docente.getByRole("alertdialog").getByRole("button", { name: "Eliminar" }).click();
    await expect(docente.getByText("Evento eliminado", { exact: true })).toBeVisible();
    await expect(evento(docente, TITULO_EDITADO)).toHaveCount(0);

    const participante = await comoRol("participante");
    await expect(await avisos(participante, `Evento cancelado: ${TITULO_EDITADO}`)).toHaveCount(1);
    await abrirDia(participante);
    await expect(evento(participante, TITULO_EDITADO)).toHaveCount(0);
  });
});

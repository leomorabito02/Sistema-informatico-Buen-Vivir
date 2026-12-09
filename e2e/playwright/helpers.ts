import { expect, type Locator, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import path from "node:path";

const RAIZ_REPO = path.resolve(__dirname, "..", "..");

/** Sufijo único por corrida, para que los datos de una corrida no choquen con otra. */
export function unico(): string {
  return Date.now().toString(36) + Math.floor(Math.random() * 1296).toString(36);
}

/** Completa el login y aprieta Continuar. No espera a ninguna pantalla en particular. */
export async function completarLogin(page: Page, email: string, password: string): Promise<void> {
  await page.goto("/login");
  await page.waitForLoadState("networkidle");
  const campoEmail = page.locator('input[formControlName="email"]');
  const campoPassword = page.locator('input[formControlName="password"]');
  // La pantalla puede reiniciar el formulario al terminar de cargar: se
  // vuelve a completar hasta que los dos campos queden con su valor.
  await expect(async () => {
    await campoEmail.fill(email);
    await campoPassword.fill(password);
    await expect(campoEmail).toHaveValue(email, { timeout: 500 });
    await expect(campoPassword).toHaveValue(password, { timeout: 500 });
  }).toPass({ timeout: 10_000 });
  await page.getByRole("button", { name: "Continuar", exact: true }).click();
}

/** Login completo hasta el dashboard. */
export async function iniciarSesion(page: Page, email: string, password: string): Promise<void> {
  await completarLogin(page, email, password);
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });
}

/**
 * Marca el email de un usuario como verificado en el Postgres del stack e2e.
 * Reemplaza el clic en el enlace del email, que en e2e no se envía (sin
 * Resend ni internet) y cuyo código solo viaja en el email (en la base queda
 * su hash). Solo puede tocar el contenedor e2e-postgres.
 */
export function simularClicEnEmailDeVerificacion(userId: string): void {
  sqlAuthE2E(userId, `UPDATE users SET is_email_verified = true WHERE user_id = '${userId}'`);
}

/** Corre una sentencia en la base auth del contenedor e2e-postgres (nunca en otra). */
function sqlAuthE2E(userId: string, sentencia: string): void {
  if (!/^usr-[A-Za-z0-9]+$/.test(userId)) {
    throw new Error(`user_id inesperado: ${userId}`);
  }
  execFileSync(
    "docker",
    [
      "exec", contenedorPostgresE2E(),
      "psql", "-U", "e2e", "-d", "auth", "-v", "ON_ERROR_STOP=1", "-q", "-c", sentencia,
    ],
    { cwd: RAIZ_REPO, stdio: "pipe" },
  );
}

function contenedorPostgresE2E(): string {
  // Se busca el contenedor por su etiqueta de servicio y no con "docker compose
  // exec": compose lee todo el archivo y exige los .env del stack habitual,
  // que en CI no existen.
  const contenedores = execFileSync(
    "docker",
    ["ps", "-q", "--filter", "label=com.docker.compose.service=e2e-postgres"],
    { cwd: RAIZ_REPO, encoding: "utf-8" },
  ).trim().split(/\s+/).filter(Boolean);
  if (contenedores.length !== 1) {
    throw new Error(`se esperaba un solo contenedor e2e-postgres y hay ${contenedores.length}`);
  }
  return contenedores[0];
}

/**
 * Hace lo que en GCP hace la tarea programada: pedir los recordatorios del
 * calendario. El gateway no publica esa ruta, así que se llama desde la red
 * interna del stack e2e.
 */
export function dispararRecordatorios(): void {
  execFileSync(
    "docker",
    [
      "exec", contenedorPostgresE2E(),
      "wget", "-qO-", "--post-data=", "http://notifications-service:8080/internal/calendar/reminders",
    ],
    { cwd: RAIZ_REPO, stdio: "pipe" },
  );
}

export type Persona = { email: string; password: string; nombre: string; apellido: string; userId: string };

/**
 * Participante nueva para una corrida, ya verificada y aprobada. Es solo
 * preparación: el registro y la aprobación por pantalla los prueba
 * 01-registro.spec.ts. Se registra por la API del gateway e2e (así sus datos
 * quedan cifrados como en el sistema real) y se aprueba en el Postgres e2e.
 */
export async function crearParticipanteDePrueba(): Promise<Persona> {
  const id = unico();
  const p: Persona = {
    email: `bv.e2e.${id}@gmail.com`,
    password: "Participante-E2e#1",
    nombre: "Paz",
    apellido: `Ficha${id}`,
    userId: "",
  };
  const res = await fetch("http://localhost:18080/api/v1/auth/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      first_name: p.nombre, last_name: p.apellido, email: p.email,
      phone: "3511234567", password: p.password, role: "participant",
    }),
  });
  if (res.status !== 201) throw new Error(`registro de participante: ${res.status} ${await res.text()}`);
  p.userId = (await res.json()).user_id;
  simularClicEnEmailDeVerificacion(p.userId);
  sqlAuthE2E(p.userId, `UPDATE participants SET approval_status = 'approved' WHERE user_id = '${p.userId}'`);
  return p;
}

/** Elige una opción de un p-select de PrimeNG. */
export async function elegir(page: Page, select: Locator, opcion: string): Promise<void> {
  // Espera a que se cierre la lista de una elección anterior (tiene animación).
  await expect(page.getByRole("listbox")).toHaveCount(0);
  await select.click();
  await page.getByRole("option", { name: opcion, exact: true }).click();
  await expect(page.getByRole("listbox")).toHaveCount(0);
}

/** Fecha de hoy como dd/mm/aaaa. */
export function hoyDMY(): string {
  const hoy = new Date();
  return [hoy.getDate(), hoy.getMonth() + 1].map((n) => String(n).padStart(2, "0")).join("/") + "/" + hoy.getFullYear();
}

/**
 * Escribe una fecha en un p-datepicker. Tecla por tecla (no toma el valor con
 * fill()) y con reintento, porque a veces pierde teclas. Tab cierra el
 * calendario (Escape cerraría el diálogo que lo contiene).
 */
export async function escribirFecha(page: Page, campo: Locator, fecha: string): Promise<void> {
  await expect(async () => {
    await campo.clear();
    await campo.pressSequentially(fecha, { delay: 40 });
    await campo.press("Tab");
    await expect(campo).toHaveValue(fecha, { timeout: 1_000 });
  }).toPass({ timeout: 15_000 });
  await expect(page.locator(".p-datepicker-panel")).toHaveCount(0);
}

/**
 * Clic que tiene que llevar a otra pantalla. Si la lista se estaba
 * redibujando (por ejemplo, después de filtrar), el clic puede caer en un
 * elemento que Angular reemplaza y no navegar: se reintenta hasta que la
 * dirección cambia.
 */
export async function clicYNavegar(page: Page, objetivo: Locator, url: RegExp): Promise<void> {
  await expect(async () => {
    // Puede haber navegado con el clic anterior (si la pantalla tardó).
    if (!url.test(page.url())) await objetivo.click({ timeout: 2_000 });
    await expect(page).toHaveURL(url, { timeout: 5_000 });
  }).toPass({ timeout: 20_000 });
}

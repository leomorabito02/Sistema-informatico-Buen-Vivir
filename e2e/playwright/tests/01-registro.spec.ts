import type { Page } from "@playwright/test";
import { test, expect, menuLateral, type ComoRol } from "../fixtures";
import { completarLogin, iniciarSesion, simularClicEnEmailDeVerificacion, unico } from "../helpers";
import { USUARIOS } from "../usuarios";

// HU-01 (registro), HU-12 (aprobación de voluntarios) y HU-38 (cuenta de
// empresa con aprobación): una persona se registra, queda pendiente y el
// administrador decide.

const PASSWORD = "Registro-E2e#1";

type Registro = { nombre: string; apellido: string; email: string; userId: string };

const ROLE_LABEL: Record<"participant" | "volunteer" | "company", string> = {
  participant: "Participante",
  volunteer: "Voluntario",
  company: "Empresa",
};

async function seleccionarRolEnCarrusel(page: Page, rol: "participant" | "volunteer" | "company"): Promise<void> {
  const activeCard = page.locator('.role-slide-card[aria-hidden="false"]');
  await activeCard.getByRole("button", { name: `Ver rol ${ROLE_LABEL[rol]}`, exact: true }).click();
  await activeCard.locator(".role-choose-btn").click();
}

async function registrarse(page: Page, rol: "volunteer" | "company", emailOverride?: string): Promise<Registro> {
  const id = unico();
  const r: Registro = {
    nombre: "E2E",
    apellido: (rol === "company" ? "Empresa" : "Voluntario") + id,
    email: emailOverride ?? `e2e.registro.${id}@example.com`,
    userId: "",
  };
  await page.goto("/register");
  await page.locator('input[formControlName="firstName"]').fill(r.nombre);
  await page.locator('input[formControlName="lastName"]').fill(r.apellido);
  await page.locator('input[formControlName="email"]').fill(r.email);
  await page.locator('input[formControlName="phone"]').fill("3511234567");
  await seleccionarRolEnCarrusel(page, rol);
  if (rol === "company") {
    // La empresa se registra con CUIT obligatorio (dígito verificador válido).
    await page.locator("#cuit").fill("30-71234567-1");
  }
  await page.locator('input[formControlName="password"]').fill(PASSWORD);
  await page.locator('input[formControlName="confirmPassword"]').fill(PASSWORD);
  await page.locator("#terms").check();

  const respuesta = page.waitForResponse((res) => res.url().endsWith("/api/v1/auth/register"));
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  const res = await respuesta;
  expect(res.status(), "el registro responde 201").toBe(201);
  r.userId = (await res.json()).user_id;

  await expect(page.getByText("Cuenta pendiente de aprobación")).toBeVisible();
  return r;
}

async function decidirComoAdmin(admin: Page, r: Registro, decision: "Aprobar" | "Rechazar"): Promise<void> {
  const nombre = `${r.nombre} ${r.apellido}`;
  await admin.goto("/dashboard/usuarios");
  await admin.getByLabel("Buscar usuarios").fill(r.apellido);
  await admin.getByRole("button", { name: `${decision} la cuenta de ${nombre}` }).click();
  await admin.getByRole("alertdialog").getByRole("button", { name: decision, exact: true }).click();
  await expect(admin.getByText(decision === "Aprobar" ? "Cuenta aprobada" : "Cuenta rechazada")).toBeVisible();
}

test.describe("HU-01 / HU-12 / HU-38: registro y aprobación", () => {
  test("HU-12: un voluntario se registra, queda pendiente y entra cuando el admin lo aprueba", async ({ page, comoRol }: { page: Page; comoRol: ComoRol }) => {
    const r = await registrarse(page, "volunteer");
    simularClicEnEmailDeVerificacion(r.userId);

    await completarLogin(page, r.email, PASSWORD);
    await expect(page).toHaveURL(/\/pending-approval/);
    await expect(page.getByRole("heading", { name: "Solicitud pendiente de aprobación" })).toBeVisible();

    await decidirComoAdmin(await comoRol("admin"), r, "Aprobar");

    await iniciarSesion(page, r.email, PASSWORD);
    await expect(menuLateral(page)).toHaveText(USUARIOS.voluntario.menu);
  });

  test("HU-38: una empresa se registra, queda pendiente y entra cuando el admin la aprueba", async ({ page, comoRol }: { page: Page; comoRol: ComoRol }) => {
    const r = await registrarse(page, "company");
    simularClicEnEmailDeVerificacion(r.userId);

    await completarLogin(page, r.email, PASSWORD);
    await expect(page).toHaveURL(/\/pending-approval/);

    await decidirComoAdmin(await comoRol("admin"), r, "Aprobar");

    await iniciarSesion(page, r.email, PASSWORD);
    await expect(menuLateral(page)).toHaveText(USUARIOS.empresa.menu);
  });

  test("HU-12: si el admin rechaza la cuenta, la persona queda eliminada y no puede entrar al sistema", async ({ page, comoRol }: { page: Page; comoRol: ComoRol }) => {
    const r = await registrarse(page, "volunteer");
    simularClicEnEmailDeVerificacion(r.userId);

    const admin = await comoRol("admin");
    await decidirComoAdmin(admin, r, "Rechazar");
    await expect(admin.getByRole("table")).toBeVisible();
    await expect(admin.getByRole("table").getByText(`${r.nombre} ${r.apellido}`)).toHaveCount(0);
    await expect(admin.getByText("No se encontraron usuarios que coincidan con la búsqueda.")).toBeVisible();

    await completarLogin(page, r.email, PASSWORD);
    await expect(page).toHaveURL(/\/login/);
    await expect(page).not.toHaveURL(/\/dashboard/);
    await expect(page.getByText(/no existe ninguna cuenta registrada/i)).toBeVisible();

    // Al quedar eliminada la cuenta rechazada, el mismo correo puede volver a registrarse.
    const reintento = await registrarse(page, "volunteer", r.email);
    expect(reintento.userId).not.toBe(r.userId);
    await decidirComoAdmin(admin, reintento, "Rechazar");
  });

  test("HU-12: rechazar una cuenta pendiente desde el modal de edición también la elimina", async ({ page, comoRol }: { page: Page; comoRol: ComoRol }) => {
    const r = await registrarse(page, "volunteer");
    const nombre = `${r.nombre} ${r.apellido}`;

    const admin = await comoRol("admin");
    await admin.goto("/dashboard/usuarios");
    await admin.getByLabel("Buscar usuarios").fill(r.apellido);
    await admin.getByRole("button", { name: `Editar a ${nombre}` }).click();
    await admin.locator("#editRoleStatus").selectOption("rejected");
    await admin.getByRole("button", { name: "Guardar cambios" }).click();
    await admin.getByRole("alertdialog").getByRole("button", { name: "Rechazar", exact: true }).click();
    await expect(admin.getByText("Cuenta rechazada")).toBeVisible();
    await expect(admin.getByRole("table")).toBeVisible();
    await expect(admin.getByRole("table").getByText(nombre)).toHaveCount(0);
    await expect(admin.getByText("No se encontraron usuarios que coincidan con la búsqueda.")).toBeVisible();
  });

  test("HU-01: un participante no puede registrarse con un email que no sea Gmail", async ({ page }: { page: Page }) => {
    await page.goto("/register");
    await seleccionarRolEnCarrusel(page, "participant");
    await page.locator('input[formControlName="firstName"]').fill("E2E");
    await page.locator('input[formControlName="lastName"]').fill("SinGmail");
    await page.locator('input[formControlName="email"]').fill(`e2e.${unico()}@example.com`);
    await page.locator('input[formControlName="phone"]').fill("3511234567");
    await page.locator('input[formControlName="password"]').fill(PASSWORD);
    await page.locator('input[formControlName="confirmPassword"]').fill(PASSWORD);
    await page.locator("#terms").check();

    await expect(page.getByText("Los participantes se registran con una cuenta de Gmail.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Crear cuenta" })).toBeDisabled();
  });
});

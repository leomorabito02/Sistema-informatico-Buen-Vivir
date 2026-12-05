import { test, expect, menuLateral } from "../fixtures";
import { ROLES, USUARIOS } from "../usuarios";

// HU-02 (inicio de sesión) y HU-06 (vistas por rol): cada rol entra y ve
// solo las secciones de su menú.
test.describe("HU-02 / HU-06: menú según el rol", () => {
  for (const rol of ROLES) {
    test(`${rol} ve solo su menú`, async ({ comoRol }) => {
      const page = await comoRol(rol);
      await page.goto("/dashboard");
      await expect(page.getByRole("complementary", { name: "Menú principal" })).toBeVisible();
      await expect(menuLateral(page)).toHaveText(USUARIOS[rol].menu);
    });
  }
});

// HU-06: entrar por URL a una pantalla de otro rol no muestra la pantalla.
test.describe("HU-06: acceso por URL a pantallas de otro rol", () => {
  test("participante que entra a Auditoría es devuelto con acceso denegado", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await page.goto("/dashboard/auditoria");
    await expect(page).toHaveURL(/\/dashboard\?acceso=denegado/);
  });

  test("empresa que entra a Gestión de cursos es devuelta con acceso denegado", async ({ comoRol }) => {
    const page = await comoRol("empresa");
    await page.goto("/dashboard/gestion-cursos");
    await expect(page).toHaveURL(/\/dashboard\?acceso=denegado/);
  });

  test("sin sesión, una pantalla interna lleva al login", async ({ page }) => {
    await page.goto("/dashboard/usuarios");
    await expect(page).toHaveURL(/\/login/);
  });
});

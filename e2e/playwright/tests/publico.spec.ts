import { test, expect } from "../fixtures";

// Páginas que se ven sin iniciar sesión.
test.describe("Páginas públicas", () => {
  test("la landing muestra el nombre del centro", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1, name: "Buen Vivir" })).toBeVisible();
    await expect(page.locator(".hero-subtitle")).toContainText("Centro de Ecología Integral");
  });

  test("HU-50: las campañas publicadas se ven sin sesión", async ({ page }) => {
    await page.goto("/campanas-publico");
    await expect(page.getByRole("heading", { level: 1, name: "Campañas del centro" })).toBeVisible();
    await expect(page).toHaveURL(/\/campanas-publico/);
  });

  test("el login carga con email, contraseña y botón de ingreso", async ({ page }) => {
    await page.goto("/login");
    await expect(page.getByRole("heading", { name: "Iniciar sesión" })).toBeVisible();
    await expect(page.locator('input[formControlName="email"]')).toBeVisible();
    await expect(page.locator('input[formControlName="password"]')).toBeVisible();
    await expect(page.getByRole("button", { name: "Continuar", exact: true })).toBeVisible();
  });
});

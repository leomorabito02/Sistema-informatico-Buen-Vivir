import { statSync } from "node:fs";
import { test, expect } from "../fixtures";
import { elegir } from "../helpers";

// Dashboard de indicadores (HU-52 a HU-55): los indicadores llegan de todos
// los servicios, hay gráficas de evolución, los filtros funcionan y el
// reporte se exporta en PDF y queda en el historial.

test.describe("Dashboard de indicadores", () => {
  test("HU-52: el administrador ve los indicadores de todos los módulos, con valores", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await page.goto("/dashboard/indicadores");
    await expect(page.getByText("Indicadores actualizados.")).toBeAttached();
    const tarjetas = page.locator("app-kpi-card");
    await expect(tarjetas).toHaveCount(10);
    // Ningún indicador "no disponible": todos los servicios respondieron.
    await expect(page.locator(".kpi-valor-nd")).toHaveCount(0);
    for (const titulo of ["Participantes activos", "Cursos en desarrollo", "Inserciones laborales", "Fichas activas"]) {
      const tarjeta = tarjetas.filter({ hasText: titulo });
      await expect(tarjeta.locator(".kpi-valor")).toHaveText(/^\d+$/);
    }
    // Paula Participante existe siempre (la crea la siembra).
    const participantes = await tarjetas.filter({ hasText: "Participantes activos" }).locator(".kpi-valor").innerText();
    expect(Number(participantes)).toBeGreaterThanOrEqual(1);
  });

  test("HU-53: se muestran las gráficas de evolución mensual", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await page.goto("/dashboard/indicadores");
    await expect(page.getByRole("heading", { name: "Evolución mensual" })).toBeVisible();
    const graficas = page.locator("app-grafica-evolucion");
    await expect(graficas.first()).toBeVisible();
    expect(await graficas.count()).toBeGreaterThanOrEqual(1);
    await expect(graficas.first().locator("canvas, svg").first()).toBeVisible();
  });

  test("HU-54: los filtros por período y módulo se aplican y se pueden limpiar", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await page.goto("/dashboard/indicadores");
    await expect(page.getByText("Indicadores actualizados.")).toBeAttached();
    const chips = page.getByRole("list", { name: "Filtros activos" });

    await page.getByRole("group", { name: "Accesos rápidos de período" }).getByRole("button", { name: "Último mes" }).click();
    await elegir(page, page.locator('p-select[inputid="filtroModulo"]'), "Educación");
    await expect(chips).toContainText("Educación");
    await expect(page.getByText("Indicadores actualizados.")).toBeAttached();
    await expect(page.locator("app-kpi-card").filter({ hasText: "Cursos en desarrollo" })).toBeVisible();

    await page.getByRole("button", { name: "Limpiar filtros" }).click();
    await expect(chips).not.toContainText("Educación");
  });

  test("HU-55: el reporte se exporta en PDF y queda en el historial", async ({ comoRol }, testInfo) => {
    const page = await comoRol("admin");
    await page.goto("/dashboard/indicadores");
    const boton = page.getByRole("button", { name: "Exportar PDF" });
    await expect(boton).toBeEnabled({ timeout: 20_000 });
    const [descarga] = await Promise.all([page.waitForEvent("download"), boton.click()]);
    expect(descarga.suggestedFilename()).toMatch(/^reporte-dashboard-.*\.pdf$/);
    const ruta = testInfo.outputPath(descarga.suggestedFilename());
    await descarga.saveAs(ruta);
    expect(statSync(ruta).size, "el PDF no está vacío").toBeGreaterThan(1000);
    // "Reporte exportado" (y no "Reporte descargado") = quedó guardado en el historial.
    await expect(page.getByText("Reporte exportado", { exact: true })).toBeVisible();
  });
});

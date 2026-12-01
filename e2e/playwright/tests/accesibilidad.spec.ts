import AxeBuilder from "@axe-core/playwright";
import { test, expect } from "../fixtures";

// Auditoría de accesibilidad con axe-core (WCAG 2.1 A y AA). El resultado
// completo queda adjunto en el reporte; la prueba falla solo si hay
// problemas de impacto "serious" o "critical".
const PAGINAS = [
  { nombre: "login", ruta: "/login" },
  { nombre: "landing", ruta: "/" },
];

for (const { nombre, ruta } of PAGINAS) {
  test(`accesibilidad (WCAG 2.1 AA): ${nombre}`, async ({ page }, testInfo) => {
    await page.goto(ruta);
    await page.waitForLoadState("networkidle");
    const resultado = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();

    await testInfo.attach(`axe-${nombre}.json`, {
      body: JSON.stringify(resultado.violations, null, 2),
      contentType: "application/json",
    });

    const graves = resultado.violations
      .filter((v) => v.impact === "serious" || v.impact === "critical")
      .map((v) => `${v.impact}: ${v.id} (${v.nodes.length} elementos) — ${v.help}`);
    expect(graves, "Problemas graves de accesibilidad").toEqual([]);
  });
}

import { defineConfig, devices } from "@playwright/test";

// Única dirección permitida: el frontend del stack e2e. global-setup.ts se
// niega a correr con cualquier otra.
export const BASE_URL = "http://localhost:14200";

export default defineConfig({
  testDir: "./tests",
  globalSetup: "./global-setup.ts",
  // Las pruebas comparten la misma base de datos: de a una y en orden.
  workers: 1,
  fullyParallel: false,
  retries: 0,
  timeout: 30_000,
  expect: { timeout: 10_000 },
  reporter: [
    ["list"],
    ["html", { outputFolder: "reporte/html", open: "never" }],
    ["json", { outputFile: "reporte/resultado.json" }],
  ],
  use: {
    baseURL: BASE_URL,
    viewport: { width: 1280, height: 800 },
    locale: "es-AR",
    timezoneId: "America/Argentina/Cordoba",
    screenshot: "only-on-failure",
    trace: "retain-on-failure",
    video: "retain-on-failure",
  },
  // Se usa el Chrome instalado: el Chromium que trae Playwright 1.48 (v130)
  // no guarda las cookies de sesión (__Host-, Secure) en http://localhost.
  projects: [
    {
      name: "chrome",
      use: { ...devices["Desktop Chrome"], channel: "chrome", viewport: { width: 1280, height: 800 } },
    },
  ],
});

import { chromium, expect, type FullConfig } from "@playwright/test";
import { spawnSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import path from "node:path";
import { BASE_URL } from "./playwright.config";
import { bloqueados, soloStackE2E } from "./red";
import { PASSWORD, ROLES, USUARIOS, sesion } from "./usuarios";

const RAIZ_REPO = path.resolve(__dirname, "..", "..");

/** Corre e2e/verificar_aislamiento.py; si falla, no corre ninguna prueba. */
function verificarAislamiento(): void {
  for (const py of ["python", "python3", "py"]) {
    const r = spawnSync(py, ["e2e/verificar_aislamiento.py"], {
      cwd: RAIZ_REPO,
      encoding: "utf-8",
      env: { ...process.env, PYTHONIOENCODING: "utf-8" },
    });
    if (r.error) continue; // ese nombre de Python no existe: probar el siguiente
    process.stdout.write(r.stdout);
    if (r.status !== 0) {
      throw new Error("El control de aislamiento falló: no se corre ninguna prueba.\n" + r.stdout + r.stderr);
    }
    return;
  }
  throw new Error("No encontré Python (python, python3 ni py) para correr el control de aislamiento.");
}

export default async function globalSetup(config: FullConfig): Promise<void> {
  const baseURL = config.projects[0].use.baseURL;
  if (baseURL !== BASE_URL) {
    throw new Error(`Las pruebas solo corren contra ${BASE_URL} (se configuró ${baseURL}).`);
  }
  verificarAislamiento();

  // Login por pantalla una vez por rol; las pruebas reusan la sesión guardada.
  mkdirSync(path.join(__dirname, ".auth"), { recursive: true });
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const rol of ROLES) {
      const context = await browser.newContext({ baseURL });
      await soloStackE2E(context);
      const page = await context.newPage();
      await page.goto("/login");
      await page.locator('input[formControlName="email"]').fill(USUARIOS[rol].email);
      await page.locator('input[formControlName="password"]').fill(PASSWORD);
      await page.getByRole("button", { name: "Continuar", exact: true }).click();
      try {
        await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });
      } catch {
        const avisos = await page.locator(".p-message, [role=alert], .p-toast-message").allInnerTexts();
        throw new Error(
          `No se pudo iniciar sesión como ${rol} (${USUARIOS[rol].email}). ¿Se corrió la siembra?\n` +
            `  Quedó en: ${page.url()}\n` +
            `  Avisos en pantalla: ${avisos.join(" | ") || "(ninguno)"}\n` +
            `  Pedidos bloqueados por el navegador: ${[...new Set(bloqueados)].join(", ") || "(ninguno)"}`,
        );
      }
      await context.storageState({ path: path.join(__dirname, sesion(rol)) });
      await context.close();
    }
  } finally {
    await browser.close();
  }
}

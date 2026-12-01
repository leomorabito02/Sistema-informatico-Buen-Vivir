import type { BrowserContext } from "@playwright/test";

// El navegador solo puede hablar con el stack e2e: frontend, gateway y
// Contentful falso. Todo lo demás (Google Maps, fuentes, el Worker de
// Cloudflare, testing o producción) se corta antes de salir.
const PERMITIDOS = new Set(["localhost:14200", "localhost:18080", "localhost:18095"]);

export const bloqueados: string[] = [];

export async function soloStackE2E(context: BrowserContext): Promise<void> {
  await context.route("**/*", (route) => {
    const url = new URL(route.request().url());
    if (url.protocol === "data:" || url.protocol === "blob:" || PERMITIDOS.has(url.host)) {
      return route.continue();
    }
    bloqueados.push(url.origin);
    return route.abort("blockedbyclient");
  });
  // Sin el cartel de cookies tapando la pantalla.
  await context.addInitScript(() => {
    try {
      window.localStorage.setItem("cookie_consent", "accepted");
    } catch {
      /* sin localStorage: el cartel aparece pero no rompe nada */
    }
  });
}

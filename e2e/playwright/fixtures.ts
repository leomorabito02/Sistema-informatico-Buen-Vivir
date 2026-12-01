import { test as base, expect, type Page } from "@playwright/test";
import { soloStackE2E } from "./red";
import { sesion, type Rol } from "./usuarios";

// test con el bloqueo de red aplicado a todas las páginas, y un helper para
// abrir una página ya logueada con un rol.
export const test = base.extend<{ comoRol: (rol: Rol) => Promise<Page> }>({
  context: async ({ context }, use) => {
    await soloStackE2E(context);
    await use(context);
  },
  comoRol: async ({ browser }, use) => {
    const abiertos: Array<() => Promise<void>> = [];
    await use(async (rol: Rol) => {
      const ctx = await browser.newContext({ storageState: sesion(rol) });
      await soloStackE2E(ctx);
      abiertos.push(() => ctx.close());
      return ctx.newPage();
    });
    for (const cerrar of abiertos) await cerrar();
  },
});

export { expect };

/** Etiquetas de primer nivel de la barra lateral. */
export function menuLateral(page: Page) {
  return page.locator("nav.sidebar-nav li.nav-entry > .nav-item .nav-label");
}

import { TestBed } from "@angular/core/testing";
import { PrimeNG } from "primeng/config";
import { TRADUCCION_PRIMENG } from "./primeng-traduccion";

describe("TRADUCCION_PRIMENG", () => {
  // PrimeNG reemplaza el grupo "aria" entero: si falta una clave, ese
  // componente queda sin nombre para los lectores de pantalla.
  it("tiene todas las claves aria que trae PrimeNG", () => {
    const porDefecto = Object.keys(
      TestBed.inject(PrimeNG).translation.aria ?? {},
    );
    const nuestras = Object.keys(TRADUCCION_PRIMENG.aria ?? {});

    expect(porDefecto.length).toBeGreaterThan(0);
    expect(porDefecto.filter((k) => !nuestras.includes(k))).toEqual([]);
  });

  it("nombra en español la X de los avisos y los botones del paginador", () => {
    const aria = TRADUCCION_PRIMENG.aria!;
    expect(aria.close).toBe("Cerrar");
    expect(aria.nextPageLabel).toBe("Página siguiente");
    expect(aria.firstPageLabel).toBe("Primera página");
  });
});

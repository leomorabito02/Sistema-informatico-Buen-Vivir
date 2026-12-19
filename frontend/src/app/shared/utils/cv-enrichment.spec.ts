import {
  INSTITUCION_CENTRO,
  NIVEL_HABILIDAD_CENTRO,
  conCursosDelCentro,
  conHabilidadesDelCentro,
  nombresDeHabilidades,
} from "./cv-enrichment";

describe("cv-enrichment", () => {
  it("merges and deduplicates center skills", () => {
    // Arrange
    const manual = [{ id: "1", name: "Compostaje", level: "Avanzado" }];
    const center = ["compostaje", "Riego por goteo", " "];

    // Act
    const result = conHabilidadesDelCentro(manual, center);

    // Assert
    expect(result).toHaveSize(2);
    expect(result[0].name).toBe("Compostaje");
    expect(result[1]).toEqual(
      jasmine.objectContaining({
        name: "Riego por goteo",
        level: NIVEL_HABILIDAD_CENTRO,
      }),
    );
  });

  it("returns sorted unique skill names", () => {
    // Arrange
    const input = [
      { nombre: "Riego" },
      { nombre: "Compost" },
      { nombre: "Riego" },
    ];

    // Act
    const result = nombresDeHabilidades(input);

    // Assert
    expect(result).toEqual(["Compost", "Riego"]);
  });

  it("merges finalized center courses into education without duplicates", () => {
    // Arrange
    const manual = [
      {
        id: "e1",
        institution: INSTITUCION_CENTRO,
        degree: "Huerta Orgánica",
        field: "",
        startDate: "2026-01",
        endDate: "2026-04",
        grade: "Finalizado",
        status: "Finalizado",
      },
    ];
    const finalized = [
      {
        cursoId: "c1",
        titulo: "Huerta orgánica",
        area: "Agroecología",
        fechaInscripcion: "2026-01-10T00:00:00Z",
        fechaFinalizacion: "2026-04-20T00:00:00Z",
      },
      {
        cursoId: "c2",
        titulo: "Carpintería Solar",
        area: "Oficios",
        fechaInscripcion: "2026-05-01T00:00:00Z",
        fechaFinalizacion: "2026-07-15T00:00:00Z",
      },
    ];

    // Act
    const result = conCursosDelCentro(manual, finalized);

    // Assert
    expect(result).toHaveSize(2);
    expect(result[1]).toEqual(
      jasmine.objectContaining({
        institution: INSTITUCION_CENTRO,
        degree: "Carpintería Solar",
        field: "Oficios",
        startDate: "2026-05",
        endDate: "2026-07",
        status: "Finalizado",
      }),
    );
  });
});

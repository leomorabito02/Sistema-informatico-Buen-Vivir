import { Activity } from "../../core/models/education.model";
import {
  generarCsv,
  generarPdf,
  reporteAsistenciaCurso,
  reporteAsistenciaGeneral,
} from "./reporte-asistencia";

async function leer(blob: Blob): Promise<string> {
  return new TextDecoder("utf-8", { ignoreBOM: true }).decode(
    await blob.arrayBuffer(),
  );
}

describe("reporte-asistencia", () => {
  it("arma el reporte general con observaciones y el resumen del período", () => {
    const t = reporteAsistenciaGeneral(
      [
        {
          fecha: "2026-09-01",
          participanteId: "p1",
          nombre: "Ana",
          apellido: "Paz",
          presente: true,
          observacion: "llegó tarde",
        },
        { fecha: "2026-09-02", participanteId: "p2", presente: false },
      ],
      "2026-09-01",
      "2026-09-30",
    );
    expect(t.detalle).toContain("Período: 01/09/2026 al 30/09/2026");
    expect(t.detalle).toContain("Registros: 2 (1 presentes, 1 ausentes)");
    expect(t.filas).toEqual([
      ["01/09/2026", "Paz", "Ana", "Presente", "llegó tarde"],
      ["02/09/2026", "", "Participante sin nombre", "Ausente", ""],
    ]);
  });

  it("arma el reporte de un curso con una columna por actividad", () => {
    const actividades = [
      { id: "a1", titulo: "TP 1", fecha: "2026-10-01T00:00:00Z" },
      { id: "a2", titulo: "TP 2", fecha: "2026-10-08T00:00:00Z" },
    ] as Activity[];
    const t = reporteAsistenciaCurso("Huerta Orgánica", actividades, [
      { participanteId: "p1", nombre: "Ana", presentes: new Set(["a1"]) },
    ]);
    expect(t.columnas).toEqual([
      "Participante",
      "01/10/2026 TP 1",
      "08/10/2026 TP 2",
      "Cumplidas",
      "Porcentaje",
    ]);
    expect(t.filas).toEqual([["Ana", "Presente", "Ausente", "1 de 2", "50%"]]);
    expect(t.archivo).toMatch(/^asistencia-huerta-organica-/);
  });

  it("genera un CSV que Excel abre con tildes y sin fórmulas", async () => {
    const csv = await leer(
      generarCsv({
        titulo: "Título",
        detalle: [],
        columnas: ["Nombre", "Observación"],
        filas: [
          ["José", 'dijo "hola"; se fue'],
          ["=1+1", "-resta"],
        ],
        archivo: "x",
      }),
    );
    expect(csv.charCodeAt(0)).toBe(0xfeff);
    const lineas = csv.slice(1).split("\r\n");
    expect(lineas).toEqual([
      "Título",
      "",
      "Nombre;Observación",
      'José;"dijo ""hola""; se fue"',
      "'=1+1;'-resta",
    ]);
  });

  it("genera un PDF", async () => {
    const pdf = await generarPdf({
      titulo: "Asistencia",
      detalle: ["Período"],
      columnas: ["Fecha", "Asistencia"],
      filas: [["01/09/2026", "Presente"]],
      archivo: "x",
    });
    expect(pdf.size).toBeGreaterThan(0);
    expect((await leer(pdf)).startsWith("%PDF")).toBeTrue();
  });
});

import {
  Activity,
  GeneralAttendanceReportRow,
  PersonalAttendanceReport,
} from "../../core/models/education.model";
import { AttendanceMatrixRow } from "../components/attendance-matrix.component";
import { formatDMY, todayYMD } from "./date-ymd";

/** Una tabla lista para descargar como Excel (CSV) o PDF. */
export interface TablaReporte {
  titulo: string;
  /** Líneas debajo del título (período, curso, resumen). */
  detalle: string[];
  columnas: string[];
  filas: string[][];
  /** Nombre del archivo sin extensión. */
  archivo: string;
}

export type FormatoReporte = "excel" | "pdf";

/** Single section inside a multi-section personal report. */
export interface SeccionReporte {
  titulo: string;
  resumen: string;
  columnas: string[];
  filas: string[][];
}

/** Report composed of multiple independent tables exported to CSV or PDF. */
export interface ReporteMultiSeccion {
  titulo: string;
  detalle: string[];
  secciones: SeccionReporte[];
  archivo: string;
}

function formatPeriodoReporte(desde?: string, hasta?: string): string {
  if (!desde && !hasta) {
    return "Período: Historial completo";
  }
  const inicio = desde ? formatDMY(desde) : "Inicio";
  const fin = hasta ? formatDMY(hasta) : "Hoy";
  return `Período: ${inicio} al ${fin}`;
}

function buildPersonalCourseRows(
  cursos: PersonalAttendanceReport["cursos"],
): string[][] {
  const rows: string[][] = [];
  for (const curso of cursos) {
    if (!curso.actividades.length) {
      rows.push([
        curso.cursoTitulo,
        curso.estadoInscripcion,
        "Sin actividades cargadas",
        "—",
        "—",
        "—",
      ]);
      continue;
    }
    for (const act of curso.actividades) {
      rows.push([
        curso.cursoTitulo,
        curso.estadoInscripcion,
        act.titulo,
        act.fechaActividad ? formatDMY(act.fechaActividad) : "—",
        act.entregado ? "Entregado" : "Sin entregar",
        act.fechaEntrega ? formatDMY(act.fechaEntrega) : "—",
      ]);
    }
  }
  return rows;
}

/** Builds a multi-section report combining daily center attendance and course submissions. */
export function reporteAsistenciaPersonal(
  reporte: PersonalAttendanceReport,
  nombreFallback = "",
  opciones: { soloCursos?: boolean } = {},
): ReporteMultiSeccion {
  const nombreApi = `${reporte.nombre ?? ""} ${reporte.apellido ?? ""}`.trim();
  const nombre = nombreApi || nombreFallback || reporte.participanteId;
  const periodo = formatPeriodoReporte(reporte.desde, reporte.hasta);
  const c = reporte.resumenCentro;
  const cur = reporte.resumenCursos;

  const filasCentro = reporte.asistenciaCentro.map((r) => [
    formatDMY(r.fecha),
    r.presente ? "Presente" : "Ausente",
    r.observacion ?? "",
  ]);
  const filasCursos = buildPersonalCourseRows(reporte.cursos);

  const seccionCentro = {
    titulo: "1. Asistencias diarias al centro",
    resumen: `${c.total} registro(s) — ${Math.round(c.porcentaje)}% de asistencia`,
    columnas: ["Fecha", "Asistencia", "Observación"],
    filas: filasCentro,
  };
  const lineaCentro = `Asistencia al centro: ${c.presentes} presentes, ${c.ausentes} ausentes de ${c.total} registros (${Math.round(c.porcentaje)}%)`;
  // El docente interno solo ve las entregas en sus cursos.
  const soloCursos = !!opciones.soloCursos;

  return {
    titulo: `Asistencias personales - ${nombre}`,
    detalle: [
      periodo,
      ...(soloCursos ? [] : [lineaCentro]),
      `Trabajos por cursos: ${cur.actividadesEntregadas} de ${cur.actividadesTotal} entregados en ${cur.cursosTotal} curso(s) (${Math.round(cur.porcentaje)}%)`,
    ],
    secciones: [
      ...(soloCursos ? [] : [seccionCentro]),
      {
        titulo: soloCursos
          ? "Entrega de trabajos por cursos"
          : "2. Entrega de trabajos por cursos",
        resumen: `${cur.actividadesEntregadas} de ${cur.actividadesTotal} entregas (${Math.round(cur.porcentaje)}%)`,
        columnas: [
          "Curso",
          "Inscripción",
          "Actividad",
          "Fecha actividad",
          "Estado",
          "Fecha entrega",
        ],
        filas: filasCursos,
      },
    ],
    archivo: `asistencias-personales-${nombreArchivo(nombre)}-${todayYMD()}`,
  };
}

/** Downloads a multi-section report as UTF-8 BOM CSV (Excel) or landscape PDF. */
export async function descargarReporteMultiSeccion(
  reporte: ReporteMultiSeccion,
  formato: FormatoReporte,
): Promise<void> {
  if (formato === "excel") {
    descargarBlob(generarCsvMultiSeccion(reporte), `${reporte.archivo}.csv`);
  } else {
    descargarBlob(
      await generarPdfMultiSeccion(reporte),
      `${reporte.archivo}.pdf`,
    );
  }
}

/** Generates a multi-section CSV compatible with Excel in Spanish locales. */
export function generarCsvMultiSeccion(reporte: ReporteMultiSeccion): Blob {
  const filas: string[][] = [
    [reporte.titulo],
    ...reporte.detalle.map((d) => [d]),
  ];
  for (const sec of reporte.secciones) {
    filas.push([], [sec.titulo], [sec.resumen], sec.columnas);
    if (sec.filas.length === 0) {
      filas.push(["Sin registros"]);
    } else {
      filas.push(...sec.filas);
    }
  }
  const contenido = filas.map((f) => f.map(celdaCsv).join(";")).join("\r\n");
  return new Blob(["\uFEFF" + contenido], { type: "text/csv;charset=utf-8" });
}

/** Generates a landscape A4 PDF containing all sections sequentially with repeated headers. */
export async function generarPdfMultiSeccion(
  reporte: ReporteMultiSeccion,
): Promise<Blob> {
  const { jsPDF } = await import("jspdf");
  const doc = new jsPDF({ unit: "mm", format: "a4", orientation: "landscape" });
  const ancho = 297;
  const alto = 210;
  const margen = 12;
  const util = ancho - margen * 2;
  const verde = "#485839";
  let y = margen;

  doc.setFont("helvetica", "bold");
  doc.setFontSize(15);
  doc.setTextColor(verde);
  doc.text(reporte.titulo, margen, y + 5);
  y += 11;

  doc.setFont("helvetica", "normal");
  doc.setFontSize(9);
  doc.setTextColor("#66655b");
  for (const d of [
    "Centro de Ecología Integral - Buen Vivir",
    ...reporte.detalle,
    `Generado el ${formatDMY(todayYMD())}`,
  ]) {
    doc.text(d, margen, y);
    y += 4.5;
  }
  y += 4;

  const ensureSpace = (needed: number) => {
    if (y + needed > alto - margen) {
      doc.addPage();
      y = margen;
      return true;
    }
    return false;
  };

  for (const sec of reporte.secciones) {
    ensureSpace(22);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(11);
    doc.setTextColor(verde);
    doc.text(sec.titulo, margen, y + 4);
    y += 6;
    doc.setFont("helvetica", "normal");
    doc.setFontSize(8.5);
    doc.setTextColor("#66655b");
    doc.text(sec.resumen, margen, y + 2);
    y += 6;

    const tabla: TablaReporte = {
      titulo: sec.titulo,
      detalle: [],
      columnas: sec.columnas,
      filas: sec.filas,
      archivo: reporte.archivo,
    };
    const anchos = anchosDeColumna(tabla, util);
    const fuente = 8.5;
    const interlineado = fuente * 0.45;

    const dibujarFila = (celdas: string[], encabezado: boolean) => {
      doc.setFont("helvetica", encabezado ? "bold" : "normal");
      doc.setFontSize(fuente);
      const lineas = celdas.map((c, i) =>
        doc.splitTextToSize(c ?? "", anchos[i] - 2),
      );
      const altoFila =
        Math.max(...lineas.map((l) => l.length)) * interlineado + 2.5;
      if (ensureSpace(altoFila) && !encabezado) {
        dibujarFila(sec.columnas, true);
        doc.setFont("helvetica", "normal");
        doc.setFontSize(fuente);
      }
      if (encabezado) {
        doc.setFillColor("#eef0e8");
        doc.rect(margen, y, util, altoFila, "F");
      }
      let x = margen;
      lineas.forEach((l, i) => {
        doc.setTextColor(encabezado ? verde : colorCelda(celdas[i]));
        doc.text(l, x + 1, y + interlineado + 0.8);
        x += anchos[i];
      });
      doc.setDrawColor("#d6d4c6");
      doc.line(margen, y + altoFila, margen + util, y + altoFila);
      y += altoFila;
    };

    dibujarFila(sec.columnas, true);
    if (sec.filas.length === 0) {
      doc.setTextColor("#66655b");
      doc.text("No hay registros para esta sección.", margen, y + 6);
      y += 10;
    } else {
      for (const fila of sec.filas) dibujarFila(fila, false);
    }
    y += 7;
  }

  return doc.output("blob");
}

/**
 * Reporte de asistencia general del centro (HU-19bis): una fila por
 * registro cargado, con su observación. Suma al detalle cuántos
 * presentes y ausentes hubo en el período.
 */
export function reporteAsistenciaGeneral(
  registros: GeneralAttendanceReportRow[],
  desde: string,
  hasta: string,
): TablaReporte {
  const presentes = registros.filter((r) => r.presente).length;
  return {
    titulo: "Asistencia general del centro",
    detalle: [
      `Período: ${formatDMY(desde)} al ${formatDMY(hasta)}`,
      `Registros: ${registros.length} (${presentes} presentes, ${registros.length - presentes} ausentes)`,
    ],
    columnas: ["Fecha", "Apellido", "Nombre", "Asistencia", "Observación"],
    filas: registros.map((r) => [
      formatDMY(r.fecha),
      r.apellido ?? "",
      r.nombre || (r.apellido ? "" : "Participante sin nombre"),
      r.presente ? "Presente" : "Ausente",
      r.observacion ?? "",
    ]),
    archivo: `asistencia-general-${desde}-a-${hasta}`,
  };
}

/**
 * Reporte de asistencia de un curso (HU-19, HU-20): una fila por
 * participante, una columna por actividad (Presente si la entregó) y
 * el porcentaje de actividades cumplidas.
 */
export function reporteAsistenciaCurso(
  curso: string,
  actividades: Activity[],
  filas: AttendanceMatrixRow[],
): TablaReporte {
  const total = actividades.length;
  return {
    titulo: `Asistencia del curso ${curso}`,
    detalle: [
      `Actividades: ${total}    Participantes: ${filas.length}`,
      "La asistencia a una actividad se registra cuando el participante la entrega.",
    ],
    columnas: [
      "Participante",
      ...actividades.map(
        (a) => `${formatDMY(a.fecha)} ${a.titulo}`.trim() || a.id,
      ),
      "Cumplidas",
      "Porcentaje",
    ],
    filas: filas.map((r) => {
      const cumplidas = actividades.filter((a) => r.presentes.has(a.id)).length;
      return [
        r.nombre,
        ...actividades.map((a) =>
          r.presentes.has(a.id) ? "Presente" : "Ausente",
        ),
        `${cumplidas} de ${total}`,
        total ? `${Math.round((cumplidas / total) * 100)}%` : "0%",
      ];
    }),
    archivo: `asistencia-${nombreArchivo(curso)}-${todayYMD()}`,
  };
}

/** Genera el archivo y lo descarga en el navegador. */
export async function descargarReporte(
  tabla: TablaReporte,
  formato: FormatoReporte,
): Promise<void> {
  if (formato === "excel") {
    descargarBlob(generarCsv(tabla), `${tabla.archivo}.csv`);
  } else {
    descargarBlob(await generarPdf(tabla), `${tabla.archivo}.pdf`);
  }
}

/**
 * CSV que Excel abre bien en español: BOM UTF-8 (tildes), separador ";"
 * y saltos de línea CRLF. Las celdas que empiezan con = + - @ llevan un
 * apóstrofo adelante para que Excel no las tome como fórmulas.
 */
export function generarCsv(tabla: TablaReporte): Blob {
  const lineas = [
    [tabla.titulo],
    ...tabla.detalle.map((d) => [d]),
    [],
    tabla.columnas,
    ...tabla.filas,
  ].map((fila) => fila.map(celdaCsv).join(";"));
  return new Blob(["﻿" + lineas.join("\r\n")], {
    type: "text/csv;charset=utf-8",
  });
}

function celdaCsv(valor = ""): string {
  let v = valor;
  if (/^[=+\-@\t\r]/.test(v)) v = "'" + v;
  return /[;"\r\n]/.test(v) ? `"${v.replaceAll('"', '""')}"` : v;
}

/** PDF apaisado con la tabla; repite el encabezado en cada hoja. */
export async function generarPdf(tabla: TablaReporte): Promise<Blob> {
  // Carga diferida: jsPDF solo se descarga cuando alguien exporta.
  const { jsPDF } = await import("jspdf");
  const doc = new jsPDF({ unit: "mm", format: "a4", orientation: "landscape" });
  const ancho = 297;
  const alto = 210;
  const margen = 12;
  const util = ancho - margen * 2;
  const verde = "#485839";
  let y = margen;

  doc.setFont("helvetica", "bold");
  doc.setFontSize(15);
  doc.setTextColor(verde);
  doc.text(tabla.titulo, margen, y + 5);
  y += 11;
  doc.setFont("helvetica", "normal");
  doc.setFontSize(9);
  doc.setTextColor("#66655b");
  for (const d of [
    "Centro de Ecología Integral - Buen Vivir",
    ...tabla.detalle,
    `Generado el ${formatDMY(todayYMD())}`,
  ]) {
    doc.text(d, margen, y);
    y += 4.5;
  }
  y += 3;

  const anchos = anchosDeColumna(tabla, util);
  const fuente = tabla.columnas.length > 10 ? 7 : 8.5;
  const interlineado = fuente * 0.45;

  const dibujarFila = (celdas: string[], encabezado: boolean) => {
    doc.setFont("helvetica", encabezado ? "bold" : "normal");
    doc.setFontSize(fuente);
    const lineas = celdas.map((c, i) =>
      doc.splitTextToSize(c ?? "", anchos[i] - 2),
    );
    const altoFila =
      Math.max(...lineas.map((l) => l.length)) * interlineado + 2.5;
    if (y + altoFila > alto - margen) {
      doc.addPage();
      y = margen;
      if (!encabezado) dibujarFila(tabla.columnas, true);
      doc.setFont("helvetica", "normal");
      doc.setFontSize(fuente);
    }
    if (encabezado) {
      doc.setFillColor("#eef0e8");
      doc.rect(margen, y, util, altoFila, "F");
    }
    let x = margen;
    lineas.forEach((l, i) => {
      doc.setTextColor(encabezado ? verde : colorCelda(celdas[i]));
      doc.text(l, x + 1, y + interlineado + 0.8);
      x += anchos[i];
    });
    doc.setDrawColor("#d6d4c6");
    doc.line(margen, y + altoFila, margen + util, y + altoFila);
    y += altoFila;
  };

  dibujarFila(tabla.columnas, true);
  if (tabla.filas.length === 0) {
    doc.setTextColor("#66655b");
    doc.text("No hay registros para este reporte.", margen, y + 6);
  }
  for (const fila of tabla.filas) dibujarFila(fila, false);
  return doc.output("blob");
}

/** Reparte el ancho según el largo de cada columna, con mínimo y máximo. */
function anchosDeColumna(tabla: TablaReporte, util: number): number[] {
  const largos = tabla.columnas.map((c, i) => {
    const max = Math.max(
      c.length,
      ...tabla.filas.map((f) => (f[i] ?? "").length),
    );
    return Math.min(Math.max(max, 6), 45);
  });
  const total = largos.reduce((a, b) => a + b, 0);
  return largos.map((l) => (l / total) * util);
}

function colorCelda(valor: string): string {
  if (valor === "Presente" || valor === "Entregado") return "#2e7d32";
  if (valor === "Ausente" || valor === "Sin entregar") return "#b3261e";
  return "#1d1d1b";
}

function descargarBlob(blob: Blob, nombre: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = nombre;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

function nombreArchivo(texto: string): string {
  return (
    texto
      .normalize("NFD")
      .replace(/[̀-ͯ]/g, "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 40) || "curso"
  );
}

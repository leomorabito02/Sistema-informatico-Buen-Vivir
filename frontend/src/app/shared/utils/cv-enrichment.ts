import { CompletedCourseItem } from "../../core/models/education.model";
import { skillKey } from "../../core/models/skills.model";
import { EducationItem, Skill } from "../../services/rxresume.service";

export const NIVEL_HABILIDAD_CENTRO = "Adquirida en el centro";
export const INSTITUCION_CENTRO = "Centro de Ecología Integral Buen Vivir";

function toYearMonth(iso?: string): string {
  if (!iso) return "";
  const match = /^(\d{4}-\d{2})/.exec(iso.trim());
  return match ? match[1] : "";
}

function normalizeEduKey(institution: string, degree: string): string {
  return `${skillKey(institution)}::${skillKey(degree)}`;
}

/**
 * Merges center-acquired skills into a resume skill list without duplicates.
 */
export function conHabilidadesDelCentro(
  skills: Skill[] | undefined,
  delCentro: string[],
): Skill[] {
  const manuales = skills ?? [];
  const vistas = new Set(manuales.map((s) => skillKey(s.name || "")));
  const extra: Skill[] = [];
  for (const nombre of delCentro) {
    const key = skillKey(nombre);
    if (!nombre.trim() || vistas.has(key)) continue;
    vistas.add(key);
    extra.push({
      id: `centro-${key}`,
      name: nombre,
      level: NIVEL_HABILIDAD_CENTRO,
    });
  }
  return [...manuales, ...extra];
}

/**
 * Returns unique skill names sorted alphabetically in Spanish locale.
 */
export function nombresDeHabilidades(
  habilidades: { nombre?: string }[],
): string[] {
  return [
    ...new Set(habilidades.map((h) => (h.nombre || "").trim()).filter(Boolean)),
  ].sort((a, b) => a.localeCompare(b, "es"));
}

/**
 * Merges finalized center courses into the resume education section without duplicates.
 */
export function conCursosDelCentro(
  education: EducationItem[] | undefined,
  cursosFinalizados: CompletedCourseItem[],
): EducationItem[] {
  const manuales = education ?? [];
  const vistas = new Set(
    manuales.map((e) => normalizeEduKey(e.institution || "", e.degree || "")),
  );
  const extra: EducationItem[] = [];
  for (const curso of cursosFinalizados) {
    const titulo = (curso.titulo || "").trim();
    if (!titulo) continue;
    const key = normalizeEduKey(INSTITUCION_CENTRO, titulo);
    if (vistas.has(key)) continue;
    vistas.add(key);
    extra.push({
      id: `centro-curso-${curso.cursoId}`,
      institution: INSTITUCION_CENTRO,
      degree: titulo,
      field: curso.area || "",
      startDate: toYearMonth(curso.fechaInscripcion),
      endDate: toYearMonth(curso.fechaFinalizacion),
      grade: "Finalizado",
      status: "Finalizado",
    });
  }
  return [...manuales, ...extra];
}

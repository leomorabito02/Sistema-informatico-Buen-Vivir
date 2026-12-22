import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../fixtures";
import { clicYNavegar, elegir, escribirFecha, hoyDMY, unico } from "../helpers";

// Módulo Educación, recorrido completo con un curso nuevo por corrida: el
// docente lo crea, el admin lo publica e inscribe a la participante, ella
// entrega una actividad y el docente ve la asistencia y el seguimiento.
// Las pruebas van en orden y comparten el curso.

// Según la pantalla, el nombre sale "Nombre Apellido" o "Apellido, Nombre".
const PARTICIPANTE = /Paula Participante|Participante, Paula/;
const id = unico();
const CURSO = `[E2E] Curso ${id}`;
const ACTIVIDAD = `[E2E] Actividad ${id}`;

test.describe.configure({ mode: "serial" });

/** Campo del formulario de curso del docente (las etiquetas envuelven al campo). */
function campoCurso(dialogo: Locator, etiqueta: string): Locator {
  return dialogo.locator("label", { hasText: etiqueta });
}

async function abrirFormularioDeCurso(page: Page): Promise<Locator> {
  await page.goto("/dashboard/mis-cursos");
  await page.getByRole("button", { name: "Nuevo curso" }).click();
  const dialogo = page.getByRole("dialog", { name: "Nuevo curso" });
  await expect(dialogo).toBeVisible();
  return dialogo;
}

async function crearCursoComoDocente(page: Page, titulo: string): Promise<void> {
  const dialogo = await abrirFormularioDeCurso(page);
  await campoCurso(dialogo, "Título").locator("input").fill(titulo);
  await campoCurso(dialogo, "Descripción").locator("textarea").fill("Curso creado por la prueba E2E.");
  await elegir(page, campoCurso(dialogo, "Área formativa").locator("p-select"), "Huerta y ambiente");
  await elegir(page, campoCurso(dialogo, "Modalidad").locator("p-select"), "Presencial");
  await campoCurso(dialogo, "Duración").locator("input").fill("4 semanas");
  await dialogo.getByRole("button", { name: "Crear curso" }).click();
  await expect(page.getByText("Curso creado", { exact: true })).toBeVisible();
}

const tarjetaDocente = (page: Page, titulo: string) => page.locator("article.course-card", { hasText: titulo });

test.describe("Educación: del curso nuevo a la asistencia", () => {
  test("HU-14: el docente crea un curso sin materiales y queda pendiente de aprobación", async ({ comoRol }) => {
    const page = await comoRol("docente");
    await crearCursoComoDocente(page, CURSO);
    await expect(tarjetaDocente(page, CURSO)).toContainText("Pendiente de aprobación");
  });

  test("HU-15: el docente edita su curso", async ({ comoRol }) => {
    const page = await comoRol("docente");
    await page.goto("/dashboard/mis-cursos");
    await tarjetaDocente(page, CURSO).getByRole("button", { name: "Editar" }).click();
    const dialogo = page.getByRole("dialog", { name: "Editar curso" });
    await campoCurso(dialogo, "Duración").locator("input").fill("6 semanas");
    await dialogo.getByRole("button", { name: "Guardar cambios" }).click();
    await expect(page.getByText("Curso actualizado", { exact: true })).toBeVisible();

    await tarjetaDocente(page, CURSO).getByRole("button", { name: "Editar" }).click();
    await expect(campoCurso(page.getByRole("dialog", { name: "Editar curso" }), "Duración").locator("input")).toHaveValue(
      "6 semanas",
    );
  });

  test("HU-14: el administrador publica el curso", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await page.goto("/dashboard/gestion-cursos");
    await page.getByLabel("Buscar curso por título").fill(id);
    await page.getByTestId("tab-cursos-despublicados").click();
    const fila = page.locator("tbody tr", { hasText: CURSO });
    await expect(fila).toContainText("Pendiente de publicación");
    await fila.getByRole("button", { name: "Más acciones del curso" }).click();
    await page.getByRole("menuitem", { name: "Publicar curso" }).click();
    await expect(page.getByText("Curso publicado", { exact: true })).toBeVisible();
    await page.getByTestId("tab-cursos-disponibles").click();
    await expect(fila).toContainText("Publicado");
  });

  test("HU-27 / HU-28: el curso se encuentra por nombre y por área formativa", async ({ comoRol }) => {
    const page = await comoRol("voluntario");
    await page.goto("/dashboard/cursos");
    const tarjeta = page.locator(".course-card-wrapper", { hasText: CURSO });

    await page.getByLabel("Buscar cursos").fill(id);
    await expect(tarjeta).toBeVisible();

    const area = page.getByRole("combobox", { name: "Área formativa" });
    await elegir(page, area, "Huerta y ambiente");
    await expect(tarjeta).toBeVisible();

    await elegir(page, area, "Informática");
    await expect(tarjeta).toHaveCount(0);
  });

  test("HU-18: el administrador inscribe a la participante", async ({ comoRol }) => {
    const page = await comoRol("admin");
    await page.goto("/dashboard/inscripciones");
    await page.locator("button.course-card", { hasText: CURSO }).click();

    await page.locator("#buscar-participante-inscripcion").fill("Paula");
    const filaParticipante = page.locator("tr", { hasText: PARTICIPANTE });
    await filaParticipante.getByRole("button", { name: "Inscribir" }).click();

    await expect(page.getByText("Inscripción registrada", { exact: true })).toBeVisible();
    await expect(filaParticipante).toContainText("Inscripto");
  });

  test("HU-19: el docente crea una actividad en el curso", async ({ comoRol }) => {
    const page = await comoRol("docente");
    await page.goto("/dashboard/mis-cursos");
    await clicYNavegar(page, tarjetaDocente(page, CURSO).getByRole("button", { name: "Ver detalle" }), /\/dashboard\/cursos\/.+/);
    await expect(page.getByRole("heading", { level: 1, name: CURSO })).toBeVisible();

    await page.getByRole("button", { name: "Nueva actividad" }).click();
    await page.locator("#act-titulo").fill(ACTIVIDAD);
    await page.locator("#act-consigna").fill("Contar en un párrafo qué aprendiste.");
    await escribirFecha(page, page.locator("#act-fecha"), hoyDMY());
    await page.getByRole("button", { name: "Crear actividad" }).click();

    await expect(page.getByText("Actividad creada", { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { level: 3, name: ACTIVIDAD })).toBeVisible();
  });

  test("HU-19 / HU-20: la participante entrega la actividad y su progreso se actualiza", async ({ comoRol }) => {
    const page = await comoRol("participante");
    await page.goto("/dashboard/cursos");
    await clicYNavegar(page, page.locator(".course-card-wrapper", { hasText: CURSO }).getByRole("button", { name: "Ir al curso" }), /\/dashboard\/cursos\/.+/);
    await expect(page.getByRole("heading", { level: 1, name: CURSO })).toBeVisible();

    const actividad = page.locator("li.activity-item", { hasText: ACTIVIDAD });
    await expect(actividad).toContainText("Sin entregar");
    await expect(page.getByText("0 de 1 actividades entregadas")).toBeVisible();

    await actividad.getByRole("button", { name: "Realizar" }).click();
    await page.locator("#entrega-texto").fill("Aprendí a preparar el compost.");
    // Los p-button con ícono no coinciden con un nombre exacto: se busca dentro del diálogo.
    await page.getByRole("dialog").getByRole("button", { name: "Entregar" }).click();
    // Confirmación: una vez entregada no se puede modificar.
    const confirmar = page.getByRole("alertdialog", { name: "Entregar actividad" });
    await confirmar.getByRole("button", { name: "Entregar" }).click();

    await expect(page.getByText("Actividad entregada", { exact: true })).toBeVisible();
    await expect(actividad).toContainText("Entregado el");
    await expect(page.getByText("1 de 1 actividades entregadas")).toBeVisible();
  });

  test("HU-19 / HU-20: el docente ve la entrega en Asistencia y en Asistencia personal", async ({ comoRol }) => {
    const page = await comoRol("docente");

    await page.goto("/dashboard/asistencia");
    await page.locator("button.course-card", { hasText: CURSO }).click();
    const filaAsistencia = page.locator("tr", { hasText: PARTICIPANTE });
    await expect(filaAsistencia.getByLabel(`Entregó ${ACTIVIDAD}`)).toBeVisible();
    await expect(filaAsistencia).toContainText("100%");

    await page.goto("/dashboard/asistencia-personal");
    await page.locator("button.participant-card", { hasText: PARTICIPANTE }).click();
    const bloqueCurso = page.locator(".curso-bloque", { hasText: CURSO });
    await expect(bloqueCurso).toContainText("1 / 1 entregadas");
    await expect(page.getByText("Asistencias diarias al centro")).toHaveCount(0);
  });

  test("HU-16: el docente elimina un curso que todavía no fue publicado", async ({ comoRol }) => {
    const page = await comoRol("docente");
    const borrador = `[E2E] Borrador ${unico()}`;
    await crearCursoComoDocente(page, borrador);

    await tarjetaDocente(page, borrador).getByRole("button", { name: "Eliminar" }).click();
    await page.getByRole("dialog", { name: "Eliminar curso" }).getByRole("button", { name: "Eliminar" }).click();

    await expect(page.getByText("Curso eliminado", { exact: true })).toBeVisible();
    await expect(tarjetaDocente(page, borrador)).toHaveCount(0);
  });
});

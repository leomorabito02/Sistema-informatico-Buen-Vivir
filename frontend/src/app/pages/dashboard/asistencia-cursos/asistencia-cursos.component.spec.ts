import { ComponentFixture, TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { provideRouter } from "@angular/router";
import { MessageService } from "primeng/api";
import { Subject, of, throwError } from "rxjs";

import { AsistenciaCursosComponent } from "./asistencia-cursos.component";
import { EducationService } from "../../../services/education.service";
import {
  Activity,
  Attendance,
  Course,
  Enrollment,
} from "../../../core/models/education.model";

describe("AsistenciaCursosComponent", () => {
  let fixture: ComponentFixture<AsistenciaCursosComponent>;
  let component: AsistenciaCursosComponent;
  let education: jasmine.SpyObj<EducationService>;

  const activities = [
    {
      id: "a1",
      cursoId: "c1",
      titulo: "TP 1",
      consigna: "",
      fecha: "2026-10-01T00:00:00Z",
      createdAt: "",
    },
    {
      id: "a2",
      cursoId: "c1",
      titulo: "TP 2",
      consigna: "",
      fecha: "2026-10-08T00:00:00Z",
      createdAt: "",
    },
  ] as Activity[];
  const enrollments = [
    {
      id: "e1",
      participanteId: "p1",
      cursoId: "c1",
      fechaInscripcion: "",
      estado: "activa",
      nombre: "Ana",
      apellido: "Paz",
    },
    {
      id: "e2",
      participanteId: "p2",
      cursoId: "c1",
      fechaInscripcion: "",
      estado: "baja",
    },
  ] as Enrollment[];
  const att = (actividadId: string, participanteId: string): Attendance => ({
    id: `${actividadId}_${participanteId}`,
    actividadId,
    participanteId,
    presente: true,
    fecha: "",
  });

  function create(opts: { coursesFail?: boolean; courses?: Course[] } = {}) {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "listCourses",
      "getParticipantAttendanceHistory",
      "searchParticipants",
      "listCourseEnrollments",
      "listCourseActivities",
      "listActivityAttendance",
    ]);
    const defaultCourses: Course[] = [
      { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
      {
        id: "c2",
        title: "Carpintería cerrada",
        estadoCurso: "finalizado",
        finalizado: true,
      },
    ] as Course[];
    education.listCourses.and.returnValue(
      opts.coursesFail
        ? throwError(() => new Error("Contentful caído"))
        : of(opts.courses ?? defaultCourses),
    );
    education.listCourseEnrollments.and.returnValue(of(enrollments));
    education.listCourseActivities.and.returnValue(of(activities));
    education.listActivityAttendance.and.callFake((id: string) =>
      of(id === "a1" ? [att("a1", "p1"), att("a1", "p2")] : [att("a2", "p1")]),
    );

    TestBed.configureTestingModule({
      imports: [AsistenciaCursosComponent, NoopAnimationsModule],
      providers: [
        { provide: EducationService, useValue: education },
        MessageService,
        provideRouter([]),
      ],
    });
    fixture = TestBed.createComponent(AsistenciaCursosComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  }

  it("lists only active courses directly without a dropdown selector", () => {
    create({
      courses: [
        { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
        { id: "c3", title: "Panadería", estadoCurso: "en_curso" },
        {
          id: "c2",
          title: "Carpintería cerrada",
          estadoCurso: "finalizado",
          finalizado: true,
        },
      ] as Course[],
    });
    expect(component.loadingCourses).toBeFalse();
    expect(component.activeCourses.map((c) => c.id)).toEqual(["c1", "c3"]);
    expect(fixture.nativeElement.querySelector("p-select")).toBeNull();
    expect(fixture.nativeElement.textContent).toContain("Huerta");
    expect(fixture.nativeElement.textContent).not.toContain(
      "Carpintería cerrada",
    );
  });

  it("auto-selects when there is only one active course", () => {
    create();
    expect(component.selectedCourseId).toBe("c1");
    expect(component.averageAttendancePercent).toBe(75);
  });

  it("filters participants inside the matrix", () => {
    create();
    component.participantSearch = "ana";
    expect(component.filteredRows.map((r) => r.participanteId)).toEqual(["p1"]);
  });

  it("cancels stale course matrix requests when switching courses rapidly", () => {
    create({
      courses: [
        { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
        { id: "c3", title: "Panadería", estadoCurso: "en_curso" },
      ] as Course[],
    });
    const enrollmentsA$ = new Subject<Enrollment[]>();
    const enrollmentsB$ = new Subject<Enrollment[]>();
    education.listCourseEnrollments.and.callFake((id: string) =>
      id === "c1" ? enrollmentsA$ : enrollmentsB$,
    );
    education.listActivityAttendance.and.returnValue(of([]));

    component.selectCourse("c1", false);
    component.selectCourse("c3", false);

    enrollmentsB$.next([
      {
        id: "e-b",
        participanteId: "p-b",
        cursoId: "c3",
        fechaInscripcion: "",
        estado: "activa",
        nombre: "Bruno",
        apellido: "Díaz",
      } as Enrollment,
    ]);
    enrollmentsB$.complete();

    enrollmentsA$.next(enrollments);
    enrollmentsA$.complete();

    expect(component.rows.map((r) => r.participanteId)).toContain("p-b");
    expect(component.rows.map((r) => r.participanteId)).not.toContain("p1");
  });

  it("filters active courses by search term", () => {
    create();
    component.searchTerm = "inexistente";
    expect(component.filteredCourses).toEqual([]);
    component.searchTerm = "huerta";
    expect(component.filteredCourses.map((c) => c.id)).toEqual(["c1"]);
  });

  it("shows the error when courses fail to load", () => {
    create({ coursesFail: true });
    expect(component.loadingCourses).toBeFalse();
    expect(component.error).toBe("Contentful caído");
  });

  it("builds the attendance matrix of the selected course", () => {
    create({
      courses: [
        { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
        { id: "c3", title: "Panadería", estadoCurso: "en_curso" },
      ] as Course[],
    });
    component.selectedCourseId = "c1";
    component.onCourseChange();
    fixture.detectChanges();

    expect(education.listActivityAttendance).toHaveBeenCalledTimes(2);
    expect(component.loadingMatrix).toBeFalse();
    expect(component.activities).toEqual(activities);
    // p2 está de baja pero entregó a1: igual aparece; sin nombre resuelto queda el id
    expect(component.rows.map((r) => r.nombre)).toEqual(["p2", "Paz, Ana"]);
    expect([...component.rows[1].presentes]).toEqual(["a1", "a2"]);
    expect([...component.rows[0].presentes]).toEqual(["a1"]);
  });

  it("handles a course without activities", () => {
    create({
      courses: [
        { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
        { id: "c3", title: "Panadería", estadoCurso: "en_curso" },
      ] as Course[],
    });
    education.listCourseActivities.and.returnValue(of([]));
    component.selectedCourseId = "c1";
    component.onCourseChange();

    expect(education.listActivityAttendance).not.toHaveBeenCalled();
    expect(component.rows.map((r) => r.participanteId)).toEqual(["p1"]);
  });

  it("shows the error when the matrix fails to load", () => {
    create();
    education.listCourseEnrollments.and.returnValue(
      throwError(() => new Error("firestore caído")),
    );
    component.selectedCourseId = "c1";
    component.onCourseChange();

    expect(component.loadingMatrix).toBeFalse();
    expect(component.error).toBe("firestore caído");
  });

  it("clears the matrix when the course is deselected", () => {
    create({
      courses: [
        { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
        { id: "c3", title: "Panadería", estadoCurso: "en_curso" },
      ] as Course[],
    });
    component.selectedCourseId = null;
    component.onCourseChange();
    expect(component.rows).toEqual([]);
    expect(education.listCourseEnrollments).not.toHaveBeenCalled();
  });

  // No hay botón "Por participante".
  it("ya no ofrece la vista por participante", () => {
    create();
    fixture.detectChanges();
    const text: string = fixture.nativeElement.textContent;
    expect(text).not.toContain("Por participante");
    expect(fixture.nativeElement.querySelector("p-selectbutton")).toBeNull();
    expect(
      fixture.nativeElement.querySelector("app-participant-picker"),
    ).toBeNull();
  });

  it("descarga el reporte del curso en Excel", async () => {
    create({
      courses: [
        { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
        { id: "c3", title: "Panadería", estadoCurso: "en_curso" },
      ] as Course[],
    });
    expect(component.puedeDescargar).toBeFalse();
    component.selectCourse("c1", false);
    fixture.detectChanges();
    expect(component.puedeDescargar).toBeTrue();
    expect(fixture.nativeElement.textContent).toContain("Excel");

    spyOn(URL, "createObjectURL").and.returnValue("blob:x");
    const click = spyOn(HTMLAnchorElement.prototype, "click");
    await component.descargar("excel");

    const enlace = click.calls.mostRecent().object as HTMLAnchorElement;
    expect(enlace.download).toMatch(
      /^asistencia-huerta-\d{4}-\d{2}-\d{2}\.csv$/,
    );
    expect(component.generandoReporte).toBeNull();
  });
});

import { ComponentFixture, TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { provideRouter } from "@angular/router";
import { MessageService } from "primeng/api";
import { Subject, of, throwError } from "rxjs";

import { InscripcionesComponent } from "./inscripciones.component";
import { EducationService } from "../../../services/education.service";
import {
  Course,
  Enrollment,
  GeneralAttendance,
} from "../../../core/models/education.model";

describe("InscripcionesComponent", () => {
  let fixture: ComponentFixture<InscripcionesComponent>;
  let component: InscripcionesComponent;
  let education: jasmine.SpyObj<EducationService>;
  let toast: MessageService;

  const courses = [
    { id: "c1", title: "Huerta", estadoCurso: "en_curso" },
    { id: "c2", title: "", estadoCurso: "en_curso" },
    {
      id: "c3",
      title: "Cerrado",
      estadoCurso: "finalizado",
      finalizado: true,
    },
  ] as Course[];

  const activeParticipants: GeneralAttendance[] = [
    { participanteId: "p1", nombre: "Ana", apellido: "Paz", presente: null },
    { participanteId: "p2", nombre: "Luis", apellido: "Gómez", presente: true },
  ];

  const enrollments: Enrollment[] = [
    {
      id: "e1",
      participanteId: "p1",
      cursoId: "c1",
      fechaInscripcion: "2026-09-01",
      estado: "activa",
      nombre: "Ana",
      apellido: "Paz",
    },
  ];

  function create(opts: { failInit?: boolean; courses?: Course[] } = {}) {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "listCourses",
      "getGeneralAttendance",
      "listCourseEnrollments",
      "enrollParticipant",
    ]);
    education.listCourses.and.returnValue(
      opts.failInit
        ? throwError(() => new Error("Contentful caído"))
        : of(opts.courses ?? courses),
    );
    education.getGeneralAttendance.and.returnValue(of(activeParticipants));
    education.listCourseEnrollments.and.returnValue(of(enrollments));

    TestBed.configureTestingModule({
      imports: [InscripcionesComponent, NoopAnimationsModule],
      providers: [
        provideRouter([]),
        { provide: EducationService, useValue: education },
      ],
    });
    fixture = TestBed.createComponent(InscripcionesComponent);
    component = fixture.componentInstance;
    toast = fixture.debugElement.injector.get(MessageService);
    spyOn(toast, "add");
    fixture.detectChanges();
  }

  it("lists only active published courses directly without a dropdown", () => {
    // Arrange & Act
    create();

    // Assert
    expect(component.loading).toBeFalse();
    expect(component.availableCourses.map((c) => c.id)).toEqual(["c1", "c2"]);
    expect(fixture.nativeElement.querySelector("p-select")).toBeNull();
    expect(fixture.nativeElement.textContent).toContain("Huerta");
    expect(fixture.nativeElement.textContent).not.toContain("Cerrado");
  });

  it("auto-selects when there is only one available course", () => {
    // Arrange & Act
    create({ courses: [courses[0]] });

    // Assert
    expect(component.selectedCourseId).toBe("c1");
    expect(component.enrolledCount).toBe(1);
    expect(component.notEnrolledCount).toBe(1);
  });

  it("shows the error when the initial load fails", () => {
    // Arrange & Act
    create({ failInit: true });

    // Assert
    expect(component.loading).toBeFalse();
    expect(component.error).toBe("Contentful caído");
  });

  it("merges active participants with enrollment states", () => {
    // Arrange
    create();

    // Act
    component.selectCourse("c1", false);
    fixture.detectChanges();

    // Assert
    expect(education.listCourseEnrollments).toHaveBeenCalledWith("c1");
    expect(component.participantRows.map((r) => r.estado)).toEqual([
      "inscripto",
      "no_inscripto",
    ]);
    component.statusFilter = "no_inscriptos";
    expect(component.filteredParticipants.map((r) => r.participanteId)).toEqual(
      ["p2"],
    );
  });

  it("cancels stale requests when switching courses rapidly", () => {
    // Arrange
    create();
    const enrA$ = new Subject<Enrollment[]>();
    const enrB$ = new Subject<Enrollment[]>();
    education.listCourseEnrollments.and.callFake((id: string) =>
      id === "c1" ? enrA$ : enrB$,
    );

    // Act
    component.selectCourse("c1", false);
    component.selectCourse("c2", false);
    enrB$.next([
      {
        id: "e-b",
        participanteId: "p2",
        cursoId: "c2",
        fechaInscripcion: "2026-09-02",
        estado: "activa",
        nombre: "Luis",
        apellido: "Gómez",
      },
    ]);
    enrB$.complete();
    enrA$.next(enrollments);
    enrA$.complete();

    // Assert
    const p2 = component.participantRows.find((r) => r.participanteId === "p2");
    expect(p2?.estado).toBe("inscripto");
  });

  it("enrolls a non-enrolled participant directly and updates status", () => {
    // Arrange
    create();
    component.selectCourse("c1", false);
    const target = component.participantRows.find(
      (r) => r.participanteId === "p2",
    )!;
    education.enrollParticipant.and.returnValue(
      of({
        id: "e2",
        participanteId: "p2",
        cursoId: "c1",
        fechaInscripcion: "2026-09-10",
        estado: "activa",
      }),
    );

    // Act
    component.inscribir(target);

    // Assert
    expect(education.enrollParticipant).toHaveBeenCalledWith("c1", {
      participanteId: "p2",
    });
    expect(toast.add).toHaveBeenCalledWith(
      jasmine.objectContaining({ severity: "success", detail: "Luis Gómez" }),
    );
    expect(component.enrolledCount).toBe(2);
    expect(component.enrollingId).toBeNull();
  });

  it("shows the backend message when enrollment is rejected", () => {
    // Arrange
    create();
    component.selectCourse("c1", false);
    const target = component.participantRows.find(
      (r) => r.participanteId === "p2",
    )!;
    education.enrollParticipant.and.returnValue(
      throwError(() => new Error("El curso no tiene cupo disponible")),
    );

    // Act
    component.inscribir(target);

    // Assert
    expect(component.enrollingId).toBeNull();
    expect(toast.add).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "error",
        detail: "El curso no tiene cupo disponible",
      }),
    );
  });

  it("maps enrollment states to tag severities", () => {
    create();
    expect(component.estadoSeverity("inscripto")).toBe("success");
    expect(component.estadoSeverity("activa")).toBe("success");
    expect(component.estadoSeverity("finalizada")).toBe("info");
    expect(component.estadoSeverity("baja")).toBe("danger");
    expect(component.estadoSeverity("no_inscripto")).toBe("secondary");
  });
});

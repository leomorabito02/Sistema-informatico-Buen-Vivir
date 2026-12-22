import { ComponentFixture, TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import {
  provideRouter,
  ActivatedRoute,
  convertToParamMap,
} from "@angular/router";
import { of } from "rxjs";
import { MessageService } from "primeng/api";
import { AsistenciaPersonalComponent } from "./asistencia-personal.component";
import { EducationService } from "../../../services/education.service";
import { AuthService } from "../../../services/auth.service";
import { GeneralAttendance } from "../../../core/models/education.model";

describe("AsistenciaPersonalComponent", () => {
  let fixture: ComponentFixture<AsistenciaPersonalComponent>;
  let component: AsistenciaPersonalComponent;
  let education: jasmine.SpyObj<EducationService>;

  const activeParticipants = [
    { participanteId: "p-1", nombre: "Ana", apellido: "Paz", presente: null },
    {
      participanteId: "p-2",
      nombre: "Luis",
      apellido: "Gómez",
      presente: true,
    },
  ] as GeneralAttendance[];

  function setup(
    queryParams: Record<string, string> = {},
    list: GeneralAttendance[] = activeParticipants,
    rol = "role_admin",
  ) {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "getGeneralAttendance",
      "getParticipantPersonalAttendance",
      "listMyParticipants",
      "getTeacherParticipantAttendance",
    ]);
    education.getGeneralAttendance.and.returnValue(of(list));
    education.listMyParticipants.and.returnValue(
      of([
        {
          participanteId: "p-7",
          nombre: "Sol",
          apellido: "Ríos",
          cursos: ["Huerta", "Panadería"],
        },
        {
          participanteId: "p-8",
          nombre: "Ana",
          apellido: "Paz",
          cursos: ["Huerta"],
        },
      ]),
    );
    const reporteVacio = {
      participanteId: "p-1",
      resumenCentro: { total: 0, presentes: 0, ausentes: 0, porcentaje: 0 },
      asistenciaCentro: [],
      resumenCursos: {
        cursosTotal: 0,
        actividadesTotal: 0,
        actividadesEntregadas: 0,
        porcentaje: 0,
      },
      cursos: [],
    };
    education.getParticipantPersonalAttendance.and.returnValue(
      of(reporteVacio),
    );
    education.getTeacherParticipantAttendance.and.returnValue(of(reporteVacio));

    TestBed.configureTestingModule({
      imports: [AsistenciaPersonalComponent, NoopAnimationsModule],
      providers: [
        provideRouter([]),
        MessageService,
        { provide: EducationService, useValue: education },
        {
          provide: AuthService,
          useValue: { isAuthenticated: () => of({ role_id: rol }) },
        },
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: { queryParamMap: convertToParamMap(queryParams) },
          },
        },
      ],
    });
    fixture = TestBed.createComponent(AsistenciaPersonalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  }

  it("lists all active participants directly without a picker", () => {
    // Arrange & Act
    setup();

    // Assert
    expect(component.loadingParticipants).toBeFalse();
    expect(component.participants.map((p) => p.participanteId)).toEqual([
      "p-1",
      "p-2",
    ]);
    expect(
      fixture.nativeElement.querySelector("app-participant-picker"),
    ).toBeNull();
    expect(fixture.nativeElement.textContent).toContain("Ana Paz");
    expect(fixture.nativeElement.textContent).toContain("Luis Gómez");
  });

  it("filters active participants by search term", () => {
    // Arrange
    setup();

    // Act
    component.searchTerm = "gómez";

    // Assert
    expect(component.filteredParticipants.map((p) => p.participanteId)).toEqual(
      ["p-2"],
    );
  });

  it("auto-selects when there is only one active participant", () => {
    // Arrange & Act
    setup({}, [activeParticipants[0]]);

    // Assert
    expect(component.selectedParticipanteId).toBe("p-1");
    expect(component.selectedParticipanteNombre).toBe("Ana Paz");
  });

  it("reads initial participant from query params", () => {
    // Arrange & Act
    setup({ participanteId: "p-9", nombre: "Paz, Ana" });

    // Assert
    expect(component.selectedParticipanteId).toBe("p-9");
    expect(component.selectedParticipanteNombre).toBe("Paz, Ana");
  });

  it("updates selected participant from card selection", () => {
    // Arrange
    setup();

    // Act
    component.selectParticipant(component.participants[1], false);

    // Assert
    expect(component.selectedParticipanteId).toBe("p-2");
    expect(component.selectedParticipanteNombre).toBe("Luis Gómez");
  });

  describe("docente interno", () => {
    it("lista solo a los participantes de sus cursos, con sus cursos", () => {
      setup({}, activeParticipants, "role_teacher");

      expect(component.esDocente).toBeTrue();
      expect(education.getGeneralAttendance).not.toHaveBeenCalled();
      expect(component.participants.map((p) => p.participanteId)).toEqual([
        "p-8",
        "p-7",
      ]);
      expect(fixture.nativeElement.textContent).toContain("Huerta · Panadería");
    });

    it("el panel pide solo sus cursos, sin la asistencia diaria al centro", () => {
      setup({}, activeParticipants, "role_teacher");

      component.selectParticipant(component.participants[0], false);
      fixture.detectChanges();

      const panel = fixture.nativeElement.querySelector(
        "app-asistencia-personal-panel",
      );
      expect(panel).not.toBeNull();
      expect(education.getTeacherParticipantAttendance).toHaveBeenCalled();
      expect(education.getParticipantPersonalAttendance).not.toHaveBeenCalled();
    });

    it("admin sigue viendo a todos los participantes activos", () => {
      setup();
      expect(component.esDocente).toBeFalse();
      expect(education.listMyParticipants).not.toHaveBeenCalled();
    });
  });
});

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
  ) {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "getGeneralAttendance",
      "getParticipantPersonalAttendance",
    ]);
    education.getGeneralAttendance.and.returnValue(of(list));
    education.getParticipantPersonalAttendance.and.returnValue(
      of({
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
      }),
    );

    TestBed.configureTestingModule({
      imports: [AsistenciaPersonalComponent, NoopAnimationsModule],
      providers: [
        provideRouter([]),
        MessageService,
        { provide: EducationService, useValue: education },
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
});

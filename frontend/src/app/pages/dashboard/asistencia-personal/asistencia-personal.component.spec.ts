import { ComponentFixture, TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { ActivatedRoute, convertToParamMap } from "@angular/router";
import { of } from "rxjs";
import { MessageService } from "primeng/api";
import { AsistenciaPersonalComponent } from "./asistencia-personal.component";
import { EducationService } from "../../../services/education.service";

describe("AsistenciaPersonalComponent", () => {
  let fixture: ComponentFixture<AsistenciaPersonalComponent>;
  let component: AsistenciaPersonalComponent;
  let education: jasmine.SpyObj<EducationService>;

  function setup(queryParams: Record<string, string> = {}) {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "searchParticipants",
      "getParticipantPersonalAttendance",
    ]);
    education.searchParticipants.and.returnValue(of([]));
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

  it("reads initial participant from query params", () => {
    // Arrange & Act
    setup({ participanteId: "p-9", nombre: "Paz, Ana" });

    // Assert
    expect(component.selectedParticipanteId).toBe("p-9");
    expect(component.selectedParticipanteNombre).toBe("Paz, Ana");
  });

  it("updates selected participant from picker selection", () => {
    // Arrange
    setup();

    // Act
    component.onParticipanteSeleccionado({
      participanteId: "p-2",
      nombre: "Luis",
      apellido: "Gómez",
    });

    // Assert
    expect(component.selectedParticipanteId).toBe("p-2");
    expect(component.selectedParticipanteNombre).toBe("Gómez, Luis");
  });
});

import { ComponentFixture, TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { of, throwError } from "rxjs";
import { MessageService } from "primeng/api";
import { AsistenciaPersonalPanelComponent } from "./asistencia-personal-panel.component";
import { EducationService } from "../../../services/education.service";
import { PersonalAttendanceReport } from "../../../core/models/education.model";

describe("AsistenciaPersonalPanelComponent", () => {
  let component: AsistenciaPersonalPanelComponent;
  let fixture: ComponentFixture<AsistenciaPersonalPanelComponent>;
  let education: jasmine.SpyObj<EducationService>;

  const sampleReport: PersonalAttendanceReport = {
    participanteId: "part-1",
    nombre: "Ana",
    apellido: "Paz",
    resumenCentro: { total: 2, presentes: 1, ausentes: 1, porcentaje: 50 },
    asistenciaCentro: [
      {
        participanteId: "part-1",
        fecha: "2026-09-10",
        presente: true,
        observacion: "Llegó puntual",
      },
    ],
    resumenCursos: {
      cursosTotal: 1,
      actividadesTotal: 2,
      actividadesEntregadas: 1,
      porcentaje: 50,
    },
    cursos: [
      {
        cursoId: "c1",
        cursoTitulo: "Huerta",
        estadoInscripcion: "activa",
        fechaInscripcion: "2026-09-01T00:00:00Z",
        actividadesTotal: 2,
        actividadesEntregadas: 1,
        porcentajeEntrega: 50,
        actividades: [
          {
            actividadId: "a1",
            titulo: "Siembra",
            fechaActividad: "2026-09-05T00:00:00Z",
            entregado: true,
            fechaEntrega: "2026-09-06T00:00:00Z",
          },
        ],
      },
    ],
  };

  beforeEach(async () => {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "getParticipantPersonalAttendance",
      "getTeacherParticipantAttendance",
    ]);
    education.getParticipantPersonalAttendance.and.returnValue(
      of(sampleReport),
    );
    education.getTeacherParticipantAttendance.and.returnValue(
      of({ ...sampleReport, asistenciaCentro: [] }),
    );

    await TestBed.configureTestingModule({
      imports: [AsistenciaPersonalPanelComponent, NoopAnimationsModule],
      providers: [
        MessageService,
        { provide: EducationService, useValue: education },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(AsistenciaPersonalPanelComponent);
    component = fixture.componentInstance;
  });

  it("loads and renders center attendance and course submissions", () => {
    // Arrange
    component.participanteId = "part-1";

    // Act
    component.ngOnChanges({
      participanteId: {
        currentValue: "part-1",
        previousValue: "",
        firstChange: true,
        isFirstChange: () => true,
      },
    });
    fixture.detectChanges();

    // Assert
    expect(education.getParticipantPersonalAttendance).toHaveBeenCalledWith(
      "part-1",
      "",
      "",
    );
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain("1. Asistencias diarias al centro");
    expect(text).toContain("Llegó puntual");
    expect(text).toContain("2. Entrega de trabajos por cursos");
    expect(text).toContain("Huerta");
    expect(text).toContain("Siembra");
  });

  it("shows error state when API call fails", () => {
    // Arrange
    education.getParticipantPersonalAttendance.and.returnValue(
      throwError(() => new Error("sin conexión")),
    );
    component.participanteId = "part-1";

    // Act
    component.cargar();
    fixture.detectChanges();

    // Assert
    expect(component.reporte).toBeNull();
    expect(component.error).toBe("sin conexión");
  });

  it("blocks invalid date range", () => {
    // Arrange
    component.participanteId = "part-1";
    component.fechaDesde = new Date(2026, 9, 20);
    component.fechaHasta = new Date(2026, 9, 10);

    // Act
    component.cargar();

    // Assert
    expect(component.rangoValido).toBeFalse();
    expect(education.getParticipantPersonalAttendance).not.toHaveBeenCalled();
  });

  it("modo docente: pide solo sus cursos y no muestra la asistencia al centro", () => {
    component.participanteId = "part-1";
    component.soloCursos = true;

    component.ngOnChanges({
      participanteId: {
        currentValue: "part-1",
        previousValue: "",
        firstChange: true,
        isFirstChange: () => true,
      },
    });
    fixture.detectChanges();

    expect(education.getTeacherParticipantAttendance).toHaveBeenCalledWith(
      "part-1",
      "",
      "",
    );
    expect(education.getParticipantPersonalAttendance).not.toHaveBeenCalled();
    const texto: string = fixture.nativeElement.textContent;
    expect(texto).not.toContain("Asistencia diaria al centro");
    expect(texto).not.toContain("Asistencias diarias al centro");
    expect(texto).toContain("Entrega de trabajos por cursos");
    expect(texto).toContain("Huerta");
  });
});

import { ComponentFixture, TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { MessageService } from "primeng/api";
import { of, throwError } from "rxjs";

import { AsistenciaGeneralComponent } from "./asistencia-general.component";
import { EducationService } from "../../../services/education.service";
import { GeneralAttendance } from "../../../core/models/education.model";
import { todayYMD } from "../../../shared/utils/date-ymd";

describe("AsistenciaGeneralComponent", () => {
  let fixture: ComponentFixture<AsistenciaGeneralComponent>;
  let component: AsistenciaGeneralComponent;
  let education: jasmine.SpyObj<EducationService>;
  let toast: jasmine.SpyObj<MessageService>;

  const list: GeneralAttendance[] = [
    {
      participanteId: "p2",
      nombre: "Zoe",
      apellido: "Ríos",
      presente: true,
      observacion: "tarde",
    },
    { participanteId: "p1", nombre: "Ana", apellido: "Paz", presente: null },
    { participanteId: "p3", presente: false },
  ];

  const sinCargar: GeneralAttendance[] = list.map((p) => ({
    ...p,
    presente: null,
    observacion: undefined,
  }));

  function texto(): string {
    return (fixture.nativeElement as HTMLElement).textContent ?? "";
  }

  beforeEach(() => {
    education = jasmine.createSpyObj<EducationService>("EducationService", [
      "getGeneralAttendance",
      "registerGeneralAttendance",
      "getGeneralAttendanceReport",
    ]);
    education.getGeneralAttendance.and.returnValue(of(list));
    toast = jasmine.createSpyObj<MessageService>("MessageService", ["add"]);

    TestBed.configureTestingModule({
      imports: [AsistenciaGeneralComponent, NoopAnimationsModule],
      providers: [
        { provide: EducationService, useValue: education },
        { provide: MessageService, useValue: toast },
      ],
    });
    fixture = TestBed.createComponent(AsistenciaGeneralComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("loads today's attendance sorted by name", () => {
    expect(education.getGeneralAttendance).toHaveBeenCalledWith(todayYMD());
    expect(component.loading).toBeFalse();
    expect(component.rows.map((r) => r.nombreCompleto)).toEqual([
      "Ana Paz",
      "Participante sin nombre",
      "Zoe Ríos",
    ]);
    expect(component.rows[2].observacion).toBe("tarde");
    expect(component.presentes).toBe(1);
    expect(component.ausentes).toBe(1);
    expect(component.sinRegistrar).toBe(1);
  });

  it("shows a day already loaded as read-only, with each status in words", () => {
    expect(component.editando).toBeFalse();
    const t = texto();
    expect(t).toContain("está guardada");
    expect(t).toContain("Presente");
    expect(t).toContain("Ausente");
    expect(t).toContain("Sin registrar");
    expect(t).toContain("Editar asistencia");
    expect(t).not.toContain("Guardar asistencia");
  });

  it("starts in edit mode when the day has nothing loaded", () => {
    education.getGeneralAttendance.and.returnValue(of(sinCargar));
    component.cargar();
    fixture.detectChanges();
    expect(component.editando).toBeTrue();
    expect(texto()).toContain("Todavía no se cargó la asistencia");
    expect(texto()).toContain("Guardar asistencia");
  });

  it("reloads when the date changes", () => {
    component.selectedDate = new Date(2026, 8, 1);
    component.onDateChange();
    expect(component.fecha).toBe("2026-09-01");
    expect(education.getGeneralAttendance).toHaveBeenCalledWith("2026-09-01");
  });

  it("shows the error when loading fails", () => {
    education.getGeneralAttendance.and.returnValue(
      throwError(() => new Error("auth caído")),
    );
    component.cargar();
    expect(component.loading).toBeFalse();
    expect(component.error).toBe("auth caído");
  });

  it("only sends the rows that changed and confirms the save", () => {
    education.registerGeneralAttendance.and.returnValue(
      of({ fecha: todayYMD(), status: "ok" }),
    );
    component.editar();
    const [ana, sinNombre, zoe] = component.rows;
    component.marcar(ana, true);
    ana.observacion = "  ";
    component.marcar(sinNombre, false); // igual que lo guardado
    zoe.observacion = "llegó 10:30";

    expect(component.pendientesDeGuardar).toBe(2);
    component.guardar();

    expect(education.registerGeneralAttendance).toHaveBeenCalledWith(
      todayYMD(),
      [
        { participanteId: "p1", presente: true, observacion: undefined },
        { participanteId: "p2", presente: true, observacion: "llegó 10:30" },
      ],
    );
    expect(toast.add).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "success",
        summary: "Asistencia guardada",
      }),
    );
    expect(component.guardando).toBeFalse();
    expect(component.guardadoA).not.toBeNull();
    // Vuelve a leer el día y queda en modo lectura con el aviso.
    fixture.detectChanges();
    expect(component.editando).toBeFalse();
    expect(texto()).toContain("guardada a las");
  });

  it("cancelling an edit restores what was saved", () => {
    component.editar();
    const zoe = component.rows[2];
    component.marcar(zoe, false);
    zoe.observacion = "otra";
    component.cancelarEdicion();
    expect(zoe.presente).toBeTrue();
    expect(zoe.observacion).toBe("tarde");
    expect(component.editando).toBeFalse();
  });

  it("does not call the backend when nothing changed", () => {
    component.editar();
    component.guardar();
    expect(education.registerGeneralAttendance).not.toHaveBeenCalled();
  });

  it("shows a toast when saving fails", () => {
    education.registerGeneralAttendance.and.returnValue(
      throwError(() => new Error("El participante p3 no está activo")),
    );
    component.editar();
    component.marcar(component.rows[0], true);
    component.guardar();
    expect(component.guardando).toBeFalse();
    expect(toast.add).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "error",
        detail: "El participante p3 no está activo",
      }),
    );
  });

  describe("reporte", () => {
    it("asks the backend for the period and downloads the file", async () => {
      spyOn(URL, "createObjectURL").and.returnValue("blob:x");
      const click = spyOn(HTMLAnchorElement.prototype, "click");
      education.getGeneralAttendanceReport.and.returnValue(
        of([
          {
            fecha: "2026-09-01",
            participanteId: "p1",
            nombre: "Ana",
            apellido: "Paz",
            presente: true,
            observacion: "tarde",
          },
        ]),
      );
      component.abrirReporte();
      component.reporteDesde = new Date(2026, 8, 1);
      component.reporteHasta = new Date(2026, 8, 30);

      component.descargar("excel");
      await fixture.whenStable();

      expect(education.getGeneralAttendanceReport).toHaveBeenCalledWith(
        "2026-09-01",
        "2026-09-30",
      );
      expect(click).toHaveBeenCalledTimes(1);
      const enlace = click.calls.mostRecent().object as HTMLAnchorElement;
      expect(enlace.download).toBe(
        "asistencia-general-2026-09-01-a-2026-09-30.csv",
      );
      expect(component.dialogoReporte).toBeFalse();
      expect(component.generandoReporte).toBeNull();
    });

    it("does not ask with an inverted period", () => {
      component.reporteDesde = new Date(2026, 8, 30);
      component.reporteHasta = new Date(2026, 8, 1);
      expect(component.rangoReporteValido).toBeFalse();
      component.descargar("pdf");
      expect(education.getGeneralAttendanceReport).not.toHaveBeenCalled();
    });

    it("shows a toast when the backend fails", () => {
      education.getGeneralAttendanceReport.and.returnValue(
        throwError(() => new Error("auth caído")),
      );
      component.descargar("pdf");
      expect(component.generandoReporte).toBeNull();
      expect(toast.add).toHaveBeenCalledWith(
        jasmine.objectContaining({ severity: "error", detail: "auth caído" }),
      );
    });
  });
});

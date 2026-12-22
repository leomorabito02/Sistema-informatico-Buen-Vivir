import { TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { ActivatedRoute, convertToParamMap } from "@angular/router";
import { ConfirmationService } from "primeng/api";
import { of, throwError } from "rxjs";
import { AuthService } from "../../../services/auth.service";
import { CalendarService, Evento } from "../../../services/calendar.service";
import { CalendarioComponent } from "./calendario.component";

describe("CalendarioComponent", () => {
  let service: jasmine.SpyObj<CalendarService>;

  const evento = (cambios: Partial<Evento> = {}): Evento => ({
    id: "evt-1",
    title: "Reunión",
    description: "Repaso",
    location: "Salón",
    starts_at: new Date(2026, 5, 10, 15, 0).toISOString(),
    ends_at: new Date(2026, 5, 10, 16, 0).toISOString(),
    creator_name: "Ana Admin",
    can_edit: true,
    recipients: [{ user_id: "u-1", name: "Paula" }],
    ...cambios,
  });

  function crear(opciones: { rol?: string; fecha?: string } = {}) {
    TestBed.configureTestingModule({
      imports: [CalendarioComponent, NoopAnimationsModule],
      providers: [
        { provide: CalendarService, useValue: service },
        {
          provide: AuthService,
          useValue: {
            isAuthenticated: () =>
              of({ role_id: opciones.rol ?? "role_admin" }),
          },
        },
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {
              queryParamMap: convertToParamMap(
                opciones.fecha ? { fecha: opciones.fecha } : {},
              ),
            },
          },
        },
      ],
    });
    const fixture = TestBed.createComponent(CalendarioComponent);
    fixture.detectChanges();
    return { fixture, c: fixture.componentInstance };
  }

  beforeEach(() => {
    service = jasmine.createSpyObj<CalendarService>("CalendarService", [
      "listar",
      "crear",
      "editar",
      "eliminar",
      "buscarInvitados",
      "responder",
    ]);
    service.listar.and.returnValue(of([evento()]));
    service.crear.and.returnValue(of(evento()));
    service.editar.and.returnValue(of(evento()));
    service.eliminar.and.returnValue(of(undefined));
    service.buscarInvitados.and.returnValue(of([]));
  });

  it("la vista de mes arranca en lunes y cubre el mes completo", () => {
    const { c } = crear({ fecha: "2026-06-10" });
    c.cambiarVista("mes");
    expect(c.titulo).toBe("Junio de 2026");
    expect(c.dias.length).toBe(35);
    expect(c.dias[0].fecha).toEqual(new Date(2026, 5, 1));
    expect(c.dias.at(-1)?.fuera).toBeTrue();
    expect(c.dias[9].eventos.length).toBe(1);
    expect(c.dias[10].eventos.length).toBe(0);
  });

  it("el enlace de un aviso abre el día del evento", () => {
    const { c } = crear({ fecha: "2026-06-10" });
    expect(c.vista).toBe("dia");
    expect(c.titulo).toBe("10 de junio de 2026");
    const [desde, hasta] = service.listar.calls.mostRecent().args;
    expect(desde).toEqual(new Date(2026, 5, 10));
    expect(hasta).toEqual(new Date(2026, 5, 11));
  });

  it("se mueve por semanas y por meses", () => {
    const { c } = crear({ fecha: "2026-01-31" });
    c.cambiarVista("semana");
    expect(c.dias[0].fecha).toEqual(new Date(2026, 0, 26));
    c.mover(1);
    expect(c.dias[0].fecha).toEqual(new Date(2026, 1, 2));
    c.fecha = new Date(2026, 0, 31);
    c.cambiarVista("mes");
    c.mover(1);
    expect(c.titulo).toBe("Febrero de 2026");
  });

  it("resalta el día de hoy", () => {
    const { fixture } = crear();
    expect(fixture.nativeElement.querySelectorAll(".dia.hoy").length).toBe(1);
  });

  it("un evento de varios días aparece en todos", () => {
    service.listar.and.returnValue(
      of([evento({ ends_at: new Date(2026, 5, 12, 10, 0).toISOString() })]),
    );
    const { c } = crear({ fecha: "2026-06-10" });
    c.cambiarVista("semana");
    expect(c.dias.map((d) => d.eventos.length)).toEqual([0, 0, 1, 1, 1, 0, 0]);
    expect(c.hora(c.dias[2].eventos[0], c.dias[2].fecha)).toBe("15:00");
    expect(c.hora(c.dias[3].eventos[0], c.dias[3].fecha)).toBe("");
  });

  it("participante y empresa no pueden crear eventos", () => {
    for (const rol of ["role_participant", "role_company"]) {
      TestBed.resetTestingModule();
      const { fixture } = crear({ rol });
      expect(fixture.nativeElement.textContent).not.toContain("Nuevo evento");
    }
  });

  it("no guarda sin título, sin invitados o con el fin antes del inicio", () => {
    const { c } = crear();
    c.nuevo();
    c.guardar();
    c.form.titulo = "Taller";
    c.guardar();
    c.form.invitados = [{ user_id: "u-1", nombre: "Paula" }];
    c.form.fin = c.form.inicio;
    c.guardar();
    expect(c.errorFechas).toContain("posterior");
    expect(service.crear).not.toHaveBeenCalled();
  });

  it("crea un evento y recarga", () => {
    const { c } = crear();
    c.nuevo();
    c.form.titulo = " Taller ";
    c.form.invitados = [{ user_id: "u-1", nombre: "Paula" }];
    service.listar.calls.reset();
    c.guardar();
    const datos = service.crear.calls.mostRecent().args[0];
    expect(datos.title).toBe("Taller");
    expect(datos.recipient_ids).toEqual(["u-1"]);
    expect(c.dialogo).toBeFalse();
    expect(service.listar).toHaveBeenCalled();
  });

  it("al editar conserva los invitados; si falla, el formulario queda abierto", () => {
    service.editar.and.returnValue(throwError(() => new Error("caído")));
    const { c } = crear();
    c.editar(evento());
    c.guardar();
    expect(service.editar.calls.mostRecent().args[1].recipient_ids).toEqual([
      "u-1",
    ]);
    expect(c.dialogo).toBeTrue();
    expect(c.guardando).toBeFalse();
  });

  it("elimina después de confirmar", () => {
    const { fixture, c } = crear();
    const confirmar = fixture.debugElement.injector.get(ConfirmationService);
    spyOn(confirmar, "confirm").and.callFake((o) => {
      o.accept?.();
      return confirmar;
    });
    c.eliminar(evento());
    expect(service.eliminar).toHaveBeenCalledWith("evt-1");
  });

  it("no sugiere a quien ya está invitado", () => {
    service.buscarInvitados.and.returnValue(
      of([
        { user_id: "u-1", nombre: "Paula" },
        { user_id: "u-2", nombre: "Pedro" },
      ]),
    );
    const { c } = crear();
    c.editar(evento());
    c.buscarInvitados("p");
    expect(c.sugerencias.map((s) => s.user_id)).toEqual(["u-2"]);
  });

  it("avisa si no se pudo cargar", () => {
    service.listar.and.returnValue(throwError(() => new Error("sin conexión")));
    const { fixture } = crear();
    expect(fixture.nativeElement.textContent).toContain("sin conexión");
  });

  describe("respuesta del invitado", () => {
    const futuro = () =>
      evento({
        can_edit: false,
        recipients: undefined,
        my_response: "pendiente",
        starts_at: new Date(Date.now() + 86400000).toISOString(),
        ends_at: new Date(Date.now() + 90000000).toISOString(),
      });

    it("el invitado puede aceptar un evento que no terminó", () => {
      const { c } = crear({ rol: "role_participant" });
      const e = futuro();
      service.responder.and.returnValue(of({ ...e, my_response: "aceptado" }));
      c.verDetalle(e);
      expect(c.puedeResponder(e)).toBeTrue();
      c.responder(e, "aceptado");
      expect(service.responder).toHaveBeenCalledWith("evt-1", "aceptado");
      expect(c.detalle?.my_response).toBe("aceptado");
    });

    it("quien creó el evento o un evento terminado no muestran los botones", () => {
      const { c } = crear();
      expect(c.puedeResponder(evento())).toBeFalse();
      expect(
        c.puedeResponder(evento({ can_edit: false, my_response: "pendiente" })),
      ).toBeFalse();
    });

    it("si falla, avisa y deja responder de nuevo", () => {
      const { c } = crear({ rol: "role_participant" });
      service.responder.and.returnValue(
        throwError(() => new Error("El evento ya terminó.")),
      );
      c.responder(futuro(), "rechazado");
      expect(c.respondiendo).toBeFalse();
    });

    it("muestra la respuesta de cada invitado a quien creó el evento", () => {
      const { c } = crear();
      expect(c.textoRespuesta("aceptado")).toBe("Asiste");
      expect(c.textoRespuesta("rechazado")).toBe("No asiste");
      expect(c.textoRespuesta(undefined)).toBe("Sin responder");
    });
  });
});

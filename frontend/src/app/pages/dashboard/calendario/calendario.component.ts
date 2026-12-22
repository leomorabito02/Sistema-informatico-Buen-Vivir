import { DatePipe, NgTemplateOutlet } from "@angular/common";
import { Component, OnInit, inject } from "@angular/core";
import { FormsModule } from "@angular/forms";
import { ActivatedRoute } from "@angular/router";
import { ConfirmationService, MessageService } from "primeng/api";
import { AutoCompleteModule } from "primeng/autocomplete";
import { ButtonModule } from "primeng/button";
import { ConfirmDialogModule } from "primeng/confirmdialog";
import { DialogModule } from "primeng/dialog";
import { InputTextModule } from "primeng/inputtext";
import { TextareaModule } from "primeng/textarea";
import { ToastModule } from "primeng/toast";
import { AuthService } from "../../../services/auth.service";
import {
  CalendarService,
  Evento,
  Invitado,
  RespuestaEvento,
} from "../../../services/calendar.service";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import { formatYMD, parseYMD } from "../../../shared/utils/date-ymd";

export type Vista = "mes" | "semana" | "dia";

interface Dia {
  fecha: Date;
  hoy: boolean;
  /** En la vista de mes, día que pertenece al mes anterior o al siguiente. */
  fuera: boolean;
  eventos: Evento[];
}

interface FormEvento {
  titulo: string;
  inicio: string;
  fin: string;
  ubicacion: string;
  descripcion: string;
  invitados: Invitado[];
}

const GESTORES = ["role_admin", "role_dev", "role_volunteer", "role_teacher"];

const MESES = [
  "enero",
  "febrero",
  "marzo",
  "abril",
  "mayo",
  "junio",
  "julio",
  "agosto",
  "septiembre",
  "octubre",
  "noviembre",
  "diciembre",
];

const RESPUESTAS: Record<RespuestaEvento, string> = {
  pendiente: "Sin responder",
  aceptado: "Asiste",
  rechazado: "No asiste",
};

const ROLES: Record<string, string> = {
  role_admin: "Responsable",
  role_volunteer: "Voluntariado",
  role_teacher: "Docente",
  role_participant: "Participante",
  role_company: "Empresa",
};

function sumarDias(d: Date, dias: number): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + dias);
}

/** Lunes de la semana de una fecha. */
function lunesDe(d: Date): Date {
  return sumarDias(d, -((d.getDay() + 6) % 7));
}

/** Valor de un campo datetime-local ("AAAA-MM-DDTHH:mm", hora local). */
function aCampo(d: Date): string {
  const dos = (n: number) => String(n).padStart(2, "0");
  return `${formatYMD(d)}T${dos(d.getHours())}:${dos(d.getMinutes())}`;
}

/**
 * Calendario (HU-63 y HU-64): cada usuario ve los eventos que creó o a los que está
 * invitado. Administración, voluntariado y docentes internos crean eventos; solo quien
 * creó un evento lo edita o lo elimina.
 */
@Component({
  selector: "app-calendario",
  standalone: true,
  imports: [
    DatePipe,
    NgTemplateOutlet,
    FormsModule,
    AutoCompleteModule,
    ButtonModule,
    ConfirmDialogModule,
    DialogModule,
    InputTextModule,
    TextareaModule,
    ToastModule,
    ErrorStateComponent,
  ],
  providers: [MessageService, ConfirmationService],
  templateUrl: "./calendario.component.html",
  styleUrl: "./calendario.component.css",
})
export class CalendarioComponent implements OnInit {
  private readonly service = inject(CalendarService);
  private readonly auth = inject(AuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly toast = inject(MessageService);
  private readonly confirm = inject(ConfirmationService);

  readonly vistas: { valor: Vista; label: string }[] = [
    { valor: "mes", label: "Mes" },
    { valor: "semana", label: "Semana" },
    { valor: "dia", label: "Día" },
  ];
  readonly diasSemana = ["Lun", "Mar", "Mié", "Jue", "Vie", "Sáb", "Dom"];
  readonly maxPorDia = 3;

  vista: Vista = "mes";
  fecha = new Date();
  dias: Dia[] = [];
  cargando = false;
  error = "";
  puedeGestionar = false;
  /** Número del último pedido: descarta respuestas de un período que ya no se ve. */
  private pedido = 0;

  detalle: Evento | null = null;
  detalleVisible = false;
  respondiendo = false;

  dialogo = false;
  editandoId: string | null = null;
  guardando = false;
  intentado = false;
  form: FormEvento = this.formVacio();
  sugerencias: Invitado[] = [];

  ngOnInit(): void {
    const fecha = this.route.snapshot.queryParamMap.get("fecha");
    if (fecha && /^\d{4}-\d{2}-\d{2}$/.test(fecha)) {
      this.fecha = parseYMD(fecha);
      this.vista = "dia";
    }
    this.auth.isAuthenticated().subscribe({
      next: (me) =>
        (this.puedeGestionar = GESTORES.includes(
          me.role_id ?? me.user?.role_id ?? "",
        )),
      error: () => (this.puedeGestionar = false),
    });
    this.cargar();
  }

  /** Primer día visible y cantidad de días de la vista actual. */
  private periodo(): { desde: Date; cantidad: number } {
    if (this.vista === "dia") {
      return { desde: sumarDias(this.fecha, 0), cantidad: 1 };
    }
    if (this.vista === "semana") {
      return { desde: lunesDe(this.fecha), cantidad: 7 };
    }
    const primero = new Date(
      this.fecha.getFullYear(),
      this.fecha.getMonth(),
      1,
    );
    const ultimo = new Date(
      this.fecha.getFullYear(),
      this.fecha.getMonth() + 1,
      0,
    );
    const previos = (primero.getDay() + 6) % 7;
    return {
      desde: lunesDe(primero),
      cantidad: Math.ceil((previos + ultimo.getDate()) / 7) * 7,
    };
  }

  cargar(): void {
    const { desde, cantidad } = this.periodo();
    const pedido = ++this.pedido;
    this.cargando = true;
    this.error = "";
    this.armarDias([]);
    this.service.listar(desde, sumarDias(desde, cantidad)).subscribe({
      next: (eventos) => {
        if (pedido !== this.pedido) return;
        this.cargando = false;
        this.armarDias(eventos);
      },
      error: (e: Error) => {
        if (pedido !== this.pedido) return;
        this.cargando = false;
        this.error = e.message;
      },
    });
  }

  private armarDias(eventos: Evento[]): void {
    const { desde, cantidad } = this.periodo();
    const hoy = formatYMD(new Date());
    this.dias = Array.from({ length: cantidad }, (_, i) => {
      const fecha = sumarDias(desde, i);
      const siguiente = sumarDias(desde, i + 1);
      return {
        fecha,
        hoy: formatYMD(fecha) === hoy,
        fuera:
          this.vista === "mes" && fecha.getMonth() !== this.fecha.getMonth(),
        eventos: eventos.filter(
          (e) =>
            new Date(e.starts_at) < siguiente && new Date(e.ends_at) > fecha,
        ),
      };
    });
  }

  get titulo(): string {
    const texto = (d: Date) =>
      `${d.getDate()} de ${MESES[d.getMonth()]} de ${d.getFullYear()}`;
    if (this.vista === "dia") {
      return texto(this.fecha);
    }
    if (this.vista === "semana") {
      const lunes = lunesDe(this.fecha);
      return `${texto(lunes)} al ${texto(sumarDias(lunes, 6))}`;
    }
    const mes = MESES[this.fecha.getMonth()];
    return `${mes[0].toUpperCase()}${mes.slice(1)} de ${this.fecha.getFullYear()}`;
  }

  cambiarVista(vista: Vista): void {
    this.vista = vista;
    this.cargar();
  }

  /** Pasa al período anterior (-1) o al siguiente (1). */
  mover(sentido: 1 | -1): void {
    if (this.vista === "mes") {
      this.fecha = new Date(
        this.fecha.getFullYear(),
        this.fecha.getMonth() + sentido,
        1,
      );
    } else {
      this.fecha = sumarDias(
        this.fecha,
        this.vista === "semana" ? 7 * sentido : sentido,
      );
    }
    this.cargar();
  }

  irAHoy(): void {
    this.fecha = new Date();
    this.cargar();
  }

  verDia(fecha: Date): void {
    this.fecha = fecha;
    this.cambiarVista("dia");
  }

  nombreDia(fecha: Date): string {
    return this.diasSemana[(fecha.getDay() + 6) % 7];
  }

  /** Hora de inicio en ese día; vacía si el evento empezó un día anterior. */
  hora(e: Evento, dia: Date): string {
    const inicio = new Date(e.starts_at);
    return formatYMD(inicio) === formatYMD(dia) ? aCampo(inicio).slice(11) : "";
  }

  verDetalle(e: Evento): void {
    this.detalle = e;
    this.detalleVisible = true;
  }

  // ── Respuesta del invitado ──

  textoRespuesta(r?: RespuestaEvento): string {
    return RESPUESTAS[r ?? "pendiente"];
  }

  /** Se puede responder mientras el evento no haya terminado. */
  puedeResponder(e: Evento): boolean {
    return !!e.my_response && new Date(e.ends_at) > new Date();
  }

  responder(e: Evento, respuesta: "aceptado" | "rechazado"): void {
    if (this.respondiendo) return;
    this.respondiendo = true;
    this.service.responder(e.id, respuesta).subscribe({
      next: (actualizado) => {
        this.respondiendo = false;
        this.detalle = actualizado;
        this.toast.add({
          severity: "success",
          summary:
            respuesta === "aceptado"
              ? "Aceptaste la invitación"
              : "Rechazaste la invitación",
        });
        this.cargar();
      },
      error: (err: Error) => {
        this.respondiendo = false;
        this.avisarError("No se pudo guardar tu respuesta", err);
      },
    });
  }

  // ── Alta y edición (HU-64) ──

  private formVacio(): FormEvento {
    // Propone el día que se está mirando; en la vista de mes, hoy si es de ese mes.
    const ahora = new Date();
    const mismoMes =
      ahora.getMonth() === this.fecha.getMonth() &&
      ahora.getFullYear() === this.fecha.getFullYear();
    const dia = this.vista === "mes" && mismoMes ? ahora : this.fecha;
    const inicio = new Date(
      dia.getFullYear(),
      dia.getMonth(),
      dia.getDate(),
      ahora.getHours() + 1,
    );
    const fin = new Date(inicio.getTime() + 60 * 60 * 1000);
    return {
      titulo: "",
      inicio: aCampo(inicio),
      fin: aCampo(fin),
      ubicacion: "",
      descripcion: "",
      invitados: [],
    };
  }

  nuevo(): void {
    this.editandoId = null;
    this.intentado = false;
    this.form = this.formVacio();
    this.dialogo = true;
  }

  editar(e: Evento): void {
    this.detalleVisible = false;
    this.editandoId = e.id;
    this.intentado = false;
    this.form = {
      titulo: e.title,
      inicio: aCampo(new Date(e.starts_at)),
      fin: aCampo(new Date(e.ends_at)),
      ubicacion: e.location,
      descripcion: e.description,
      invitados: (e.recipients ?? []).map((r) => ({
        user_id: r.user_id,
        nombre: r.name,
      })),
    };
    this.dialogo = true;
  }

  buscarInvitados(q: string): void {
    this.service.buscarInvitados(q).subscribe({
      next: (usuarios) => {
        const elegidos = new Set(this.form.invitados.map((i) => i.user_id));
        this.sugerencias = usuarios.filter((u) => !elegidos.has(u.user_id));
      },
      error: (e: Error) => {
        this.sugerencias = [];
        this.avisarError("No se pudo buscar", e);
      },
    });
  }

  rol(roleId?: string): string {
    return ROLES[roleId ?? ""] ?? "";
  }

  get errorFechas(): string {
    if (!this.form.inicio || !this.form.fin) {
      return "Indicá la fecha y la hora de inicio y de fin.";
    }
    return new Date(this.form.fin) > new Date(this.form.inicio)
      ? ""
      : "El fin tiene que ser posterior al inicio.";
  }

  get formValido(): boolean {
    return !!(
      this.form.titulo.trim() &&
      !this.errorFechas &&
      this.form.invitados.length
    );
  }

  guardar(): void {
    this.intentado = true;
    if (!this.formValido || this.guardando) return;
    this.guardando = true;
    const datos = {
      title: this.form.titulo.trim(),
      description: this.form.descripcion.trim(),
      location: this.form.ubicacion.trim(),
      starts_at: new Date(this.form.inicio).toISOString(),
      ends_at: new Date(this.form.fin).toISOString(),
      recipient_ids: this.form.invitados.map((i) => i.user_id),
    };
    const editando = this.editandoId;
    const pedido = editando
      ? this.service.editar(editando, datos)
      : this.service.crear(datos);
    pedido.subscribe({
      next: () => {
        this.guardando = false;
        this.dialogo = false;
        this.toast.add({
          severity: "success",
          summary: editando ? "Evento modificado" : "Evento creado",
        });
        this.cargar();
      },
      error: (e: Error) => {
        this.guardando = false;
        this.avisarError("No se pudo guardar el evento", e);
      },
    });
  }

  eliminar(e: Evento): void {
    this.confirm.confirm({
      header: "Eliminar evento",
      message: `¿Eliminar «${e.title}»? Se les avisa a los invitados que se canceló.`,
      acceptLabel: "Eliminar",
      rejectLabel: "Volver",
      acceptButtonStyleClass: "p-button-danger",
      rejectButtonStyleClass: "p-button-text",
      accept: () => {
        this.service.eliminar(e.id).subscribe({
          next: () => {
            this.detalleVisible = false;
            this.toast.add({
              severity: "success",
              summary: "Evento eliminado",
            });
            this.cargar();
          },
          error: (err: Error) =>
            this.avisarError("No se pudo eliminar el evento", err),
        });
      },
    });
  }

  private avisarError(summary: string, e: Error): void {
    this.toast.add({ severity: "error", summary, detail: e.message });
  }
}

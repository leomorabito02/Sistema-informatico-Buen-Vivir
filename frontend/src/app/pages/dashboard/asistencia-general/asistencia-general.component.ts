import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { TableModule } from "primeng/table";
import { ButtonModule } from "primeng/button";
import { CardModule } from "primeng/card";
import { DatePickerModule } from "primeng/datepicker";
import { InputTextModule } from "primeng/inputtext";
import { TagModule } from "primeng/tag";
import { MessageModule } from "primeng/message";
import { DialogModule } from "primeng/dialog";
import { MessageService } from "primeng/api";

import { EducationService } from "../../../services/education.service";
import {
  formatDMY,
  formatYMD,
  parseYMD,
  todayYMD,
} from "../../../shared/utils/date-ymd";
import {
  FormatoReporte,
  descargarReporte,
  reporteAsistenciaGeneral,
} from "../../../shared/utils/reporte-asistencia";
import { LoadingStateComponent } from "../../../shared/components/loading-state.component";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";

interface AttendanceRow {
  participanteId: string;
  nombreCompleto: string;
  /** null = todavía sin registrar ese día. */
  presente: boolean | null;
  observacion: string;
  /** Lo que está guardado, para saber qué cambió. */
  guardado: { presente: boolean | null; observacion: string };
}

/**
 * Asistencia general del centro (HU-19bis): control diario, independiente de los
 * cursos. Un día ya cargado se muestra en modo lectura (Presente / Ausente / Sin
 * registrar) y se corrige con "Editar". Solo se envían las filas que cambiaron.
 * También descarga el reporte de un período, con las observaciones.
 */
@Component({
  selector: "app-asistencia-general",
  standalone: true,
  imports: [
    LoadingStateComponent,
    ErrorStateComponent,
    CommonModule,
    FormsModule,
    TableModule,
    ButtonModule,
    CardModule,
    DatePickerModule,
    InputTextModule,
    TagModule,
    MessageModule,
    DialogModule,
  ],
  templateUrl: "./asistencia-general.component.html",
  styleUrls: ["./asistencia-general.component.css"],
})
export class AsistenciaGeneralComponent implements OnInit {
  private education = inject(EducationService);
  // El toast global de la app (app.component) queda por encima del menú.
  private toast = inject(MessageService);

  selectedDate: Date = parseYMD(todayYMD());
  loading = false;
  error = "";
  guardando = false;
  /** true = se están marcando o corrigiendo asistencias. */
  editando = false;
  /** Hora del último guardado de este día en esta pantalla, para el aviso. */
  guardadoA: Date | null = null;

  rows: AttendanceRow[] = [];

  dialogoReporte = false;
  reporteDesde: Date = primerDiaDelMes(new Date());
  reporteHasta: Date = parseYMD(todayYMD());
  generandoReporte: FormatoReporte | null = null;

  readonly formatDMY = formatDMY;

  ngOnInit() {
    this.cargar();
  }

  get fecha(): string {
    return formatYMD(this.selectedDate);
  }

  onDateChange() {
    this.guardadoA = null;
    this.cargar();
  }

  cargar() {
    this.loading = true;
    this.error = "";
    this.education.getGeneralAttendance(this.fecha).subscribe({
      next: (list) => {
        this.rows = list
          .map((p) => {
            const observacion = p.observacion ?? "";
            return {
              participanteId: p.participanteId,
              nombreCompleto:
                `${p.nombre ?? ""} ${p.apellido ?? ""}`.trim() ||
                "Participante sin nombre",
              presente: p.presente,
              observacion,
              guardado: { presente: p.presente, observacion },
            };
          })
          .sort((a, b) => a.nombreCompleto.localeCompare(b.nombreCompleto));
        // Un día sin nada cargado arranca listo para marcar.
        this.editando = this.registrados === 0;
        this.loading = false;
      },
      error: (err: Error) => {
        this.error = err.message;
        this.loading = false;
      },
    });
  }

  marcar(row: AttendanceRow, presente: boolean) {
    row.presente = presente;
  }

  editar() {
    this.editando = true;
  }

  /** Descarta lo que no se guardó y vuelve al modo lectura. */
  cancelarEdicion() {
    for (const r of this.rows) {
      r.presente = r.guardado.presente;
      r.observacion = r.guardado.observacion;
    }
    this.editando = this.registrados === 0;
  }

  cambio(row: AttendanceRow): boolean {
    return (
      row.presente !== null &&
      (row.presente !== row.guardado.presente ||
        row.observacion.trim() !== row.guardado.observacion.trim())
    );
  }

  /** Filas con un cambio para guardar. */
  get pendientesDeGuardar(): number {
    return this.rows.filter((r) => this.cambio(r)).length;
  }

  /** Filas con asistencia ya guardada ese día. */
  get registrados(): number {
    return this.rows.filter((r) => r.guardado.presente !== null).length;
  }

  get presentes(): number {
    return this.rows.filter((r) => r.guardado.presente === true).length;
  }

  get ausentes(): number {
    return this.rows.filter((r) => r.guardado.presente === false).length;
  }

  get sinRegistrar(): number {
    return this.rows.length - this.registrados;
  }

  guardar() {
    const payload = this.rows
      .filter((r) => this.cambio(r))
      .map((r) => ({
        participanteId: r.participanteId,
        presente: r.presente as boolean,
        observacion: r.observacion.trim() || undefined,
      }));
    if (payload.length === 0) return;
    this.guardando = true;
    this.error = "";
    this.education.registerGeneralAttendance(this.fecha, payload).subscribe({
      next: () => {
        this.guardando = false;
        this.guardadoA = new Date();
        this.toast.add({
          severity: "success",
          summary: "Asistencia guardada",
          detail: `Se guardaron ${payload.length} participante(s) del ${formatDMY(this.fecha)}.`,
        });
        this.cargar();
      },
      error: (err: Error) => {
        this.guardando = false;
        this.toast.add({
          severity: "error",
          summary: "No se pudo guardar la asistencia",
          detail: err.message,
          life: 8000,
        });
      },
    });
  }

  abrirReporte() {
    this.dialogoReporte = true;
  }

  get rangoReporteValido(): boolean {
    return this.reporteDesde <= this.reporteHasta;
  }

  descargar(formato: FormatoReporte) {
    if (!this.rangoReporteValido || this.generandoReporte) return;
    const desde = formatYMD(this.reporteDesde);
    const hasta = formatYMD(this.reporteHasta);
    this.generandoReporte = formato;
    this.education.getGeneralAttendanceReport(desde, hasta).subscribe({
      next: async (registros) => {
        try {
          await descargarReporte(
            reporteAsistenciaGeneral(registros, desde, hasta),
            formato,
          );
          this.dialogoReporte = false;
        } catch {
          this.toast.add({
            severity: "error",
            summary: "No se pudo generar el reporte",
            detail: "Probá de nuevo en unos segundos.",
          });
        } finally {
          this.generandoReporte = null;
        }
      },
      error: (err: Error) => {
        this.generandoReporte = null;
        this.toast.add({
          severity: "error",
          summary: "No se pudo generar el reporte",
          detail: err.message,
          life: 8000,
        });
      },
    });
  }
}

function primerDiaDelMes(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), 1);
}

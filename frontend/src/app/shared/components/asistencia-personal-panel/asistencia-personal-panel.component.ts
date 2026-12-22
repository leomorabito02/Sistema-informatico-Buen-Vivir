import {
  Component,
  Input,
  OnChanges,
  SimpleChanges,
  inject,
} from "@angular/core";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { ButtonModule } from "primeng/button";
import { CardModule } from "primeng/card";
import { DatePickerModule } from "primeng/datepicker";
import { ProgressBarModule } from "primeng/progressbar";
import { TableModule } from "primeng/table";
import { TagModule } from "primeng/tag";
import { MessageService } from "primeng/api";

import { EducationService } from "../../../services/education.service";
import { PersonalAttendanceReport } from "../../../core/models/education.model";
import { formatDMY, formatYMD } from "../../utils/date-ymd";
import {
  FormatoReporte,
  descargarReporteMultiSeccion,
  reporteAsistenciaPersonal,
} from "../../utils/reporte-asistencia";
import { LoadingStateComponent } from "../loading-state.component";
import { ErrorStateComponent } from "../error-state.component";

/**
 * Reusable panel displaying a participant's daily center attendance and
 * course activity submissions, with optional date filtering and PDF/Excel export.
 */
@Component({
  selector: "app-asistencia-personal-panel",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    ButtonModule,
    CardModule,
    DatePickerModule,
    ProgressBarModule,
    TableModule,
    TagModule,
    LoadingStateComponent,
    ErrorStateComponent,
  ],
  templateUrl: "./asistencia-personal-panel.component.html",
  styleUrls: ["./asistencia-personal-panel.component.css"],
})
export class AsistenciaPersonalPanelComponent implements OnChanges {
  private readonly education = inject(EducationService);
  private readonly toast = inject(MessageService);

  @Input({ required: true }) participanteId = "";
  @Input() participanteNombre = "";
  @Input() compacto = false;
  /**
   * Modo docente interno: pide solo las entregas en sus cursos y no muestra la
   * asistencia diaria al centro.
   */
  @Input() soloCursos = false;

  loading = false;
  error = "";
  reporte: PersonalAttendanceReport | null = null;

  fechaDesde: Date | null = null;
  fechaHasta: Date | null = null;
  generandoReporte: FormatoReporte | null = null;

  readonly formatDMY = formatDMY;

  ngOnChanges(changes: SimpleChanges): void {
    if (changes["participanteId"] && this.participanteId) {
      this.cargar();
    }
  }

  get rangoValido(): boolean {
    if (this.fechaDesde && this.fechaHasta) {
      return this.fechaDesde <= this.fechaHasta;
    }
    return true;
  }

  get tieneFiltrosFecha(): boolean {
    return Boolean(this.fechaDesde || this.fechaHasta);
  }

  get nombreMostrado(): string {
    if (this.reporte) {
      const apiName =
        `${this.reporte.nombre ?? ""} ${this.reporte.apellido ?? ""}`.trim();
      if (apiName) return apiName;
    }
    return this.participanteNombre || this.participanteId;
  }

  cargar(): void {
    const id = this.participanteId?.trim();
    if (!id || !this.rangoValido) return;

    const desde = this.fechaDesde ? formatYMD(this.fechaDesde) : "";
    const hasta = this.fechaHasta ? formatYMD(this.fechaHasta) : "";

    this.loading = true;
    this.error = "";
    const pedido = this.soloCursos
      ? this.education.getTeacherParticipantAttendance(id, desde, hasta)
      : this.education.getParticipantPersonalAttendance(id, desde, hasta);
    pedido.subscribe({
        next: (data) => {
          this.reporte = data;
          this.loading = false;
        },
        error: (err: Error) => {
          this.error =
            err?.message || "No se pudo cargar la asistencia personal.";
          this.reporte = null;
          this.loading = false;
        },
      });
  }

  limpiarFiltros(): void {
    this.fechaDesde = null;
    this.fechaHasta = null;
    this.cargar();
  }

  async descargar(formato: FormatoReporte): Promise<void> {
    if (!this.reporte || this.generandoReporte) return;
    this.generandoReporte = formato;
    try {
      const tabla = reporteAsistenciaPersonal(
        this.reporte,
        this.participanteNombre,
        { soloCursos: this.soloCursos },
      );
      await descargarReporteMultiSeccion(tabla, formato);
    } catch {
      this.toast.add({
        severity: "error",
        summary: "No se pudo generar el reporte",
        detail: "Probá de nuevo en unos segundos.",
      });
    } finally {
      this.generandoReporte = null;
    }
  }
}

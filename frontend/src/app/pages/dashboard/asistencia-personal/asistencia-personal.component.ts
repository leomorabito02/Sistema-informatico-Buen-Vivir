import {
  Component,
  DestroyRef,
  ElementRef,
  OnInit,
  ViewChild,
  inject,
} from "@angular/core";
import { takeUntilDestroyed } from "@angular/core/rxjs-interop";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { ActivatedRoute, Router } from "@angular/router";
import { Observable, map } from "rxjs";
import { EducationService } from "../../../services/education.service";
import { AuthService } from "../../../services/auth.service";
import { ParticipanteResumen } from "../../../core/models/education.model";
import { etiquetaParticipante } from "../../../shared/components/participant-picker.component";
import { LoadingStateComponent } from "../../../shared/components/loading-state.component";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import { EmptyStateComponent } from "../../../shared/components/empty-state.component";
import { AsistenciaPersonalPanelComponent } from "../../../shared/components/asistencia-personal-panel/asistencia-personal-panel.component";
import { todayYMD } from "../../../shared/utils/date-ymd";

interface ActiveParticipantItem {
  participanteId: string;
  nombreCompleto: string;
  iniciales: string;
  /** Para el docente: sus cursos en los que está inscripto. */
  cursos?: string[];
}

function itemParticipante(
  participanteId: string,
  nombreRaw?: string,
  apellidoRaw?: string,
  cursos?: string[],
): ActiveParticipantItem {
  const nombre = nombreRaw?.trim() ?? "";
  const apellido = apellidoRaw?.trim() ?? "";
  const nombreCompleto = `${nombre} ${apellido}`.trim() || participanteId;
  const iniciales = (
    (nombre[0] ?? "") + (apellido[0] ?? "") ||
    nombreCompleto[0] ||
    "P"
  ).toUpperCase();
  return { participanteId, nombreCompleto, iniciales, cursos };
}

/**
 * Staff page for viewing and exporting a participant's consolidated attendance
 * (daily center attendance and course activity submissions). Lists all active,
 * non-blocked participants directly to skip an extra lookup step.
 *
 * El docente interno ve solo a los participantes de sus cursos y solo las entregas en
 * esos cursos, sin la asistencia diaria al centro.
 */
@Component({
  selector: "app-asistencia-personal",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    LoadingStateComponent,
    ErrorStateComponent,
    EmptyStateComponent,
    AsistenciaPersonalPanelComponent,
  ],
  templateUrl: "./asistencia-personal.component.html",
  styleUrls: ["./asistencia-personal.component.css"],
})
export class AsistenciaPersonalComponent implements OnInit {
  @ViewChild("panelSection")
  private readonly panelSection?: ElementRef<HTMLElement>;

  private readonly education = inject(EducationService);
  private readonly auth = inject(AuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);

  loadingParticipants = true;
  error = "";
  participants: ActiveParticipantItem[] = [];
  searchTerm = "";

  selectedParticipanteId = "";
  selectedParticipanteNombre = "";
  /** Docente interno: ve solo sus cursos. */
  esDocente = false;

  get filteredParticipants(): ActiveParticipantItem[] {
    const q = this.searchTerm.trim().toLowerCase();
    if (!q) return this.participants;
    return this.participants.filter(
      (p) =>
        p.nombreCompleto.toLowerCase().includes(q) ||
        p.participanteId.toLowerCase().includes(q),
    );
  }

  ngOnInit(): void {
    const queryId = (
      this.route.snapshot.queryParamMap.get("participanteId") ?? ""
    ).trim();
    const queryNombre = (
      this.route.snapshot.queryParamMap.get("nombre") ?? ""
    ).trim();
    if (queryId) {
      this.selectedParticipanteId = queryId;
      this.selectedParticipanteNombre = queryNombre;
    }
    this.auth
      .isAuthenticated()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (me) => {
          this.esDocente =
            (me.role_id ?? me.user?.role_id ?? "") === "role_teacher";
          this.loadParticipants();
        },
        error: () => this.loadParticipants(),
      });
  }

  private participantes$(): Observable<ActiveParticipantItem[]> {
    if (this.esDocente) {
      return this.education
        .listMyParticipants()
        .pipe(
          map((list) =>
            (list ?? []).map((p) =>
              itemParticipante(
                p.participanteId,
                p.nombre,
                p.apellido,
                p.cursos,
              ),
            ),
          ),
        );
    }
    return this.education
      .getGeneralAttendance(todayYMD())
      .pipe(
        map((list) =>
          (list ?? []).map((p) =>
            itemParticipante(p.participanteId, p.nombre, p.apellido),
          ),
        ),
      );
  }

  loadParticipants(): void {
    this.loadingParticipants = true;
    this.error = "";
    this.participantes$()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (list) => {
          this.participants = list.sort((a, b) =>
            a.nombreCompleto.localeCompare(b.nombreCompleto),
          );
          this.loadingParticipants = false;
          this.applyInitialSelection();
        },
        error: (err: Error) => {
          this.error =
            err?.message || "No se pudo cargar el listado de participantes.";
          this.loadingParticipants = false;
        },
      });
  }

  private applyInitialSelection(): void {
    if (this.selectedParticipanteId) {
      if (!this.selectedParticipanteNombre) {
        const match = this.participants.find(
          (p) => p.participanteId === this.selectedParticipanteId,
        );
        if (match) this.selectedParticipanteNombre = match.nombreCompleto;
      }
      return;
    }
    if (this.participants.length === 1) {
      this.selectParticipant(this.participants[0], false);
    }
  }

  selectParticipant(p: ActiveParticipantItem, scrollToPanel = true): void {
    if (this.selectedParticipanteId === p.participanteId) {
      if (scrollToPanel) this.scrollToPanelSection();
      return;
    }
    this.selectedParticipanteId = p.participanteId;
    this.selectedParticipanteNombre = p.nombreCompleto;
    this.syncQueryParams(p.participanteId, p.nombreCompleto);
    if (scrollToPanel) {
      setTimeout(() => this.scrollToPanelSection(), 0);
    }
  }

  clearSelection(): void {
    this.selectedParticipanteId = "";
    this.selectedParticipanteNombre = "";
    this.syncQueryParams(null, null);
  }

  onParticipanteSeleccionado(p: ParticipanteResumen | null): void {
    if (!p) {
      this.clearSelection();
      return;
    }
    const nombreCompleto = etiquetaParticipante(p);
    this.selectedParticipanteId = p.participanteId;
    this.selectedParticipanteNombre = nombreCompleto;
    this.syncQueryParams(p.participanteId, nombreCompleto);
  }

  private syncQueryParams(id: string | null, nombre: string | null): void {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: {
        participanteId: id || null,
        nombre: nombre || null,
      },
      queryParamsHandling: "merge",
      replaceUrl: true,
    });
  }

  private scrollToPanelSection(): void {
    this.panelSection?.nativeElement?.scrollIntoView({
      behavior: "smooth",
      block: "start",
    });
  }
}

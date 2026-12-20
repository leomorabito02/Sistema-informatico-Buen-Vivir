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
import { TableModule } from "primeng/table";
import { ButtonModule } from "primeng/button";
import { TagModule } from "primeng/tag";
import { CardModule } from "primeng/card";
import { ToastModule } from "primeng/toast";
import { MessageService } from "primeng/api";
import { Subject, catchError, forkJoin, of, switchMap } from "rxjs";

import { EducationService } from "../../../services/education.service";
import {
  Course,
  Enrollment,
  GeneralAttendance,
} from "../../../core/models/education.model";
import { LoadingStateComponent } from "../../../shared/components/loading-state.component";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import { EmptyStateComponent } from "../../../shared/components/empty-state.component";
import { etiquetaParticipante } from "../../../shared/components/participant-picker.component";
import { todayYMD } from "../../../shared/utils/date-ymd";

export type EnrollmentFilter = "todos" | "no_inscriptos" | "inscriptos";

export interface ParticipantEnrollmentRow {
  participanteId: string;
  nombreCompleto: string;
  estado: "inscripto" | "no_inscripto" | "finalizada" | "baja";
  estadoLabel: string;
  fechaInscripcion?: string;
}

function buildParticipantRows(
  activeList: GeneralAttendance[],
  enrollments: Enrollment[],
): ParticipantEnrollmentRow[] {
  const byId = new Map<string, Enrollment>();
  for (const e of enrollments) {
    const prev = byId.get(e.participanteId);
    if (!prev || e.estado === "activa") {
      byId.set(e.participanteId, e);
    }
  }

  const rows = new Map<string, ParticipantEnrollmentRow>();
  for (const p of activeList) {
    const enr = byId.get(p.participanteId);
    const nombreCompleto =
      `${p.nombre ?? ""} ${p.apellido ?? ""}`.trim() || p.participanteId;
    rows.set(p.participanteId, toRow(p.participanteId, nombreCompleto, enr));
  }

  for (const e of byId.values()) {
    if (!rows.has(e.participanteId)) {
      rows.set(
        e.participanteId,
        toRow(e.participanteId, etiquetaParticipante(e), e),
      );
    }
  }

  return [...rows.values()].sort((a, b) =>
    a.nombreCompleto.localeCompare(b.nombreCompleto),
  );
}

function toRow(
  participanteId: string,
  nombreCompleto: string,
  enrollment?: Enrollment,
): ParticipantEnrollmentRow {
  if (!enrollment) {
    return {
      participanteId,
      nombreCompleto,
      estado: "no_inscripto",
      estadoLabel: "No inscripto",
    };
  }
  if (enrollment.estado === "activa") {
    return {
      participanteId,
      nombreCompleto,
      estado: "inscripto",
      estadoLabel: "Inscripto",
      fechaInscripcion: enrollment.fechaInscripcion,
    };
  }
  if (enrollment.estado === "finalizada") {
    return {
      participanteId,
      nombreCompleto,
      estado: "finalizada",
      estadoLabel: "Finalizada",
      fechaInscripcion: enrollment.fechaInscripcion,
    };
  }
  return {
    participanteId,
    nombreCompleto,
    estado: "baja",
    estadoLabel: "Baja",
    fechaInscripcion: enrollment.fechaInscripcion,
  };
}

/**
 * Inscripción de participantes a cursos (HU-18), para admin y voluntario.
 * Muestra directamente los cursos publicados y activos (sin despublicados ni
 * finalizados) y la lista de participantes activos con su estado de inscripción.
 */
@Component({
  selector: "app-inscripciones",
  standalone: true,
  imports: [
    LoadingStateComponent,
    ErrorStateComponent,
    EmptyStateComponent,
    CommonModule,
    FormsModule,
    TableModule,
    ButtonModule,
    TagModule,
    CardModule,
    ToastModule,
  ],
  providers: [MessageService],
  templateUrl: "./inscripciones.component.html",
  styleUrls: ["./inscripciones.component.css"],
})
export class InscripcionesComponent implements OnInit {
  @ViewChild("participantsSection")
  private readonly participantsSection?: ElementRef<HTMLElement>;

  private readonly education = inject(EducationService);
  private readonly toast = inject(MessageService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly courseLoad$ = new Subject<string | null>();

  loading = true;
  error = "";

  availableCourses: Course[] = [];
  courseSearch = "";
  selectedCourseId: string | null = null;

  loadingParticipants = false;
  participantRows: ParticipantEnrollmentRow[] = [];
  participantSearch = "";
  statusFilter: EnrollmentFilter = "todos";
  enrollingId: string | null = null;

  get filteredCourses(): Course[] {
    const q = this.courseSearch.trim().toLowerCase();
    if (!q) return this.availableCourses;
    return this.availableCourses.filter((c) => {
      const haystack = [
        c.title,
        c.mode,
        c.trainingArea?.name,
        c.responsibleTeacherName,
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return haystack.includes(q);
    });
  }

  get selectedCourse(): Course | null {
    if (!this.selectedCourseId) return null;
    return (
      this.availableCourses.find((c) => c.id === this.selectedCourseId) ?? null
    );
  }

  get enrolledCount(): number {
    return this.participantRows.filter((r) => r.estado === "inscripto").length;
  }

  get notEnrolledCount(): number {
    return this.participantRows.filter((r) => r.estado !== "inscripto").length;
  }

  get filteredParticipants(): ParticipantEnrollmentRow[] {
    const q = this.participantSearch.trim().toLowerCase();
    return this.participantRows.filter((r) => {
      if (this.statusFilter === "inscriptos" && r.estado !== "inscripto") {
        return false;
      }
      if (this.statusFilter === "no_inscriptos" && r.estado === "inscripto") {
        return false;
      }
      if (!q) return true;
      return (
        r.nombreCompleto.toLowerCase().includes(q) ||
        r.participanteId.toLowerCase().includes(q)
      );
    });
  }

  ngOnInit() {
    this.initCourseStream();
    this.loadCourses();
  }

  private initCourseStream() {
    this.courseLoad$
      .pipe(
        switchMap((cursoId) => {
          this.participantRows = [];
          this.participantSearch = "";
          this.statusFilter = "todos";
          if (!cursoId) {
            this.loadingParticipants = false;
            return of(null);
          }
          this.loadingParticipants = true;
          this.error = "";
          return forkJoin({
            activeList: this.education
              .getGeneralAttendance(todayYMD())
              .pipe(catchError(() => of([] as GeneralAttendance[]))),
            enrollments: this.education.listCourseEnrollments(cursoId),
          }).pipe(
            catchError((err: Error) => {
              this.error = err.message;
              this.loadingParticipants = false;
              return of(null);
            }),
          );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((result) => {
        if (!result) return;
        this.participantRows = buildParticipantRows(
          result.activeList,
          result.enrollments,
        );
        this.loadingParticipants = false;
      });
  }

  loadCourses() {
    this.loading = true;
    this.error = "";
    this.education
      .listCourses()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (courses) => {
          // listCourses() returns published courses only; exclude finalized ones.
          this.availableCourses = courses.filter(
            (c) => !c.finalizado && c.estadoCurso !== "finalizado",
          );
          this.loading = false;
          this.applyInitialSelection();
        },
        error: (err: Error) => {
          this.error = err.message;
          this.loading = false;
        },
      });
  }

  private applyInitialSelection() {
    const queryCurso = this.route.snapshot.queryParamMap.get("curso");
    if (queryCurso && this.availableCourses.some((c) => c.id === queryCurso)) {
      this.selectCourse(queryCurso, false);
      return;
    }
    if (this.availableCourses.length === 1) {
      this.selectCourse(this.availableCourses[0].id, false);
    }
  }

  selectCourse(courseId: string, scrollToList = true) {
    if (this.selectedCourseId === courseId && !this.error) {
      if (scrollToList) this.scrollToParticipantsSection();
      return;
    }
    this.selectedCourseId = courseId;
    this.syncCourseQueryParam(courseId);
    this.onCourseChange();
    if (scrollToList) {
      setTimeout(() => this.scrollToParticipantsSection(), 0);
    }
  }

  clearSelection() {
    this.selectedCourseId = null;
    this.error = "";
    this.syncCourseQueryParam(null);
    this.onCourseChange();
  }

  onCourseChange() {
    this.courseLoad$.next(this.selectedCourseId);
  }

  retry() {
    if (this.availableCourses.length === 0) {
      this.loadCourses();
      return;
    }
    if (this.selectedCourseId) {
      this.onCourseChange();
    }
  }

  inscribir(row: ParticipantEnrollmentRow) {
    if (
      !this.selectedCourseId ||
      row.estado === "inscripto" ||
      this.enrollingId
    ) {
      return;
    }
    this.enrollingId = row.participanteId;
    this.education
      .enrollParticipant(this.selectedCourseId, {
        participanteId: row.participanteId,
      })
      .subscribe({
        next: (created) => {
          this.enrollingId = null;
          this.participantRows = this.participantRows.map((item) =>
            item.participanteId === row.participanteId
              ? {
                  ...item,
                  estado: "inscripto",
                  estadoLabel: "Inscripto",
                  fechaInscripcion:
                    created?.fechaInscripcion ?? new Date().toISOString(),
                }
              : item,
          );
          this.toast.add({
            severity: "success",
            summary: "Inscripción registrada",
            detail: row.nombreCompleto,
          });
        },
        error: (err: Error) => {
          this.enrollingId = null;
          this.toast.add({
            severity: "error",
            summary: "No se pudo inscribir",
            detail: err.message,
          });
        },
      });
  }

  estadoSeverity(estado: string): string {
    switch (estado) {
      case "inscripto":
      case "activa":
        return "success";
      case "finalizada":
        return "info";
      case "baja":
        return "danger";
      case "no_inscripto":
      default:
        return "secondary";
    }
  }

  private syncCourseQueryParam(courseId: string | null) {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { curso: courseId || null },
      queryParamsHandling: "merge",
      replaceUrl: true,
    });
  }

  private scrollToParticipantsSection() {
    this.participantsSection?.nativeElement?.scrollIntoView({
      behavior: "smooth",
      block: "start",
    });
  }
}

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
import { ActivatedRoute, Router, RouterLink } from "@angular/router";
import { ButtonModule } from "primeng/button";
import { MessageService } from "primeng/api";
import { Subject, forkJoin, of } from "rxjs";
import { catchError, map, switchMap } from "rxjs/operators";

import { EducationService } from "../../../services/education.service";
import { Activity, Course } from "../../../core/models/education.model";
import { LoadingStateComponent } from "../../../shared/components/loading-state.component";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import { EmptyStateComponent } from "../../../shared/components/empty-state.component";
import {
  AttendanceMatrixComponent,
  AttendanceMatrixRow,
  buildAttendanceMatrixRows,
} from "../../../shared/components/attendance-matrix.component";
import {
  FormatoReporte,
  descargarReporte,
  reporteAsistenciaCurso,
} from "../../../shared/utils/reporte-asistencia";
import { etiquetaParticipante } from "../../../shared/components/participant-picker.component";

/**
 * Historial de asistencia (HU-19) para admin y voluntario, solo consulta: la asistencia
 * la genera cada entrega. Lista los cursos activos directamente, persiste la selección
 * en `?curso=` y cancela cargas previas al cambiar rápido de curso.
 */
@Component({
  selector: "app-asistencia-cursos",
  standalone: true,
  imports: [
    LoadingStateComponent,
    ErrorStateComponent,
    EmptyStateComponent,
    CommonModule,
    FormsModule,
    RouterLink,
    ButtonModule,
    AttendanceMatrixComponent,
  ],
  templateUrl: "./asistencia-cursos.component.html",
  styleUrls: ["./asistencia-cursos.component.css"],
})
export class AsistenciaCursosComponent implements OnInit {
  @ViewChild("matrixSection")
  private readonly matrixSection?: ElementRef<HTMLElement>;

  private readonly education = inject(EducationService);
  private readonly toast = inject(MessageService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly matrixLoad$ = new Subject<string | null>();

  loadingCourses = true;
  error = "";

  activeCourses: Course[] = [];
  searchTerm = "";
  participantSearch = "";
  selectedCourseId: string | null = null;

  loadingMatrix = false;
  activities: Activity[] = [];
  rows: AttendanceMatrixRow[] = [];
  generandoReporte: FormatoReporte | null = null;

  get filteredCourses(): Course[] {
    const q = this.searchTerm.trim().toLowerCase();
    if (!q) return this.activeCourses;
    return this.activeCourses.filter((c) => {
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

  get filteredRows(): AttendanceMatrixRow[] {
    const q = this.participantSearch.trim().toLowerCase();
    if (!q) return this.rows;
    return this.rows.filter((r) => r.nombre.toLowerCase().includes(q));
  }

  get selectedCourse(): Course | null {
    if (!this.selectedCourseId) return null;
    return (
      this.activeCourses.find((c) => c.id === this.selectedCourseId) ?? null
    );
  }

  get averageAttendancePercent(): number {
    const totalCells = this.rows.length * this.activities.length;
    if (totalCells === 0) return 0;
    const activityIds = new Set(this.activities.map((a) => a.id));
    let presentCount = 0;
    for (const row of this.rows) {
      for (const actId of row.presentes) {
        if (activityIds.has(actId)) presentCount++;
      }
    }
    return Math.round((presentCount / totalCells) * 100);
  }

  get showSummary(): boolean {
    return (
      !!this.selectedCourseId &&
      !this.loadingMatrix &&
      this.activities.length > 0 &&
      this.rows.length > 0
    );
  }

  ngOnInit() {
    this.initMatrixStream();
    this.loadActiveCourses();
  }

  private initMatrixStream() {
    this.matrixLoad$
      .pipe(
        switchMap((cursoId) => {
          this.activities = [];
          this.rows = [];
          this.participantSearch = "";
          if (!cursoId) {
            this.loadingMatrix = false;
            return of(null);
          }
          this.loadingMatrix = true;
          this.error = "";
          return forkJoin({
            enrollments: this.education.listCourseEnrollments(cursoId),
            activities: this.education.listCourseActivities(cursoId),
          }).pipe(
            switchMap(({ enrollments, activities }) =>
              (activities.length
                ? forkJoin(
                    activities.map((a) =>
                      this.education.listActivityAttendance(a.id),
                    ),
                  )
                : of([])
              ).pipe(
                map((porActividad) => ({
                  enrollments,
                  activities,
                  attendance: porActividad.flat(),
                })),
              ),
            ),
            catchError((err: Error) => {
              this.error = err.message;
              this.loadingMatrix = false;
              return of(null);
            }),
          );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((result) => {
        if (!result) return;
        const { enrollments, activities, attendance } = result;
        this.activities = activities;
        const nombres = new Map(
          enrollments.map((e) => [e.participanteId, etiquetaParticipante(e)]),
        );
        this.rows = buildAttendanceMatrixRows(enrollments, attendance, nombres);
        this.loadingMatrix = false;
      });
  }

  loadActiveCourses() {
    this.loadingCourses = true;
    this.error = "";
    this.education
      .listCourses()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (courses) => {
          this.activeCourses = courses.filter(
            (c) => !c.finalizado && c.estadoCurso !== "finalizado",
          );
          this.loadingCourses = false;
          this.applyInitialSelection();
        },
        error: (err: Error) => {
          this.error = err.message;
          this.loadingCourses = false;
        },
      });
  }

  private applyInitialSelection() {
    const queryCurso = this.route.snapshot.queryParamMap.get("curso");
    if (queryCurso && this.activeCourses.some((c) => c.id === queryCurso)) {
      this.selectCourse(queryCurso, false);
      return;
    }
    if (this.activeCourses.length === 1) {
      this.selectCourse(this.activeCourses[0].id, false);
    }
  }

  selectCourse(courseId: string, scrollToMatrix = true) {
    if (this.selectedCourseId === courseId && !this.error) {
      if (scrollToMatrix) this.scrollToMatrixSection();
      return;
    }
    this.selectedCourseId = courseId;
    this.syncCourseQueryParam(courseId);
    this.onCourseChange();
    if (scrollToMatrix) {
      setTimeout(() => this.scrollToMatrixSection(), 0);
    }
  }

  clearSelection() {
    this.selectedCourseId = null;
    this.error = "";
    this.syncCourseQueryParam(null);
    this.onCourseChange();
  }

  onCourseChange() {
    this.matrixLoad$.next(this.selectedCourseId);
  }

  retry() {
    if (this.activeCourses.length === 0) {
      this.loadActiveCourses();
      return;
    }
    if (this.selectedCourseId) {
      this.onCourseChange();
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

  private scrollToMatrixSection() {
    this.matrixSection?.nativeElement?.scrollIntoView({
      behavior: "smooth",
      block: "start",
    });
  }

  /** Hay algo para descargar: un curso con actividades y participantes. */
  get puedeDescargar(): boolean {
    return this.showSummary;
  }

  /** Descarga la matriz del curso elegido como Excel o PDF. */
  async descargar(formato: FormatoReporte) {
    if (!this.puedeDescargar || this.generandoReporte) return;
    const curso = this.selectedCourse?.title ?? this.selectedCourseId ?? "";
    this.generandoReporte = formato;
    try {
      await descargarReporte(
        reporteAsistenciaCurso(curso, this.activities, this.rows),
        formato,
      );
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

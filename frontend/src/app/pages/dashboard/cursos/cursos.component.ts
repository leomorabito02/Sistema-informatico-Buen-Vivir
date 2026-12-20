import { Component, DestroyRef, OnInit, inject } from "@angular/core";
import { takeUntilDestroyed } from "@angular/core/rxjs-interop";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { Router } from "@angular/router";
import { ButtonModule } from "primeng/button";
import { CardModule } from "primeng/card";
import { TagModule } from "primeng/tag";
import { InputTextModule } from "primeng/inputtext";
import { TooltipModule } from "primeng/tooltip";
import { DialogModule } from "primeng/dialog";
import { SelectModule } from "primeng/select";
import { ToastModule } from "primeng/toast";
import { MessageService } from "primeng/api";
import { Subject, forkJoin, of } from "rxjs";
import {
  catchError,
  debounceTime,
  distinctUntilChanged,
  map,
  switchMap,
} from "rxjs/operators";
import { AuthService } from "../../../services/auth.service";
import { EducationService } from "../../../services/education.service";
import {
  Course,
  ParticipanteResumen,
  materialHref,
  portadaUrl,
  richTextToPlain,
} from "../../../core/models/education.model";
import { RichTextComponent } from "../../../shared/components/rich-text.component";
import { LoadingStateComponent } from "../../../shared/components/loading-state.component";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import { EmptyStateComponent } from "../../../shared/components/empty-state.component";
import {
  ParticipantPickerComponent,
  etiquetaParticipante,
} from "../../../shared/components/participant-picker.component";
import {
  CourseStatusTab,
  CourseStatusTabsComponent,
} from "../../../shared/components/course-status-tabs.component";

interface Option {
  label: string;
  value: string;
}

interface CursoVM {
  id: string;
  title: string;
  area: string;
  descripcion: string;
  mode: string;
  duration: string;
  teacherId: string;
  /** Nombre del docente (Educación lo resuelve); vacío si no se pudo. */
  teacherName: string;
  materialsCount: number;
  portada: string | null;
  publicado: boolean;
  raw: Course;
}

@Component({
  selector: "app-cursos",
  standalone: true,
  imports: [
    LoadingStateComponent,
    ErrorStateComponent,
    EmptyStateComponent,
    CommonModule,
    FormsModule,
    ButtonModule,
    CardModule,
    TagModule,
    InputTextModule,
    TooltipModule,
    DialogModule,
    SelectModule,
    ToastModule,
    RichTextComponent,
    ParticipantPickerComponent,
    CourseStatusTabsComponent,
  ],
  providers: [MessageService],
  templateUrl: "./cursos.component.html",
  styleUrls: ["./cursos.component.css"],
})
export class CursosComponent implements OnInit {
  private readonly education = inject(EducationService);
  private readonly authService = inject(AuthService);
  private readonly toast = inject(MessageService);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  /** Buscador y área elegida; los dos los aplica el backend (?q=&area=). */
  private readonly busqueda$ = new Subject<{ q: string; area: string }>();

  searchTerm = "";
  /** Filtro por área formativa (HU-28), combinable con el buscador. */
  areaOptions: Option[] = [];
  selectedArea = "";
  statusTab: CourseStatusTab = "disponibles";
  loading = true;
  error = "";
  cursos: CursoVM[] = [];
  filteredCursos: CursoVM[] = [];

  get disponiblesCount(): number {
    return this.cursos.filter((c) => c.publicado && !c.raw.finalizado).length;
  }

  get finalizadosCount(): number {
    return this.cursos.filter((c) => c.publicado && !!c.raw.finalizado).length;
  }

  get despublicadosCount(): number {
    return this.cursos.filter((c) => !c.publicado).length;
  }

  get emptyMessage(): string {
    if (this.selectedArea) {
      return "No hay cursos de esa área con esa búsqueda.";
    }
    const q = this.searchTerm.trim();
    if (q) {
      return `No se encontraron cursos con «${q}».`;
    }
    if (this.statusTab === "despublicados") {
      return "No hay cursos despublicados por ahora.";
    }
    if (this.statusTab === "finalizados") {
      return this.esParticipante
        ? "Todavía no tenés cursos finalizados."
        : "Todavía no hay cursos finalizados.";
    }
    return this.esParticipante
      ? "Todavía no estás inscripto en ningún curso disponible. Pedile a un voluntario o administrador que te inscriba."
      : "No hay cursos disponibles por ahora.";
  }

  detailVisible = false;
  detail: CursoVM | null = null;

  /** true para role_admin/role_volunteer: pueden inscribir participantes
   * desde el catálogo (HU-18/RF-18). */
  canEnrollParticipants = false;
  /** true para role_admin/role_dev: pueden ver la pestaña de despublicados. */
  canViewDrafts = false;
  /** El participante ve solo sus cursos inscriptos ("Mis cursos"). */
  esParticipante = false;
  /** true cuando ya se sabe el rol (para no mostrar un título y cambiarlo). */
  rolCargado = false;
  private roleId = "";
  private userId = "";
  enrollVisible = false;
  enrollCurso: CursoVM | null = null;
  selectedParticipant: ParticipanteResumen | null = null;
  inscribiendo = false;

  ngOnInit() {
    // Espera a que se deje de escribir y cancela la consulta anterior si
    // llega una nueva (switchMap).
    this.busqueda$
      .pipe(
        map((b) => ({ q: b.q.trim(), area: b.area })),
        debounceTime(300),
        distinctUntilChanged((a, b) => a.q === b.q && a.area === b.area),
        switchMap(({ q, area }) =>
          this.cursos$(q, area).pipe(
            catchError((err: Error) => {
              this.error = err.message;
              return of(null);
            }),
          ),
        ),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((courses) => {
        if (courses) {
          this.error = "";
          this.mostrar(courses);
        }
      });

    this.authService.isAuthenticated().subscribe({
      next: (res) => {
        this.roleId = res.role_id ?? res.user?.role_id ?? "";
        this.userId = res.user?.user_id ?? "";
        this.esParticipante = this.roleId === "role_participant";
        this.rolCargado = true;
        this.canEnrollParticipants =
          this.roleId === "role_admin" || this.roleId === "role_volunteer";
        this.canViewDrafts =
          this.roleId === "role_admin" || this.roleId === "role_dev";
        this.loadAreas();
        this.loadCursos();
      },
      error: () => {
        this.rolCargado = true;
        this.loadCursos();
      },
    });
  }

  private cursos$(q = "", area = "") {
    if (this.esParticipante) {
      return this.education
        .listMyEnrolledCourses(q, area)
        .pipe(
          map((courses) =>
            courses.map((course) => ({ course, publicado: true })),
          ),
        );
    }
    if (this.canViewDrafts) {
      const qNorm = q.toLowerCase();
      return forkJoin({
        published: this.education.listCourses(q, area),
        drafts: this.education
          .listDraftCourses()
          .pipe(catchError(() => of([] as Course[]))),
      }).pipe(
        map(({ published, drafts }) => {
          const filteredDrafts = drafts.filter((c) => {
            if (area && c.trainingArea?.id !== area) return false;
            if (!qNorm) return true;
            return (c.title ?? "").toLowerCase().includes(qNorm);
          });
          return [
            ...published.map((course) => ({ course, publicado: true })),
            ...filteredDrafts.map((course) => ({ course, publicado: false })),
          ];
        }),
      );
    }
    return this.education
      .listCourses(q, area)
      .pipe(
        map((courses) =>
          courses.map((course) => ({ course, publicado: true })),
        ),
      );
  }

  /** Opciones del filtro por área; si fallan, el filtro no se muestra. */
  private loadAreas() {
    this.education.listTrainingAreas().subscribe({
      next: (areas) => {
        this.areaOptions = [
          { label: "Todas las áreas", value: "" },
          ...areas
            .map((a) => ({ label: a.name, value: a.id }))
            .sort((a, b) => a.label.localeCompare(b.label)),
        ];
      },
      error: () => (this.areaOptions = []),
    });
  }

  private loadCursos() {
    this.cursos$(this.searchTerm.trim(), this.selectedArea).subscribe({
      next: (courses) => {
        this.mostrar(courses);
        this.loading = false;
      },
      error: (err: Error) => {
        this.error = err.message;
        this.loading = false;
      },
    });
  }

  private mostrar(courses: { course: Course; publicado: boolean }[]) {
    this.cursos = courses.map(({ course, publicado }) =>
      this.toVM(course, publicado),
    );
    this.applyStatusTab();
  }

  onStatusTabChange(tab: CourseStatusTab) {
    this.statusTab = tab;
    this.applyStatusTab();
  }

  private applyStatusTab() {
    if (this.statusTab === "despublicados") {
      this.filteredCursos = this.cursos.filter((c) => !c.publicado);
      return;
    }
    this.filteredCursos = this.cursos.filter((c) =>
      this.statusTab === "finalizados"
        ? c.publicado && !!c.raw.finalizado
        : c.publicado && !c.raw.finalizado,
    );
  }

  openEnrollDialog(curso: CursoVM) {
    this.enrollCurso = curso;
    this.selectedParticipant = null;
    this.enrollVisible = true;
  }

  inscribir() {
    const participante = this.selectedParticipant;
    if (!this.enrollCurso || !participante) return;
    this.inscribiendo = true;
    const participantLabel = etiquetaParticipante(participante);
    this.education
      .enrollParticipant(this.enrollCurso.id, {
        participanteId: participante.participanteId,
      })
      .subscribe({
        next: () => {
          this.inscribiendo = false;
          this.enrollVisible = false;
          this.toast.add({
            severity: "success",
            summary: "Inscripción registrada",
            detail: participantLabel,
          });
        },
        error: (err: Error) => {
          this.inscribiendo = false;
          this.toast.add({
            severity: "error",
            summary: "No se pudo inscribir",
            detail: err.message,
          });
        },
      });
  }

  private toVM(c: Course, publicado: boolean): CursoVM {
    return {
      id: c.id,
      title: c.title,
      area: c.trainingArea?.name ?? "Sin área",
      descripcion: richTextToPlain(c.description),
      mode: c.mode || "—",
      duration: c.duration || "Duración a confirmar",
      teacherId: c.responsibleTeacher ?? "",
      teacherName: c.responsibleTeacherName?.trim() ?? "",
      materialsCount: c.material?.length ?? 0,
      portada: portadaUrl(c.coverImage, 640),
      publicado,
      raw: c,
    };
  }

  /** Lo llaman el buscador (en cada tecla) y el filtro de área: filtra el backend. */
  filterCursos() {
    this.busqueda$.next({ q: this.searchTerm, area: this.selectedArea });
  }

  /**
   * Abre la pantalla de detalle (`/dashboard/cursos/:id`) para quien
   * puede verla: admin, voluntario, el participante inscripto y el
   * docente responsable de ese curso. Para el resto (otro docente,
   * empresa) se muestra el resumen público en un diálogo.
   */
  openDetail(c: CursoVM) {
    if (this.tieneDetalleCompleto(c)) {
      void this.router.navigate(["/dashboard/cursos", c.id]);
      return;
    }
    this.detail = c;
    this.detailVisible = true;
  }

  openMaterials(c: CursoVM) {
    void this.router.navigate(["/dashboard/cursos", c.id], {
      fragment: "materiales",
    });
  }

  private tieneDetalleCompleto(c: CursoVM): boolean {
    switch (this.roleId) {
      case "role_admin":
      case "role_dev":
      case "role_volunteer":
      case "role_participant":
        return true;
      case "role_teacher":
        return !!this.userId && c.teacherId === this.userId;
      default:
        return false;
    }
  }

  matHref = materialHref;

  modeSeverity(mode: string): string {
    switch (mode) {
      case "Presencial":
        return "success";
      case "Virtual":
        return "info";
      case "Mixta":
        return "warn";
      default:
        return "secondary";
    }
  }
}

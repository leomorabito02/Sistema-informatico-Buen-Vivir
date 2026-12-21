import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { RouterLink } from "@angular/router";
import { ButtonModule } from "primeng/button";
import { TagModule } from "primeng/tag";
import { DialogModule } from "primeng/dialog";
import { SelectModule } from "primeng/select";
import { InputTextModule } from "primeng/inputtext";
import { ToastModule } from "primeng/toast";
import { MessageService, ConfirmationService } from "primeng/api";
import { ConfirmDialogModule } from "primeng/confirmdialog";
import { Observable, forkJoin, of } from "rxjs";
import { map, switchMap } from "rxjs/operators";
import { EducationService } from "../../../services/education.service";
import {
  AssetRef,
  Course,
  CourseInput,
  Material,
  MaterialType,
  materialHref,
  plainToRichText,
  portadaUrl,
  richTextToPlain,
} from "../../../core/models/education.model";
import { LoadingStateComponent } from "../../../shared/components/loading-state.component";
import { PortadaInputComponent } from "../../../shared/components/portada-input.component";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import {
  CourseStatusTab,
  CourseStatusTabsComponent,
} from "../../../shared/components/course-status-tabs.component";

interface CourseVM {
  id: string;
  title: string;
  area: string;
  mode: string;
  duration: string;
  materialsCount: number;
  publicado: boolean;
  portada: string | null;
  raw: Course;
}

@Component({
  selector: "app-mis-cursos",
  standalone: true,
  imports: [
    LoadingStateComponent,
    PortadaInputComponent,
    ErrorStateComponent,
    CommonModule,
    FormsModule,
    RouterLink,
    ButtonModule,
    TagModule,
    DialogModule,
    SelectModule,
    InputTextModule,
    ToastModule,
    ConfirmDialogModule,
    CourseStatusTabsComponent,
  ],
  providers: [MessageService, ConfirmationService],
  templateUrl: "./mis-cursos.component.html",
  styleUrls: ["./mis-cursos.component.css"],
})
export class MisCursosComponent implements OnInit {
  private readonly education = inject(EducationService);
  private readonly toast = inject(MessageService);
  private readonly confirm = inject(ConfirmationService);

  loading = true;
  error = "";
  courses: CourseVM[] = [];
  statusTab: CourseStatusTab = "disponibles";

  get disponiblesCount(): number {
    return this.courses.filter((c) => !c.raw.finalizado).length;
  }

  get finalizadosCount(): number {
    return this.courses.filter((c) => !!c.raw.finalizado).length;
  }

  get displayedCourses(): CourseVM[] {
    return this.courses.filter((c) =>
      this.statusTab === "finalizados" ? !!c.raw.finalizado : !c.raw.finalizado,
    );
  }

  get emptyMessage(): string {
    if (this.statusTab === "finalizados") {
      return "Todavía no tenés cursos finalizados.";
    }
    if (this.courses.length > 0) {
      return "No tenés cursos disponibles o en curso en este momento.";
    }
    return 'Todavía no tenés cursos. Creá uno con "Nuevo curso": queda pendiente hasta que el administrador lo aprueba y publica.';
  }

  matHref = materialHref;

  // ---- diálogo de materiales del curso ----
  matDialog = false;
  matCourse: CourseVM | null = null;
  savingMat = false;
  matFile: File | null = null;
  matFileError = "";
  matForm: { title: string; type: MaterialType; url: string } = {
    title: "",
    type: "PDF",
    url: "",
  };

  private readonly uploadLimits: Record<string, number> = {
    "image/jpeg": 5,
    "image/png": 5,
    "image/webp": 5,
    "application/pdf": 10,
    "application/msword": 10,
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document": 10,
  };

  // ---- crear / editar / eliminar curso propio ----
  courseDialog = false;
  editingCourse: CourseVM | null = null;
  savingCourse = false;
  courseForm = {
    title: "",
    description: "",
    trainingAreaId: "",
    mode: "Presencial",
    duration: "",
  };
  /** Portada elegida, todavía sin subir. */
  portadaArchivo: File | null = null;
  /** Portada que ya tiene el curso que se edita. */
  portadaActual?: AssetRef;
  areaOptions: { label: string; value: string }[] = [];
  readonly modeOptions = [
    { label: "Presencial", value: "Presencial" },
    { label: "Virtual", value: "Virtual" },
    { label: "Mixta", value: "Mixta" },
  ];
  deleteDialog = false;
  deletingCourse: CourseVM | null = null;
  deletingBusy = false;

  ngOnInit() {
    this.cargar();
    this.education.listTrainingAreas().subscribe({
      next: (areas) =>
        (this.areaOptions = areas.map((a) => ({ label: a.name, value: a.id }))),
      error: () => (this.areaOptions = []),
    });
  }

  cargar() {
    this.loading = true;
    this.error = "";
    forkJoin({
      publicados: this.education.listMyCourses(),
      borradores: this.education.listMyDraftCourses(),
    }).subscribe({
      next: ({ publicados, borradores }) => {
        this.courses = [
          ...publicados.map((c) => this.toVM(c, true)),
          ...borradores.map((c) => this.toVM(c, false)),
        ];
        this.loading = false;
      },
      error: (err: Error) => {
        this.error = err.message;
        this.loading = false;
      },
    });
  }

  private toVM(c: Course, publicado: boolean): CourseVM {
    return {
      id: c.id,
      title: c.title || "(sin título)",
      area: c.trainingArea?.name ?? "—",
      mode: c.mode || "—",
      duration: c.duration || "—",
      materialsCount: c.material?.length ?? 0,
      publicado,
      portada: portadaUrl(c.coverImage, 640),
      raw: c,
    };
  }

  preview(c: Course): string {
    return richTextToPlain(c.description);
  }

  // ---------------- materiales ----------------
  openMaterials(c: CourseVM) {
    this.matCourse = c;
    this.matForm = { title: "", type: "PDF", url: "" };
    this.matFile = null;
    this.matFileError = "";
    this.matDialog = true;
  }

  get matUrlInvalid(): boolean {
    const u = this.matForm.url.trim();
    return !!u && !/^https?:\/\//i.test(u);
  }

  onMatTypeChange() {
    // el campo que no corresponde al tipo elegido no se manda al backend
    this.matForm.url = "";
    this.matFile = null;
    this.matFileError = "";
  }

  onMatFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const f = input.files?.[0] ?? null;
    this.matFileError = "";
    if (!f) {
      this.matFile = null;
      return;
    }
    const limitMb = this.uploadLimits[f.type];
    if (!limitMb) {
      this.matFileError =
        "Tipo no permitido (JPG/PNG/WEBP/PDF/DOC). Video: usá URL.";
      this.matFile = null;
      return;
    }
    if (f.size > limitMb * 1024 * 1024) {
      this.matFileError = `Máximo ${limitMb} MB para este tipo.`;
      this.matFile = null;
      return;
    }
    this.matFile = f;
    if (!this.matForm.title.trim()) {
      this.matForm.title = f.name.replace(/\.[^.]+$/, "");
    }
  }

  addMaterial() {
    if (!this.matCourse || !this.matForm.title.trim() || this.matUrlInvalid)
      return;
    this.savingMat = true;

    const create$ = this.matFile
      ? this.education.uploadMaterial(
          this.matFile,
          this.matForm.title.trim(),
          this.matForm.type,
        )
      : this.education.createMaterial({
          title: this.matForm.title.trim(),
          type: this.matForm.type,
          url: this.matForm.url.trim() || undefined,
        });

    create$.subscribe({
      next: (material: Material) => this.attachToCourse(material),
      error: (err: Error) => {
        this.savingMat = false;
        this.toast.add({
          severity: "error",
          summary: "No se pudo crear el material",
          detail: err.message,
        });
      },
    });
  }

  private attachToCourse(material: Material) {
    const c = this.matCourse!.raw;
    const nextMaterials: Material[] = [...(c.material ?? []), material];
    const input: CourseInput = {
      title: c.title,
      description: c.description ?? plainToRichText(""),
      mode: c.mode,
      duration: c.duration,
      trainingAreaId: c.trainingArea?.id ?? "",
      // El PUT reemplaza el curso entero: sin esto se perdería la portada.
      coverImageAssetId: c.coverImage?.id,
      materialIds: nextMaterials.map((m) => m.id),
    };
    this.education.updateMyCourse(c.id, input).subscribe({
      next: (updated) => {
        this.savingMat = false;
        this.matDialog = false;
        this.toast.add({
          severity: "success",
          summary: "Material agregado al curso",
          detail: material.title,
        });
        // Preserve full material metadata (PUT response returns only ids).
        const vm = this.courses.find((x) => x.id === c.id);
        if (vm) {
          vm.raw = {
            ...updated,
            coverImage: c.coverImage,
            material: nextMaterials,
            finalizado: c.finalizado,
            estadoCurso: c.estadoCurso,
            fechaFinalizacion: c.fechaFinalizacion,
          };
          vm.materialsCount = nextMaterials.length;
        }
      },
      error: (err: Error) => {
        this.savingMat = false;
        this.toast.add({
          severity: "warn",
          summary: "Material creado, pero no se pudo adjuntar",
          detail: err.message,
        });
      },
    });
  }

  toggleCourseStatus(course: CourseVM): void {
    const finalizar = !course.raw.finalizado;
    const nuevoEstado = finalizar ? "finalizado" : "en_curso";
    this.confirm.confirm({
      header: finalizar ? "Finalizar curso" : "Reabrir curso",
      message: finalizar
        ? `¿Finalizar "${course.title}"? Solo los participantes con todas las actividades entregadas lo verán en su CV, recibirán las habilidades del curso y un correo de aviso.`
        : `¿Reabrir "${course.title}"? Volverá a estado "En curso" y se revertirán las inscripciones finalizadas.`,
      acceptLabel: finalizar ? "Finalizar curso" : "Reabrir curso",
      rejectLabel: "Cancelar",
      acceptButtonStyleClass: finalizar
        ? "p-button-warning"
        : "p-button-primary",
      accept: () => {
        this.education.setMyCourseStatus(course.id, nuevoEstado).subscribe({
          next: (updated) => {
            course.raw = {
              ...course.raw,
              finalizado: updated.finalizado,
              estadoCurso: updated.estadoCurso,
              fechaFinalizacion: updated.fechaFinalizacion,
            };
            this.toast.add({
              severity: "success",
              summary: finalizar ? "Curso finalizado" : "Curso reabierto",
              detail: course.title,
            });
          },
          error: (err: Error) =>
            this.toast.add({
              severity: "error",
              summary: "Error al cambiar el estado",
              detail: err.message,
            }),
        });
      },
    });
  }

  // ---------------- curso propio ----------------
  openCourseForm(c?: CourseVM) {
    this.editingCourse = c ?? null;
    const raw = c?.raw;
    this.courseForm = {
      title: raw?.title ?? "",
      description: raw ? richTextToPlain(raw.description) : "",
      trainingAreaId: raw?.trainingArea?.id ?? "",
      mode: raw?.mode || "Presencial",
      duration: raw?.duration ?? "",
    };
    this.portadaArchivo = null;
    this.portadaActual = raw?.coverImage;
    this.courseDialog = true;
  }

  get courseFormValid(): boolean {
    const f = this.courseForm;
    return (
      !!f.title.trim() &&
      !!f.description.trim() &&
      !!f.trainingAreaId &&
      !!f.mode &&
      !!f.duration.trim()
    );
  }

  /** Sube la portada elegida (si hay) y da el id de Asset con el que guardar el curso. */
  private subirPortada(): Observable<string | undefined> {
    if (!this.portadaArchivo) return of(this.portadaActual?.id);
    return this.education.uploadCourseCover(this.portadaArchivo).pipe(
      map(({ id }) => {
        // Si después falla el guardado, reintentar no la vuelve a subir.
        this.portadaActual = { id };
        this.portadaArchivo = null;
        return id;
      }),
    );
  }

  saveCourse() {
    if (!this.courseFormValid || this.savingCourse) return;
    const f = this.courseForm;
    const input: CourseInput = {
      title: f.title.trim(),
      description: plainToRichText(f.description.trim()),
      mode: f.mode,
      duration: f.duration.trim(),
      trainingAreaId: f.trainingAreaId,
      // Al editar se conservan los materiales que ya tenía.
      materialIds: (this.editingCourse?.raw.material ?? []).map((m) => m.id),
    };
    const editing = this.editingCourse;
    this.savingCourse = true;
    const req$ = this.subirPortada().pipe(
      switchMap((coverImageAssetId) => {
        const datos = { ...input, coverImageAssetId };
        return editing
          ? this.education.updateMyCourse(editing.id, datos)
          : this.education.createMyCourse(datos);
      }),
    );
    req$.subscribe({
      next: () => {
        this.savingCourse = false;
        this.courseDialog = false;
        this.toast.add({
          severity: "success",
          summary: editing ? "Curso actualizado" : "Curso creado",
          detail: editing
            ? "Se guardaron los cambios."
            : "Quedó pendiente de aprobación del administrador.",
        });
        this.cargar();
      },
      error: (err: Error) => {
        this.savingCourse = false;
        this.toast.add({
          severity: "error",
          summary: "No se pudo guardar el curso",
          detail: err.message,
        });
      },
    });
  }

  askDelete(c: CourseVM) {
    this.deletingCourse = c;
    this.deleteDialog = true;
  }

  confirmDelete() {
    const c = this.deletingCourse;
    if (!c || this.deletingBusy) return;
    this.deletingBusy = true;
    this.education.deleteMyCourse(c.id).subscribe({
      next: () => {
        this.deletingBusy = false;
        this.deleteDialog = false;
        this.courses = this.courses.filter((x) => x.id !== c.id);
        this.toast.add({
          severity: "success",
          summary: "Curso eliminado",
          detail: c.title,
        });
      },
      error: (err: Error) => {
        this.deletingBusy = false;
        this.toast.add({
          severity: "error",
          summary: "No se pudo eliminar el curso",
          detail: err.message,
        });
      },
    });
  }
}

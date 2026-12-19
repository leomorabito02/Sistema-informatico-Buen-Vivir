import { Component, EventEmitter, Input, Output, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { ButtonModule } from "primeng/button";
import { TagModule } from "primeng/tag";
import { DialogModule } from "primeng/dialog";
import { SelectModule } from "primeng/select";
import { InputTextModule } from "primeng/inputtext";
import { TooltipModule } from "primeng/tooltip";
import { MessageService } from "primeng/api";

import { EducationService } from "../../../services/education.service";
import {
  Course,
  CourseInput,
  Material,
  MaterialType,
  materialHref,
  plainToRichText,
} from "../../../core/models/education.model";

const UPLOAD_LIMITS_MB: Record<string, number> = {
  "image/jpeg": 5,
  "image/png": 5,
  "image/webp": 5,
  "application/pdf": 10,
  "application/msword": 10,
  "application/vnd.openxmlformats-officedocument.wordprocessingml.document": 10,
};

@Component({
  selector: "app-course-materials",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    ButtonModule,
    TagModule,
    DialogModule,
    SelectModule,
    InputTextModule,
    TooltipModule,
  ],
  templateUrl: "./course-materials.component.html",
  styleUrls: ["./course-materials.component.css"],
})
export class CourseMaterialsComponent {
  private readonly education = inject(EducationService);
  private readonly toast = inject(MessageService);

  @Input({ required: true }) course!: Course;
  @Input() canManage = false;
  @Input() isTeacherMode = false;
  @Output() materialsChanged = new EventEmitter<Material[]>();

  readonly matHref = materialHref;
  readonly typeOptions: { label: string; value: MaterialType }[] = [
    { label: "PDF", value: "PDF" },
    { label: "Video", value: "Video" },
    { label: "Link", value: "Link" },
  ];

  addDialog = false;
  saving = false;
  matFile: File | null = null;
  matFileError = "";
  form: { title: string; type: MaterialType; url: string } = {
    title: "",
    type: "PDF",
    url: "",
  };

  attachDialog = false;
  loadingLibrary = false;
  libraryMaterials: Material[] = [];
  selectedExistingId: string | null = null;
  attachingExisting = false;

  removingId: string | null = null;

  get materials(): Material[] {
    return this.course?.material ?? [];
  }

  get urlInvalid(): boolean {
    if (this.form.type === "PDF") return false;
    const u = this.form.url.trim();
    if (!u) return true;
    return !/^https?:\/\/\S+$/i.test(u);
  }

  get availableExistingOptions(): { label: string; value: string }[] {
    const linked = new Set(this.materials.map((m) => m.id));
    return this.libraryMaterials
      .filter((m) => !linked.has(m.id))
      .map((m) => ({
        label: m.type ? `${m.title} (${m.type})` : m.title,
        value: m.id,
      }));
  }

  iconFor(m: Material): string {
    switch (m.type) {
      case "PDF":
        return "pi pi-file-pdf";
      case "Video":
        return "pi pi-video";
      case "Link":
        return "pi pi-link";
      default:
        return "pi pi-file";
    }
  }

  actionLabelFor(m: Material): string {
    switch (m.type) {
      case "Video":
        return "Ver video";
      case "Link":
        return "Abrir enlace";
      default:
        return "Abrir / Descargar";
    }
  }

  openAddDialog(): void {
    this.form = { title: "", type: "PDF", url: "" };
    this.matFile = null;
    this.matFileError = "";
    this.addDialog = true;
  }

  onTypeChange(): void {
    this.form.url = "";
    this.matFile = null;
    this.matFileError = "";
  }

  onFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0] ?? null;
    this.matFileError = "";
    if (!file) {
      this.matFile = null;
      return;
    }
    const limitMb = UPLOAD_LIMITS_MB[file.type];
    if (!limitMb) {
      this.matFileError =
        "Tipo no permitido (JPG/PNG/WEBP/PDF/DOC). Video: usá URL.";
      this.matFile = null;
      return;
    }
    if (file.size > limitMb * 1024 * 1024) {
      this.matFileError = `Máximo ${limitMb} MB para este tipo.`;
      this.matFile = null;
      return;
    }
    this.matFile = file;
    if (!this.form.title.trim()) {
      this.form.title = file.name.replace(/\.[^.]+$/, "");
    }
  }

  createAndAttach(): void {
    const title = this.form.title.trim();
    if (!title || this.urlInvalid || this.matFileError) return;
    if (this.form.type === "PDF" && !this.matFile) {
      this.matFileError = "Seleccioná un archivo para subir.";
      return;
    }

    this.saving = true;
    const create$ = this.matFile
      ? this.education.uploadMaterial(this.matFile, title, this.form.type)
      : this.education.createMaterial({
          title,
          type: this.form.type,
          url: this.form.url.trim(),
        });

    create$.subscribe({
      next: (created) => {
        const nextList = [...this.materials, created];
        this.persistMaterials(
          nextList,
          `Material «${created.title}» agregado al curso.`,
          () => {
            this.saving = false;
            this.addDialog = false;
          },
          () => {
            this.saving = false;
          },
        );
      },
      error: (err: Error) => {
        this.saving = false;
        this.toast.add({
          severity: "error",
          summary: "No se pudo subir el material",
          detail: err.message,
        });
      },
    });
  }

  openAttachExisting(): void {
    this.selectedExistingId = null;
    this.attachDialog = true;
    this.loadingLibrary = true;
    this.education.listMaterials().subscribe({
      next: (list) => {
        this.libraryMaterials = list;
        this.loadingLibrary = false;
      },
      error: (err: Error) => {
        this.loadingLibrary = false;
        this.toast.add({
          severity: "error",
          summary: "No se pudo cargar la biblioteca de materiales",
          detail: err.message,
        });
      },
    });
  }

  attachSelected(): void {
    const found = this.libraryMaterials.find(
      (m) => m.id === this.selectedExistingId,
    );
    if (!found) return;
    this.attachingExisting = true;
    const nextList = [...this.materials, found];
    this.persistMaterials(
      nextList,
      `Material «${found.title}» vinculado al curso.`,
      () => {
        this.attachingExisting = false;
        this.attachDialog = false;
      },
      () => {
        this.attachingExisting = false;
      },
    );
  }

  unlink(material: Material): void {
    this.removingId = material.id;
    const nextList = this.materials.filter((m) => m.id !== material.id);
    this.persistMaterials(
      nextList,
      `Material «${material.title}» quitado del curso.`,
      () => {
        this.removingId = null;
      },
      () => {
        this.removingId = null;
      },
    );
  }

  private persistMaterials(
    nextList: Material[],
    successMsg: string,
    onDone: () => void,
    onError: () => void,
  ): void {
    const input: CourseInput = {
      title: this.course.title,
      description: this.course.description ?? plainToRichText(""),
      mode: this.course.mode,
      duration: this.course.duration,
      trainingAreaId: this.course.trainingArea?.id ?? "",
      responsibleTeacher: this.course.responsibleTeacher,
      coverImageAssetId: this.course.coverImage?.id,
      materialIds: nextList.map((m) => m.id),
    };
    const call$ = this.isTeacherMode
      ? this.education.updateMyCourse(this.course.id, input)
      : this.education.updateCourse(this.course.id, input);

    call$.subscribe({
      next: () => {
        this.course.material = nextList;
        this.materialsChanged.emit(nextList);
        this.toast.add({
          severity: "success",
          summary: "Materiales actualizados",
          detail: successMsg,
        });
        onDone();
      },
      error: (err: Error) => {
        this.toast.add({
          severity: "error",
          summary: "No se pudieron actualizar los materiales del curso",
          detail: err.message,
        });
        onError();
      },
    });
  }
}

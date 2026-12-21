import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { ActivatedRoute } from "@angular/router";
import { of } from "rxjs";
import { catchError } from "rxjs/operators";
import {
  RxResumeService,
  Resume,
  EducationItem,
  Skill,
} from "../../services/rxresume.service";
import { EducationService } from "../../services/education.service";
import { CompletedCourseItem } from "../../core/models/education.model";
import {
  NIVEL_HABILIDAD_CENTRO,
  conCursosDelCentro,
  conHabilidadesDelCentro,
} from "../../shared/utils/cv-enrichment";
import { ProgressSpinnerModule } from "primeng/progressspinner";
import { ButtonModule } from "primeng/button";

import { ImageService } from "../../services/image.service";
import { CvPdfService } from "../../services/cv-pdf.service";
import { WebShareService } from "../../services/web-share.service";

@Component({
  selector: "app-cv-public",
  standalone: true,
  imports: [CommonModule, ProgressSpinnerModule, ButtonModule],
  templateUrl: "./cv-public.component.html",
  styleUrls: ["./cv-public.component.css"],
})
export class CvPublicComponent implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly rxResumeService = inject(RxResumeService);
  private readonly educationService = inject(EducationService);
  private readonly imageService = inject(ImageService);
  private readonly cvPdfService = inject(CvPdfService);
  private readonly webShare = inject(WebShareService);

  readonly nivelCentro = NIVEL_HABILIDAD_CENTRO;

  resume: Resume | null = null;
  habilidadesCentro: string[] = [];
  cursosFinalizadosCentro: CompletedCourseItem[] = [];
  loading = true;
  error = false;
  userId = "";

  get educationCombinada(): EducationItem[] {
    return conCursosDelCentro(
      this.resume?.data?.education,
      this.cursosFinalizadosCentro,
    );
  }

  get skillsCombinadas(): Skill[] {
    return conHabilidadesDelCentro(
      this.resume?.data?.skills,
      this.habilidadesCentro,
    );
  }

  resolveImageUrl(url?: string | null): string {
    return this.imageService.resolveImageUrl(url);
  }

  ngOnInit() {
    this.userId = this.route.snapshot.paramMap.get("id") || "";
    if (this.userId) {
      this.loadResume();
    } else {
      this.error = true;
      this.loading = false;
    }
  }

  loadResume() {
    this.rxResumeService.getPublicResume(this.userId).subscribe({
      next: (res) => {
        this.resume = res;
        this.loading = false;
        if (this.resume?.data?.basics) {
          document.title = `CV - ${this.resume.data.basics.name}`;
        }
        const targetId = this.resume?.user_id || this.userId;
        this.educationService
          .getPublicCVAchievements(targetId)
          .pipe(
            catchError(() => of({ habilidades: [], cursosFinalizados: [] })),
          )
          .subscribe((ach) => {
            this.habilidadesCentro = ach.habilidades ?? [];
            this.cursosFinalizadosCentro = ach.cursosFinalizados ?? [];
          });
      },
      error: () => {
        this.error = true;
        this.loading = false;
      },
    });
  }

  async downloadPDF() {
    if (!this.userId) return;

    if (this.resume?.data) {
      const filename = `cv-${this.userId}.pdf`;
      const picture = this.resolveImageUrl(this.resume.data.basics?.picture);
      const enrichedResume: Resume = {
        ...this.resume,
        data: {
          ...this.resume.data,
          education: this.educationCombinada,
          skills: this.skillsCombinadas,
        },
      };

      try {
        await this.cvPdfService.downloadPdf(enrichedResume, filename, {
          primaryColor: this.getPrimaryColor(),
          pictureUrl: picture,
        });
        return;
      } catch {
        // Fallback to backend PDF generation
      }
    }

    this.rxResumeService.downloadPublicPDF(this.userId);
  }

  async shareCV(): Promise<void> {
    if (typeof window === "undefined") {
      return;
    }
    const name = this.resume?.data?.basics?.name?.trim();
    await this.webShare.share({
      title: name ? `CV de ${name} — Buen Vivir` : "Currículum — Buen Vivir",
      text: "Consultá este currículum en Buen Vivir.",
      url: window.location.href,
    });
  }

  getPrimaryColor(): string {
    return this.resume?.data?.metadata?.design?.colors?.primary || "#485839";
  }
}

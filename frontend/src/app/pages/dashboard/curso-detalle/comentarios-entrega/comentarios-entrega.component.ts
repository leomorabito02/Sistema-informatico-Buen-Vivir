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
import { TextareaModule } from "primeng/textarea";

import { EducationService } from "../../../../services/education.service";
import { SubmissionComment } from "../../../../core/models/education.model";

const MAX_CARACTERES = 2000;

const ROLES: Record<string, string> = {
  role_teacher: "Docente",
  role_admin: "Administración",
  role_dev: "Administración",
  role_volunteer: "Equipo del centro",
};

/**
 * Comentarios sobre una entrega, del más viejo al más nuevo. Con
 * `puedeComentar` (docente del curso, admin, voluntario) muestra el
 * formulario; el participante solo los lee.
 */
@Component({
  selector: "app-comentarios-entrega",
  standalone: true,
  imports: [CommonModule, FormsModule, ButtonModule, TextareaModule],
  template: `
    <section class="ce" [attr.aria-label]="'Comentarios de la entrega'">
      <h4>Comentarios</h4>

      @if (cargando) {
        <p class="muted" role="status">Cargando comentarios…</p>
      } @else if (errorLista) {
        <p class="ce-error" role="alert">{{ errorLista }}</p>
      } @else if (comentarios.length === 0) {
        <p class="muted">
          {{
            puedeComentar
              ? "Todavía no hay comentarios. El participante recibe un aviso cuando comentás."
              : "Todavía no hay comentarios sobre tu entrega."
          }}
        </p>
      }

      @if (comentarios.length > 0) {
        <ul class="ce-lista">
          @for (c of comentarios; track c.id) {
            <li class="ce-item">
              <p class="ce-autor">
                {{ c.autorNombre || rol(c.autorRol) }}
                @if (c.autorNombre) {
                  <span class="ce-meta">· {{ rol(c.autorRol) }}</span>
                }
                <span class="ce-meta"
                  >· {{ c.fecha | date: "dd/MM/yyyy HH:mm" }}</span
                >
              </p>
              <p class="ce-texto">{{ c.texto }}</p>
            </li>
          }
        </ul>
      }

      @if (puedeComentar) {
        <form class="ce-form" (ngSubmit)="enviar()" novalidate>
          <label [for]="'ce-texto-' + entregaId" class="sr-only"
            >Nuevo comentario</label
          >
          <textarea
            pTextarea
            [id]="'ce-texto-' + entregaId"
            name="texto"
            rows="3"
            [maxlength]="maxCaracteres"
            [(ngModel)]="texto"
            placeholder="Escribí una devolución para el participante"
          ></textarea>
          @if (errorForm) {
            <p class="ce-error" role="alert">{{ errorForm }}</p>
          }
          <div class="ce-acciones">
            <p-button
              type="submit"
              label="Comentar"
              icon="pi pi-send"
              size="small"
              [loading]="enviando"
              [disabled]="!texto.trim()"
            ></p-button>
          </div>
        </form>
      }
    </section>
  `,
  styles: [
    `
      .ce {
        display: grid;
        gap: 0.5rem;
        margin-top: 0.75rem;
      }
      .ce h4 {
        margin: 0;
      }
      .ce-lista {
        list-style: none;
        padding: 0;
        margin: 0;
        display: grid;
        gap: 0.5rem;
      }
      .ce-item {
        border: 1px solid var(--border, #e5e5e0);
        border-radius: 8px;
        padding: 0.625rem 0.75rem;
        background: var(--card, #fff);
      }
      .ce-autor {
        margin: 0;
        font-weight: 600;
        font-size: var(--font-size-sm, 0.875rem);
      }
      .ce-meta {
        font-weight: 400;
        color: var(--muted-foreground, #66655b);
      }
      .ce-texto {
        margin: 0.25rem 0 0;
        white-space: pre-line;
        overflow-wrap: anywhere;
      }
      .ce-form {
        display: grid;
        gap: 0.5rem;
      }
      .ce-form textarea {
        width: 100%;
      }
      .ce-acciones {
        display: flex;
        justify-content: flex-end;
      }
      .ce-error {
        margin: 0;
        color: var(--destructive, #b91c1c);
        font-size: var(--font-size-sm, 0.875rem);
      }
      .muted {
        margin: 0;
        color: var(--muted-foreground, #66655b);
        font-size: var(--font-size-sm, 0.875rem);
      }
      .sr-only {
        position: absolute;
        width: 1px;
        height: 1px;
        overflow: hidden;
        clip: rect(0 0 0 0);
        white-space: nowrap;
      }
    `,
  ],
})
export class ComentariosEntregaComponent implements OnChanges {
  private readonly education = inject(EducationService);

  @Input({ required: true }) entregaId = "";
  @Input() puedeComentar = false;

  readonly maxCaracteres = MAX_CARACTERES;
  comentarios: SubmissionComment[] = [];
  cargando = false;
  errorLista = "";
  texto = "";
  enviando = false;
  errorForm = "";

  ngOnChanges(changes: SimpleChanges) {
    if (changes["entregaId"] && this.entregaId) {
      this.cargar();
    }
  }

  rol(rolId: string): string {
    return ROLES[rolId] ?? "Equipo del centro";
  }

  cargar() {
    this.cargando = true;
    this.errorLista = "";
    this.education.listSubmissionComments(this.entregaId).subscribe({
      next: (lista) => {
        this.comentarios = lista;
        this.cargando = false;
      },
      error: () => {
        this.cargando = false;
        this.errorLista = "No se pudieron cargar los comentarios.";
      },
    });
  }

  enviar() {
    const texto = this.texto.trim();
    if (!texto || this.enviando) return;
    this.enviando = true;
    this.errorForm = "";
    this.education.createSubmissionComment(this.entregaId, texto).subscribe({
      next: (nuevo) => {
        this.comentarios = [...this.comentarios, nuevo];
        this.texto = "";
        this.enviando = false;
      },
      error: (err: Error) => {
        this.enviando = false;
        this.errorForm =
          err.message || "No se pudo guardar el comentario. Probá de nuevo.";
      },
    });
  }
}

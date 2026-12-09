import {
  Component,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
} from "@angular/core";
import { ButtonModule } from "primeng/button";
import { MAX_FOTOS_HITO } from "../../core/models/human-promotion.model";
import { FotoAvanceComponent } from "./foto-avance.component";

const TIPOS = ["image/jpeg", "image/png", "image/webp"];
const MAX_BYTES = 5 * 1024 * 1024;

/**
 * Selector de fotos de un avance (opcional). `actuales` son los ids de las que ya tiene;
 * `nuevas`, los archivos todavía sin subir. Nada se sube ni se borra hasta guardar.
 */
@Component({
  selector: "app-fotos-input",
  standalone: true,
  imports: [ButtonModule, FotoAvanceComponent],
  template: `
    <span class="titulo">Fotos</span>
    @if (total) {
      <ul>
        @for (id of actuales; track id) {
          <li>
            <app-foto-avance
              [fichaId]="fichaId"
              [hitoId]="hitoId"
              [fotoId]="id"
            ></app-foto-avance>
            <p-button
              label="Quitar"
              size="small"
              [text]="true"
              [disabled]="disabled"
              (onClick)="quitarActual(id)"
            ></p-button>
          </li>
        }
        @for (f of nuevas; track f) {
          <li>
            <img [src]="vistas.get(f)" [alt]="'Foto nueva: ' + f.name" />
            <p-button
              label="Quitar"
              size="small"
              [text]="true"
              [disabled]="disabled"
              (onClick)="quitarNueva(f)"
            ></p-button>
          </li>
        }
      </ul>
    }
    <input
      #entrada
      type="file"
      hidden
      multiple
      accept="image/jpeg,image/png,image/webp"
      aria-label="Fotos del avance"
      (change)="elegir(entrada)"
    />
    @if (total < max) {
      <p-button
        label="Agregar fotos"
        icon="pi pi-image"
        size="small"
        [outlined]="true"
        [disabled]="disabled"
        (onClick)="entrada.click()"
      ></p-button>
    }
    <small [class.err]="error" aria-live="polite">{{
      error ||
        "Opcional. Hasta " + max + " fotos JPG, PNG o WEBP de hasta 5 MB."
    }}</small>
  `,
  styles: [
    `
      :host {
        display: flex;
        flex-direction: column;
        gap: 0.4rem;
      }
      .titulo {
        font-size: var(--font-size-sm);
        font-weight: 600;
        color: #334155;
      }
      ul {
        display: flex;
        flex-wrap: wrap;
        gap: 0.5rem;
        margin: 0;
        padding: 0;
        list-style: none;
      }
      li {
        display: flex;
        flex-direction: column;
        align-items: center;
      }
      img {
        width: 96px;
        height: 96px;
        object-fit: cover;
        border-radius: var(--radius-lg);
      }
      small {
        color: var(--text-muted);
      }
      small.err {
        color: #dc2626;
      }
    `,
  ],
})
export class FotosInputComponent implements OnChanges, OnDestroy {
  @Input() fichaId = "";
  @Input() hitoId = "";
  @Input() disabled = false;
  @Input() actuales: string[] = [];
  @Output() actualesChange = new EventEmitter<string[]>();
  @Input() nuevas: File[] = [];
  @Output() nuevasChange = new EventEmitter<File[]>();

  readonly max = MAX_FOTOS_HITO;
  error = "";
  /** Vista previa (blob URL) de cada foto nueva. */
  vistas = new Map<File, string>();

  get total(): number {
    return this.actuales.length + this.nuevas.length;
  }

  ngOnChanges() {
    for (const [f, url] of this.vistas) {
      if (!this.nuevas.includes(f)) {
        URL.revokeObjectURL(url);
        this.vistas.delete(f);
      }
    }
    for (const f of this.nuevas) {
      if (!this.vistas.has(f)) this.vistas.set(f, URL.createObjectURL(f));
    }
  }

  ngOnDestroy() {
    this.vistas.forEach((url) => URL.revokeObjectURL(url));
  }

  elegir(entrada: HTMLInputElement) {
    this.agregar(Array.from(entrada.files ?? []));
    // Sin esto, volver a elegir el mismo archivo no dispara "change".
    entrada.value = "";
  }

  agregar(archivos: File[]) {
    if (!archivos.length) return;
    this.error = "";
    if (archivos.some((f) => !TIPOS.includes(f.type))) {
      this.error = "Las fotos tienen que ser JPG, PNG o WEBP.";
    } else if (archivos.some((f) => f.size > MAX_BYTES)) {
      this.error = "Cada foto no debe superar los 5 MB.";
    } else if (this.total + archivos.length > this.max) {
      this.error = `Cada avance admite hasta ${this.max} fotos.`;
    } else {
      this.nuevasChange.emit([...this.nuevas, ...archivos]);
    }
  }

  quitarActual(id: string) {
    this.error = "";
    this.actualesChange.emit(this.actuales.filter((a) => a !== id));
  }

  quitarNueva(f: File) {
    this.error = "";
    this.nuevasChange.emit(this.nuevas.filter((n) => n !== f));
  }
}

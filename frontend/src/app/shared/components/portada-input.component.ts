import {
  Component,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  SimpleChanges,
} from "@angular/core";
import { ButtonModule } from "primeng/button";
import { AssetRef, portadaUrl } from "../../core/models/education.model";

const TIPOS = ["image/jpeg", "image/png", "image/webp"];
const MAX_BYTES = 5 * 1024 * 1024;

/**
 * Selector de la imagen de portada de un curso (opcional), con vista previa.
 * `archivo` es la imagen nueva, todavía sin subir; `actual`, la que ya tiene el curso.
 */
@Component({
  selector: "app-portada-input",
  standalone: true,
  imports: [ButtonModule],
  template: `
    <span class="titulo">Imagen de portada</span>
    @if (vistaPrevia) {
      <img [src]="vistaPrevia" alt="Vista previa de la portada" />
    } @else if (actual) {
      <small>El curso ya tiene una imagen cargada.</small>
    }
    <input
      #entrada
      type="file"
      hidden
      accept="image/jpeg,image/png,image/webp"
      aria-label="Imagen de portada"
      (change)="elegir(entrada)"
    />
    <div class="acciones">
      <p-button
        [label]="archivo || actual ? 'Cambiar imagen' : 'Elegir imagen'"
        icon="pi pi-image"
        size="small"
        [outlined]="true"
        (onClick)="entrada.click()"
      ></p-button>
      @if (archivo || actual) {
        <p-button
          [label]="archivo && actual ? 'Descartar cambio' : 'Quitar imagen'"
          icon="pi pi-times"
          size="small"
          [text]="true"
          (onClick)="quitar()"
        ></p-button>
      }
    </div>
    <small [class.err]="error" aria-live="polite">{{
      error || "Opcional. JPG, PNG o WEBP de hasta 5 MB."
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
      img {
        width: 100%;
        aspect-ratio: 16 / 9;
        object-fit: cover;
        border-radius: var(--radius-lg);
      }
      .acciones {
        display: flex;
        flex-wrap: wrap;
        gap: 0.5rem;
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
export class PortadaInputComponent implements OnChanges, OnDestroy {
  @Input() archivo: File | null = null;
  @Output() archivoChange = new EventEmitter<File | null>();
  @Input() actual?: AssetRef;
  @Output() actualChange = new EventEmitter<AssetRef | undefined>();

  error = "";
  private blobUrl = "";

  get vistaPrevia(): string | null {
    return this.blobUrl || portadaUrl(this.actual, 640);
  }

  ngOnChanges(changes: SimpleChanges) {
    this.error = "";
    if (changes["archivo"]) {
      this.liberar();
      if (this.archivo) this.blobUrl = URL.createObjectURL(this.archivo);
    }
  }

  ngOnDestroy() {
    this.liberar();
  }

  elegir(entrada: HTMLInputElement) {
    const f = entrada.files?.[0];
    // Sin esto, volver a elegir el mismo archivo no dispara "change".
    entrada.value = "";
    if (!f) return;
    this.error = "";
    if (!TIPOS.includes(f.type)) {
      this.error = "La imagen tiene que ser JPG, PNG o WEBP.";
    } else if (f.size > MAX_BYTES) {
      this.error = "La imagen no debe superar los 5 MB.";
    } else {
      this.archivoChange.emit(f);
    }
  }

  /** Descarta la imagen recién elegida; si no hay, quita la que tiene el curso. */
  quitar() {
    this.error = "";
    if (this.archivo) this.archivoChange.emit(null);
    else this.actualChange.emit(undefined);
  }

  private liberar() {
    if (this.blobUrl) URL.revokeObjectURL(this.blobUrl);
    this.blobUrl = "";
  }
}

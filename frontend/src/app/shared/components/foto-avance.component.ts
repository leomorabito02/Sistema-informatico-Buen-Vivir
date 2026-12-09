import { Component, Input, OnDestroy, OnInit, inject } from "@angular/core";
import { ImageModule } from "primeng/image";
import { Subscription } from "rxjs";
import { HumanPromotionService } from "../../services/human-promotion.service";

/**
 * Miniatura de una foto de un avance; al tocarla se amplía. La foto es privada, así que
 * se baja con la sesión del usuario. Sin `fichaId` usa la vista del participante (HU-34).
 */
@Component({
  selector: "app-foto-avance",
  standalone: true,
  imports: [ImageModule],
  template: `
    @if (url) {
      <p-image
        [src]="url"
        alt="Foto del avance"
        [preview]="true"
        appendTo="body"
      ></p-image>
    } @else if (error) {
      <small>No se pudo cargar la foto</small>
    } @else {
      <i class="pi pi-spin pi-spinner" aria-label="Cargando foto"></i>
    }
  `,
  styles: [
    `
      :host {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 96px;
        height: 96px;
        overflow: hidden;
        text-align: center;
        border: 1px solid var(--border);
        border-radius: var(--radius-lg);
      }
      :host ::ng-deep .p-image > img {
        display: block;
        width: 96px;
        height: 96px;
        object-fit: cover;
      }
      small {
        color: var(--text-muted);
      }
    `,
  ],
})
export class FotoAvanceComponent implements OnInit, OnDestroy {
  private readonly service = inject(HumanPromotionService);

  @Input() fichaId?: string;
  @Input({ required: true }) hitoId!: string;
  @Input({ required: true }) fotoId!: string;

  url = "";
  error = false;
  private sub?: Subscription;

  ngOnInit() {
    const foto$ = this.fichaId
      ? this.service.verFoto(this.fichaId, this.hitoId, this.fotoId)
      : this.service.verMiFoto(this.hitoId, this.fotoId);
    this.sub = foto$.subscribe({
      next: (blob) => (this.url = URL.createObjectURL(blob)),
      error: () => (this.error = true),
    });
  }

  ngOnDestroy() {
    this.sub?.unsubscribe();
    if (this.url) URL.revokeObjectURL(this.url);
  }
}

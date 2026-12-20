import { Component, EventEmitter, Input, Output } from "@angular/core";

export type CourseStatusTab = "disponibles" | "finalizados" | "despublicados";

/**
 * Accessible segmented tab bar to switch between active/available courses and
 * finalized courses with live counts.
 */
@Component({
  selector: "app-course-status-tabs",
  standalone: true,
  template: `
    <div
      class="status-tabs"
      role="tablist"
      aria-label="Filtrar cursos por estado"
    >
      <button
        type="button"
        role="tab"
        class="status-tab"
        [class.active]="activeTab === 'disponibles'"
        [attr.aria-selected]="activeTab === 'disponibles'"
        data-testid="tab-cursos-disponibles"
        (click)="select('disponibles')"
      >
        <i class="pi pi-book" aria-hidden="true"></i>
        <span>{{ disponiblesLabel }}</span>
        <span class="count">{{ disponiblesCount }}</span>
      </button>
      <button
        type="button"
        role="tab"
        class="status-tab"
        [class.active]="activeTab === 'finalizados'"
        [attr.aria-selected]="activeTab === 'finalizados'"
        data-testid="tab-cursos-finalizados"
        (click)="select('finalizados')"
      >
        <i class="pi pi-check-circle" aria-hidden="true"></i>
        <span>{{ finalizadosLabel }}</span>
        <span class="count">{{ finalizadosCount }}</span>
      </button>
      @if (showDespublicados) {
        <button
          type="button"
          role="tab"
          class="status-tab"
          [class.active]="activeTab === 'despublicados'"
          [attr.aria-selected]="activeTab === 'despublicados'"
          data-testid="tab-cursos-despublicados"
          (click)="select('despublicados')"
        >
          <i class="pi pi-eye-slash" aria-hidden="true"></i>
          <span>{{ despublicadosLabel }}</span>
          <span class="count">{{ despublicadosCount }}</span>
        </button>
      }
    </div>
  `,
  styles: [
    `
      :host {
        display: block;
      }
      .status-tabs {
        display: inline-flex;
        flex-wrap: wrap;
        gap: 0.25rem;
        padding: 0.25rem;
        background: var(--bg-soft, #f1f5f9);
        border: 1px solid var(--border, #e2e8f0);
        border-radius: var(--radius-lg, 10px);
        max-width: 100%;
      }
      .status-tab {
        display: inline-flex;
        align-items: center;
        gap: 0.45rem;
        padding: 0.5rem 0.9rem;
        border: none;
        border-radius: calc(var(--radius-lg, 10px) - 2px);
        background: transparent;
        color: var(--text-muted, #475569);
        font-size: var(--font-size-sm, 0.875rem);
        font-weight: 500;
        cursor: pointer;
        transition:
          background-color 0.15s ease,
          color 0.15s ease,
          box-shadow 0.15s ease;
        white-space: nowrap;
      }
      .status-tab:hover {
        color: var(--primary, #485839);
      }
      .status-tab:focus-visible {
        outline: 2px solid var(--primary, #485839);
        outline-offset: 2px;
      }
      .status-tab.active {
        background: var(--bg-white, #ffffff);
        color: var(--primary, #485839);
        font-weight: 600;
        box-shadow: var(--shadow-sm, 0 1px 2px rgba(15, 23, 42, 0.08));
      }
      .count {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 1.4rem;
        height: 1.35rem;
        padding: 0 0.4rem;
        border-radius: 999px;
        background: rgba(71, 85, 105, 0.12);
        color: inherit;
        font-size: var(--font-size-xs, 0.75rem);
        font-weight: 600;
        line-height: 1;
      }
      .status-tab.active .count {
        background: var(--primary-10, rgba(72, 88, 57, 0.12));
        color: var(--primary, #485839);
      }
      @media (max-width: 480px) {
        .status-tabs {
          display: flex;
          width: 100%;
        }
        .status-tab {
          flex: 1 1 auto;
          justify-content: center;
          padding: 0.5rem 0.65rem;
        }
      }
    `,
  ],
})
export class CourseStatusTabsComponent {
  @Input() activeTab: CourseStatusTab = "disponibles";
  @Input() disponiblesCount = 0;
  @Input() finalizadosCount = 0;
  @Input() despublicadosCount = 0;
  @Input() showDespublicados = false;
  @Input() disponiblesLabel = "Cursos disponibles";
  @Input() finalizadosLabel = "Cursos finalizados";
  @Input() despublicadosLabel = "Despublicados";
  @Output() readonly activeTabChange = new EventEmitter<CourseStatusTab>();

  select(tab: CourseStatusTab): void {
    if (this.activeTab === tab) return;
    this.activeTabChange.emit(tab);
  }
}

import { CommonModule } from "@angular/common";
import {
  ChangeDetectorRef,
  Component,
  ElementRef,
  EventEmitter,
  Input,
  OnChanges,
  OnDestroy,
  Output,
  SimpleChanges,
  ViewChild,
  inject,
} from "@angular/core";
import {
  ChevronLeft,
  ChevronRight,
  LucideAngularModule,
  Sprout,
} from "lucide-angular";

export interface RoleCarouselItem {
  label: string;
  value: string;
  icon: typeof Sprout;
  badge: string;
  summary: string;
  capabilities: string[];
}

@Component({
  selector: "app-role-carousel",
  standalone: true,
  imports: [CommonModule, LucideAngularModule],
  templateUrl: "./role-carousel.component.html",
  styleUrl: "./role-carousel.component.css",
})
export class RoleCarouselComponent implements OnChanges, OnDestroy {
  readonly ChevronLeftIcon = ChevronLeft;
  readonly ChevronRightIcon = ChevronRight;

  private readonly cdr = inject(ChangeDetectorRef);

  @ViewChild("roleTrack") roleTrackRef?: ElementRef<HTMLElement>;

  @Input() roles: RoleCarouselItem[] = [];
  @Input() selectedRole = "";
  @Input() ariaLabelledBy?: string;
  @Input() ariaLabel = "Guía rápida de roles";

  @Output() selectedRoleChange = new EventEmitter<string>();

  slideIndex = 0;
  isDragging = false;
  isAnimating = false;
  dragOffset = 0;
  trackBasePercent = -100;

  private pointerId: number | null = null;
  private dragStartX = 0;
  private dragStartY = 0;
  private animFrameId: number | null = null;
  private animTimer: ReturnType<typeof setTimeout> | null = null;

  get activeSlide(): RoleCarouselItem | undefined {
    return this.roles[this.slideIndex] ?? this.roles[0];
  }

  get visibleSlides(): RoleCarouselItem[] {
    const total = this.roles.length;
    if (total <= 1) {
      return this.roles;
    }
    const prevIdx = (this.slideIndex - 1 + total) % total;
    const nextIdx = (this.slideIndex + 1) % total;
    return [
      this.roles[prevIdx],
      this.roles[this.slideIndex] ?? this.roles[0],
      this.roles[nextIdx],
    ];
  }

  get trackTransform(): string {
    if (this.roles.length <= 1) {
      return "translateX(0)";
    }
    return `translateX(calc(${this.trackBasePercent}% + ${this.dragOffset}px))`;
  }

  ngOnChanges(changes: SimpleChanges): void {
    const rolesChange = changes["roles"];
    const rolesValuesChanged =
      Boolean(rolesChange) &&
      this.rolesKey(rolesChange.previousValue) !==
        this.rolesKey(rolesChange.currentValue);
    const selectedRoleChanged = Boolean(changes["selectedRole"]);

    if (!rolesValuesChanged && !selectedRoleChanged) {
      return;
    }

    this.cancelAnimation();
    this.dragOffset = 0;
    this.trackBasePercent = -100;
    if (this.selectedRole) {
      this.syncSlideToValue(this.selectedRole);
    } else if (this.slideIndex >= this.roles.length) {
      this.slideIndex = 0;
    }
  }

  private rolesKey(items: RoleCarouselItem[] | undefined): string {
    if (!Array.isArray(items)) return "";
    return items.map((item) => item.value).join("|");
  }

  ngOnDestroy(): void {
    this.cancelAnimation();
  }

  prevSlide(fromOffset = 0): void {
    const total = this.roles.length;
    if (total <= 1) return;
    this.slideIndex = (this.slideIndex - 1 + total) % total;
    this.animateTrackFrom(-200, fromOffset);
  }

  nextSlide(fromOffset = 0): void {
    const total = this.roles.length;
    if (total <= 1) return;
    this.slideIndex = (this.slideIndex + 1) % total;
    this.animateTrackFrom(0, fromOffset);
  }

  goToSlide(index: number): void {
    const total = this.roles.length;
    if (
      total <= 1 ||
      index < 0 ||
      index >= total ||
      index === this.slideIndex
    ) {
      return;
    }
    const directionStart = index > this.slideIndex ? 0 : -200;
    this.slideIndex = index;
    this.animateTrackFrom(directionStart, 0);
  }

  selectCurrentRole(): void {
    const active = this.activeSlide;
    if (!active) return;
    this.selectedRoleChange.emit(active.value);
  }

  syncSlideToValue(value: string): void {
    const idx = this.roles.findIndex((r) => r.value === value);
    if (idx !== -1) {
      this.slideIndex = idx;
    } else if (this.slideIndex >= this.roles.length) {
      this.slideIndex = 0;
    }
  }

  trackByRoleValue(_index: number, slide: RoleCarouselItem): string {
    return slide.value;
  }

  onPointerDown(event: PointerEvent): void {
    if (this.roles.length <= 1) return;
    if (event.pointerType === "mouse" && event.button !== 0) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (target?.closest("button")) {
      return;
    }
    this.cancelAnimation();
    this.pointerId = event.pointerId;
    this.dragStartX = event.clientX;
    this.dragStartY = event.clientY;
    this.isDragging = false;
    this.trackBasePercent = -100;
    this.dragOffset = 0;
  }

  onPointerMove(event: PointerEvent): void {
    if (this.pointerId !== event.pointerId) {
      return;
    }
    const dx = event.clientX - this.dragStartX;
    const dy = event.clientY - this.dragStartY;

    if (!this.isDragging) {
      if (Math.abs(dx) <= 8 || Math.abs(dx) <= Math.abs(dy)) {
        return;
      }
      this.isDragging = true;
      try {
        (event.currentTarget as HTMLElement | null)?.setPointerCapture?.(
          event.pointerId,
        );
      } catch {
        // Ignore capture errors for synthetic pointer events.
      }
    }

    const maxDrag = this.roleTrackRef?.nativeElement.clientWidth || 400;
    this.dragOffset = Math.max(-maxDrag, Math.min(maxDrag, dx));
  }

  onPointerEnd(event: PointerEvent): void {
    if (this.pointerId !== event.pointerId) {
      return;
    }
    const offset = this.dragOffset;
    const wasDragging = this.isDragging;
    this.pointerId = null;
    this.isDragging = false;

    if (!wasDragging) {
      this.dragOffset = 0;
      return;
    }

    if (offset <= -40) {
      this.nextSlide(offset);
    } else if (offset >= 40) {
      this.prevSlide(offset);
    } else {
      this.animateTrackFrom(-100, offset);
    }
  }

  private animateTrackFrom(startPercent: number, startOffsetPx: number): void {
    this.cancelAnimation();
    this.isAnimating = false;
    this.trackBasePercent = startPercent;
    this.dragOffset = startOffsetPx;
    this.cdr.detectChanges();
    this.roleTrackRef?.nativeElement.getBoundingClientRect();

    const triggerSlide = () => {
      this.animFrameId = null;
      this.isAnimating = true;
      this.trackBasePercent = -100;
      this.dragOffset = 0;
      this.cdr.detectChanges();
      this.animTimer = setTimeout(() => {
        this.isAnimating = false;
        this.animTimer = null;
      }, 320);
    };

    if (typeof requestAnimationFrame === "function") {
      this.animFrameId = requestAnimationFrame(() => triggerSlide());
    } else {
      triggerSlide();
    }
  }

  private cancelAnimation(): void {
    if (
      this.animFrameId !== null &&
      typeof cancelAnimationFrame === "function"
    ) {
      cancelAnimationFrame(this.animFrameId);
      this.animFrameId = null;
    }
    if (this.animTimer !== null) {
      clearTimeout(this.animTimer);
      this.animTimer = null;
    }
    this.isAnimating = false;
  }
}

import { CommonModule } from "@angular/common";
import {
  Component,
  DestroyRef,
  HostListener,
  computed,
  inject,
  signal,
} from "@angular/core";
import { Router } from "@angular/router";
import {
  Bell,
  BookOpen,
  Briefcase,
  CalendarDays,
  CircleAlert,
  CircleCheck,
  LucideAngularModule,
  LucideIconData,
  Megaphone,
  ShieldAlert,
  Sprout,
  TriangleAlert,
  X,
} from "lucide-angular";
import {
  InAppNotificationService,
  InAppNotificationVariant,
  InAppPushNotification,
} from "../../../services/in-app-notification.service";
import { NetworkStatusService } from "../../../services/network-status.service";
import { NotificationsService } from "../../../services/notifications.service";

const MOBILE_BREAKPOINT_QUERY = "(max-width: 640px)";
const SWIPE_DISMISS_THRESHOLD_PX = -36;
const DRAG_ACTIVATION_PX = 6;
const MAX_VISIBLE_DESKTOP = 3;
const MAX_VISIBLE_MOBILE = 1;

const VARIANT_LABELS: Readonly<Record<InAppNotificationVariant, string>> = {
  security: "Seguridad",
  education: "Educación",
  labor: "Inserción laboral",
  campaigns: "Campañas",
  human_promotion: "Promoción humana",
  calendar: "Calendario",
  system: "Buen Vivir",
  error: "Error",
  warning: "Aviso",
  success: "Listo",
};

const VARIANT_ICONS: Readonly<
  Record<InAppNotificationVariant, LucideIconData>
> = {
  security: ShieldAlert,
  education: BookOpen,
  labor: Briefcase,
  campaigns: Megaphone,
  human_promotion: Sprout,
  calendar: CalendarDays,
  system: Bell,
  error: CircleAlert,
  warning: TriangleAlert,
  success: CircleCheck,
};

@Component({
  selector: "app-push-banner-stack",
  standalone: true,
  imports: [CommonModule, LucideAngularModule],
  templateUrl: "./push-banner-stack.component.html",
  styleUrl: "./push-banner-stack.component.css",
})
export class PushBannerStackComponent {
  private readonly inAppService = inject(InAppNotificationService);
  private readonly notificationsService = inject(NotificationsService, {
    optional: true,
  });
  private readonly networkStatus = inject(NetworkStatusService, {
    optional: true,
  });
  private readonly router = inject(Router, { optional: true });
  private readonly destroyRef = inject(DestroyRef);

  readonly CloseIcon = X;

  readonly isMobile = signal(this.detectMobileViewport());
  readonly dragId = signal<string | null>(null);
  readonly dragOffsetY = signal(0);

  private activePointerId: number | null = null;
  private dragStartY = 0;
  private dragMoved = false;

  readonly allNotifications = this.inAppService.notifications;

  readonly visibleNotifications = computed(() => {
    const limit = this.isMobile() ? MAX_VISIBLE_MOBILE : MAX_VISIBLE_DESKTOP;
    return this.allNotifications().slice(0, limit);
  });

  readonly hiddenCount = computed(() => {
    const total = this.allNotifications().length;
    const shown = this.visibleNotifications().length;
    return Math.max(0, total - shown);
  });

  readonly hasConnectivityBanner = computed(() => {
    if (!this.networkStatus) {
      return false;
    }
    return (
      !this.networkStatus.isOnline() || this.networkStatus.justReconnected()
    );
  });

  constructor() {
    if (
      typeof window !== "undefined" &&
      typeof window.matchMedia === "function"
    ) {
      const mql = window.matchMedia(MOBILE_BREAKPOINT_QUERY);
      const onChange = (event: MediaQueryListEvent) => {
        this.isMobile.set(event.matches);
      };
      mql.addEventListener?.("change", onChange);
      this.destroyRef.onDestroy(() => {
        mql.removeEventListener?.("change", onChange);
      });
    }
  }

  @HostListener("document:keydown.escape")
  onEscapeKey(): void {
    if (this.allNotifications().length > 0) {
      this.inAppService.dismissLatest();
    }
  }

  getIcon(variant: InAppNotificationVariant): LucideIconData {
    return VARIANT_ICONS[variant] ?? Bell;
  }

  getLabel(variant: InAppNotificationVariant): string {
    return VARIANT_LABELS[variant] ?? "Buen Vivir";
  }

  isInteractive(item: InAppPushNotification): boolean {
    return Boolean(
      item.actionUrl || item.source === "push" || item.source === "polling",
    );
  }

  getCardTransform(id: string): string | null {
    if (this.dragId() !== id || this.dragOffsetY() === 0) {
      return null;
    }
    return `translateY(${this.dragOffsetY()}px)`;
  }

  onMouseEnter(id: string): void {
    this.inAppService.pause(id);
  }

  onMouseLeave(id: string): void {
    if (this.dragId() !== id) {
      this.inAppService.resume(id);
    }
  }

  onPointerDown(item: InAppPushNotification, event: PointerEvent): void {
    if (event.pointerType === "mouse" && event.button !== 0) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (target?.closest("button")) {
      return;
    }
    this.activePointerId = event.pointerId;
    this.dragId.set(item.id);
    this.dragStartY = event.clientY;
    this.dragOffsetY.set(0);
    this.dragMoved = false;
    this.inAppService.pause(item.id);
  }

  onPointerMove(item: InAppPushNotification, event: PointerEvent): void {
    if (this.activePointerId !== event.pointerId || this.dragId() !== item.id) {
      return;
    }
    const dy = event.clientY - this.dragStartY;
    if (!this.dragMoved && Math.abs(dy) < DRAG_ACTIVATION_PX) {
      return;
    }
    this.dragMoved = true;
    // Allow full upward swipe to dismiss and slight elastic resistance downward.
    const clamped = dy < 0 ? Math.max(-140, dy) : Math.min(14, dy * 0.25);
    this.dragOffsetY.set(clamped);
  }

  onPointerEnd(item: InAppPushNotification, event: PointerEvent): void {
    if (this.activePointerId !== event.pointerId || this.dragId() !== item.id) {
      return;
    }
    const finalOffset = this.dragOffsetY();
    this.activePointerId = null;
    this.dragId.set(null);
    this.dragOffsetY.set(0);

    if (finalOffset <= SWIPE_DISMISS_THRESHOLD_PX) {
      this.inAppService.dismiss(item.id);
      return;
    }
    this.inAppService.resume(item.id);
  }

  onCardActivate(item: InAppPushNotification): void {
    if (this.dragMoved) {
      this.dragMoved = false;
      return;
    }
    if (!this.isInteractive(item)) {
      return;
    }
    if (item.recipientId && this.notificationsService) {
      void this.notificationsService
        .markAsRead(item.recipientId)
        .then(() => this.notificationsService?.refreshUnread())
        .catch(() => undefined);
    }

    const targetUrl =
      item.actionUrl ||
      (item.source === "push" || item.source === "polling"
        ? "/dashboard/notificaciones"
        : undefined);
    this.inAppService.dismiss(item.id);
    if (targetUrl && this.router) {
      void this.router.navigateByUrl(targetUrl);
    }
  }

  onDismiss(item: InAppPushNotification, event: Event): void {
    event.stopPropagation();
    this.inAppService.dismiss(item.id);
  }

  openNotificationsCenter(): void {
    this.inAppService.clearAll();
    if (this.router) {
      void this.router.navigateByUrl("/dashboard/notificaciones");
    }
  }

  private detectMobileViewport(): boolean {
    if (
      typeof window === "undefined" ||
      typeof window.matchMedia !== "function"
    ) {
      return false;
    }
    return window.matchMedia(MOBILE_BREAKPOINT_QUERY).matches;
  }
}

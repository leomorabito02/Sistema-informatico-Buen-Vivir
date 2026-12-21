import {
  Component,
  DestroyRef,
  NgZone,
  OnDestroy,
  OnInit,
  inject,
} from "@angular/core";
import { takeUntilDestroyed } from "@angular/core/rxjs-interop";
import { firstValueFrom } from "rxjs";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { ButtonModule } from "primeng/button";
import { TagModule } from "primeng/tag";
import { DialogModule } from "primeng/dialog";
import { ToggleSwitchModule } from "primeng/toggleswitch";
import {
  NotificationsService,
  NotificationItem,
  NotificationDetail,
  NotificationPreference,
} from "../../../services/notifications.service";
import { PushNotificationService } from "../../../services/push-notification.service";
import { InAppNotificationService } from "../../../services/in-app-notification.service";
import { PwaInstallService } from "../../../services/pwa-install.service";
import { resolveHttpErrorMessage } from "../../../shared/utils/error-messages.util";

@Component({
  selector: "app-notificaciones",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    ButtonModule,
    TagModule,
    DialogModule,
    ToggleSwitchModule,
  ],
  templateUrl: "./notificaciones.component.html",
  styleUrls: ["./notificaciones.component.css"],
})
export class NotificacionesComponent implements OnInit, OnDestroy {
  notifications: NotificationItem[] = [];
  loading = false;
  error: string | null = null;
  currentFilter: "all" | "unread" = "all";
  activeTab: "inbox" | "preferences" = "inbox";

  // Detail Modal state
  selectedDetail: NotificationDetail | null = null;
  displayDetailModal = false;
  detailLoading = false;

  // Preferences state
  preferences: NotificationPreference[] = [];
  initialPreferences: NotificationPreference[] = [];
  hasUnsavedChanges = false;
  preferencesLoading = false;
  preferencesSaving = false;
  preferencesSuccessMessage: string | null = null;
  preferencesErrorMessage: string | null = null;

  pushPermission: NotificationPermission | "unsupported" = "unsupported";
  pushEnabling = false;
  pushBannerDismissed = false;
  pushFeedbackError: string | null = null;
  pushFeedbackSuccess: string | null = null;

  constructor(private readonly notificationsService: NotificationsService) {}

  /** Periodic list refresh to show new notifications without reloading. */
  private refreshTimer: ReturnType<typeof setInterval> | null = null;
  private readonly zone = inject(NgZone);
  private readonly destroyRef = inject(DestroyRef);
  private readonly pushService = inject(PushNotificationService, {
    optional: true,
  });
  private readonly inAppNotifications = inject(InAppNotificationService, {
    optional: true,
  });
  private readonly pwaInstall = inject(PwaInstallService, { optional: true });
  static readonly REFRESH_MS = 60_000;

  ngOnInit(): void {
    this.pushPermission =
      this.pushService?.getPermissionState() ?? "unsupported";
    void this.loadNotifications();
    void this.loadPreferences();
    this.pushService?.incomingPush$
      ?.pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        void this.loadNotifications(true);
      });
    // Outside Angular zone so the interval never blocks application stability.
    this.zone.runOutsideAngular(() => {
      this.refreshTimer = setInterval(() => {
        if (typeof document === "undefined" || !document.hidden) {
          this.zone.run(() => void this.loadNotifications(true));
        }
      }, NotificacionesComponent.REFRESH_MS);
    });
  }

  /**
   * Refresca el contador de la campana. Va aparte de la acción principal:
   * si falla, no deshace lo que el usuario ya hizo (marcar, borrar).
   */
  private refreshBadge(): void {
    Promise.resolve()
      .then(() => this.notificationsService.refreshUnread())
      .catch(() => undefined);
  }

  ngOnDestroy(): void {
    if (this.refreshTimer) {
      clearInterval(this.refreshTimer);
      this.refreshTimer = null;
    }
  }

  get unreadCount(): number {
    return this.notifications.filter((n) => !n.is_read).length;
  }

  get showPushOptIn(): boolean {
    return (
      !this.pushBannerDismissed &&
      (this.pushPermission === "default" || this.isIosInstallRequired)
    );
  }

  get showPushBlockedNotice(): boolean {
    return this.pushPermission === "denied" && !this.pushBannerDismissed;
  }

  get isIosInstallRequired(): boolean {
    return this.pushService?.isIosInstallRequired?.() ?? false;
  }

  openIosInstallGuide(): void {
    if (!this.pwaInstall) {
      return;
    }
    this.pwaInstall.iosGuideVisible.set(true);
  }

  async enablePushNotifications(): Promise<void> {
    if (!this.pushService || this.pushEnabling) {
      return;
    }
    this.pushEnabling = true;
    this.pushFeedbackError = null;
    this.pushFeedbackSuccess = null;
    try {
      const result = await this.pushService.enablePushWithResult(true);
      this.pushPermission = result.permission;
      if (!result.ok || !result.token) {
        const title =
          result.errorDetail?.title || "No pudimos activar las notificaciones";
        const message =
          result.errorDetail?.message ||
          "No se pudieron activar las notificaciones del navegador.";
        this.pushFeedbackError = message;
        this.inAppNotifications?.pushError(title, message);
        return;
      }

      await firstValueFrom(
        this.pushService.registerDeviceToken(result.token, true),
      );
      this.pushService.listenForegroundMessages();
      this.pushFeedbackSuccess =
        "Notificaciones activadas en este dispositivo.";
      this.inAppNotifications?.push({
        title: "Notificaciones activadas",
        message:
          "Vas a recibir avisos en pantalla cuando uses la app y notificaciones del navegador en segundo plano.",
        variant: "success",
        source: "system",
      });
    } catch (err) {
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos guardar tu dispositivo",
      );
      this.pushFeedbackError = resolved.message;
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    } finally {
      this.pushEnabling = false;
    }
  }

  dismissPushBanner(): void {
    this.pushBannerDismissed = true;
  }

  get displayedNotifications(): NotificationItem[] {
    if (this.currentFilter === "unread") {
      return this.notifications.filter((n) => !n.is_read);
    }
    return this.notifications;
  }

  /** silent: refresco de fondo, sin spinner ni cartel de error. */
  async loadNotifications(silent = false): Promise<void> {
    if (!silent) {
      this.loading = true;
      this.error = null;
    }
    try {
      this.notifications = await this.notificationsService.getNotifications();
      this.refreshBadge();
    } catch (err) {
      if (silent) return;
      console.error(
        "[NotificacionesComponent] Error loading notifications:",
        err,
      );
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos cargar las notificaciones",
      );
      this.error = resolved.message;
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    } finally {
      this.loading = false;
    }
  }

  setFilter(filter: "all" | "unread"): void {
    this.currentFilter = filter;
  }

  async markAsRead(item: NotificationItem, event?: Event): Promise<void> {
    if (event) {
      event.stopPropagation();
    }
    if (item.is_read) return;

    // Optimistic update
    item.is_read = true;
    item.read_at = new Date().toISOString();

    try {
      await this.notificationsService.markAsRead(item.recipient_id);
      this.refreshBadge();
    } catch (err) {
      console.error(
        "[NotificacionesComponent] Error marking notification as read:",
        err,
      );
      // Rollback on failure
      item.is_read = false;
      item.read_at = undefined;
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos marcar la notificación como leída",
      );
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    }
  }

  async markAllAsRead(): Promise<void> {
    const previousState = this.notifications.map((n) => ({ ...n }));
    this.notifications.forEach((n) => {
      n.is_read = true;
      n.read_at = new Date().toISOString();
    });

    try {
      await this.notificationsService.markAllAsRead();
      this.refreshBadge();
    } catch (err) {
      console.error(
        "[NotificacionesComponent] Error marking all as read:",
        err,
      );
      this.notifications = previousState;
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos marcar todas como leídas",
      );
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    }
  }

  async deleteNotification(
    item: NotificationItem,
    event?: Event,
  ): Promise<void> {
    if (event) {
      event.stopPropagation();
    }

    const previousList = [...this.notifications];
    this.notifications = this.notifications.filter(
      (n) => n.recipient_id !== item.recipient_id,
    );

    try {
      await this.notificationsService.deleteNotification(item.recipient_id);
      this.refreshBadge();
      if (this.selectedDetail?.recipient_id === item.recipient_id) {
        this.displayDetailModal = false;
        this.selectedDetail = null;
      }
    } catch (err) {
      console.error(
        "[NotificacionesComponent] Error deleting notification:",
        err,
      );
      this.notifications = previousList;
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos eliminar la notificación",
      );
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    }
  }

  async viewDetails(item: NotificationItem): Promise<void> {
    this.displayDetailModal = true;
    this.detailLoading = true;
    this.selectedDetail = {
      ...item,
      sender_type: "system",
      sender_id: "system",
    };

    // Auto mark as read when inspecting detail
    if (!item.is_read) {
      void this.markAsRead(item);
    }

    try {
      const fullDetail = await this.notificationsService.getNotificationDetail(
        item.recipient_id,
      );
      this.selectedDetail = fullDetail;
    } catch (err) {
      console.error("[NotificacionesComponent] Error fetching detail:", err);
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos cargar el detalle",
      );
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    } finally {
      this.detailLoading = false;
    }
  }

  closeDetailModal(): void {
    this.displayDetailModal = false;
    this.selectedDetail = null;
  }

  getCategorySeverity(
    category?: string,
  ): "success" | "info" | "warn" | "danger" | "secondary" {
    switch (category) {
      case "security":
        return "danger";
      case "education":
        return "info";
      case "labor":
        return "success";
      case "campaigns":
        return "warn";
      case "human_promotion":
        return "info";
      case "calendar":
        return "success";
      default:
        return "secondary";
    }
  }

  getCategoryLabel(category?: string): string {
    switch (category) {
      case "security":
        return "Seguridad";
      case "education":
        return "Educación";
      case "labor":
        return "Inserción laboral";
      case "campaigns":
        return "Campañas";
      case "human_promotion":
        return "Promoción humana";
      case "calendar":
        return "Calendario";
      default:
        return "Sistema";
    }
  }

  formatDate(dateStr?: string): string {
    if (!dateStr) return "";
    try {
      const d = new Date(dateStr);
      return d.toLocaleDateString("es-AR", {
        day: "2-digit",
        month: "short",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      });
    } catch {
      return dateStr;
    }
  }

  setActiveTab(tab: "inbox" | "preferences"): void {
    this.activeTab = tab;
    if (tab === "preferences" && this.preferences.length === 0) {
      void this.loadPreferences();
    }
  }

  async loadPreferences(): Promise<void> {
    this.preferencesLoading = true;
    this.preferencesErrorMessage = null;
    try {
      const loaded = await this.notificationsService.getPreferences();
      this.preferences = loaded.map((p) => ({ ...p }));
      this.initialPreferences = loaded.map((p) => ({ ...p }));
      this.hasUnsavedChanges = false;
    } catch (err) {
      console.error(
        "[NotificacionesComponent] Error loading preferences:",
        err,
      );
      this.preferences = [];
      this.initialPreferences = [];
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos cargar las preferencias",
      );
      this.preferencesErrorMessage = resolved.message;
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    } finally {
      this.preferencesLoading = false;
    }
  }

  supportsEmailChannel(category?: string): boolean {
    return category !== "calendar";
  }

  onPreferenceChange(): void {
    for (const p of this.preferences) {
      if (!this.supportsEmailChannel(p.category)) {
        p.email_enabled = false;
        p.in_app_enabled = p.push_enabled;
        continue;
      }
      p.in_app_enabled = p.email_enabled || p.push_enabled;
    }
    this.hasUnsavedChanges = this.checkUnsavedChanges();
  }

  isCategoryChanged(pref: NotificationPreference): boolean {
    const init = this.initialPreferences.find(
      (item) => item.category === pref.category,
    );
    if (!init) return false;
    return (
      init.push_enabled !== pref.push_enabled ||
      init.email_enabled !== pref.email_enabled ||
      init.in_app_enabled !== pref.in_app_enabled
    );
  }

  private checkUnsavedChanges(): boolean {
    if (this.preferences.length !== this.initialPreferences.length) {
      return true;
    }
    return this.preferences.some((p) => this.isCategoryChanged(p));
  }

  async saveAllPreferences(): Promise<void> {
    if (this.preferencesSaving) {
      return;
    }

    this.preferencesSaving = true;
    this.preferencesSuccessMessage = null;
    this.preferencesErrorMessage = null;

    try {
      const saved = await this.notificationsService.savePreferences(
        this.preferences,
      );
      this.preferences = saved.map((p) => ({ ...p }));
      this.initialPreferences = saved.map((p) => ({ ...p }));
      this.hasUnsavedChanges = false;
      this.preferencesSuccessMessage =
        "Configuración de notificaciones guardada con éxito.";
      setTimeout(() => {
        this.preferencesSuccessMessage = null;
      }, 3500);
    } catch (err) {
      console.error("[NotificacionesComponent] Error saving preferences:", err);
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos guardar las preferencias",
      );
      this.preferencesErrorMessage = resolved.message;
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    } finally {
      this.preferencesSaving = false;
    }
  }

  cancelPreferenceChanges(): void {
    this.preferences = this.initialPreferences.map((p) => ({ ...p }));
    this.hasUnsavedChanges = false;
    this.preferencesErrorMessage = null;
  }

  async savePreference(pref: NotificationPreference): Promise<void> {
    this.onPreferenceChange();
    await this.saveAllPreferences();
  }

  async resetPreferences(): Promise<void> {
    this.preferencesSaving = true;
    this.preferencesSuccessMessage = null;
    this.preferencesErrorMessage = null;

    try {
      const defaults = await this.notificationsService.initPreferences(true);
      this.preferences = defaults.map((p) => ({ ...p }));
      this.initialPreferences = defaults.map((p) => ({ ...p }));
      this.hasUnsavedChanges = false;
      this.preferencesSuccessMessage =
        "Todas las preferencias se restablecieron a su configuración predeterminada en el servidor.";
      setTimeout(() => {
        this.preferencesSuccessMessage = null;
      }, 3500);
    } catch (err) {
      console.error(
        "[NotificacionesComponent] Error resetting preferences:",
        err,
      );
      const resolved = resolveHttpErrorMessage(
        err,
        "No pudimos restablecer las preferencias",
      );
      this.preferencesErrorMessage = resolved.message;
      this.inAppNotifications?.pushError(resolved.title, resolved.message);
    } finally {
      this.preferencesSaving = false;
    }
  }

  getChannelModeLabel(pref: NotificationPreference): string {
    if (!this.supportsEmailChannel(pref.category)) {
      return pref.push_enabled ? "Solo Push" : "Ninguna";
    }
    if (pref.email_enabled && pref.push_enabled) {
      return "Ambas";
    }
    if (pref.email_enabled && !pref.push_enabled) {
      return "Solo Email";
    }
    if (!pref.email_enabled && pref.push_enabled) {
      return "Solo Push";
    }
    return "Ninguna";
  }

  getChannelModeSeverity(
    pref: NotificationPreference,
  ): "success" | "info" | "warn" | "danger" | "secondary" {
    if (!this.supportsEmailChannel(pref.category)) {
      return pref.push_enabled ? "info" : "warn";
    }
    if (pref.email_enabled && pref.push_enabled) {
      return "success";
    }
    if (pref.email_enabled || pref.push_enabled) {
      return "info";
    }
    return "warn";
  }

  getCategoryDescription(category?: string): string {
    switch (category) {
      case "security":
        return "Alertas de acceso, restablecimiento de contraseña y eventos de seguridad críticos.";
      case "education":
        return "Novedades de cursos, inscripciones, material formativo y recordatorios de clases.";
      case "labor":
        return "Nuevas ofertas laborales, actualización del estado de tus postulaciones y revisión de CV.";
      case "campaigns":
        return "Iniciativas comunitarias, voluntariados, colectas y eventos de la fundación.";
      case "human_promotion":
        return "Actualizaciones de acompañamiento, fichas de seguimiento y nuevos hitos en tu línea de tiempo.";
      case "calendar":
        return "Invitaciones a eventos, cambios, cancelaciones y recordatorios.";
      default:
        return "Avisos generales del sistema, novedades y mantenimiento de la plataforma.";
    }
  }

  getCategoryIcon(category?: string): string {
    switch (category) {
      case "security":
        return "pi pi-shield";
      case "education":
        return "pi pi-book";
      case "labor":
        return "pi pi-briefcase";
      case "campaigns":
        return "pi pi-heart";
      case "human_promotion":
        return "pi pi-users";
      case "calendar":
        return "pi pi-calendar";
      default:
        return "pi pi-cog";
    }
  }
}

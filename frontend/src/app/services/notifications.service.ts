import { Injectable, inject, signal } from "@angular/core";
import { environment } from "../../environments/environment";
import { AppBadgeService } from "./app-badge.service";
import { InAppNotificationService } from "./in-app-notification.service";
import {
  buildFetchSpanishError,
  resolveHttpErrorMessage,
} from "../shared/utils/error-messages.util";

export interface NotificationItem {
  recipient_id: string;
  notification_id: string;
  title: string;
  message: string;
  category: string;
  priority: string;
  source_service: string;
  action_url?: string;
  is_critical: boolean;
  is_read: boolean;
  read_at?: string;
  created_at: string;
}

export interface NotificationDetail extends NotificationItem {
  sender_type: string;
  sender_id: string;
  data?: Record<string, unknown>;
}

export interface UnreadCountResponse {
  unread_count: number;
}

export interface NotificationPreference {
  category: string;
  email_enabled: boolean;
  push_enabled: boolean;
  in_app_enabled: boolean;
}

@Injectable({
  providedIn: "root",
})
export class NotificationsService {
  private readonly appBadge = inject(AppBadgeService, { optional: true });
  private readonly inAppNotifications = inject(InAppNotificationService, {
    optional: true,
  });

  private lastKnownUnread: number | null = null;
  private readonly notifiedPollingIds = new Set<string>();

  private get baseUrl(): string {
    const base = environment.apiUrl ?? "";
    return `${base}/api/v1/notifications`;
  }

  async getNotifications(limit = 50, offset = 0): Promise<NotificationItem[]> {
    try {
      const url = `${this.baseUrl}?limit=${encodeURIComponent(limit)}&offset=${encodeURIComponent(offset)}`;
      const res = await fetch(url, {
        method: "GET",
        headers: {
          Accept: "application/json",
        },
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos cargar tus notificaciones",
        );
      }

      return (await res.json()) as NotificationItem[];
    } catch (err) {
      console.error("[NotificationsService] Error loading notifications:", err);
      throw this.ensureSpanishError(
        err,
        "No pudimos cargar tus notificaciones",
      );
    }
  }

  async getNotificationDetail(id: string): Promise<NotificationDetail> {
    try {
      const url = `${this.baseUrl}/${encodeURIComponent(id)}`;
      const res = await fetch(url, {
        method: "GET",
        headers: {
          Accept: "application/json",
        },
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos abrir la notificación",
        );
      }

      return (await res.json()) as NotificationDetail;
    } catch (err) {
      console.error(
        `[NotificationsService] Error fetching detail for ${id}:`,
        err,
      );
      throw this.ensureSpanishError(err, "No pudimos abrir la notificación");
    }
  }

  async markAsRead(id: string): Promise<void> {
    try {
      const url = `${this.baseUrl}/${encodeURIComponent(id)}/read`;
      const res = await fetch(url, {
        method: "PATCH",
        headers: {
          Accept: "application/json",
        },
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos marcar la notificación como leída",
        );
      }
    } catch (err) {
      console.error(`[NotificationsService] Error marking as read ${id}:`, err);
      throw this.ensureSpanishError(
        err,
        "No pudimos marcar la notificación como leída",
      );
    }
  }

  async markAllAsRead(): Promise<void> {
    try {
      const url = `${this.baseUrl}/read-all`;
      const res = await fetch(url, {
        method: "PATCH",
        headers: {
          Accept: "application/json",
        },
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos marcar todas como leídas",
        );
      }
    } catch (err) {
      console.error("[NotificationsService] Error marking all as read:", err);
      throw this.ensureSpanishError(err, "No pudimos marcar todas como leídas");
    }
  }

  async deleteNotification(id: string): Promise<void> {
    try {
      const url = `${this.baseUrl}/${encodeURIComponent(id)}`;
      const res = await fetch(url, {
        method: "DELETE",
        credentials: "include",
      });

      if (!res.ok && res.status !== 204) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos eliminar la notificación",
        );
      }
    } catch (err) {
      console.error(
        `[NotificationsService] Error deleting notification ${id}:`,
        err,
      );
      throw this.ensureSpanishError(err, "No pudimos eliminar la notificación");
    }
  }

  /**
   * Unread count displayed on the header bell. Refreshed periodically by the
   * header and whenever a push arrives or an item is read/deleted.
   */
  readonly unread = signal(0);

  async refreshUnread(): Promise<number> {
    const previous = this.lastKnownUnread;
    const n = await this.getUnreadCount();
    this.unread.set(n);
    this.lastKnownUnread = n;
    void this.appBadge?.setCount(n);

    // Fallback in-app slide-down delivery when browser push permission is not enabled.
    if (previous !== null && n > previous && this.inAppNotifications) {
      void this.emitLatestUnreadAsBanners(Math.min(3, n - previous));
    }

    return n;
  }

  resetSessionState(): void {
    this.lastKnownUnread = null;
    this.notifiedPollingIds.clear();
    this.unread.set(0);
  }

  async getUnreadCount(): Promise<number> {
    try {
      const url = `${this.baseUrl}/unread-count`;
      const res = await fetch(url, {
        method: "GET",
        headers: {
          Accept: "application/json",
        },
        credentials: "include",
      });

      if (!res.ok) {
        return 0;
      }

      const body = (await res.json()) as UnreadCountResponse;
      return body.unread_count ?? 0;
    } catch (err) {
      console.error("[NotificationsService] Error fetching unread count:", err);
      return 0;
    }
  }

  async getPreferences(): Promise<NotificationPreference[]> {
    try {
      const url = `${this.baseUrl}/preferences`;
      const res = await fetch(url, {
        method: "GET",
        headers: {
          Accept: "application/json",
        },
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos cargar las preferencias",
        );
      }

      const data = (await res.json()) as NotificationPreference[];
      return Array.isArray(data) ? data : [];
    } catch (err) {
      console.error("[NotificationsService] Error fetching preferences:", err);
      throw this.ensureSpanishError(err, "No pudimos cargar las preferencias");
    }
  }

  async initPreferences(reset = false): Promise<NotificationPreference[]> {
    try {
      const url = `${this.baseUrl}/preferences/init${reset ? "?reset=true" : ""}`;
      const res = await fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({ reset }),
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos restablecer las preferencias",
        );
      }

      const data = (await res.json()) as NotificationPreference[];
      return Array.isArray(data) ? data : [];
    } catch (err) {
      console.error(
        "[NotificationsService] Error initializing preferences:",
        err,
      );
      throw this.ensureSpanishError(
        err,
        "No pudimos restablecer las preferencias",
      );
    }
  }

  async patchPreference(
    category: string,
    patch: {
      email_enabled?: boolean;
      push_enabled?: boolean;
      in_app_enabled?: boolean;
    },
  ): Promise<NotificationPreference> {
    try {
      const url = `${this.baseUrl}/preferences?category=${encodeURIComponent(category)}`;
      const res = await fetch(url, {
        method: "PATCH",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify(patch),
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos actualizar la preferencia",
        );
      }

      return (await res.json()) as NotificationPreference;
    } catch (err) {
      console.error(
        `[NotificationsService] Error updating preference for ${category}:`,
        err,
      );
      throw this.ensureSpanishError(
        err,
        "No pudimos actualizar la preferencia",
      );
    }
  }

  async savePreferences(
    prefs: NotificationPreference[],
  ): Promise<NotificationPreference[]> {
    try {
      const url = `${this.baseUrl}/preferences`;
      const res = await fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify(prefs),
        credentials: "include",
      });

      if (!res.ok) {
        throw await buildFetchSpanishError(
          res,
          "No pudimos guardar las preferencias",
        );
      }

      return (await res.json()) as NotificationPreference[];
    } catch (err) {
      console.error("[NotificationsService] Error saving preferences:", err);
      throw this.ensureSpanishError(err, "No pudimos guardar las preferencias");
    }
  }

  private async emitLatestUnreadAsBanners(maxItems: number): Promise<void> {
    if (!this.inAppNotifications) {
      return;
    }
    try {
      const items = await this.getNotifications(Math.max(5, maxItems), 0);
      const unreadItems = items
        .filter((item) => !item.is_read)
        .slice(0, maxItems);
      for (const item of unreadItems.reverse()) {
        const key = item.notification_id || item.recipient_id;
        if (this.notifiedPollingIds.has(key)) {
          continue;
        }
        this.notifiedPollingIds.add(key);
        this.inAppNotifications.push({
          dedupeKey: key,
          recipientId: item.recipient_id,
          title: item.title,
          message: item.message,
          variant: item.category,
          priority: item.priority,
          isCritical: item.is_critical,
          actionUrl: item.action_url,
          actionLabel: item.action_url ? "Ver detalle" : undefined,
          source: "polling",
        });
      }
    } catch {
      // Non-blocking fallback: do not disrupt polling when fetching previews fails.
    }
  }

  private ensureSpanishError(err: unknown, fallbackTitle: string): Error {
    if (err instanceof Error && "title" in err && "status" in err) {
      return err;
    }
    const resolved = resolveHttpErrorMessage(err, fallbackTitle);
    return Object.assign(new Error(resolved.message), {
      title: resolved.title,
    });
  }
}

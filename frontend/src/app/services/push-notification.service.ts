import { Injectable, NgZone, inject } from "@angular/core";
import { HttpClient } from "@angular/common/http";
import { Router } from "@angular/router";
import { environment } from "../../environments/environment";
import { Observable, Subject, of, throwError } from "rxjs";
import { catchError } from "rxjs/operators";
import { SKIP_GLOBAL_ERROR_HEADER } from "../core/interceptors/error.interceptor";
import {
  getFirebaseMessagingLazy,
  requestFcmTokenLazy,
} from "../shared/utils/firebase-lazy";
import {
  PushErrorCode,
  SpanishErrorDetail,
  resolveHttpErrorMessage,
  resolvePushErrorMessage,
} from "../shared/utils/error-messages.util";
import {
  InAppNotificationService,
  sanitizeInternalActionUrl,
} from "./in-app-notification.service";
import { NotificationsService } from "./notifications.service";

export interface DeviceRegistrationResponse {
  message?: string;
}

export interface PushEnableResult {
  ok: boolean;
  token: string | null;
  permission: NotificationPermission | "unsupported";
  errorCode?: PushErrorCode;
  errorDetail?: SpanishErrorDetail;
}

export interface ParsedPushPayload {
  notificationId?: string;
  recipientId?: string;
  title: string;
  body: string;
  icon: string;
  category: string;
  priority: string;
  isCritical: boolean;
  actionUrl?: string;
}

/**
 * Dedicated scope for Firebase messaging service worker so it never collides
 * with Angular's ngsw-worker.js registered at "/".
 */
export const FIREBASE_SW_SCOPE = "/firebase-cloud-messaging-push-scope";

@Injectable({
  providedIn: "root",
})
export class PushNotificationService {
  private readonly http = inject(HttpClient, { optional: true });
  private readonly router = inject(Router, { optional: true });
  private readonly zone = inject(NgZone);
  private readonly inAppNotifications = inject(InAppNotificationService, {
    optional: true,
  });
  private readonly notificationsService = inject(NotificationsService, {
    optional: true,
  });
  private readonly apiUrl = environment.apiUrl ?? "";

  private listening = false;
  private swBridgeAttached = false;
  private swRegistration: ServiceWorkerRegistration | null = null;
  private lastRegisteredToken: string | null = null;

  private readonly incomingPushSubject = new Subject<ParsedPushPayload>();
  readonly incomingPush$ = this.incomingPushSubject.asObservable();

  getPermissionState(): NotificationPermission | "unsupported" {
    if (
      typeof window === "undefined" ||
      !("Notification" in window) ||
      !("serviceWorker" in navigator)
    ) {
      return "unsupported";
    }
    return Notification.permission;
  }

  /**
   * Returns true on iOS/iPadOS Safari when the app is not installed as a standalone PWA,
   * where Web Push requires installation to Home Screen first.
   */
  isIosInstallRequired(): boolean {
    if (typeof navigator === "undefined" || typeof window === "undefined") {
      return false;
    }
    const ua = navigator.userAgent || "";
    const isIos =
      /iPad|iPhone|iPod/i.test(ua) ||
      (ua.includes("Macintosh") && navigator.maxTouchPoints > 1);
    if (!isIos) {
      return false;
    }
    const isStandalone =
      Boolean((navigator as Navigator & { standalone?: boolean }).standalone) ||
      window.matchMedia?.("(display-mode: standalone)").matches;
    return !isStandalone;
  }

  /**
   * Obtains the browser FCM token and returns a structured result with clear
   * Spanish error details when activation fails or is unsupported.
   */
  async enablePushWithResult(askPermission = true): Promise<PushEnableResult> {
    const envFailure = this.checkPushEnvironment();
    if (envFailure) {
      return envFailure;
    }

    const permOutcome = await this.resolveBrowserPermission(askPermission);
    if (!permOutcome.granted) {
      return permOutcome.failure;
    }

    const vapidKey =
      environment.firebase?.firebaseVapidKey ||
      (environment as { firebaseVapidKey?: string }).firebaseVapidKey;
    if (!vapidKey) {
      console.error(
        "[PushNotificationService] firebaseVapidKey is not defined in environment.",
      );
      return this.buildFailureResult("missing_vapid", permOutcome.permission);
    }

    return this.registerSwAndFetchToken(vapidKey, permOutcome.permission);
  }

  private checkPushEnvironment(): PushEnableResult | null {
    if (this.isIosInstallRequired()) {
      return this.buildFailureResult(
        "ios_pwa_required",
        this.getPermissionState(),
      );
    }
    if (typeof window !== "undefined" && window.isSecureContext === false) {
      return this.buildFailureResult("insecure_context", "unsupported");
    }
    if (
      typeof window === "undefined" ||
      !("Notification" in window) ||
      !("serviceWorker" in navigator)
    ) {
      console.warn(
        "[PushNotificationService] Push notifications or service workers not supported in this environment.",
      );
      return this.buildFailureResult("unsupported", "unsupported");
    }
    return null;
  }

  private async resolveBrowserPermission(
    askPermission: boolean,
  ): Promise<
    | { granted: true; permission: NotificationPermission }
    | { granted: false; failure: PushEnableResult }
  > {
    let permission = Notification.permission;
    if (permission === "default") {
      if (!askPermission) {
        return {
          granted: false,
          failure: this.buildFailureResult("permission_dismissed", permission),
        };
      }
      try {
        permission = await Notification.requestPermission();
      } catch (error) {
        return {
          granted: false,
          failure: this.buildFailureResult(
            "unknown",
            this.getPermissionState(),
            error,
          ),
        };
      }
    }

    if (permission === "denied") {
      return {
        granted: false,
        failure: this.buildFailureResult("permission_denied", permission),
      };
    }
    if (permission !== "granted") {
      return {
        granted: false,
        failure: this.buildFailureResult("permission_dismissed", permission),
      };
    }
    return { granted: true, permission };
  }

  private async registerSwAndFetchToken(
    vapidKey: string,
    permission: NotificationPermission,
  ): Promise<PushEnableResult> {
    let swRegistration: ServiceWorkerRegistration;
    try {
      swRegistration = await navigator.serviceWorker.register(
        "/firebase-messaging-sw.js",
        { scope: FIREBASE_SW_SCOPE },
      );
      await waitUntilActive(swRegistration);
      this.swRegistration = swRegistration;
    } catch (error) {
      console.error(
        "[PushNotificationService] Error registering Firebase service worker:",
        error,
      );
      return this.buildFailureResult(
        "sw_registration_failed",
        permission,
        error,
      );
    }

    try {
      const token = await requestFcmTokenLazy(vapidKey, swRegistration);
      if (!token) {
        return this.buildFailureResult("token_failed", permission);
      }
      this.lastRegisteredToken = token;
      return { ok: true, token, permission };
    } catch (error) {
      console.error(
        "[PushNotificationService] Error obtaining FCM token:",
        error,
      );
      return this.buildFailureResult("token_failed", permission, error);
    }
  }

  private buildFailureResult(
    errorCode: PushErrorCode,
    permission: NotificationPermission | "unsupported",
    rawError?: unknown,
  ): PushEnableResult {
    return {
      ok: false,
      token: null,
      permission,
      errorCode,
      errorDetail: resolvePushErrorMessage(errorCode, rawError),
    };
  }

  /**
   * Returns the browser FCM token or null. Preserved for existing callers.
   * @param askPermission When true, prompts the browser permission dialog if default.
   */
  async requestPermissionAndGetToken(
    askPermission = true,
  ): Promise<string | null> {
    const result = await this.enablePushWithResult(askPermission);
    return result.token;
  }

  /**
   * Attaches the foreground FCM listener once per session.
   * In visible tabs shows the in-app slide-down banner; in hidden tabs dispatches
   * a native browser notification via Service Worker.
   */
  listenForegroundMessages(callback?: (payload: unknown) => void): void {
    if (
      typeof window === "undefined" ||
      !("Notification" in window) ||
      !("serviceWorker" in navigator) ||
      this.listening
    ) {
      return;
    }
    this.listening = true;
    this.initServiceWorkerNavigationBridge();

    void getFirebaseMessagingLazy()
      .then(({ messaging, onMessage }) => {
        onMessage(messaging, (payload) => {
          this.handleIncomingPayload(payload, callback);
        });
      })
      .catch((error) => {
        this.listening = false;
        console.warn(
          "[PushNotificationService] Could not attach foreground listener.",
          error,
        );
      });
  }

  /**
   * Processes an incoming FCM payload: routes visible tabs to the in-app
   * slide-down modal and hidden tabs to the native browser notification.
   */
  handleIncomingPayload(
    payload: unknown,
    callback?: (payload: unknown) => void,
  ): void {
    const parsed = parsePushPayload(payload);

    if (callback) {
      callback(payload);
    }

    this.zone.run(() => {
      this.incomingPushSubject.next(parsed);
    });

    void this.notificationsService?.refreshUnread();

    if (this.isDocumentVisible()) {
      this.inAppNotifications?.push({
        dedupeKey: parsed.notificationId || parsed.recipientId,
        recipientId: parsed.recipientId,
        title: parsed.title,
        message: parsed.body,
        variant: parsed.category,
        priority: parsed.priority,
        isCritical: parsed.isCritical,
        actionUrl: parsed.actionUrl,
        actionLabel: parsed.actionUrl ? "Ver detalle" : undefined,
        source: "push",
      });
      return;
    }

    void this.showNativeBrowserNotification(parsed);
  }

  /**
   * Listens for navigation messages sent by firebase-messaging-sw.js when a user
   * clicks a background native notification while an app tab is already open.
   */
  initServiceWorkerNavigationBridge(): void {
    if (
      this.swBridgeAttached ||
      typeof navigator === "undefined" ||
      !("serviceWorker" in navigator)
    ) {
      return;
    }
    this.swBridgeAttached = true;

    navigator.serviceWorker.addEventListener(
      "message",
      (event: MessageEvent) => {
        const data = event.data as {
          type?: string;
          actionUrl?: string;
          recipientId?: string;
        } | null;
        if (data?.type !== "PUSH_NOTIFICATION_CLICK") {
          return;
        }

        if (data.recipientId && this.notificationsService) {
          void this.notificationsService
            .markAsRead(data.recipientId)
            .then(() => this.notificationsService?.refreshUnread())
            .catch(() => undefined);
        }

        const targetUrl =
          sanitizeInternalActionUrl(data.actionUrl) ??
          "/dashboard/notificaciones";
        if (this.router) {
          this.zone.run(() => {
            void this.router?.navigateByUrl(targetUrl);
          });
        }
      },
    );
  }

  registerDeviceToken(
    token: string,
    reportError = false,
  ): Observable<DeviceRegistrationResponse | null> {
    if (!this.http) {
      return of(null);
    }
    this.lastRegisteredToken = token;
    return this.http
      .post<DeviceRegistrationResponse>(
        `${this.apiUrl}/api/v1/users/me/devices`,
        {
          token,
          userAgent:
            typeof navigator !== "undefined" ? navigator.userAgent : "",
        },
        {
          withCredentials: true,
          headers: { [SKIP_GLOBAL_ERROR_HEADER]: "true" },
        },
      )
      .pipe(
        catchError((error) => {
          if (reportError) {
            const detail = resolveHttpErrorMessage(
              error,
              resolvePushErrorMessage("device_registration_failed").title,
            );
            return throwError(() => new Error(detail.message));
          }
          return of(null);
        }),
      );
  }

  /**
   * Unregisters the current browser FCM token from the backend on logout
   * so shared devices stop receiving notifications for the previous user.
   */
  unregisterCurrentDeviceToken(): Observable<void> {
    const token = this.lastRegisteredToken;
    this.lastRegisteredToken = null;
    if (!this.http || !token) {
      return of(undefined);
    }
    return this.http
      .delete<void>(`${this.apiUrl}/api/v1/users/me/devices`, {
        body: { token },
        withCredentials: true,
        headers: { [SKIP_GLOBAL_ERROR_HEADER]: "true" },
      })
      .pipe(catchError(() => of(undefined)));
  }

  resetSessionState(): void {
    this.lastRegisteredToken = null;
  }

  private isDocumentVisible(): boolean {
    if (typeof document === "undefined") {
      return true;
    }
    return document.visibilityState === "visible";
  }

  private async showNativeBrowserNotification(
    parsed: ParsedPushPayload,
  ): Promise<void> {
    if (
      typeof Notification === "undefined" ||
      Notification.permission !== "granted"
    ) {
      return;
    }

    const tag = parsed.notificationId || parsed.recipientId || "bv-push";
    const options: NotificationOptions = {
      body: parsed.body,
      icon: parsed.icon,
      badge: "/assets/icons/icon-72x72.png",
      tag,
      data: {
        action_url: parsed.actionUrl,
        recipient_id: parsed.recipientId,
        notification_id: parsed.notificationId,
      },
    };

    try {
      const reg =
        this.swRegistration ??
        (await navigator.serviceWorker?.getRegistration(FIREBASE_SW_SCOPE));
      if (reg && typeof reg.showNotification === "function") {
        await reg.showNotification(parsed.title, options);
        return;
      }
    } catch (error) {
      console.warn(
        "[PushNotificationService] ServiceWorker showNotification failed, trying Notification fallback.",
        error,
      );
    }

    try {
      const nativeNotif = new Notification(parsed.title, options);
      nativeNotif.onclick = () => {
        window.focus();
        nativeNotif.close();
        const target =
          sanitizeInternalActionUrl(parsed.actionUrl) ??
          "/dashboard/notificaciones";
        if (this.router) {
          this.zone.run(() => {
            void this.router?.navigateByUrl(target);
          });
        }
      };
    } catch {
      // Android Chrome PWA disallows direct Notification constructor; SW path is primary.
    }
  }
}

export function parsePushPayload(payload: unknown): ParsedPushPayload {
  const raw = (payload ?? {}) as {
    notification?: { title?: string; body?: string; icon?: string };
    data?: Record<string, string | undefined>;
  };
  const data = raw.data ?? {};
  const notif = raw.notification ?? {};

  const title = notif.title || data["title"] || "Buen Vivir";
  const body = notif.body || data["body"] || data["message"] || "";
  const icon = notif.icon || data["icon"] || "/assets/icons/icon-192x192.png";
  const category = data["category"] || "system";
  const priority = data["priority"] || "normal";
  const isCritical =
    data["is_critical"] === "true" ||
    priority === "critical" ||
    category === "security";

  return {
    notificationId: data["notification_id"] || undefined,
    recipientId: data["recipient_id"] || undefined,
    title,
    body,
    icon,
    category,
    priority,
    isCritical,
    actionUrl: sanitizeInternalActionUrl(data["action_url"]),
  };
}

/** Waits until a newly registered service worker reaches activated or redundant state. */
function waitUntilActive(
  registration: ServiceWorkerRegistration,
): Promise<void> {
  if (registration.active) {
    return Promise.resolve();
  }
  const worker = registration.installing ?? registration.waiting;
  if (!worker) {
    return Promise.resolve();
  }
  return new Promise((resolve) => {
    worker.addEventListener("statechange", () => {
      if (worker.state === "activated" || worker.state === "redundant") {
        resolve();
      }
    });
  });
}

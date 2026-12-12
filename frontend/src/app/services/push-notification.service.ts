import { Injectable, inject } from "@angular/core";
import { HttpClient } from "@angular/common/http";
import { environment } from "../../environments/environment";
import { Observable, of } from "rxjs";
import { catchError } from "rxjs/operators";
import { SKIP_GLOBAL_ERROR_HEADER } from "../core/interceptors/error.interceptor";
import {
  getFirebaseMessagingLazy,
  requestFcmTokenLazy,
} from "../shared/utils/firebase-lazy";

export interface DeviceRegistrationResponse {
  message?: string;
}

/**
 * Scope propio del service worker de Firebase (el mismo que usa Firebase
 * por defecto). Registrarlo en "/" pisaba al service worker de la app
 * (ngsw-worker.js), que vive en ese scope.
 */
export const FIREBASE_SW_SCOPE = "/firebase-cloud-messaging-push-scope";

@Injectable({
  providedIn: "root",
})
export class PushNotificationService {
  private readonly http = inject(HttpClient, { optional: true });
  private readonly apiUrl = environment.apiUrl ?? "";
  private listening = false;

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
   * Devuelve el token FCM del navegador.
   * @param askPermission si es `true` y el usuario todavía no respondió,
   *   muestra el pedido de permiso. Con `false` nunca pregunta: solo
   *   obtiene el token si el permiso ya estaba concedido.
   */
  async requestPermissionAndGetToken(
    askPermission = true,
  ): Promise<string | null> {
    if (
      typeof window === "undefined" ||
      !("Notification" in window) ||
      !("serviceWorker" in navigator)
    ) {
      console.warn(
        "[PushNotificationService] Push notifications or service workers not supported in this environment.",
      );
      return null;
    }

    try {
      let permission = Notification.permission;
      if (permission === "default" && askPermission) {
        permission = await Notification.requestPermission();
      }
      if (permission !== "granted") {
        return null;
      }

      const vapidKey =
        environment.firebase?.firebaseVapidKey ||
        (environment as { firebaseVapidKey?: string }).firebaseVapidKey;

      if (!vapidKey) {
        console.error(
          "[PushNotificationService] firebaseVapidKey is not defined in environment.",
        );
        return null;
      }

      // `navigator.serviceWorker.ready` daría el de la app (scope "/"),
      // así que se usa el registro de Firebase y se espera a que esté activo.
      const swRegistration = await navigator.serviceWorker.register(
        "/firebase-messaging-sw.js",
        { scope: FIREBASE_SW_SCOPE },
      );
      await waitUntilActive(swRegistration);

      const token = await requestFcmTokenLazy(vapidKey, swRegistration);

      console.info("[PushNotificationService] FCM token obtained:", token);
      return token;
    } catch (error) {
      console.error(
        "[PushNotificationService] Error obtaining FCM token:",
        error,
      );
      return null;
    }
  }

  /** Se suscribe una sola vez: llamarla de nuevo no agrega otro listener. */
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

    void getFirebaseMessagingLazy()
      .then(({ messaging, onMessage }) => {
        onMessage(messaging, (payload) => {
          console.info(
            "[PushNotificationService] Foreground notification received:",
            payload,
          );
          if (callback) {
            callback(payload);
          }

          // Automatically display native browser notification if in foreground
          const notif = (
            payload as {
              notification?: { title?: string; body?: string; icon?: string };
            }
          )?.notification;
          if (
            notif &&
            typeof Notification !== "undefined" &&
            Notification.permission === "granted"
          ) {
            new Notification(notif.title || "Buen Vivir", {
              body: notif.body || "",
              icon: notif.icon || "/assets/icons/icon-192x192.png",
            });
          }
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

  registerDeviceToken(
    token: string,
  ): Observable<DeviceRegistrationResponse | null> {
    if (!this.http) {
      return of(null);
    }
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
      .pipe(catchError(() => of(null)));
  }
}

/** Espera a que el service worker recién registrado quede activo. */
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

import { DestroyRef, Injectable, inject, signal } from "@angular/core";

@Injectable({
  providedIn: "root",
})
export class NetworkStatusService {
  private readonly destroyRef = inject(DestroyRef);
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;

  readonly isOnline = signal<boolean>(
    typeof navigator === "undefined" ? true : navigator.onLine,
  );
  readonly justReconnected = signal<boolean>(false);

  constructor() {
    if (typeof window === "undefined") {
      return;
    }

    const onOffline = () => {
      this.clearReconnectTimer();
      this.justReconnected.set(false);
      this.isOnline.set(false);
    };

    const onOnline = () => {
      const wasOffline = !this.isOnline();
      this.isOnline.set(true);
      if (wasOffline) {
        this.justReconnected.set(true);
        this.clearReconnectTimer();
        this.reconnectTimer = setTimeout(() => {
          this.justReconnected.set(false);
          this.reconnectTimer = null;
        }, 3500);
      }
    };

    window.addEventListener("offline", onOffline);
    window.addEventListener("online", onOnline);

    this.destroyRef.onDestroy(() => {
      window.removeEventListener("offline", onOffline);
      window.removeEventListener("online", onOnline);
      this.clearReconnectTimer();
    });
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }
}

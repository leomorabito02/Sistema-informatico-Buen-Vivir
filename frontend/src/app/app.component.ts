import { DOCUMENT } from "@angular/common";
import {
  Component,
  DestroyRef,
  HostListener,
  inject,
  isDevMode,
  OnInit,
  signal,
} from "@angular/core";
import { takeUntilDestroyed } from "@angular/core/rxjs-interop";
import { RouterOutlet } from "@angular/router";
import { SwUpdate } from "@angular/service-worker";
import { ToastModule } from "primeng/toast";
import { CookieConsentComponent } from "./components/layout/cookie-consent/cookie-consent.component";
import { SessionExpiredDialogComponent } from "./components/layout/session-expired-dialog/session-expired-dialog.component";
import { GlobalErrorDialogComponent } from "./components/layout/global-error-dialog/global-error-dialog.component";
import { PushBannerStackComponent } from "./components/layout/push-banner-stack/push-banner-stack.component";
import { isMockAuthEnabled } from "./core/mock/mock-auth.state";
import { MockRoleSwitcherComponent } from "./core/mock/mock-role-switcher/mock-role-switcher.component";
import { NetworkStatusService } from "./services/network-status.service";
import { PushNotificationService } from "./services/push-notification.service";
import { PwaInstallService } from "./services/pwa-install.service";

@Component({
  selector: "app-root",
  standalone: true,
  imports: [
    RouterOutlet,
    ToastModule,
    CookieConsentComponent,
    SessionExpiredDialogComponent,
    GlobalErrorDialogComponent,
    PushBannerStackComponent,
    MockRoleSwitcherComponent,
  ],
  templateUrl: "./app.component.html",
  styleUrl: "./app.component.css",
})
export class AppComponent implements OnInit {
  title = "frontend-buen-vivir";
  readonly mockAuthEnabled = isMockAuthEnabled();
  readonly updateAvailable = signal(false);
  readonly isUpdating = signal(false);

  readonly networkStatus = inject(NetworkStatusService);
  readonly pwaInstall = inject(PwaInstallService);
  private readonly pushNotifications = inject(PushNotificationService, {
    optional: true,
  });
  private readonly swUpdate = inject(SwUpdate, { optional: true });
  private readonly destroyRef = inject(DestroyRef);
  private readonly document = inject(DOCUMENT);

  @HostListener("document:keydown.escape")
  onEscapeKey(): void {
    if (this.pwaInstall.iosGuideVisible()) {
      this.pwaInstall.closeIosGuide();
    }
  }

  ngOnInit(): void {
    this.pushNotifications?.initServiceWorkerNavigationBridge();

    if (isDevMode()) {
      void this.cleanupDevServiceWorker();
      return;
    }

    this.initServiceWorkerUpdates();
  }

  async applyUpdate(): Promise<void> {
    if (this.isUpdating()) {
      return;
    }
    this.isUpdating.set(true);
    try {
      await this.swUpdate?.activateUpdate();
    } finally {
      this.document.location.reload();
    }
  }

  dismissUpdate(): void {
    this.updateAvailable.set(false);
  }

  private async cleanupDevServiceWorker(): Promise<void> {
    if (typeof navigator === "undefined" || !("serviceWorker" in navigator)) {
      return;
    }
    try {
      const registrations = await navigator.serviceWorker.getRegistrations();
      const ngswRegistrations = registrations.filter((reg) =>
        (reg.active ?? reg.waiting ?? reg.installing)?.scriptURL.includes(
          "ngsw-worker.js",
        ),
      );
      if (ngswRegistrations.length === 0) {
        return;
      }
      await Promise.all(ngswRegistrations.map((reg) => reg.unregister()));

      if (typeof caches !== "undefined") {
        const cacheKeys = await caches.keys();
        const ngswCaches = cacheKeys.filter((key) => key.startsWith("ngsw:"));
        await Promise.all(ngswCaches.map((key) => caches.delete(key)));
      }
      this.document.location.reload();
    } catch {
      // Ignore cleanup errors in restricted browser contexts.
    }
  }

  private initServiceWorkerUpdates(): void {
    if (!this.swUpdate?.isEnabled) {
      return;
    }

    this.swUpdate.versionUpdates
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((event) => {
        if (event.type === "VERSION_READY") {
          this.updateAvailable.set(true);
        }
      });

    this.swUpdate.unrecoverable
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        this.document.location.reload();
      });

    const onVisibilityChange = () => {
      if (this.document.visibilityState === "visible") {
        void this.swUpdate?.checkForUpdate();
      }
    };
    this.document.addEventListener("visibilitychange", onVisibilityChange);
    this.destroyRef.onDestroy(() => {
      this.document.removeEventListener("visibilitychange", onVisibilityChange);
    });

    void this.swUpdate.checkForUpdate();
  }
}

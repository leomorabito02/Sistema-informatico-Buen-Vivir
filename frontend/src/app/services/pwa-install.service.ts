import {
  Injectable,
  computed,
  DestroyRef,
  inject,
  signal,
} from "@angular/core";

export interface BeforeInstallPromptEvent extends Event {
  readonly platforms: string[];
  readonly userChoice: Promise<{
    outcome: "accepted" | "dismissed";
    platform: string;
  }>;
  prompt(): Promise<void>;
}

export type InstallPromptResult =
  "accepted" | "dismissed" | "ios-guide" | "unavailable";

interface NavigatorStandalone extends Navigator {
  standalone?: boolean;
}

@Injectable({
  providedIn: "root",
})
export class PwaInstallService {
  private readonly destroyRef = inject(DestroyRef);
  private deferredPrompt: BeforeInstallPromptEvent | null = null;

  readonly canPromptInstall = signal(false);
  readonly isIosSafari = signal(false);
  readonly isStandalone = signal(false);
  readonly iosGuideVisible = signal(false);

  readonly canShowInstallAction = computed(
    () =>
      !this.isStandalone() && (this.canPromptInstall() || this.isIosSafari()),
  );

  constructor() {
    if (typeof window === "undefined") {
      return;
    }

    this.isStandalone.set(this.detectStandalone());
    this.isIosSafari.set(this.detectIosSafari());

    const onBeforeInstallPrompt = (event: Event) => {
      event.preventDefault();
      this.deferredPrompt = event as BeforeInstallPromptEvent;
      this.canPromptInstall.set(true);
    };

    const onAppInstalled = () => {
      this.deferredPrompt = null;
      this.canPromptInstall.set(false);
      this.isStandalone.set(true);
      this.iosGuideVisible.set(false);
    };

    window.addEventListener("beforeinstallprompt", onBeforeInstallPrompt);
    window.addEventListener("appinstalled", onAppInstalled);

    const mediaQuery =
      typeof window.matchMedia === "function"
        ? window.matchMedia("(display-mode: standalone)")
        : null;
    const onDisplayModeChange = (event: MediaQueryListEvent) => {
      this.isStandalone.set(event.matches || this.detectStandalone());
    };
    mediaQuery?.addEventListener?.("change", onDisplayModeChange);

    this.destroyRef.onDestroy(() => {
      window.removeEventListener("beforeinstallprompt", onBeforeInstallPrompt);
      window.removeEventListener("appinstalled", onAppInstalled);
      mediaQuery?.removeEventListener?.("change", onDisplayModeChange);
    });
  }

  /**
   * Triggers the native install prompt when available, or opens the iOS Safari
   * manual installation guide on iOS devices.
   */
  async promptInstall(): Promise<InstallPromptResult> {
    if (this.isStandalone()) {
      return "unavailable";
    }

    if (this.deferredPrompt) {
      const promptEvent = this.deferredPrompt;
      this.deferredPrompt = null;
      this.canPromptInstall.set(false);
      try {
        await promptEvent.prompt();
        const choice = await promptEvent.userChoice;
        if (choice.outcome === "accepted") {
          this.isStandalone.set(true);
        }
        return choice.outcome;
      } catch {
        return "unavailable";
      }
    }

    if (this.isIosSafari()) {
      this.iosGuideVisible.set(true);
      return "ios-guide";
    }

    return "unavailable";
  }

  closeIosGuide(): void {
    this.iosGuideVisible.set(false);
  }

  private detectStandalone(): boolean {
    if (typeof window === "undefined") {
      return false;
    }
    const standaloneMedia =
      typeof window.matchMedia === "function" &&
      window.matchMedia("(display-mode: standalone)").matches;
    const iosStandalone =
      typeof navigator !== "undefined" &&
      (navigator as NavigatorStandalone).standalone === true;
    return standaloneMedia || iosStandalone;
  }

  private detectIosSafari(): boolean {
    if (typeof navigator === "undefined") {
      return false;
    }
    const ua = navigator.userAgent || "";
    const isIosDevice =
      /iPad|iPhone|iPod/.test(ua) ||
      (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
    const isOtherIosBrowser = /CriOS|FxiOS|EdgiOS|OPiOS/.test(ua);
    const isSafari = /Safari/.test(ua) && !isOtherIosBrowser;
    return isIosDevice && isSafari;
  }
}

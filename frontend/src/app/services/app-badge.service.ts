import { Injectable } from "@angular/core";

interface NavigatorBadgeApi {
  setAppBadge?: (contents?: number) => Promise<void>;
  clearAppBadge?: () => Promise<void>;
}

@Injectable({
  providedIn: "root",
})
export class AppBadgeService {
  /**
   * Synchronizes the OS home-screen app badge with the current unread count
   * when the Badging API is available.
   */
  async setCount(count: number): Promise<void> {
    if (typeof navigator === "undefined") {
      return;
    }
    const nav = navigator as unknown as NavigatorBadgeApi;
    try {
      if (count > 0 && typeof nav.setAppBadge === "function") {
        await nav.setAppBadge(Math.floor(count));
      } else if (typeof nav.clearAppBadge === "function") {
        await nav.clearAppBadge();
      }
    } catch {
      // Ignore badge failures on unsupported platforms or restricted contexts.
    }
  }

  async clear(): Promise<void> {
    await this.setCount(0);
  }
}

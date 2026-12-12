import { Injectable, inject } from "@angular/core";
import { AlertService } from "./alert.service";

export interface SharePayload {
  title: string;
  text?: string;
  url: string;
}

export type ShareOutcome = "shared" | "copied" | "cancelled" | "failed";

@Injectable({
  providedIn: "root",
})
export class WebShareService {
  private readonly alertService = inject(AlertService, { optional: true });

  /**
   * Shares a link using the native Web Share API when supported, falling back
   * to copying the URL to the clipboard with user feedback.
   */
  async share(
    payload: SharePayload,
    options: { copiedMessage?: string; notify?: boolean } = {},
  ): Promise<ShareOutcome> {
    const notify = options.notify ?? true;
    const copiedMessage =
      options.copiedMessage ?? "Enlace copiado. Ya podés compartirlo.";
    const safeUrl = this.normalizeHttpUrl(payload.url);
    if (!safeUrl) {
      return "failed";
    }

    if (
      typeof navigator !== "undefined" &&
      typeof navigator.share === "function"
    ) {
      try {
        await navigator.share({
          title: payload.title,
          text: payload.text,
          url: safeUrl,
        });
        return "shared";
      } catch (err) {
        if ((err as { name?: string } | null)?.name === "AbortError") {
          return "cancelled";
        }
      }
    }

    if (
      typeof navigator !== "undefined" &&
      typeof navigator.clipboard?.writeText === "function"
    ) {
      try {
        await navigator.clipboard.writeText(safeUrl);
        if (notify) {
          this.alertService?.showSuccess("Enlace copiado", copiedMessage);
        }
        return "copied";
      } catch {
        // Fall through to failure notification.
      }
    }

    if (notify) {
      this.alertService?.showError(
        "No se pudo compartir",
        "No fue posible compartir ni copiar el enlace. Intentá de nuevo.",
      );
    }
    return "failed";
  }

  private normalizeHttpUrl(rawUrl: string): string | null {
    const trimmed = rawUrl.trim();
    if (!trimmed) {
      return null;
    }
    try {
      const origin =
        typeof window !== "undefined"
          ? window.location.origin
          : "https://ceibuenvivir.org";
      const parsed = new URL(trimmed, origin);
      if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
        return null;
      }
      return parsed.toString();
    } catch {
      return null;
    }
  }
}

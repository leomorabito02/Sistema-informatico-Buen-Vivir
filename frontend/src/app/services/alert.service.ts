import { inject, Injectable, signal } from "@angular/core";
import { MessageService } from "primeng/api";
import { InAppNotificationService } from "./in-app-notification.service";
import { resolveHttpErrorMessage } from "../shared/utils/error-messages.util";

export interface GlobalDialogConfig {
  visible: boolean;
  title: string;
  message: string;
  severity: "warn" | "error" | "info";
  confirmLabel: string;
  cancelLabel?: string;
  onConfirm?: () => void;
  onCancel?: () => void;
}

const DEFAULT_DIALOG_CONFIG: GlobalDialogConfig = {
  visible: false,
  title: "",
  message: "",
  severity: "info",
  confirmLabel: "Entendido",
};

@Injectable({
  providedIn: "root",
})
export class AlertService {
  private readonly messageService = inject(MessageService);
  private readonly inAppNotifications = inject(InAppNotificationService, {
    optional: true,
  });

  readonly dialogConfig = signal<GlobalDialogConfig>({
    ...DEFAULT_DIALOG_CONFIG,
  });

  showSuccess(summary: string, detail?: string): void {
    this.messageService.add({
      severity: "success",
      summary,
      detail: detail || "",
      life: 4000,
    });
  }

  /**
   * Displays a non-blocking error clearly in Spanish via the top slide-down banner.
   */
  showError(summary: string, detail?: string): void {
    const normalized = detail
      ? resolveHttpErrorMessage(detail, summary)
      : resolveHttpErrorMessage(summary);
    if (this.inAppNotifications) {
      this.inAppNotifications.pushError(normalized.title, normalized.message);
      return;
    }
    this.messageService.add({
      severity: "error",
      summary: normalized.title,
      detail: normalized.message,
      life: 5000,
    });
  }

  /**
   * Displays a non-blocking warning clearly in Spanish via the top slide-down banner.
   */
  showWarn(summary: string, detail?: string): void {
    if (this.inAppNotifications) {
      this.inAppNotifications.pushWarning(summary, detail || "");
      return;
    }
    this.messageService.add({
      severity: "warn",
      summary,
      detail: detail || "",
      life: 4500,
    });
  }

  showInfo(summary: string, detail?: string): void {
    this.messageService.add({
      severity: "info",
      summary,
      detail: detail || "",
      life: 4000,
    });
  }

  showOfflineToast(): void {
    const title = "Sin conexión con el servidor";
    const message =
      "No se puede establecer comunicación con el servidor. Verificá tu conexión a internet e intentá nuevamente.";
    if (this.inAppNotifications) {
      this.inAppNotifications.pushError(title, message, {
        dedupeKey: "err:offline-server",
        durationMs: 0,
      });
      return;
    }
    this.messageService.add({
      severity: "error",
      summary: title,
      detail: message,
      sticky: true,
    });
  }

  showRateLimitDialog(): void {
    this.dialogConfig.set({
      visible: true,
      title: "Límite de solicitudes superado",
      message:
        "Realizaste demasiadas solicitudes en un corto periodo de tiempo. Aguardá unos instantes antes de volver a intentar.",
      severity: "warn",
      confirmLabel: "Entendido",
    });
  }

  showForbiddenDialog(message?: string): void {
    const resolved = message
      ? resolveHttpErrorMessage(message, "Acceso denegado")
      : {
          title: "Acceso denegado",
          message:
            "No contás con los permisos necesarios para realizar esta acción en el sistema.",
        };
    this.dialogConfig.set({
      visible: true,
      title: resolved.title,
      message: resolved.message,
      severity: "error",
      confirmLabel: "Entendido",
    });
  }

  showServerErrorDialog(message?: string, onRetry?: () => void): void {
    const resolved = message
      ? resolveHttpErrorMessage(message, "Error inesperado del servidor")
      : {
          title: "Error inesperado del servidor",
          message:
            "Ocurrió un problema temporal al procesar tu solicitud. Intentá nuevamente en unos instantes.",
        };
    this.dialogConfig.set({
      visible: true,
      title: resolved.title,
      message: resolved.message,
      severity: "error",
      confirmLabel: onRetry ? "Reintentar" : "Cerrar",
      cancelLabel: onRetry ? "Cancelar" : undefined,
      onConfirm: onRetry,
    });
  }

  closeDialog(): void {
    const current = this.dialogConfig();
    this.dialogConfig.set({ ...current, visible: false });
  }

  confirmDialog(): void {
    const current = this.dialogConfig();
    if (current.onConfirm) {
      current.onConfirm();
    }
    this.closeDialog();
  }

  cancelDialog(): void {
    const current = this.dialogConfig();
    if (current.onCancel) {
      current.onCancel();
    }
    this.closeDialog();
  }
}

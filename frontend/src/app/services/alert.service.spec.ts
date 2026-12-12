import { TestBed } from "@angular/core/testing";
import { AlertService } from "./alert.service";
import { MessageService } from "primeng/api";
import { InAppNotificationService } from "./in-app-notification.service";

describe("AlertService", () => {
  let service: AlertService;
  let messageServiceSpy: jasmine.SpyObj<MessageService>;
  let inAppSpy: jasmine.SpyObj<InAppNotificationService>;

  beforeEach(() => {
    messageServiceSpy = jasmine.createSpyObj("MessageService", ["add"]);
    inAppSpy = jasmine.createSpyObj("InAppNotificationService", [
      "pushError",
      "pushWarning",
    ]);

    TestBed.configureTestingModule({
      providers: [
        AlertService,
        { provide: MessageService, useValue: messageServiceSpy },
        { provide: InAppNotificationService, useValue: inAppSpy },
      ],
    });

    service = TestBed.inject(AlertService);
  });

  it("should be created", () => {
    expect(service).toBeTruthy();
  });

  it("should dispatch success toast via MessageService", () => {
    // Arrange & Act
    service.showSuccess("Operación exitosa", "Los datos fueron guardados");

    // Assert
    expect(messageServiceSpy.add).toHaveBeenCalledWith(
      jasmine.objectContaining({
        severity: "success",
        summary: "Operación exitosa",
        detail: "Los datos fueron guardados",
      }),
    );
  });

  it("should dispatch error via InAppNotificationService in Spanish", () => {
    // Arrange & Act
    service.showError("Error al guardar", "Intenta de nuevo");

    // Assert
    expect(inAppSpy.pushError).toHaveBeenCalledWith(
      "Error al guardar",
      "Intenta de nuevo",
    );
  });

  it("should translate English errors before showing them in-app", () => {
    // Arrange & Act
    service.showError("Error", "notification not found");

    // Assert
    expect(inAppSpy.pushError).toHaveBeenCalledWith(
      "Error",
      jasmine.stringMatching(/no existe/),
    );
  });

  it("should dispatch offline error via InAppNotificationService without auto-close", () => {
    // Arrange & Act
    service.showOfflineToast();

    // Assert
    expect(inAppSpy.pushError).toHaveBeenCalledWith(
      "Sin conexión con el servidor",
      jasmine.stringMatching(/conexión a internet/),
      jasmine.objectContaining({ durationMs: 0 }),
    );
  });

  it("should open rate limit dialog with severity warn", () => {
    // Arrange & Act
    service.showRateLimitDialog();
    const config = service.dialogConfig();

    // Assert
    expect(config.visible).toBeTrue();
    expect(config.severity).toBe("warn");
    expect(config.title).toContain("Límite de solicitudes");
  });

  it("should open forbidden dialog with severity error", () => {
    // Arrange & Act
    service.showForbiddenDialog("Acceso no autorizado");
    const config = service.dialogConfig();

    // Assert
    expect(config.visible).toBeTrue();
    expect(config.severity).toBe("error");
    expect(config.message).toBe("Acceso no autorizado");
  });

  it("should open server error dialog and trigger onConfirm on confirmDialog", () => {
    // Arrange
    const onRetrySpy = jasmine.createSpy("onRetry");
    service.showServerErrorDialog("Fallo del servidor", onRetrySpy);
    const config = service.dialogConfig();
    expect(config.visible).toBeTrue();
    expect(config.confirmLabel).toBe("Reintentar");

    // Act
    service.confirmDialog();

    // Assert
    expect(onRetrySpy).toHaveBeenCalled();
    expect(service.dialogConfig().visible).toBeFalse();
  });

  it("should close dialog on cancelDialog", () => {
    // Arrange
    const onCancelSpy = jasmine.createSpy("onCancel");
    service.dialogConfig.set({
      visible: true,
      title: "Test",
      message: "Test",
      severity: "info",
      confirmLabel: "OK",
      onCancel: onCancelSpy,
    });

    // Act
    service.cancelDialog();

    // Assert
    expect(onCancelSpy).toHaveBeenCalled();
    expect(service.dialogConfig().visible).toBeFalse();
  });
});

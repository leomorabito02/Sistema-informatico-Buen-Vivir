import { TestBed, fakeAsync, tick } from "@angular/core/testing";
import {
  InAppNotificationService,
  sanitizeInternalActionUrl,
} from "./in-app-notification.service";

describe("InAppNotificationService", () => {
  let service: InAppNotificationService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [InAppNotificationService],
    });
    service = TestBed.inject(InAppNotificationService);
  });

  afterEach(() => {
    service.clearAll();
  });

  it("should enqueue notifications with latest first and auto-dismiss", fakeAsync(() => {
    // Arrange & Act
    const id = service.push({
      title: "Nuevo curso",
      message: "Te inscribimos correctamente.",
      variant: "education",
      durationMs: 3000,
    });

    // Assert
    expect(id).toBeTruthy();
    expect(service.notifications()).toHaveSize(1);
    expect(service.notifications()[0].title).toBe("Nuevo curso");

    tick(3000);
    expect(service.notifications()).toHaveSize(0);
  }));

  it("should deduplicate notifications with the same dedupeKey within TTL", () => {
    // Arrange
    const first = service.push({
      dedupeKey: "ntf-42",
      title: "Aviso",
      message: "Mensaje 1",
      durationMs: 0,
    });

    // Act
    const duplicate = service.push({
      dedupeKey: "ntf-42",
      title: "Aviso",
      message: "Mensaje 1",
      durationMs: 0,
    });

    // Assert
    expect(first).toBeTruthy();
    expect(duplicate).toBeNull();
    expect(service.notifications()).toHaveSize(1);
  });

  it("should pause and resume auto-dismiss timer", fakeAsync(() => {
    // Arrange
    const id = service.push({
      title: "Alerta",
      message: "Revisá tu calendario.",
      durationMs: 2000,
    })!;

    // Act
    tick(1000);
    service.pause(id);
    tick(5000);

    // Assert: still present while paused
    expect(service.notifications()).toHaveSize(1);
    expect(service.notifications()[0].paused).toBeTrue();

    service.resume(id);
    tick(1500);
    expect(service.notifications()).toHaveSize(0);
  }));

  it("should sanitize external or malicious action URLs", () => {
    // Arrange & Act & Assert
    expect(sanitizeInternalActionUrl("/dashboard/cursos/1")).toBe(
      "/dashboard/cursos/1",
    );
    expect(
      sanitizeInternalActionUrl("https://evil.example/phish"),
    ).toBeUndefined();
    expect(sanitizeInternalActionUrl("//evil.example/phish")).toBeUndefined();
    expect(sanitizeInternalActionUrl("javascript:alert(1)")).toBeUndefined();
  });

  it("should push clear Spanish errors with error variant", () => {
    // Arrange & Act
    const id = service.pushError(
      "Sin conexión",
      "Verificá tu conexión a internet.",
      { durationMs: 0 },
    );

    // Assert
    expect(id).toBeTruthy();
    const item = service.notifications()[0];
    expect(item.variant).toBe("error");
    expect(item.source).toBe("error");
  });

  it("should clear all active notifications and reset deduplication on clearAll", () => {
    // Arrange
    service.push({
      dedupeKey: "ntf-1",
      title: "Uno",
      message: "Mensaje",
      durationMs: 0,
    });

    // Act
    service.clearAll();
    const readded = service.push({
      dedupeKey: "ntf-1",
      title: "Uno",
      message: "Mensaje",
      durationMs: 0,
    });

    // Assert
    expect(readded).toBeTruthy();
    expect(service.notifications()).toHaveSize(1);
  });
});

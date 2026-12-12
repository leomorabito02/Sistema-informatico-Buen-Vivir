import { TestBed } from "@angular/core/testing";
import {
  BeforeInstallPromptEvent,
  PwaInstallService,
} from "./pwa-install.service";

describe("PwaInstallService", () => {
  let service: PwaInstallService;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(PwaInstallService);
  });

  it("should capture beforeinstallprompt and resolve accepted outcome", async () => {
    // Arrange
    const promptSpy = jasmine.createSpy("prompt").and.resolveTo();
    const event = new Event("beforeinstallprompt", {
      cancelable: true,
    }) as BeforeInstallPromptEvent;
    Object.defineProperty(event, "prompt", { value: promptSpy });
    Object.defineProperty(event, "userChoice", {
      value: Promise.resolve({ outcome: "accepted", platform: "web" }),
    });

    // Act
    window.dispatchEvent(event);
    const canPromptBefore = service.canPromptInstall();
    const outcome = await service.promptInstall();

    // Assert
    expect(event.defaultPrevented).toBeTrue();
    expect(canPromptBefore).toBeTrue();
    expect(promptSpy).toHaveBeenCalled();
    expect(outcome).toBe("accepted");
    expect(service.isStandalone()).toBeTrue();
    expect(service.canShowInstallAction()).toBeFalse();
  });

  it("should open iOS guide when iOS Safari is active without beforeinstallprompt", async () => {
    // Arrange
    service.isStandalone.set(false);
    service.canPromptInstall.set(false);
    service.isIosSafari.set(true);

    // Act
    const outcome = await service.promptInstall();

    // Assert
    expect(outcome).toBe("ios-guide");
    expect(service.iosGuideVisible()).toBeTrue();

    // Act
    service.closeIosGuide();

    // Assert
    expect(service.iosGuideVisible()).toBeFalse();
  });
});

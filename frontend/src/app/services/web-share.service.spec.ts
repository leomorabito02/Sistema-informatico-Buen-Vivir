import { TestBed } from "@angular/core/testing";
import { WebShareService } from "./web-share.service";
import { AlertService } from "./alert.service";

describe("WebShareService", () => {
  let service: WebShareService;
  let alertSpy: jasmine.SpyObj<AlertService>;

  beforeEach(() => {
    alertSpy = jasmine.createSpyObj("AlertService", [
      "showSuccess",
      "showError",
    ]);
    TestBed.configureTestingModule({
      providers: [{ provide: AlertService, useValue: alertSpy }],
    });
    service = TestBed.inject(WebShareService);
  });

  it("should reject non-http protocols for security", async () => {
    // Arrange
    const payload = { title: "Test", url: "javascript:alert(1)" };

    // Act
    const result = await service.share(payload);

    // Assert
    expect(result).toBe("failed");
  });

  it("should fall back to clipboard when navigator.share is unavailable", async () => {
    // Arrange
    const writeTextSpy = jasmine.createSpy("writeText").and.resolveTo();
    const originalShare = Object.getOwnPropertyDescriptor(navigator, "share");
    const originalClipboard = Object.getOwnPropertyDescriptor(
      navigator,
      "clipboard",
    );
    Object.defineProperty(navigator, "share", {
      value: undefined,
      configurable: true,
    });
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: writeTextSpy },
      configurable: true,
    });

    try {
      // Act
      const result = await service.share({
        title: "CV Buen Vivir",
        url: "https://ceibuenvivir.org/cv-public/123",
      });

      // Assert
      expect(result).toBe("copied");
      expect(writeTextSpy).toHaveBeenCalledWith(
        "https://ceibuenvivir.org/cv-public/123",
      );
      expect(alertSpy.showSuccess).toHaveBeenCalled();
    } finally {
      if (originalShare) {
        Object.defineProperty(navigator, "share", originalShare);
      } else {
        delete (navigator as { share?: unknown }).share;
      }
      if (originalClipboard) {
        Object.defineProperty(navigator, "clipboard", originalClipboard);
      } else {
        delete (navigator as { clipboard?: unknown }).clipboard;
      }
    }
  });
});

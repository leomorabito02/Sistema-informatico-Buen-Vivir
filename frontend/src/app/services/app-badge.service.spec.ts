import { TestBed } from "@angular/core/testing";
import { AppBadgeService } from "./app-badge.service";

describe("AppBadgeService", () => {
  let service: AppBadgeService;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(AppBadgeService);
  });

  it("should call setAppBadge for positive count and clearAppBadge for zero", async () => {
    // Arrange
    const setSpy = jasmine.createSpy("setAppBadge").and.resolveTo();
    const clearSpy = jasmine.createSpy("clearAppBadge").and.resolveTo();
    const nav = navigator as unknown as {
      setAppBadge?: (count?: number) => Promise<void>;
      clearAppBadge?: () => Promise<void>;
    };
    const originalSet = nav.setAppBadge;
    const originalClear = nav.clearAppBadge;
    nav.setAppBadge = setSpy;
    nav.clearAppBadge = clearSpy;

    try {
      // Act
      await service.setCount(4);
      await service.clear();

      // Assert
      expect(setSpy).toHaveBeenCalledWith(4);
      expect(clearSpy).toHaveBeenCalled();
    } finally {
      nav.setAppBadge = originalSet;
      nav.clearAppBadge = originalClear;
    }
  });
});

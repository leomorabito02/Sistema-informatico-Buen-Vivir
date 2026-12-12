import { TestBed, fakeAsync, tick } from "@angular/core/testing";
import { NetworkStatusService } from "./network-status.service";

describe("NetworkStatusService", () => {
  let service: NetworkStatusService;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(NetworkStatusService);
  });

  it("should react to offline and online window events", fakeAsync(() => {
    // Arrange
    expect(service.justReconnected()).toBeFalse();

    // Act
    window.dispatchEvent(new Event("offline"));

    // Assert
    expect(service.isOnline()).toBeFalse();
    expect(service.justReconnected()).toBeFalse();

    // Act
    window.dispatchEvent(new Event("online"));

    // Assert
    expect(service.isOnline()).toBeTrue();
    expect(service.justReconnected()).toBeTrue();

    tick(3500);
    expect(service.justReconnected()).toBeFalse();
  }));
});

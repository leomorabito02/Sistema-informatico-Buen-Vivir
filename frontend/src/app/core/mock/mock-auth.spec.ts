import { TestBed } from "@angular/core/testing";
import {
  HttpClient,
  provideHttpClient,
  withInterceptors,
} from "@angular/common/http";
import {
  HttpTestingController,
  provideHttpClientTesting,
} from "@angular/common/http/testing";
import { isMockAuthEnabled } from "./mock-auth.state";
import { mockHttpInterceptor } from "./mock-http.interceptor";

describe("Mock Auth safeguards", () => {
  it("enables mock auth only for localhost with mock flag and dev mode", () => {
    // Arrange & Act & Assert
    expect(isMockAuthEnabled("localhost", true, true)).toBeTrue();
    expect(isMockAuthEnabled("127.0.0.1", true, true)).toBeTrue();
    expect(isMockAuthEnabled("[::1]", true, true)).toBeTrue();
    expect(isMockAuthEnabled("staging.buenvivir.org", true, true)).toBeFalse();
    expect(isMockAuthEnabled("buenvivir.org", true, true)).toBeFalse();
    expect(isMockAuthEnabled("localhost", false, true)).toBeFalse();
    expect(isMockAuthEnabled("localhost", true, false)).toBeFalse();
    expect(isMockAuthEnabled(undefined, true, true)).toBeFalse();
  });

  it("passes HTTP requests through when mock auth is disabled", () => {
    // Arrange
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([mockHttpInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const http = TestBed.inject(HttpClient);
    const httpMock = TestBed.inject(HttpTestingController);
    let responded = false;

    // Act
    http.get("/api/v1/auth/me").subscribe(() => {
      responded = true;
    });

    // Assert
    const req = httpMock.expectOne("/api/v1/auth/me");
    req.flush({ ok: true });
    expect(responded).toBeTrue();
    httpMock.verify();
  });
});

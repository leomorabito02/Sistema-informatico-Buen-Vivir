import { TestBed } from "@angular/core/testing";
import {
  HttpTestingController,
  provideHttpClientTesting,
} from "@angular/common/http/testing";
import { provideHttpClient } from "@angular/common/http";
import { ImpactService } from "./impact.service";
import {
  SKIP_500_REDIRECT_CONTEXT,
  SKIP_GLOBAL_ERROR_CONTEXT,
} from "../core/interceptors/error.interceptor";
import { environment } from "../../environments/environment";

describe("ImpactService", () => {
  let service: ImpactService;
  let httpMock: HttpTestingController;
  const originalWorkerUrl = environment.workerImpactUrl;

  beforeEach(() => {
    environment.workerImpactUrl =
      "https://buen-vivir-impact-staging.leonardomorabito02.workers.dev/api/impact";
    TestBed.configureTestingModule({
      providers: [
        ImpactService,
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    service = TestBed.inject(ImpactService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
    environment.workerImpactUrl = originalWorkerUrl;
  });

  it("should request impact metrics without custom CORS-preflight headers and set skip contexts", () => {
    // Arrange
    const expected = { activeParticipants: 42, volunteers: 10, courses: 6 };
    let actual: unknown;

    // Act
    service.getImpactMetrics().subscribe((metrics) => {
      actual = metrics;
    });

    const req = httpMock.expectOne(environment.workerImpactUrl);

    // Assert
    expect(req.request.method).toBe("GET");
    expect(req.request.headers.keys()).toHaveSize(0);
    expect(req.request.context.get(SKIP_GLOBAL_ERROR_CONTEXT)).toBeTrue();
    expect(req.request.context.get(SKIP_500_REDIRECT_CONTEXT)).toBeTrue();

    req.flush(expected);
    expect(actual).toEqual(expected);
  });

  it("should fall back to default metrics when the worker fails", () => {
    // Arrange
    spyOn(console, "warn");
    let actual: unknown;

    // Act
    service.getImpactMetrics().subscribe((metrics) => {
      actual = metrics;
    });

    const req = httpMock.expectOne(environment.workerImpactUrl);
    req.error(new ProgressEvent("error"), { status: 0 });

    // Assert
    expect(actual).toEqual({
      activeParticipants: 0,
      volunteers: 0,
      courses: "Pendiente",
    });
  });
});

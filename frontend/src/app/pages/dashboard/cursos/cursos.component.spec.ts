import {
  ComponentFixture,
  TestBed,
  fakeAsync,
  tick,
} from "@angular/core/testing";
import { CursosComponent } from "./cursos.component";
import { EducationService } from "../../../services/education.service";
import { of, throwError } from "rxjs";
import { provideHttpClient } from "@angular/common/http";
import { provideHttpClientTesting } from "@angular/common/http/testing";
import { Router, provideRouter } from "@angular/router";
import { AuthService } from "../../../services/auth.service";
import { BrowserAnimationsModule } from "@angular/platform-browser/animations";
import { Auth } from "@angular/fire/auth";

describe("CursosComponent", () => {
  let component: CursosComponent;
  let fixture: ComponentFixture<CursosComponent>;
  let educationServiceSpy: jasmine.SpyObj<EducationService>;
  let authServiceSpy: jasmine.SpyObj<AuthService>;

  const me = (role_id: string, user_id = "u1"): any => ({
    role_id,
    user: { user_id, role_id },
  });

  beforeEach(async () => {
    educationServiceSpy = jasmine.createSpyObj("EducationService", [
      "listCourses",
      "listDraftCourses",
      "listMyEnrolledCourses",
      "listTrainingAreas",
    ]);
    educationServiceSpy.listCourses.and.returnValue(of([]));
    educationServiceSpy.listDraftCourses.and.returnValue(of([]));
    educationServiceSpy.listMyEnrolledCourses.and.returnValue(of([]));
    educationServiceSpy.listTrainingAreas.and.returnValue(of([]));
    authServiceSpy = jasmine.createSpyObj("AuthService", ["isAuthenticated"]);
    authServiceSpy.isAuthenticated.and.returnValue(of(me("role_company")));

    await TestBed.configureTestingModule({
      imports: [CursosComponent, BrowserAnimationsModule],
      providers: [
        { provide: EducationService, useValue: educationServiceSpy },
        { provide: AuthService, useValue: authServiceSpy },
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([]),
        { provide: Auth, useValue: {} },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(CursosComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("should create", () => {
    expect(component).toBeTruthy();
  });

  it("should load courses on init", () => {
    const mockCourses: any[] = [
      {
        id: "1",
        title: "Course 1",
        description: { content: [{ content: [{ text: "desc 1" }] }] },
        mode: "Virtual",
        trainingArea: { name: "Area 1" },
      },
    ];
    educationServiceSpy.listCourses.and.returnValue(of(mockCourses));

    component.ngOnInit();

    expect(educationServiceSpy.listCourses).toHaveBeenCalled();
    expect(component.cursos).toHaveSize(1);
    expect(component.cursos[0].title).toBe("Course 1");
    expect(component.cursos[0].area).toBe("Area 1");
    expect(component.cursos[0].mode).toBe("Virtual");
    expect(component.loading).toBeFalse();
  });

  it("muestra la portada solo en los cursos que la tienen", () => {
    const base: any = { mode: "Virtual", description: null };
    educationServiceSpy.listCourses.and.returnValue(
      of([
        { ...base, id: "1", title: "A", coverImage: { url: "data:," } },
        { ...base, id: "2", title: "B" },
      ]),
    );
    component.ngOnInit();
    fixture.detectChanges();
    const cards = fixture.nativeElement.querySelectorAll("p-card");
    expect(cards[0].querySelector("img.course-cover")).not.toBeNull();
    expect(cards[1].querySelector("img")).toBeNull();
    const header = cards[1].querySelector(".p-card-header");
    expect(header?.offsetHeight ?? 0).toBe(0);
  });

  it("should handle error when loading courses", () => {
    educationServiceSpy.listCourses.and.returnValue(
      throwError(() => new Error("Load error")),
    );

    component.ngOnInit();

    expect(component.error).toBe("Load error");
    expect(component.loading).toBeFalse();
  });

  it("busca en el backend esperando a que se deje de escribir", fakeAsync(() => {
    educationServiceSpy.listCourses.calls.reset();
    educationServiceSpy.listCourses.and.returnValue(
      of([{ id: "1", title: "Angular Basics", mode: "Virtual" } as any]),
    );

    for (const t of ["an", "ang", " angular "]) {
      component.searchTerm = t;
      component.filterCursos();
    }
    tick(300);

    expect(educationServiceSpy.listCourses).toHaveBeenCalledOnceWith(
      "angular",
      "",
    );
    expect(component.filteredCursos).toHaveSize(1);
    expect(component.filteredCursos[0].title).toBe("Angular Basics");
  }));

  it("combina el buscador con el área formativa (HU-28)", fakeAsync(() => {
    educationServiceSpy.listCourses.calls.reset();
    component.searchTerm = "huerta";
    component.selectedArea = "a1";
    component.filterCursos();
    tick(300);
    expect(educationServiceSpy.listCourses).toHaveBeenCalledOnceWith(
      "huerta",
      "a1",
    );
  }));

  it("arma las opciones de área con 'Todas' primero", () => {
    educationServiceSpy.listTrainingAreas.and.returnValue(
      of([
        { id: "a2", name: "Oficios" },
        { id: "a1", name: "Huerta" },
      ] as any),
    );
    component.ngOnInit();
    expect(component.areaOptions.map((o) => o.value)).toEqual(["", "a1", "a2"]);
  });

  it("el participante busca entre sus cursos", fakeAsync(() => {
    component.esParticipante = true;
    component.searchTerm = "huerta";
    component.filterCursos();
    tick(300);
    expect(educationServiceSpy.listMyEnrolledCourses).toHaveBeenCalledWith(
      "huerta",
      "",
    );
  }));

  it("sin resultados lo dice con el texto buscado", fakeAsync(() => {
    educationServiceSpy.listCourses.and.returnValue(of([]));
    component.searchTerm = "carpintería";
    component.filterCursos();
    tick(300);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain(
      "No se encontraron cursos con «carpintería»",
    );
  }));

  it("should open the summary dialog for roles without the detail page", () => {
    const c: any = { id: "1", title: "Course 1", teacherId: "otro" };
    component.openDetail(c);
    expect(component.detail).toBe(c);
    expect(component.detailVisible).toBeTrue();
  });

  it("participant sees only enrolled courses and goes to the detail page", () => {
    authServiceSpy.isAuthenticated.and.returnValue(of(me("role_participant")));
    educationServiceSpy.listMyEnrolledCourses.and.returnValue(
      of([{ id: "c9", title: "Mi curso", mode: "Virtual" } as any]),
    );
    educationServiceSpy.listCourses.calls.reset();
    const navigate = spyOn(TestBed.inject(Router), "navigate").and.resolveTo(
      true,
    );

    component.ngOnInit();

    expect(component.esParticipante).toBeTrue();
    expect(educationServiceSpy.listCourses).not.toHaveBeenCalled();
    expect(component.cursos.map((c) => c.id)).toEqual(["c9"]);

    component.openDetail(component.cursos[0]);
    expect(navigate).toHaveBeenCalledWith(["/dashboard/cursos", "c9"]);
  });

  it("teacher goes to the detail page only for their own courses", () => {
    authServiceSpy.isAuthenticated.and.returnValue(
      of(me("role_teacher", "t1")),
    );
    const navigate = spyOn(TestBed.inject(Router), "navigate").and.resolveTo(
      true,
    );
    component.ngOnInit();

    component.openDetail({ id: "c1", teacherId: "t1" } as any);
    expect(navigate).toHaveBeenCalledWith(["/dashboard/cursos", "c1"]);

    component.openDetail({ id: "c2", teacherId: "t2" } as any);
    expect(navigate).toHaveBeenCalledTimes(1);
    expect(component.detailVisible).toBeTrue();
  });

  it("should return correct severity for mode", () => {
    expect(component.modeSeverity("Presencial")).toBe("success");
    expect(component.modeSeverity("Virtual")).toBe("info");
    expect(component.modeSeverity("Mixta")).toBe("warn");
    expect(component.modeSeverity("Unknown")).toBe("secondary");
  });

  it("separates available and finalized courses into tabs with live counts", () => {
    // Arrange
    const mockCourses: any[] = [
      { id: "c1", title: "Activo", mode: "Virtual", finalizado: false },
      { id: "c2", title: "Terminado", mode: "Presencial", finalizado: true },
    ];
    educationServiceSpy.listCourses.and.returnValue(of(mockCourses));

    // Act
    component.ngOnInit();
    fixture.detectChanges();

    // Assert: defaults to disponibles
    expect(component.disponiblesCount).toBe(1);
    expect(component.finalizadosCount).toBe(1);
    expect(component.filteredCursos.map((c) => c.id)).toEqual(["c1"]);

    // Act: switch to finalizados tab
    component.onStatusTabChange("finalizados");
    fixture.detectChanges();

    // Assert
    expect(component.filteredCursos.map((c) => c.id)).toEqual(["c2"]);
  });

  it("shows empty finalized message when there are no finalized courses", () => {
    // Arrange
    component.esParticipante = true;
    component.cursos = [];

    // Act
    component.onStatusTabChange("finalizados");
    fixture.detectChanges();

    // Assert
    expect(component.emptyMessage).toBe("Todavía no tenés cursos finalizados.");
  });

  it("loads unpublished courses into despublicados tab only for admins", () => {
    // Arrange
    authServiceSpy.isAuthenticated.and.returnValue(of(me("role_admin")));
    educationServiceSpy.listCourses.and.returnValue(
      of([
        { id: "c1", title: "Publicado", mode: "Virtual", finalizado: false },
      ] as any[]),
    );
    educationServiceSpy.listDraftCourses.and.returnValue(
      of([
        { id: "d1", title: "Borrador", mode: "Presencial", finalizado: false },
      ] as any[]),
    );

    // Act
    component.ngOnInit();
    fixture.detectChanges();

    // Assert
    expect(component.canViewDrafts).toBeTrue();
    expect(component.disponiblesCount).toBe(1);
    expect(component.despublicadosCount).toBe(1);
    component.onStatusTabChange("despublicados");
    expect(component.filteredCursos.map((c) => c.id)).toEqual(["d1"]);
  });
});

import { ComponentFixture, TestBed } from "@angular/core/testing";
import { Building2, Handshake, Sprout } from "lucide-angular";
import {
  RoleCarouselComponent,
  RoleCarouselItem,
} from "./role-carousel.component";

const SAMPLE_ROLES: RoleCarouselItem[] = [
  {
    label: "Participante",
    value: "participant",
    icon: Sprout,
    badge: "Requiere aprobación",
    summary: "Para quienes necesiten acompañamiento.",
    capabilities: ["Inscribirte a cursos"],
  },
  {
    label: "Voluntario",
    value: "volunteer",
    icon: Handshake,
    badge: "Requiere aprobación",
    summary: "Para quienes colaboran.",
    capabilities: ["Acompañar a participantes"],
  },
  {
    label: "Empresa",
    value: "company",
    icon: Building2,
    badge: "Requiere aprobación",
    summary: "Para organizaciones.",
    capabilities: ["Publicar búsquedas laborales"],
  },
];

describe("RoleCarouselComponent", () => {
  let component: RoleCarouselComponent;
  let fixture: ComponentFixture<RoleCarouselComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [RoleCarouselComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(RoleCarouselComponent);
    component = fixture.componentInstance;
    component.roles = SAMPLE_ROLES;
    component.selectedRole = "participant";
    fixture.detectChanges();
  });

  it("cycles slides and emits selected role on selectCurrentRole", () => {
    // Arrange
    const emitSpy = spyOn(component.selectedRoleChange, "emit");
    component.goToSlide(0);

    // Act
    component.nextSlide();
    component.selectCurrentRole();

    // Assert
    expect(component.activeSlide?.value).toBe("volunteer");
    expect(emitSpy).toHaveBeenCalledWith("volunteer");

    // Act
    component.prevSlide();

    // Assert
    expect(component.activeSlide?.value).toBe("participant");
  });

  it("navigates slides via pointer swipe/drag", () => {
    // Arrange
    const track = fixture.nativeElement.querySelector(
      ".role-carousel-track",
    ) as HTMLElement;
    expect(component.visibleSlides.map((r) => r.value)).toEqual([
      "company",
      "participant",
      "volunteer",
    ]);

    // Act - swipe left to next role
    track.dispatchEvent(
      new PointerEvent("pointerdown", {
        pointerId: 1,
        clientX: 200,
        clientY: 100,
      }),
    );
    track.dispatchEvent(
      new PointerEvent("pointermove", {
        pointerId: 1,
        clientX: 120,
        clientY: 100,
      }),
    );
    track.dispatchEvent(
      new PointerEvent("pointerup", {
        pointerId: 1,
        clientX: 120,
        clientY: 100,
      }),
    );

    // Assert
    expect(component.activeSlide?.value).toBe("volunteer");

    // Act - swipe right to previous role
    track.dispatchEvent(
      new PointerEvent("pointerdown", {
        pointerId: 2,
        clientX: 100,
        clientY: 100,
      }),
    );
    track.dispatchEvent(
      new PointerEvent("pointermove", {
        pointerId: 2,
        clientX: 180,
        clientY: 100,
      }),
    );
    track.dispatchEvent(
      new PointerEvent("pointerup", {
        pointerId: 2,
        clientX: 180,
        clientY: 100,
      }),
    );

    // Assert
    expect(component.activeSlide?.value).toBe("participant");
  });

  it("renders a single static slide without nav arrows when only one role is provided", () => {
    // Arrange
    component.roles = [SAMPLE_ROLES[0]];
    component.selectedRole = "participant";
    component.ngOnChanges({
      roles: {
        currentValue: component.roles,
        previousValue: SAMPLE_ROLES,
        firstChange: false,
        isFirstChange: () => false,
      },
    });
    fixture.detectChanges();

    // Act
    const navButtons = fixture.nativeElement.querySelectorAll(".role-nav-btn");
    const dots = fixture.nativeElement.querySelectorAll(".role-dot");

    // Assert
    expect(component.visibleSlides).toHaveSize(1);
    expect(component.trackTransform).toBe("translateX(0)");
    expect(navButtons).toHaveSize(0);
    expect(dots).toHaveSize(0);
  });

  it("preserves current slide when roles input receives a new reference with identical role values", () => {
    // Arrange
    component.nextSlide();
    expect(component.activeSlide?.value).toBe("volunteer");
    const clonedRoles = [...SAMPLE_ROLES];

    // Act
    component.roles = clonedRoles;
    component.ngOnChanges({
      roles: {
        currentValue: clonedRoles,
        previousValue: SAMPLE_ROLES,
        firstChange: false,
        isFirstChange: () => false,
      },
    });

    // Assert
    expect(component.activeSlide?.value).toBe("volunteer");
  });
});

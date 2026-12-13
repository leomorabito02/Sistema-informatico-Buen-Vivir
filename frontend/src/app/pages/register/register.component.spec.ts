import { ComponentFixture, TestBed } from "@angular/core/testing";
import {
  RegisterComponent,
  participantGmailValidator,
  companyCuitValidator,
} from "./register.component";
import { AuthService } from "../../services/auth.service";
import { ActivatedRoute } from "@angular/router";
import { of, throwError } from "rxjs";
import { FormControl, FormGroup, ReactiveFormsModule } from "@angular/forms";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";

describe("RegisterComponent", () => {
  let component: RegisterComponent;
  let fixture: ComponentFixture<RegisterComponent>;
  let authServiceSpy: jasmine.SpyObj<AuthService>;

  beforeEach(async () => {
    authServiceSpy = jasmine.createSpyObj("AuthService", ["registerWithEmail"]);

    await TestBed.configureTestingModule({
      imports: [RegisterComponent, ReactiveFormsModule, NoopAnimationsModule],
      providers: [
        { provide: AuthService, useValue: authServiceSpy },
        {
          provide: ActivatedRoute,
          useValue: { queryParams: of({ role: "teacher" }) },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(RegisterComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("should create", () => {
    expect(component).toBeTruthy();
  });

  it("should set role from query params on init", () => {
    expect(component.registerForm.controls["role"].value).toBe("teacher");
  });

  it("should compute needsApproval correctly", () => {
    component.registerForm.controls["role"].setValue("participant");
    expect(component.needsApproval).toBeFalse();

    component.registerForm.controls["role"].setValue("volunteer");
    expect(component.needsApproval).toBeTrue();
  });

  it("should toggle password visibility", () => {
    expect(component.showPassword).toBeFalse();
    component.togglePasswordVisibility();
    expect(component.showPassword).toBeTrue();

    expect(component.showConfirmPassword).toBeFalse();
    component.toggleConfirmPasswordVisibility();
    expect(component.showConfirmPassword).toBeTrue();
  });

  describe("Form Validation", () => {
    it("should validate required fields", () => {
      component.onSubmit();
      expect(component.registerForm.invalid).toBeTrue();
      expect(component.registerError).toContain(
        "completá todos los campos obligatorios",
      );
    });

    it("should validate email format", () => {
      component.registerForm.patchValue({
        firstName: "John",
        lastName: "Doe",
        phone: "123456",
        password: "Password1!",
        confirmPassword: "Password1!",
        terms: true,
      });
      component.registerForm.controls["email"].setValue("invalid");
      component.onSubmit();
      expect(component.registerError).toContain("correo electrónico válida");
    });

    it("should validate password complexity", () => {
      component.registerForm.patchValue({
        firstName: "John",
        lastName: "Doe",
        email: "test@test.com",
        phone: "123456",
        terms: true,
      });

      component.registerForm.controls["password"].setValue("short");
      component.onSubmit();
      expect(component.registerError).toContain("al menos 8 caracteres");

      component.registerForm.controls["password"].setValue("password!");
      component.onSubmit();
      expect(component.registerError).toContain("letra mayúscula");

      component.registerForm.controls["password"].setValue("PASSWORD!");
      component.onSubmit();
      expect(component.registerError).toContain("letra minúscula");

      component.registerForm.controls["password"].setValue("Password123");
      component.onSubmit();
      expect(component.registerError).toContain("carácter especial");
    });

    it("should validate password match", () => {
      component.registerForm.patchValue({
        firstName: "John",
        lastName: "Doe",
        email: "test@test.com",
        phone: "123456",
        terms: true,
        password: "Password1!",
        confirmPassword: "Password2!",
      });
      component.onSubmit();
      expect(component.registerError).toContain("no coinciden");
    });

    it("should validate terms acceptance", () => {
      component.registerForm.patchValue({
        firstName: "John",
        lastName: "Doe",
        email: "test@test.com",
        phone: "123456",
        password: "Password1!",
        confirmPassword: "Password1!",
        terms: false,
      });
      component.onSubmit();
      expect(component.registerError).toContain("términos y condiciones");
    });
  });

  describe("Successful Registration", () => {
    it("should call register api and set registered flag", () => {
      component.registerForm.patchValue({
        firstName: "John",
        lastName: "Doe",
        email: "test@test.com",
        phone: "123456",
        role: "teacher",
        password: "Password1!",
        confirmPassword: "Password1!",
        terms: true,
      });

      authServiceSpy.registerWithEmail.and.returnValue(of({} as any));

      component.onSubmit();

      expect(authServiceSpy.registerWithEmail).toHaveBeenCalledWith({
        first_name: "John",
        last_name: "Doe",
        email: "test@test.com",
        phone: "123456",
        password: "Password1!",
        role: "teacher",
      });
      expect(component.registered).toBeTrue();
      expect(component.loading).toBeFalse();
    });

    it("should handle registration error", () => {
      component.registerForm.patchValue({
        firstName: "John",
        lastName: "Doe",
        email: "test@test.com",
        phone: "123456",
        role: "teacher",
        password: "Password1!",
        confirmPassword: "Password1!",
        terms: true,
      });

      authServiceSpy.registerWithEmail.and.returnValue(
        throwError(() => ({ error: { error: "API Error" } })),
      );

      component.onSubmit();

      expect(component.registerError).toBe("API Error");
      expect(component.registered).toBeFalse();
      expect(component.loading).toBeFalse();
    });

    it("should render the login button inside the register card", () => {
      // Arrange
      const cardElement = fixture.nativeElement.querySelector(".auth-card");

      // Act
      const loginButton = cardElement?.querySelector(
        "a.btn-login-link",
      ) as HTMLAnchorElement | null;

      // Assert
      expect(loginButton).toBeTruthy();
      expect(loginButton?.textContent?.trim()).toBe("Iniciá sesión");
    });

    it("should open legal modal for terms, privacy, and cookies and accept on acceptLegalAndClose", () => {
      // Arrange
      expect(component.legalModalVisible).toBeFalse();

      // Act
      component.openLegalModal("cookies");

      // Assert
      expect(component.legalModalVisible).toBeTrue();
      expect(component.legalModalType).toBe("cookies");
      expect(component.activeLegalDocument.title).toContain(
        "Política de cookies",
      );

      // Act
      component.acceptLegalAndClose();

      // Assert
      expect(component.legalModalVisible).toBeFalse();
      expect(component.registerForm.controls["terms"].value).toBeTrue();
    });

    it("should cycle role carousel slides and select the active carousel role", () => {
      // Arrange
      component.goToRoleSlide(0);

      // Act
      component.nextRoleSlide();

      // Assert
      expect(component.activeRoleSlide.value).toBe("volunteer");

      // Act
      component.selectCarouselRole();

      // Assert
      expect(component.registerForm.controls["role"].value).toBe("volunteer");

      // Act
      component.prevRoleSlide();

      // Assert
      expect(component.activeRoleSlide.value).toBe("participant");
    });

    it("should navigate role carousel slides via pointer swipe/drag", () => {
      // Arrange
      component.goToRoleSlide(0);
      fixture.detectChanges();
      const track = fixture.nativeElement.querySelector(
        ".role-carousel-track",
      ) as HTMLElement;
      expect(component.visibleRoleSlides.map((r) => r.value)).toEqual([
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
      expect(component.activeRoleSlide.value).toBe("volunteer");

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
      expect(component.activeRoleSlide.value).toBe("participant");
    });

    it("should sanitize register inputs and enforce backend character limits", () => {
      // Arrange
      authServiceSpy.registerWithEmail.and.returnValue(of({} as any));
      component.registerForm.patchValue({
        firstName: "  María  <script>  José ",
        lastName: "  Pérez  ",
        email: "  MARIA@Test.COM  ",
        phone: " +54 9 3547 45-6184 ",
        role: "teacher",
        password: "Password1!",
        confirmPassword: "Password1!",
        terms: true,
      });

      // Act
      component.onSubmit();

      // Assert
      expect(authServiceSpy.registerWithEmail).toHaveBeenCalledWith({
        first_name: "María script José",
        last_name: "Pérez",
        email: "maria@test.com",
        phone: "+54 9 3547 45-6184",
        password: "Password1!",
        role: "teacher",
      });
    });

    it("should reject firstName exceeding 50 characters", () => {
      // Arrange
      component.registerForm.patchValue({
        firstName: "A".repeat(51),
        lastName: "Pérez",
        email: "maria@test.com",
        phone: "123456",
        role: "teacher",
        password: "Password1!",
        confirmPassword: "Password1!",
        terms: true,
      });

      // Act
      component.onSubmit();

      // Assert
      expect(component.registerForm.invalid).toBeTrue();
      expect(component.registerError).toContain("50 caracteres");
      expect(authServiceSpy.registerWithEmail).not.toHaveBeenCalled();
    });
  });
});

describe("participantGmailValidator (HU-01, decisión 15/11)", () => {
  const form = (role: string, email: string) =>
    new FormGroup({
      role: new FormControl(role),
      email: new FormControl(email),
    });

  it("rechaza un participante sin Gmail", () => {
    expect(
      participantGmailValidator(form("participant", "ana@hotmail.com")),
    ).toEqual({ participantGmail: true });
  });

  it("acepta Gmail para participantes y cualquier dominio para otros roles", () => {
    expect(
      participantGmailValidator(form("participant", "Ana@Gmail.com ")),
    ).toBeNull();
    expect(
      participantGmailValidator(form("company", "rrhh@empresa.com.ar")),
    ).toBeNull();
  });
});

describe("companyCuitValidator", () => {
  const form = (role: string, cuit: string) =>
    new FormGroup({
      role: new FormControl(role),
      cuit: new FormControl(cuit),
    });

  it("pide el CUIT a las empresas", () => {
    expect(companyCuitValidator(form("company", " "))).toEqual({
      cuitRequired: true,
    });
  });

  it("rechaza un CUIT con el dígito verificador mal", () => {
    expect(companyCuitValidator(form("company", "30-71234567-2"))).toEqual({
      cuitInvalid: true,
    });
  });

  it("acepta un CUIT válido y no lo pide a otros roles", () => {
    expect(companyCuitValidator(form("company", "30712345671"))).toBeNull();
    expect(companyCuitValidator(form("participant", ""))).toBeNull();
  });
});

import { ComponentFixture, TestBed } from "@angular/core/testing";
import { LoginComponent, accountAccessRoute } from "./login.component";
import { AuthService } from "../../services/auth.service";
import { Router, ActivatedRoute, provideRouter } from "@angular/router";
import { of, throwError } from "rxjs";
import { ReactiveFormsModule } from "@angular/forms";
import { By } from "@angular/platform-browser";

describe("LoginComponent", () => {
  let component: LoginComponent;
  let fixture: ComponentFixture<LoginComponent>;
  let authServiceSpy: jasmine.SpyObj<AuthService>;
  let routerSpy: jasmine.SpyObj<Router>;

  beforeEach(async () => {
    authServiceSpy = jasmine.createSpyObj("AuthService", [
      "checkCredentials",
      "checkGoogleCredentials",
      "loginWithAccount",
      "verifyTwoFactor",
      "resendTwoFactorCode",
    ]);

    await TestBed.configureTestingModule({
      imports: [LoginComponent, ReactiveFormsModule],
      providers: [
        provideRouter([]),
        { provide: AuthService, useValue: authServiceSpy },
        { provide: ActivatedRoute, useValue: { queryParams: of({}) } },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(LoginComponent);
    component = fixture.componentInstance;
    routerSpy = TestBed.inject(Router) as jasmine.SpyObj<Router>;
    spyOn(routerSpy, "navigate");
    fixture.detectChanges();
  });

  it("should create", () => {
    expect(component).toBeTruthy();
  });

  it("should toggle password visibility", () => {
    expect(component.showPassword).toBeFalse();
    component.togglePasswordVisibility();
    expect(component.showPassword).toBeTrue();
  });

  it("should handle invalid form on submit", () => {
    component.onSubmit();
    expect(component.loginForm.invalid).toBeTrue();
    expect(component.loginError).toContain(
      "Por favor, ingresá tu email y contraseña",
    );
  });

  describe("Form Validation", () => {
    it("should validate email format", () => {
      component.loginForm.controls["email"].setValue("invalid");
      component.loginForm.controls["password"].setValue("1234");
      component.onSubmit();
      expect(component.loginError).toContain("correo electrónico válido");
    });

    it("should validate password length", () => {
      component.loginForm.controls["email"].setValue("test@test.com");
      component.loginForm.controls["password"].setValue("123");
      component.onSubmit();
      expect(component.loginError).toContain("al menos 4 caracteres");
    });

    it("should reject password above 72 characters and sanitize email on submit", () => {
      // Arrange
      authServiceSpy.checkCredentials.and.returnValue(
        of({ accounts: [], login_nonce: "n" } as any),
      );
      component.loginForm.setValue({
        email: "  TEST@Gmail.COM ",
        password: "a".repeat(73),
        rememberMe: false,
      });

      // Act
      component.onSubmit();

      // Assert
      expect(component.loginForm.controls["email"].value).toBe(
        "test@gmail.com",
      );
      expect(component.loginError).toContain("72 caracteres");
      expect(authServiceSpy.checkCredentials).not.toHaveBeenCalled();
    });
  });

  describe("Successful Login", () => {
    it("should login directly if single account", () => {
      const accounts = [
        {
          user_id: "u1",
          role_id: "r1",
          status: "active",
          role_name: "admin",
          entity_name: "",
        },
      ];
      authServiceSpy.checkCredentials.and.returnValue(
        of({ accounts, login_nonce: "nonce" }),
      );
      authServiceSpy.loginWithAccount.and.returnValue(
        of({ user_status: "active", approval_status: "approved" } as any),
      );

      component.loginForm.setValue({
        email: "test@test.com",
        password: "password",
        rememberMe: false,
      });
      component.onSubmit();

      expect(authServiceSpy.loginWithAccount).toHaveBeenCalledWith(
        "u1",
        "r1",
        "nonce",
      );
      expect(routerSpy.navigate).toHaveBeenCalledWith(["/dashboard"]);
    });

    it("should navigate to role select if multiple accounts", () => {
      const accounts = [
        {
          user_id: "u1",
          role_id: "r1",
          status: "active",
          role_name: "admin",
          entity_name: "",
        },
        {
          user_id: "u2",
          role_id: "r2",
          status: "active",
          role_name: "user",
          entity_name: "",
        },
      ];
      authServiceSpy.checkCredentials.and.returnValue(
        of({ accounts, login_nonce: "nonce" }),
      );

      component.loginForm.setValue({
        email: "test@test.com",
        password: "password",
        rememberMe: false,
      });
      component.onSubmit();

      expect(routerSpy.navigate).toHaveBeenCalledWith(["/select-role"], {
        state: { accounts, loginNonce: "nonce" },
      });
    });
  });

  describe("Error Handling & Account Status", () => {
    it("should handle blocked status on checkCredentials", () => {
      authServiceSpy.checkCredentials.and.returnValue(
        throwError(() => ({ error: { user_status: "blocked" } })),
      );

      component.loginForm.setValue({
        email: "test@test.com",
        password: "password",
        rememberMe: false,
      });
      component.onSubmit();

      expect(routerSpy.navigate).toHaveBeenCalledWith(["/account-notice"]);
    });

    it("should lock when the backend answers 423 ACCOUNT_LOCKED (HU-02)", () => {
      authServiceSpy.checkCredentials.and.returnValue(
        throwError(() => ({
          status: 423,
          error: {
            code: "ACCOUNT_LOCKED",
            error:
              "Tu cuenta quedó bloqueada por demasiados intentos fallidos. Probá de nuevo en 15 minuto(s).",
          },
        })),
      );
      component.loginForm.setValue({
        email: "test@gmail.com",
        password: "password",
        rememberMe: false,
      });

      component.onSubmit();

      expect(component.locked).toBeTrue();
      expect(component.loginError).toContain("15 minuto");
    });

    it("con contraseña incorrecta muestra el error y no va a Acceso no disponible", () => {
      authServiceSpy.checkCredentials.and.returnValue(
        throwError(() => ({
          status: 401,
          error: {
            error:
              "la contraseña ingresada es incorrecta. Te quedan 4 intento(s) antes del bloqueo temporal",
          },
        })),
      );
      component.loginForm.setValue({
        email: "test@gmail.com",
        password: "password",
        rememberMe: false,
      });

      component.onSubmit();

      expect(routerSpy.navigate).not.toHaveBeenCalledWith(["/account-notice"]);
      expect(component.loginError).toContain(
        "La contraseña ingresada es incorrecta",
      );
      expect(component.locked).toBeFalse();
    });

    it("should lock out after max attempts", () => {
      authServiceSpy.checkCredentials.and.returnValue(
        throwError(() => ({ error: { error: "Invalid" } })),
      );
      component.loginForm.setValue({
        email: "test@test.com",
        password: "password",
        rememberMe: false,
      });

      for (let i = 0; i < 5; i++) {
        component.onSubmit();
      }

      expect(component.locked).toBeTrue();
      expect(component.loginError).toContain("bloqueada temporalmente");
    });

    it("should handle pending approval status", () => {
      const accounts = [
        {
          user_id: "u1",
          role_id: "r1",
          status: "active",
          role_name: "admin",
          entity_name: "",
        },
      ];
      authServiceSpy.checkCredentials.and.returnValue(
        of({ accounts, login_nonce: "nonce" }),
      );
      authServiceSpy.loginWithAccount.and.returnValue(
        of({ user_status: "active", approval_status: "pending" } as any),
      );

      component.loginForm.setValue({
        email: "test@test.com",
        password: "password",
        rememberMe: false,
      });
      component.onSubmit();

      expect(routerSpy.navigate).toHaveBeenCalledWith(["/pending-approval"]);
    });

    // HU-12 / HU-38: auth-service no da sesión a una cuenta pendiente o
    // rechazada; responde 403 con el código del estado.
    const loginRechazadoPorEstado = (codigo: string) => {
      authServiceSpy.checkCredentials.and.returnValue(
        of({
          accounts: [
            {
              user_id: "u1",
              role_id: "role_volunteer",
              status: "active",
              role_name: "Voluntario",
              entity_name: "",
            },
          ],
          login_nonce: "nonce",
        } as any),
      );
      authServiceSpy.loginWithAccount.and.returnValue(
        throwError(() => ({ status: 403, error: { error: codigo } })),
      );
      component.loginForm.setValue({
        email: "test@test.com",
        password: "password",
        rememberMe: false,
      });
      component.onSubmit();
    };

    it("should go to /pending-approval when login answers 403 ACCOUNT_PENDING_APPROVAL", () => {
      loginRechazadoPorEstado("ACCOUNT_PENDING_APPROVAL");
      expect(routerSpy.navigate).toHaveBeenCalledWith(["/pending-approval"]);
      expect(component.loginError).toBe("");
    });

    it("should go to /account-notice when login answers 403 ACCOUNT_REJECTED", () => {
      loginRechazadoPorEstado("ACCOUNT_REJECTED");
      expect(routerSpy.navigate).toHaveBeenCalledWith(["/account-notice"]);
      expect(routerSpy.navigate).not.toHaveBeenCalledWith([
        "/pending-approval",
      ]);
    });
  });

  describe("accountAccessRoute", () => {
    it("maps account state codes to their screen and ignores other errors", () => {
      expect(
        accountAccessRoute({ error: { error: "ACCOUNT_PENDING_APPROVAL" } }),
      ).toBe("/pending-approval");
      expect(accountAccessRoute({ error: { error: "ACCOUNT_REJECTED" } })).toBe(
        "/account-notice",
      );
      expect(accountAccessRoute({ error: { error: "ACCOUNT_BLOCKED" } })).toBe(
        "/account-notice",
      );
      expect(accountAccessRoute({ error: { user_status: "blocked" } })).toBe(
        "/account-notice",
      );
      expect(
        accountAccessRoute({ error: { error: "credenciales inválidas" } }),
      ).toBeNull();
      expect(accountAccessRoute({ error: null })).toBeNull();
    });
  });

  describe("Google Login", () => {
    it("should handle google login success", () => {
      const accounts = [
        {
          user_id: "u1",
          role_id: "r1",
          status: "active",
          role_name: "admin",
          entity_name: "",
        },
      ];
      authServiceSpy.checkGoogleCredentials.and.returnValue(
        of({ accounts, login_nonce: "nonce" }),
      );
      authServiceSpy.loginWithAccount.and.returnValue(
        of({ user_status: "active", approval_status: "approved" } as any),
      );

      component.handleGoogleLogin();

      expect(authServiceSpy.checkGoogleCredentials).toHaveBeenCalled();
      expect(routerSpy.navigate).toHaveBeenCalledWith(["/dashboard"]);
    });

    it("should handle google login error", () => {
      authServiceSpy.checkGoogleCredentials.and.returnValue(
        throwError(() => ({ error: { error: "Google Error" } })),
      );

      component.handleGoogleLogin();

      expect(component.loginError).toBe("Google Error");
    });

    it("should navigate to /verify-email when google login account has is_email_verified = false", () => {
      const accounts = [
        {
          user_id: "u1",
          role_id: "r1",
          status: "active",
          role_name: "admin",
          entity_name: "",
        },
      ];
      authServiceSpy.checkGoogleCredentials.and.returnValue(
        of({
          accounts,
          login_nonce: "nonce",
          is_email_verified: false,
          email: "google@example.com",
        }),
      );

      component.handleGoogleLogin();

      expect(routerSpy.navigate).toHaveBeenCalledWith(["/verify-email"], {
        queryParams: { email: "google@example.com" },
      });
    });

    it("should navigate to /verify-email when checkCredentials has is_email_verified = false", () => {
      component.loginForm.setValue({
        email: "test@example.com",
        password: "Password123!",
        rememberMe: false,
      });

      authServiceSpy.checkCredentials.and.returnValue(
        of({
          accounts: [],
          login_nonce: "nonce",
          is_email_verified: false,
          email: "test@example.com",
        }),
      );

      component.onSubmit();

      expect(routerSpy.navigate).toHaveBeenCalledWith(["/verify-email"], {
        queryParams: { email: "test@example.com" },
      });
    });

    it("should transition to 2FA step when credentials check returns requires_2fa = true", () => {
      component.loginForm.setValue({
        email: "2fa@example.com",
        password: "Password123!",
        rememberMe: false,
      });

      authServiceSpy.checkCredentials.and.returnValue(
        of({
          accounts: [],
          login_nonce: "",
          requires_2fa: true,
          twofa_method: "totp",
          twofa_nonce: "nonce-2fa-123",
          email: "2fa@example.com",
        }),
      );

      component.onSubmit();

      expect(component.is2faStep).toBeTrue();
      expect(component.twofaNonce).toBe("nonce-2fa-123");
      expect(component.twofaMethod).toBe("totp");
    });

    it("should verify 2FA code and log in on success", () => {
      component.is2faStep = true;
      component.twofaNonce = "nonce-2fa-123";
      component.twofaCode = "123456";

      const accounts = [
        {
          user_id: "u1",
          role_id: "r1",
          status: "active",
          role_name: "admin",
          entity_name: "",
        },
      ];
      authServiceSpy.verifyTwoFactor.and.returnValue(
        of({
          accounts,
          login_nonce: "step2-nonce",
          requires_2fa: false,
        }),
      );
      authServiceSpy.loginWithAccount.and.returnValue(
        of({ user_status: "active", approval_status: "approved" } as any),
      );

      component.onVerifyTwofa();

      expect(authServiceSpy.verifyTwoFactor).toHaveBeenCalledWith(
        "nonce-2fa-123",
        "123456",
        false,
      );
      expect(component.is2faStep).toBeFalse();
      expect(authServiceSpy.loginWithAccount).toHaveBeenCalledWith(
        "u1",
        "r1",
        "step2-nonce",
      );
    });

    it("should render the register button inside the login card", () => {
      // Arrange
      const cardElement = fixture.nativeElement.querySelector(".auth-card");

      // Act
      const registerButton = cardElement?.querySelector(
        "a.btn-register",
      ) as HTMLAnchorElement | null;

      // Assert
      expect(registerButton).toBeTruthy();
      expect(registerButton?.textContent?.trim()).toBe("Registrate acá");
    });

    it("should reset 2FA state on cancelTwofa", () => {
      component.is2faStep = true;
      component.twofaNonce = "nonce-123";
      component.twofaCode = "654321";

      component.cancelTwofa();

      expect(component.is2faStep).toBeFalse();
      expect(component.twofaNonce).toBe("");
      expect(component.twofaCode).toBe("");
    });
  });
});

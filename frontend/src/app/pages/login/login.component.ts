import { Component, inject, OnInit } from "@angular/core";
import { CommonModule } from "@angular/common";
import {
  FormBuilder,
  FormGroup,
  FormsModule,
  ReactiveFormsModule,
  Validators,
} from "@angular/forms";
import { Router, RouterLink } from "@angular/router";
import {
  LucideAngularModule,
  Mail,
  Lock,
  Eye,
  EyeOff,
  ShieldCheck,
} from "lucide-angular";
import { AuthService } from "../../services/auth.service";
import { AvailableAccount } from "../../core/models/auth.model";
import {
  AUTH_INPUT_LIMITS,
  noNullByteValidator,
  sanitizeEmailInput,
  sanitizeTwofaCode,
} from "../../shared/utils/auth-input";

import { ButtonModule } from "primeng/button";
import { CardModule } from "primeng/card";
import { InputTextModule } from "primeng/inputtext";
import { MessageModule } from "primeng/message";

/**
 * La cuenta está bloqueada o dada de baja por el centro (no por intentos
 * fallidos): auth-service lo indica con user_status "blocked" o con el
 * código ACCOUNT_BLOCKED. No se mira el texto del mensaje.
 */
export function isBlockedAccountError(err: {
  error?: { user_status?: string; error?: string; code?: string } | null;
}): boolean {
  const body = err?.error;
  return (
    body?.user_status === "blocked" ||
    body?.error === "ACCOUNT_BLOCKED" ||
    body?.code === "ACCOUNT_BLOCKED"
  );
}

/**
 * Pantalla a la que va el login cuando auth-service no deja entrar por el
 * estado de la cuenta (HU-12 / HU-38): pendiente de aprobación o rechazada
 * o bloqueada. null si el error es otro (por ejemplo, contraseña mal).
 */
export function accountAccessRoute(err: {
  error?: { user_status?: string; error?: string; code?: string } | null;
}): string | null {
  const code = err?.error?.error ?? err?.error?.code;
  if (code === "ACCOUNT_PENDING_APPROVAL") return "/pending-approval";
  if (code === "ACCOUNT_REJECTED" || isBlockedAccountError(err)) {
    return "/account-notice";
  }
  return null;
}

@Component({
  selector: "app-login",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    LucideAngularModule,
    ButtonModule,
    CardModule,
    InputTextModule,
    MessageModule,
  ],
  templateUrl: "./login.component.html",
  styleUrl: "./login.component.css",
})
export class LoginComponent implements OnInit {
  readonly MailIcon = Mail;
  readonly LockIcon = Lock;
  readonly EyeIcon = Eye;
  readonly EyeOffIcon = EyeOff;
  readonly ShieldIcon = ShieldCheck;

  private readonly fb = inject(FormBuilder);
  private readonly authService = inject(AuthService);
  private readonly router = inject(Router);

  loginForm: FormGroup;
  loginError = "";
  locked = false;
  loading = false;
  googleLoading = false;
  failedAttempts = 0;
  MAX_ATTEMPTS = 5;
  showPassword = false;
  readonly limits = AUTH_INPUT_LIMITS;

  // 2FA state
  is2faStep = false;
  twofaMethod = "email";
  twofaNonce = "";
  twofaCode = "";
  trustDevice = false;
  twofaEmail = "";
  resendSuccess = "";
  resendingCode = false;

  constructor() {
    this.loginForm = this.fb.group({
      email: [
        "",
        [
          Validators.required,
          Validators.email,
          Validators.maxLength(AUTH_INPUT_LIMITS.emailMax),
        ],
      ],
      password: [
        "",
        [
          Validators.required,
          Validators.minLength(AUTH_INPUT_LIMITS.loginPasswordMin),
          Validators.maxLength(AUTH_INPUT_LIMITS.passwordMax),
          noNullByteValidator,
        ],
      ],
      rememberMe: [false],
    });
  }

  ngOnInit(): void {
    const savedEmail = sanitizeEmailInput(
      localStorage.getItem("rememberedEmail"),
    );
    if (savedEmail) {
      this.loginForm.patchValue({
        email: savedEmail.slice(0, AUTH_INPUT_LIMITS.emailMax),
        rememberMe: true,
      });
    }
  }

  togglePasswordVisibility(): void {
    this.showPassword = !this.showPassword;
  }

  private getFirstFormError(): string {
    const c = this.loginForm.controls;
    if (c["email"].hasError("required") || c["password"].hasError("required")) {
      return "Por favor, ingresá tu email y contraseña.";
    }
    if (c["email"].hasError("maxlength")) {
      return `El email no puede superar los ${AUTH_INPUT_LIMITS.emailMax} caracteres.`;
    }
    if (c["email"].hasError("email")) {
      return "Por favor, ingresá un correo electrónico válido.";
    }
    if (c["password"].hasError("minlength")) {
      return `La contraseña debe tener al menos ${AUTH_INPUT_LIMITS.loginPasswordMin} caracteres.`;
    }
    if (c["password"].hasError("maxlength")) {
      return `La contraseña no puede superar los ${AUTH_INPUT_LIMITS.passwordMax} caracteres.`;
    }
    if (c["password"].hasError("invalidChars")) {
      return "La contraseña contiene caracteres inválidos.";
    }
    return "Por favor, completá los campos del formulario correctamente.";
  }

  onTwofaCodeInput(event: Event): void {
    const input = event.target as HTMLInputElement | null;
    if (!input) return;
    const clean = sanitizeTwofaCode(input.value);
    this.twofaCode = clean;
    if (input.value !== clean) {
      input.value = clean;
    }
  }

  onSubmit() {
    if (this.locked || this.loading || this.googleLoading) return;

    const cleanEmail = sanitizeEmailInput(this.loginForm.value.email);
    this.loginForm.patchValue({ email: cleanEmail });

    if (this.loginForm.invalid) {
      this.loginForm.markAllAsTouched();
      this.loginError = this.getFirstFormError();
      return;
    }

    const email = cleanEmail;
    const { password, rememberMe } = this.loginForm.value;

    if (rememberMe) {
      localStorage.setItem("rememberedEmail", email);
    } else {
      localStorage.removeItem("rememberedEmail");
    }

    this.loading = true;
    this.loginError = "";

    this.authService.checkCredentials(email, password).subscribe({
      next: (res) => {
        this.loading = false;
        this.loginError = "";
        if (res.requires_2fa) {
          this.is2faStep = true;
          this.twofaNonce = res.twofa_nonce || "";
          this.twofaMethod = res.twofa_method || "email";
          this.twofaEmail = res.email || email;
          this.twofaCode = "";
          return;
        }
        if (res.is_email_verified === false) {
          void this.router.navigate(["/verify-email"], {
            queryParams: { email: res.email || email },
          });
          return;
        }
        this.handleAccountsResponse(res.accounts, res.login_nonce);
      },
      error: (err) => {
        this.loading = false;
        const errorMsg = err.error?.error || "";
        // HU-02: el backend bloquea la cuenta tras 5 intentos fallidos
        // (423 + code ACCOUNT_LOCKED) y dice cuántos minutos faltan.
        if (err.status === 423 || err.error?.code === "ACCOUNT_LOCKED") {
          this.locked = true;
          this.loginError =
            errorMsg ||
            "Tu cuenta fue bloqueada temporalmente por demasiados intentos fallidos. Intentá nuevamente más tarde.";
          return;
        }
        // No se mira el texto del mensaje: con contraseña mal el backend también menciona el
        // bloqueo ("...antes del bloqueo temporal").
        if (isBlockedAccountError(err)) {
          this.loginError = "";
          void this.router.navigate(["/account-notice"]);
        } else {
          this.handleFailedAttempt(errorMsg);
        }
      },
    });
  }

  handleGoogleLogin() {
    if (this.loading || this.googleLoading) return;
    this.googleLoading = true;
    this.loginError = "";

    this.authService.checkGoogleCredentials().subscribe({
      next: (res) => {
        this.googleLoading = false;
        this.loginError = "";
        if (res.requires_2fa) {
          this.is2faStep = true;
          this.twofaNonce = res.twofa_nonce || "";
          this.twofaMethod = res.twofa_method || "email";
          this.twofaEmail = res.email || "";
          this.twofaCode = "";
          return;
        }
        if (res.is_email_verified === false) {
          void this.router.navigate(["/verify-email"], {
            queryParams: { email: res.email },
          });
          return;
        }
        this.handleAccountsResponse(res.accounts, res.login_nonce);
      },
      error: (err) => {
        this.googleLoading = false;
        const errorMsg = err.error?.error;
        this.loginError =
          errorMsg ||
          "Hubo un error al iniciar sesión con Google. Intentá nuevamente.";
      },
    });
  }

  onVerifyTwofa(): void {
    const cleanCode = sanitizeTwofaCode(this.twofaCode);
    this.twofaCode = cleanCode;
    if (
      this.loading ||
      cleanCode.length !== AUTH_INPUT_LIMITS.twofaCodeLength
    ) {
      return;
    }
    this.loading = true;
    this.loginError = "";
    this.resendSuccess = "";

    this.authService
      .verifyTwoFactor(this.twofaNonce, cleanCode, this.trustDevice)
      .subscribe({
        next: (res) => {
          this.loading = false;
          this.is2faStep = false;
          this.handleAccountsResponse(res.accounts, res.login_nonce);
        },
        error: (err) => {
          this.loading = false;
          const errorMsg = err.error?.error || err.message || "";
          this.loginError = errorMsg || "Código de verificación incorrecto.";
        },
      });
  }

  onResendTwofa(): void {
    if (this.resendingCode || !this.twofaNonce) return;
    this.resendingCode = true;
    this.loginError = "";
    this.resendSuccess = "";

    this.authService.resendTwoFactorCode(this.twofaNonce).subscribe({
      next: (res) => {
        this.resendingCode = false;
        this.resendSuccess =
          res.message || "Se ha reenviado el código a tu correo electrónico.";
      },
      error: (err) => {
        this.resendingCode = false;
        const errorMsg = err.error?.error || err.message || "";
        this.loginError = errorMsg || "Error al reenviar el código.";
      },
    });
  }

  cancelTwofa(): void {
    this.is2faStep = false;
    this.twofaNonce = "";
    this.twofaCode = "";
    this.trustDevice = false;
    this.loginError = "";
    this.resendSuccess = "";
  }

  /**
   * If only one account is available, log in directly.
   * If multiple accounts exist, navigate to role selection screen.
   * The loginNonce must be forwarded to Step 2 in both paths.
   */
  private handleAccountsResponse(
    accounts: AvailableAccount[],
    loginNonce: string,
  ) {
    if (!accounts || accounts.length === 0) {
      this.handleFailedAttempt(
        "No se encontraron cuentas activas asociadas a este correo electrónico.",
      );
      return;
    }

    if (accounts.length === 1) {
      // Single account — log in directly
      this.loginWithAccount(accounts[0], loginNonce);
    } else {
      // Multiple accounts — navigate to role selection, carry nonce in router state
      void this.router.navigate(["/select-role"], {
        state: { accounts, loginNonce },
      });
    }
  }

  /**
   * Initiates step 2: select account/role and receive the JWT.
   */
  private loginWithAccount(account: AvailableAccount, loginNonce: string) {
    if (account.status !== "active") {
      void this.router.navigate(["/account-notice"]);
      return;
    }

    this.loading = true;
    this.authService
      .loginWithAccount(account.user_id, account.role_id, loginNonce)
      .subscribe({
        next: (res) => {
          this.loading = false;
          this.loginError = "";
          if (res.user_status === "blocked") {
            void this.router.navigate(["/account-notice"]);
          } else if (res.approval_status === "pending") {
            void this.router.navigate(["/pending-approval"]);
          } else {
            void this.router.navigate(["/dashboard"]);
          }
        },
        error: (err) => {
          this.loading = false;
          const errorMsg = err.error?.error || err.message || "";
          if (
            errorMsg === "EMAIL_NOT_VERIFIED" ||
            errorMsg.includes("verificar tu correo")
          ) {
            const email = this.loginForm.get("email")?.value;
            void this.router.navigate(["/verify-email"], {
              queryParams: email ? { email } : undefined,
            });
            return;
          }
          const ruta = accountAccessRoute(err);
          if (ruta) {
            void this.router.navigate([ruta]);
          } else {
            this.handleFailedAttempt(errorMsg);
          }
        },
      });
  }

  handleFailedAttempt(specificError?: string) {
    this.failedAttempts++;
    if (this.failedAttempts >= this.MAX_ATTEMPTS) {
      this.locked = true;
      this.loginError =
        "Tu cuenta fue bloqueada temporalmente por demasiados intentos fallidos. Intentá nuevamente más tarde.";
    } else {
      const msg = (specificError || "Email o contraseña incorrectos.").trim();
      this.loginError = msg.charAt(0).toUpperCase() + msg.slice(1);
    }
  }
}

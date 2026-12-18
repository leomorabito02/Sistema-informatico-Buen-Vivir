import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import {
  FormBuilder,
  FormGroup,
  ReactiveFormsModule,
  Validators,
  AbstractControl,
  ValidationErrors,
} from "@angular/forms";
import { RouterLink, ActivatedRoute } from "@angular/router";
import {
  LucideAngularModule,
  User,
  Mail,
  Lock,
  Phone,
  CircleCheck,
  Clock,
  Eye,
  EyeOff,
  Sprout,
  Handshake,
  BookOpen,
  FileText,
  Building2,
} from "lucide-angular";
import { AuthService } from "../../services/auth.service";
import {
  AUTH_INPUT_LIMITS,
  personNameValidator,
  phoneValidator,
  sanitizeEmailInput,
  sanitizePhoneInput,
  sanitizeTextInput,
  isValidCuit,
} from "../../shared/utils/auth-input";

/**
 * HU-01: los participantes se registran con una cuenta de Gmail; el resto de los roles
 * puede usar cualquier dominio. El backend valida lo mismo.
 */
export function participantGmailValidator(
  control: AbstractControl,
): ValidationErrors | null {
  const role = control.get("role")?.value;
  const email = String(control.get("email")?.value ?? "")
    .trim()
    .toLowerCase();
  if (role !== "participant" || !email) return null;
  return email.endsWith("@gmail.com") ? null : { participantGmail: true };
}

/** La empresa se registra con un CUIT válido; el backend valida lo mismo. */
export function companyCuitValidator(
  control: AbstractControl,
): ValidationErrors | null {
  if (control.get("role")?.value !== "company") return null;
  const cuit = String(control.get("cuit")?.value ?? "").trim();
  if (!cuit) return { cuitRequired: true };
  return isValidCuit(cuit) ? null : { cuitInvalid: true };
}

function passwordMatchValidator(
  control: AbstractControl,
): ValidationErrors | null {
  const password = control.get("password");
  const confirmPassword = control.get("confirmPassword");

  if (password && confirmPassword && password.value !== confirmPassword.value) {
    return { passwordMismatch: true };
  }
  return null;
}

function passwordComplexityValidator(
  control: AbstractControl,
): ValidationErrors | null {
  const value = control.value || "";
  if (!value) return null;

  if (value.includes("\0")) {
    return { invalidChars: true };
  }
  if (value.length < AUTH_INPUT_LIMITS.registerPasswordMin) {
    return {
      minlength: {
        requiredLength: AUTH_INPUT_LIMITS.registerPasswordMin,
        actualLength: value.length,
      },
    };
  }
  if (value.length > AUTH_INPUT_LIMITS.passwordMax) {
    return {
      maxlength: {
        requiredLength: AUTH_INPUT_LIMITS.passwordMax,
        actualLength: value.length,
      },
    };
  }
  if (!/[A-Z]/.test(value)) {
    return { missingUpper: true };
  }
  if (!/[a-z]/.test(value)) {
    return { missingLower: true };
  }
  if (!/[^a-zA-Z0-9]/.test(value)) {
    return { missingSpecial: true };
  }
  return null;
}

import { ButtonModule } from "primeng/button";
import { CardModule } from "primeng/card";
import { DialogModule } from "primeng/dialog";
import { InputTextModule } from "primeng/inputtext";
import { DropdownModule } from "primeng/dropdown";
import { MessageModule } from "primeng/message";
import { LegalContentComponent } from "../../shared/components/legal/legal-content.component";
import {
  LEGAL_DOCUMENTS,
  LegalDocument,
  LegalDocumentKey,
} from "../../shared/components/legal/legal-documents.data";
import {
  RoleCarouselComponent,
  RoleCarouselItem,
} from "../../shared/components/role-carousel/role-carousel.component";

@Component({
  selector: "app-register",
  standalone: true,
  imports: [
    CommonModule,
    ReactiveFormsModule,
    RouterLink,
    LucideAngularModule,
    ButtonModule,
    CardModule,
    DialogModule,
    InputTextModule,
    DropdownModule,
    MessageModule,
    LegalContentComponent,
    RoleCarouselComponent,
  ],
  templateUrl: "./register.component.html",
  styleUrl: "./register.component.css",
})
export class RegisterComponent implements OnInit {
  readonly UserIcon = User;
  readonly MailIcon = Mail;
  readonly LockIcon = Lock;
  readonly PhoneIcon = Phone;
  readonly CheckCircle2Icon = CircleCheck;
  readonly ClockIcon = Clock;
  readonly EyeIcon = Eye;
  readonly EyeOffIcon = EyeOff;

  private readonly fb = inject(FormBuilder);
  private readonly authService = inject(AuthService);
  private readonly route = inject(ActivatedRoute);

  registerForm: FormGroup;
  registered = false;
  registerError = "";
  loading = false;
  showPassword = false;
  showConfirmPassword = false;
  readonly limits = AUTH_INPUT_LIMITS;
  legalModalVisible = false;
  legalModalType: LegalDocumentKey = "terms";
  readonly legalTabs: LegalDocument[] = [
    LEGAL_DOCUMENTS.terms,
    LEGAL_DOCUMENTS.privacy,
    LEGAL_DOCUMENTS.cookies,
  ];

  get activeLegalDocument(): LegalDocument {
    return LEGAL_DOCUMENTS[this.legalModalType];
  }

  roles: RoleCarouselItem[] = [
    {
      label: "Participante",
      value: "participant",
      icon: Sprout,
      badge: "Requiere aprobación",
      summary: "Para quienes necesiten acompañamiento.",
      capabilities: [
        "Inscribirte a cursos y talleres gratuitos",
        "Armar tu CV y postularte a ofertas laborales",
        "Recibir acompañamiento personalizado",
      ],
    },
    {
      label: "Voluntario",
      value: "volunteer",
      icon: Handshake,
      badge: "Requiere aprobación",
      summary: "Para quienes colaboran acompañando a la comunidad.",
      capabilities: [
        "Acompañar a participantes y gestionar sus perfiles",
        "Colaborar en la organización de cursos y asistencias",
        "Apoyar las campañas y actividades del centro",
      ],
    },
    {
      label: "Docente",
      value: "teacher",
      icon: BookOpen,
      badge: "Requiere aprobación",
      summary: "Para docentes que dictan formaciones en el centro.",
      capabilities: [
        "Dictar cursos y talleres dentro de la plataforma",
        "Registrar asistencias y evaluar avances",
        "Compartir materiales educativos con tus alumnos",
      ],
    },
    // Docente externo (HU-23): se registra para subir material a la
    // biblioteca pública. Se guarda como teacher + is_external.
    {
      label: "Docente externo",
      value: "teacher_external",
      icon: FileText,
      badge: "Requiere aprobación",
      summary: "Para docentes que aportan a la biblioteca abierta.",
      capabilities: [
        "Subir guías y recursos a la biblioteca pública",
        "Compartir saberes gratuitos con toda la comunidad",
        "Administrar tus publicaciones enviadas",
      ],
    },
    {
      label: "Empresa",
      value: "company",
      icon: Building2,
      badge: "Requiere aprobación",
      summary: "Para organizaciones que ofrecen empleo o pasantías.",
      capabilities: [
        "Publicar búsquedas laborales y pasantías",
        "Conectar con participantes capacitados del centro",
        "Gestionar tus ofertas activas",
      ],
    },
  ];

  constructor() {
    this.registerForm = this.fb.group(
      {
        firstName: [
          "",
          [
            Validators.required,
            Validators.minLength(AUTH_INPUT_LIMITS.firstNameMin),
            Validators.maxLength(AUTH_INPUT_LIMITS.firstNameMax),
            personNameValidator,
          ],
        ],
        lastName: [
          "",
          [
            Validators.required,
            Validators.minLength(AUTH_INPUT_LIMITS.lastNameMin),
            Validators.maxLength(AUTH_INPUT_LIMITS.lastNameMax),
            personNameValidator,
          ],
        ],
        email: [
          "",
          [
            Validators.required,
            Validators.email,
            Validators.maxLength(AUTH_INPUT_LIMITS.emailMax),
          ],
        ],
        phone: [
          "",
          [
            Validators.required,
            Validators.minLength(AUTH_INPUT_LIMITS.phoneMin),
            Validators.maxLength(AUTH_INPUT_LIMITS.phoneMax),
            phoneValidator,
          ],
        ],
        role: ["participant", [Validators.required]],
        cuit: [""],
        password: ["", [Validators.required, passwordComplexityValidator]],
        confirmPassword: [
          "",
          [
            Validators.required,
            Validators.maxLength(AUTH_INPUT_LIMITS.passwordMax),
          ],
        ],
        terms: [false, [Validators.requiredTrue]],
      },
      {
        validators: [
          passwordMatchValidator,
          participantGmailValidator,
          companyCuitValidator,
        ],
      },
    );
  }

  ngOnInit() {
    this.route.queryParams.subscribe((params) => {
      if (params["role"]) {
        this.registerForm.patchValue({ role: params["role"] });
      }
    });
  }

  onRoleSelected(roleValue: string): void {
    this.registerForm.controls["role"].setValue(roleValue);
  }

  get needsApproval(): boolean {
    const role = this.registerForm.controls["role"].value;
    return (
      role === "volunteer" ||
      role === "teacher" ||
      role === "teacher_external" ||
      role === "company"
    );
  }

  private getPasswordError(password: AbstractControl): string | null {
    const passwordRules: [string, string][] = [
      ["invalidChars", "La contraseña contiene caracteres inválidos."],
      [
        "minlength",
        `La contraseña debe tener al menos ${AUTH_INPUT_LIMITS.registerPasswordMin} caracteres.`,
      ],
      [
        "maxlength",
        `La contraseña no puede superar los ${AUTH_INPUT_LIMITS.passwordMax} caracteres.`,
      ],
      [
        "missingUpper",
        "La contraseña debe incluir al menos una letra mayúscula.",
      ],
      [
        "missingLower",
        "La contraseña debe incluir al menos una letra minúscula.",
      ],
      [
        "missingSpecial",
        "La contraseña debe incluir al menos un carácter especial (ej: !@#$%^&*).",
      ],
    ];
    return passwordRules.find(([key]) => password.hasError(key))?.[1] ?? null;
  }

  private getFirstFormError(): string {
    const c = this.registerForm.controls;
    const reqFields = [
      c["firstName"],
      c["lastName"],
      c["email"],
      c["phone"],
      c["password"],
    ];
    const hasAny = (ctrl: AbstractControl, keys: string[]) =>
      keys.some((key) => ctrl.hasError(key));

    const rules: [boolean, string][] = [
      [
        reqFields.some((ctrl) => ctrl.hasError("required")),
        "Por favor, completá todos los campos obligatorios.",
      ],
      [
        hasAny(c["firstName"], ["minlength", "maxlength", "personName"]),
        `El nombre debe tener entre ${AUTH_INPUT_LIMITS.firstNameMin} y ${AUTH_INPUT_LIMITS.firstNameMax} caracteres válidos.`,
      ],
      [
        hasAny(c["lastName"], ["minlength", "maxlength", "personName"]),
        `El apellido debe tener entre ${AUTH_INPUT_LIMITS.lastNameMin} y ${AUTH_INPUT_LIMITS.lastNameMax} caracteres válidos.`,
      ],
      [
        c["email"].hasError("maxlength"),
        `El correo electrónico no puede superar los ${AUTH_INPUT_LIMITS.emailMax} caracteres.`,
      ],
      [
        c["email"].hasError("email"),
        "Por favor, ingresá una dirección de correo electrónico válida.",
      ],
      [
        this.registerForm.hasError("participantGmail"),
        "Los participantes se registran con una cuenta de Gmail (@gmail.com).",
      ],
      [
        hasAny(c["phone"], ["minlength", "maxlength", "phone"]),
        `El teléfono debe tener entre ${AUTH_INPUT_LIMITS.phoneMin} y ${AUTH_INPUT_LIMITS.phoneMax} caracteres numéricos válidos.`,
      ],
      [
        this.registerForm.hasError("cuitRequired"),
        "Las empresas tienen que ingresar su CUIT.",
      ],
      [
        this.registerForm.hasError("cuitInvalid"),
        "El CUIT no es válido. Revisá los 11 dígitos (ej.: 30-12345678-9).",
      ],
    ];

    const fieldError = rules.find(([failed]) => failed)?.[1];
    if (fieldError) {
      return fieldError;
    }

    const passwordError = this.getPasswordError(c["password"]);
    if (passwordError) {
      return passwordError;
    }

    if (this.registerForm.hasError("passwordMismatch")) {
      return "Las contraseñas no coinciden.";
    }
    if (c["terms"].hasError("required")) {
      return "Debés aceptar los términos y condiciones para continuar.";
    }
    return "Por favor, revisá los campos del formulario.";
  }

  onSubmit() {
    if (this.loading) return;

    const sanitizedFirstName = sanitizeTextInput(
      this.registerForm.value.firstName,
    );
    const sanitizedLastName = sanitizeTextInput(
      this.registerForm.value.lastName,
    );
    const sanitizedEmail = sanitizeEmailInput(this.registerForm.value.email);
    const sanitizedPhone = sanitizePhoneInput(this.registerForm.value.phone);

    this.registerForm.patchValue({
      firstName: sanitizedFirstName,
      lastName: sanitizedLastName,
      email: sanitizedEmail,
      phone: sanitizedPhone,
    });
    this.registerForm.updateValueAndValidity();

    if (this.registerForm.invalid) {
      this.registerForm.markAllAsTouched();
      this.registerError = this.getFirstFormError();
      return;
    }

    this.loading = true;
    this.registerError = "";

    const formData = {
      first_name: sanitizedFirstName,
      last_name: sanitizedLastName,
      email: sanitizedEmail,
      phone: sanitizedPhone,
      password: this.registerForm.value.password,
      role:
        this.registerForm.value.role === "teacher_external"
          ? "teacher"
          : this.registerForm.value.role,
      ...(this.registerForm.value.role === "teacher_external"
        ? { is_external: true }
        : {}),
      ...(this.registerForm.value.role === "company"
        ? { cuit: String(this.registerForm.value.cuit ?? "").trim() }
        : {}),
    };

    this.authService.registerWithEmail(formData).subscribe({
      next: () => {
        this.loading = false;
        this.registered = true;
      },
      error: (err) => {
        this.loading = false;
        const apiError = err.error?.error;
        this.registerError =
          apiError ||
          "Ocurrió un error al procesar el registro. Verificá los datos e intentá nuevamente.";
        console.error("Registration error", err);
      },
    });
  }

  togglePasswordVisibility(): void {
    this.showPassword = !this.showPassword;
  }

  toggleConfirmPasswordVisibility(): void {
    this.showConfirmPassword = !this.showConfirmPassword;
  }

  openLegalModal(type: LegalDocumentKey): void {
    this.legalModalType = type;
    this.legalModalVisible = true;
  }

  acceptLegalAndClose(): void {
    this.registerForm.controls["terms"].setValue(true);
    this.legalModalVisible = false;
  }
}

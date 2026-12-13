import {
  ChangeDetectorRef,
  Component,
  ElementRef,
  OnInit,
  ViewChild,
  inject,
} from "@angular/core";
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
  ChevronLeft,
  ChevronRight,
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
  readonly ChevronLeftIcon = ChevronLeft;
  readonly ChevronRightIcon = ChevronRight;

  private readonly fb = inject(FormBuilder);
  private readonly authService = inject(AuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly cdr = inject(ChangeDetectorRef);

  @ViewChild("roleTrack") roleTrackRef?: ElementRef<HTMLElement>;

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

  roleSlideIndex = 0;
  isDraggingRole = false;
  isAnimatingRole = false;
  roleDragOffset = 0;
  roleTrackBasePercent = -100;
  private rolePointerId: number | null = null;
  private roleDragStartX = 0;
  private roleDragStartY = 0;
  private roleAnimFrameId: number | null = null;
  private roleAnimTimer: ReturnType<typeof setTimeout> | null = null;

  roles = [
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

  get activeRoleSlide() {
    return this.roles[this.roleSlideIndex] ?? this.roles[0];
  }

  get visibleRoleSlides() {
    const total = this.roles.length;
    const prevIdx = (this.roleSlideIndex - 1 + total) % total;
    const nextIdx = (this.roleSlideIndex + 1) % total;
    return [
      this.roles[prevIdx],
      this.roles[this.roleSlideIndex] ?? this.roles[0],
      this.roles[nextIdx],
    ];
  }

  get roleTrackTransform(): string {
    return `translateX(calc(${this.roleTrackBasePercent}% + ${this.roleDragOffset}px))`;
  }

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
        this.syncRoleSlideToValue(params["role"]);
      }
    });
  }

  prevRoleSlide(fromOffset = 0): void {
    this.roleSlideIndex =
      (this.roleSlideIndex - 1 + this.roles.length) % this.roles.length;
    this.animateTrackFrom(-200, fromOffset);
  }

  nextRoleSlide(fromOffset = 0): void {
    this.roleSlideIndex = (this.roleSlideIndex + 1) % this.roles.length;
    this.animateTrackFrom(0, fromOffset);
  }

  goToRoleSlide(index: number): void {
    if (
      index < 0 ||
      index >= this.roles.length ||
      index === this.roleSlideIndex
    ) {
      return;
    }
    const directionStart = index > this.roleSlideIndex ? 0 : -200;
    this.roleSlideIndex = index;
    this.animateTrackFrom(directionStart, 0);
  }

  trackByRoleValue(_index: number, slide: { value: string }): string {
    return slide.value;
  }

  selectCarouselRole(): void {
    this.registerForm.controls["role"].setValue(this.activeRoleSlide.value);
  }

  syncRoleSlideToValue(value: string): void {
    const idx = this.roles.findIndex((r) => r.value === value);
    if (idx !== -1) {
      this.roleSlideIndex = idx;
    }
  }

  onRolePointerDown(event: PointerEvent): void {
    if (event.pointerType === "mouse" && event.button !== 0) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (target?.closest("button")) {
      return;
    }
    this.cancelRoleAnimation();
    this.rolePointerId = event.pointerId;
    this.roleDragStartX = event.clientX;
    this.roleDragStartY = event.clientY;
    this.isDraggingRole = false;
    this.roleTrackBasePercent = -100;
    this.roleDragOffset = 0;
  }

  onRolePointerMove(event: PointerEvent): void {
    if (this.rolePointerId !== event.pointerId) {
      return;
    }
    const dx = event.clientX - this.roleDragStartX;
    const dy = event.clientY - this.roleDragStartY;

    if (!this.isDraggingRole) {
      if (Math.abs(dx) <= 8 || Math.abs(dx) <= Math.abs(dy)) {
        return;
      }
      this.isDraggingRole = true;
      try {
        (event.currentTarget as HTMLElement | null)?.setPointerCapture?.(
          event.pointerId,
        );
      } catch {
        // Ignore capture errors for synthetic pointer events.
      }
    }

    const maxDrag = this.roleTrackRef?.nativeElement.clientWidth || 400;
    this.roleDragOffset = Math.max(-maxDrag, Math.min(maxDrag, dx));
  }

  onRolePointerEnd(event: PointerEvent): void {
    if (this.rolePointerId !== event.pointerId) {
      return;
    }
    const offset = this.roleDragOffset;
    const wasDragging = this.isDraggingRole;
    this.rolePointerId = null;
    this.isDraggingRole = false;

    if (!wasDragging) {
      this.roleDragOffset = 0;
      return;
    }

    if (offset <= -40) {
      this.nextRoleSlide(offset);
    } else if (offset >= 40) {
      this.prevRoleSlide(offset);
    } else {
      this.animateTrackFrom(-100, offset);
    }
  }

  private animateTrackFrom(startPercent: number, startOffsetPx: number): void {
    this.cancelRoleAnimation();
    this.isAnimatingRole = false;
    this.roleTrackBasePercent = startPercent;
    this.roleDragOffset = startOffsetPx;
    this.cdr.detectChanges();
    this.roleTrackRef?.nativeElement.getBoundingClientRect();

    const triggerSlide = () => {
      this.roleAnimFrameId = null;
      this.isAnimatingRole = true;
      this.roleTrackBasePercent = -100;
      this.roleDragOffset = 0;
      this.cdr.detectChanges();
      this.roleAnimTimer = setTimeout(() => {
        this.isAnimatingRole = false;
        this.roleAnimTimer = null;
      }, 320);
    };

    if (typeof requestAnimationFrame === "function") {
      this.roleAnimFrameId = requestAnimationFrame(() => triggerSlide());
    } else {
      triggerSlide();
    }
  }

  private cancelRoleAnimation(): void {
    if (
      this.roleAnimFrameId !== null &&
      typeof cancelAnimationFrame === "function"
    ) {
      cancelAnimationFrame(this.roleAnimFrameId);
      this.roleAnimFrameId = null;
    }
    if (this.roleAnimTimer !== null) {
      clearTimeout(this.roleAnimTimer);
      this.roleAnimTimer = null;
    }
    this.isAnimatingRole = false;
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

  private getFirstFormError(): string {
    const c = this.registerForm.controls;
    const reqFields = [
      c["firstName"],
      c["lastName"],
      c["email"],
      c["phone"],
      c["password"],
    ];
    if (reqFields.some((ctrl) => ctrl.hasError("required"))) {
      return "Por favor, completá todos los campos obligatorios.";
    }
    if (
      c["firstName"].hasError("minlength") ||
      c["firstName"].hasError("maxlength") ||
      c["firstName"].hasError("personName")
    ) {
      return `El nombre debe tener entre ${AUTH_INPUT_LIMITS.firstNameMin} y ${AUTH_INPUT_LIMITS.firstNameMax} caracteres válidos.`;
    }
    if (
      c["lastName"].hasError("minlength") ||
      c["lastName"].hasError("maxlength") ||
      c["lastName"].hasError("personName")
    ) {
      return `El apellido debe tener entre ${AUTH_INPUT_LIMITS.lastNameMin} y ${AUTH_INPUT_LIMITS.lastNameMax} caracteres válidos.`;
    }
    if (c["email"].hasError("maxlength")) {
      return `El correo electrónico no puede superar los ${AUTH_INPUT_LIMITS.emailMax} caracteres.`;
    }
    if (c["email"].hasError("email")) {
      return "Por favor, ingresá una dirección de correo electrónico válida.";
    }
    if (this.registerForm.hasError("participantGmail")) {
      return "Los participantes se registran con una cuenta de Gmail (@gmail.com).";
    }
    if (
      c["phone"].hasError("minlength") ||
      c["phone"].hasError("maxlength") ||
      c["phone"].hasError("phone")
    ) {
      return `El teléfono debe tener entre ${AUTH_INPUT_LIMITS.phoneMin} y ${AUTH_INPUT_LIMITS.phoneMax} caracteres numéricos válidos.`;
    }
    if (this.registerForm.hasError("cuitRequired")) {
      return "Las empresas tienen que ingresar su CUIT.";
    }
    if (this.registerForm.hasError("cuitInvalid")) {
      return "El CUIT no es válido. Revisá los 11 dígitos (ej.: 30-12345678-9).";
    }
    if (c["password"].hasError("invalidChars")) {
      return "La contraseña contiene caracteres inválidos.";
    }
    if (c["password"].hasError("minlength")) {
      return `La contraseña debe tener al menos ${AUTH_INPUT_LIMITS.registerPasswordMin} caracteres.`;
    }
    if (c["password"].hasError("maxlength")) {
      return `La contraseña no puede superar los ${AUTH_INPUT_LIMITS.passwordMax} caracteres.`;
    }
    if (c["password"].hasError("missingUpper")) {
      return "La contraseña debe incluir al menos una letra mayúscula.";
    }
    if (c["password"].hasError("missingLower")) {
      return "La contraseña debe incluir al menos una letra minúscula.";
    }
    if (c["password"].hasError("missingSpecial")) {
      return "La contraseña debe incluir al menos un carácter especial (ej: !@#$%^&*).";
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

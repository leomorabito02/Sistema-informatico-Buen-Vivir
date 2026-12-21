import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import { FormsModule } from "@angular/forms";
import { catchError, firstValueFrom, of } from "rxjs";
import {
  LucideAngularModule,
  Eye,
  EyeOff,
  Sprout,
  Handshake,
  BookOpen,
  FileText,
  Building2,
  ShieldCheck,
} from "lucide-angular";
import { TableModule } from "primeng/table";
import { ButtonModule } from "primeng/button";
import { TagModule } from "primeng/tag";
import { InputTextModule } from "primeng/inputtext";
import { CardModule } from "primeng/card";
import { DialogModule } from "primeng/dialog";
import { ToastModule } from "primeng/toast";
import { ConfirmDialogModule } from "primeng/confirmdialog";
import { ConfirmationService, MessageService } from "primeng/api";
import { ProgressSpinnerModule } from "primeng/progressspinner";
import { SkeletonModule } from "primeng/skeleton";
import { AuthService } from "../../../services/auth.service";
import { UsersService } from "../../../services/users.service";
import { EducationService } from "../../../services/education.service";
import {
  ContenidoDocente,
  ContenidosService,
  EstadoModeracion,
} from "../../../services/contenidos.service";
import { JobOffer, JobOfferService } from "../../../services/job-offer.service";
import { User } from "../../../core/models/auth.model";
import { Router } from "@angular/router";
import { ErrorStateComponent } from "../../../shared/components/error-state.component";
import { RxResumeService } from "../../../services/rxresume.service";
import { ImageService } from "../../../services/image.service";
import { UserDataReportService } from "../../../services/user-data-report.service";
import { InAppNotificationService } from "../../../services/in-app-notification.service";
import { resolveHttpErrorMessage } from "../../../shared/utils/error-messages.util";
import { validarFotoPerfil } from "../../../shared/utils/foto-perfil";
import {
  AUTH_INPUT_LIMITS,
  sanitizeEmailInput,
  sanitizePhoneInput,
  sanitizeTextInput,
} from "../../../shared/utils/auth-input";
import {
  RoleCarouselComponent,
  RoleCarouselItem,
} from "../../../shared/components/role-carousel/role-carousel.component";
import { AsistenciaPersonalPanelComponent } from "../../../shared/components/asistencia-personal-panel/asistencia-personal-panel.component";

export interface DashboardUser {
  id: string;
  name: string;
  email: string;
  phone: string;
  role: string;
  status: string; // 'Activo' | 'Pendiente' | 'Bloqueado'
  roleApprovalStatus?: string; // 'approved' | 'pending' | 'rejected'
  image_url?: string;
  originalUser?: any; // To store full backend data if needed
  profileData?: any; // Full profile data fetched on demand
  coursesList?: any[]; // Enrolled courses or taught courses
}

/** Valor del selector para el docente externo (role_teacher + is_external). */
export const ROLE_TEACHER_EXTERNAL = "role_teacher_external";

const NEW_ROLE_LABELS: Record<string, string> = {
  role_participant: "Participante",
  role_volunteer: "Voluntario",
  role_company: "Empresa",
  role_teacher: "Docente",
  [ROLE_TEACHER_EXTERNAL]: "Docente externo",
  role_admin: "Responsable (administración)",
};

export type NewUserRoleCard = RoleCarouselItem;

export const NEW_USER_ROLE_CARDS: NewUserRoleCard[] = [
  {
    label: "Participante",
    value: "role_participant",
    icon: Sprout,
    badge: "Acceso inmediato",
    summary: "Para quienes necesiten acompañamiento integral.",
    capabilities: [
      "Inscribirse a cursos y talleres gratuitos",
      "Armar su CV y postularse a ofertas laborales",
      "Recibir acompañamiento personalizado (requiere Gmail, DNI y dirección)",
    ],
  },
  {
    label: "Voluntario",
    value: "role_volunteer",
    icon: Handshake,
    badge: "Gestión comunitaria",
    summary: "Para quienes colaboran acompañando a la comunidad.",
    capabilities: [
      "Acompañar a participantes y gestionar sus perfiles",
      "Colaborar en la organización de cursos y asistencias",
      "Dar de alta participantes y apoyar campañas del centro",
    ],
  },
  {
    label: "Docente",
    value: "role_teacher",
    icon: BookOpen,
    badge: "Portal educativo",
    summary: "Para docentes que dictan formaciones en el centro.",
    capabilities: [
      "Dictar cursos y talleres dentro de la plataforma",
      "Registrar asistencias y evaluar entregas de alumnos",
      "Compartir materiales educativos con sus cursos",
    ],
  },
  {
    label: "Docente externo",
    value: ROLE_TEACHER_EXTERNAL,
    icon: FileText,
    badge: "Biblioteca abierta",
    summary: "Para docentes que aportan recursos a la biblioteca pública.",
    capabilities: [
      "Subir guías y recursos gratuitos a la biblioteca pública",
      "Las publicaciones quedan sujetas a moderación editorial",
      "Administrar sus materiales enviados",
    ],
  },
  {
    label: "Empresa",
    value: "role_company",
    icon: Building2,
    badge: "Vinculación laboral",
    summary: "Para organizaciones que ofrecen empleo o pasantías.",
    capabilities: [
      "Publicar búsquedas laborales y pasantías",
      "Conectar con participantes capacitados del centro",
      "Gestionar sus ofertas activas y postulaciones",
    ],
  },
  {
    label: "Responsable",
    value: "role_admin",
    icon: ShieldCheck,
    badge: "Administración total",
    summary: "Para responsables de la gestión integral del centro.",
    capabilities: [
      "Administrar usuarios, aprobar cuentas y asignar roles",
      "Moderar y publicar cursos, biblioteca y campañas",
      "Acceder a métricas globales, reportes y auditoría",
    ],
  },
];

export type NewUserFieldName =
  | "first_name"
  | "last_name"
  | "email"
  | "phone"
  | "password"
  | "role_id"
  | "dni"
  | "address";

export type NewUserValidationErrors = Partial<Record<NewUserFieldName, string>>;

export type EditUserFieldName =
  | "first_name"
  | "last_name"
  | "phone"
  | "dni"
  | "birthdate"
  | "address"
  | "emergency_contact_name"
  | "emergency_contact_phone"
  | "business_name"
  | "cuit"
  | "specialization";

export type EditUserValidationErrors = Partial<
  Record<EditUserFieldName, string>
>;

const EDIT_BUSINESS_NAME_MAX = 120;
const EDIT_SPECIALIZATION_MAX = 120;
const EDIT_CUIT_PATTERN = /^\d{2}-?\d{8}-?\d$/;

const USER_STATUS_LABELS: Record<string, string> = {
  active: "Activo",
  activo: "Activo",
  blocked: "Bloqueado",
  bloqueado: "Bloqueado",
  suspended: "Bloqueado",
  suspendido: "Bloqueado",
  pending: "Pendiente",
  pendiente: "Pendiente",
  inactive: "Inactivo",
  inactivo: "Inactivo",
};

const APPROVAL_STATUS_LABELS: Record<string, string> = {
  pending: "Pendiente",
  pendiente: "Pendiente",
  approved: "Aprobado",
  accepted: "Aprobado",
  aprobado: "Aprobado",
  aceptado: "Aprobado",
  rejected: "Rechazado",
  rechazado: "Rechazado",
};

const GENDER_LABELS: Record<string, string> = {
  male: "Masculino",
  masculino: "Masculino",
  female: "Femenino",
  femenino: "Femenino",
  other: "Otro",
  otro: "Otro",
  prefer_not_to_say: "Prefiero no decirlo",
  "prefiero no decirlo": "Prefiero no decirlo",
};

/** Translates backend user status codes into Spanish display labels. */
export function formatUserStatusLabel(raw?: string | null): string {
  const key = String(raw ?? "")
    .trim()
    .toLowerCase();
  if (!key) return "-";
  return USER_STATUS_LABELS[key] ?? String(raw);
}

/** Translates backend role approval status codes into Spanish display labels. */
export function formatApprovalStatusLabel(raw?: string | null): string {
  const key = String(raw ?? "")
    .trim()
    .toLowerCase();
  if (!key) return "-";
  return APPROVAL_STATUS_LABELS[key] ?? String(raw);
}

/** Translates backend gender values into Spanish display labels. */
export function formatGenderLabel(raw?: string | null): string {
  const key = String(raw ?? "")
    .trim()
    .toLowerCase();
  if (!key) return "";
  return GENDER_LABELS[key] ?? String(raw);
}

function validateBirthdate(rawDate: string | undefined): string | undefined {
  const value = String(rawDate ?? "").trim();
  if (!value) {
    return "La fecha de nacimiento es obligatoria.";
  }
  const parsed = new Date(`${value}T00:00:00`);
  if (Number.isNaN(parsed.getTime())) {
    return "Ingresá una fecha de nacimiento válida.";
  }
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  if (parsed > today) {
    return "La fecha de nacimiento no puede ser futura.";
  }
  if (parsed.getFullYear() < 1900) {
    return "Ingresá un año válido (1900 o posterior).";
  }
  return undefined;
}

function validateCuit(rawCuit: string | undefined): string | undefined {
  const value = String(rawCuit ?? "").trim();
  if (!value) {
    return "El CUIT es obligatorio.";
  }
  if (!EDIT_CUIT_PATTERN.test(value)) {
    return "Ingresá un CUIT válido (11 dígitos, ej: 30-71234567-8).";
  }
  return undefined;
}

function validateOptionalText(
  rawValue: string | undefined,
  max: number,
  label: string,
): string | undefined {
  const value = String(rawValue ?? "").trim();
  if (!value) return undefined;
  if (value.length > max) {
    return `${label} no puede superar los ${max} caracteres.`;
  }
  if (
    NEW_USER_CONTROL_CHARS.test(value) ||
    NEW_USER_DISALLOWED_TEXT_CHARS.test(value)
  ) {
    return `${label} contiene caracteres no permitidos.`;
  }
  return undefined;
}

function validateEditParticipantFields(
  form: Record<string, any>,
  assign: (field: EditUserFieldName, message?: string) => void,
): void {
  const dni = String(form["dni"] ?? "").trim();
  if (dni) {
    assign("dni", validateNewUserDni(dni));
  }
  assign("birthdate", validateBirthdate(form["birthdate"]));
  const address = String(form["address"] ?? "").trim();
  if (address) {
    assign("address", validateNewUserAddress(address));
  }
  assign(
    "emergency_contact_name",
    validateOptionalText(
      form["emergency_contact_name"],
      AUTH_INPUT_LIMITS.firstNameMax + AUTH_INPUT_LIMITS.lastNameMax,
      "El nombre de emergencia",
    ),
  );
  const emergencyPhone = String(form["emergency_contact_phone"] ?? "").trim();
  if (emergencyPhone) {
    assign("emergency_contact_phone", validateNewUserPhone(emergencyPhone));
  }
}

/** Validates edit user modal fields according to the target user role. */
export function validateEditUserForm(
  form: Record<string, any>,
  roleId?: string,
): EditUserValidationErrors {
  const errors: EditUserValidationErrors = {};
  const assign = (field: EditUserFieldName, message?: string) => {
    if (message) errors[field] = message;
  };

  assign(
    "first_name",
    validatePersonNameField(
      form["first_name"],
      AUTH_INPUT_LIMITS.firstNameMin,
      AUTH_INPUT_LIMITS.firstNameMax,
      "El nombre es obligatorio.",
    ),
  );
  assign(
    "last_name",
    validatePersonNameField(
      form["last_name"],
      AUTH_INPUT_LIMITS.lastNameMin,
      AUTH_INPUT_LIMITS.lastNameMax,
      "El apellido es obligatorio.",
    ),
  );
  assign("phone", validateNewUserPhone(form["phone"]));

  if (roleId === "role_participant") {
    validateEditParticipantFields(form, assign);
  } else if (roleId === "role_company") {
    assign(
      "business_name",
      validatePersonNameField(
        form["business_name"],
        2,
        EDIT_BUSINESS_NAME_MAX,
        "La razón social es obligatoria.",
      ),
    );
    assign("cuit", validateCuit(form["cuit"]));
  } else if (roleId === "role_teacher") {
    assign(
      "specialization",
      validateOptionalText(
        form["specialization"],
        EDIT_SPECIALIZATION_MAX,
        "La especialización",
      ),
    );
  }

  return errors;
}

export interface PasswordRequirementsState {
  minLength: boolean;
  maxLength: boolean;
  hasUpper: boolean;
  hasLower: boolean;
  hasSpecial: boolean;
  noNullByte: boolean;
}

const NEW_USER_ADDRESS_MAX = 200;
const NEW_USER_DNI_MAX = 8;
const NEW_USER_CONTROL_CHARS = /[\u0000-\u001F\u007F]/;
const NEW_USER_DISALLOWED_TEXT_CHARS = /[<>{}[\]]/;
const NEW_USER_PHONE_PATTERN = /^[0-9+\-()\s]{6,20}$/;

function isValidEmailAddress(email: string): boolean {
  if (/\s/.test(email)) return false;
  const atIndex = email.indexOf("@");
  if (atIndex <= 0 || atIndex !== email.lastIndexOf("@")) return false;
  const domain = email.slice(atIndex + 1);
  const dotIndex = domain.indexOf(".");
  return dotIndex > 0 && dotIndex < domain.length - 1;
}

function validatePersonNameField(
  rawValue: string | undefined,
  min: number,
  max: number,
  requiredMessage: string,
): string | undefined {
  const value = String(rawValue ?? "").trim();
  if (!value) {
    return requiredMessage;
  }
  const invalidLength = value.length < min || value.length > max;
  const invalidChars =
    NEW_USER_CONTROL_CHARS.test(value) ||
    NEW_USER_DISALLOWED_TEXT_CHARS.test(value) ||
    !/\p{L}/u.test(value);
  if (invalidLength || invalidChars) {
    return `Entre ${min} y ${max} caracteres válidos.`;
  }
  return undefined;
}

function validateNewUserEmail(
  rawEmail: string | undefined,
  roleId: string | undefined,
): string | undefined {
  const email = String(rawEmail ?? "")
    .trim()
    .toLowerCase();
  if (!email) {
    return "El correo electrónico es obligatorio.";
  }
  if (email.length > AUTH_INPUT_LIMITS.emailMax) {
    return `El correo electrónico no puede superar los ${AUTH_INPUT_LIMITS.emailMax} caracteres.`;
  }
  if (!isValidEmailAddress(email)) {
    return "Ingresá una dirección de correo electrónico válida.";
  }
  if (roleId === "role_participant" && !email.endsWith("@gmail.com")) {
    return "El correo del participante tiene que ser una cuenta de Gmail (@gmail.com).";
  }
  return undefined;
}

function validateNewUserPhone(
  rawPhone: string | undefined,
): string | undefined {
  const phone = String(rawPhone ?? "").trim();
  if (!phone) {
    return "El teléfono es obligatorio.";
  }
  const phoneDigits = phone.replace(/\D/g, "").length;
  if (
    !NEW_USER_PHONE_PATTERN.test(phone) ||
    phoneDigits < AUTH_INPUT_LIMITS.phoneMin
  ) {
    return `Ingresá un teléfono válido (${AUTH_INPUT_LIMITS.phoneMin} a ${AUTH_INPUT_LIMITS.phoneMax} caracteres numéricos, sin letras).`;
  }
  return undefined;
}

function validateNewUserPassword(
  rawPassword: string | undefined,
): string | undefined {
  const password = String(rawPassword ?? "");
  if (!password) {
    return "La contraseña es obligatoria.";
  }
  const pwd = evaluatePasswordRequirements(password);
  if (!pwd.noNullByte) return "La contraseña contiene caracteres inválidos.";
  if (!pwd.minLength) {
    return `La contraseña debe tener al menos ${AUTH_INPUT_LIMITS.registerPasswordMin} caracteres.`;
  }
  if (!pwd.maxLength) {
    return `La contraseña no puede superar los ${AUTH_INPUT_LIMITS.passwordMax} caracteres.`;
  }
  if (!pwd.hasUpper) return "Debe incluir al menos una letra mayúscula.";
  if (!pwd.hasLower) return "Debe incluir al menos una letra minúscula.";
  if (!pwd.hasSpecial) {
    return "Debe incluir al menos un carácter especial (ej: !@#$%^&*).";
  }
  return undefined;
}

function validateNewUserRole(
  roleId: string,
  availableRoles?: string[],
): string | undefined {
  if (!roleId) {
    return "Seleccioná un rol para continuar.";
  }
  if (availableRoles?.length && !availableRoles.includes(roleId)) {
    return "El rol seleccionado no está permitido.";
  }
  return undefined;
}

function validateNewUserDni(rawDni: string | undefined): string | undefined {
  const dni = String(rawDni ?? "").trim();
  if (!/^\d{7,8}$/.test(dni)) {
    return "El DNI es obligatorio y debe tener 7 u 8 números, sin puntos.";
  }
  return undefined;
}

function validateNewUserAddress(
  rawAddress: string | undefined,
): string | undefined {
  const address = String(rawAddress ?? "").trim();
  if (address.length < 3) {
    return "La dirección es obligatoria (mínimo 3 caracteres).";
  }
  if (address.length > NEW_USER_ADDRESS_MAX) {
    return `La dirección no puede superar los ${NEW_USER_ADDRESS_MAX} caracteres.`;
  }
  return undefined;
}

/** Evaluates password complexity requirements matching auth backend rules. */
export function evaluatePasswordRequirements(
  password: unknown,
): PasswordRequirementsState {
  const value = typeof password === "string" ? password : "";
  return {
    minLength: value.length >= AUTH_INPUT_LIMITS.registerPasswordMin,
    maxLength:
      value.length > 0 && value.length <= AUTH_INPUT_LIMITS.passwordMax,
    hasUpper: /[A-Z]/.test(value),
    hasLower: /[a-z]/.test(value),
    hasSpecial: /[^a-zA-Z0-9]/.test(value),
    noNullByte: !value.includes("\0"),
  };
}

/**
 * Validates the new-user modal fields against the same constraints enforced by
 * `register` and the `auth` backend (`CreateUserRequest` + `validateParticipantAccount`).
 */
export function validateNewUserForm(
  form: {
    first_name?: string;
    last_name?: string;
    email?: string;
    phone?: string;
    password?: string;
    role_id?: string;
    dni?: string;
    address?: string;
  },
  availableRoles?: string[],
): NewUserValidationErrors {
  const errors: NewUserValidationErrors = {};
  const roleId = String(form.role_id ?? "").trim();

  const assign = (field: NewUserFieldName, message?: string) => {
    if (message) errors[field] = message;
  };

  assign(
    "first_name",
    validatePersonNameField(
      form.first_name,
      AUTH_INPUT_LIMITS.firstNameMin,
      AUTH_INPUT_LIMITS.firstNameMax,
      "El nombre es obligatorio.",
    ),
  );
  assign(
    "last_name",
    validatePersonNameField(
      form.last_name,
      AUTH_INPUT_LIMITS.lastNameMin,
      AUTH_INPUT_LIMITS.lastNameMax,
      "El apellido es obligatorio.",
    ),
  );
  assign("email", validateNewUserEmail(form.email, roleId));
  assign("phone", validateNewUserPhone(form.phone));
  assign("password", validateNewUserPassword(form.password));
  assign("role_id", validateNewUserRole(roleId, availableRoles));

  if (roleId === "role_participant") {
    assign("dni", validateNewUserDni(form.dni));
    assign("address", validateNewUserAddress(form.address));
  }

  return errors;
}

@Component({
  selector: "app-usuarios",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    LucideAngularModule,
    TableModule,
    ButtonModule,
    TagModule,
    InputTextModule,
    CardModule,
    DialogModule,
    ToastModule,
    ConfirmDialogModule,
    ErrorStateComponent,
    ProgressSpinnerModule,
    SkeletonModule,
    RoleCarouselComponent,
    AsistenciaPersonalPanelComponent,
  ],
  providers: [MessageService, ConfirmationService],
  templateUrl: "./usuarios.component.html",
  styleUrls: ["./usuarios.component.css"],
})
export class UsuariosComponent implements OnInit {
  readonly ROLE_TEACHER_EXTERNAL = ROLE_TEACHER_EXTERNAL;
  readonly limits = AUTH_INPUT_LIMITS;
  readonly addressMaxLength = NEW_USER_ADDRESS_MAX;
  readonly dniMaxLength = NEW_USER_DNI_MAX;
  readonly businessNameMaxLength = EDIT_BUSINESS_NAME_MAX;
  readonly specializationMaxLength = EDIT_SPECIALIZATION_MAX;
  readonly todayIsoDate = new Date().toISOString().split("T")[0];
  readonly EyeIcon = Eye;
  readonly EyeOffIcon = EyeOff;

  private readonly authService = inject(AuthService);
  private readonly usersService = inject(UsersService);
  private readonly educationService = inject(EducationService);
  private readonly contenidosService = inject(ContenidosService, {
    optional: true,
  });
  private readonly jobOfferService = inject(JobOfferService, {
    optional: true,
  });
  private readonly router = inject(Router);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  /** Filas de muestra para el skeleton de la tabla. */
  readonly skeletonRows = [0, 1, 2, 3, 4, 5];

  /** Carga inicial de la lista (para skeleton y estado de error). */
  loading = true;
  loadError = "";
  private readonly rxResumeService = inject(RxResumeService);
  private readonly imageService = inject(ImageService);
  private readonly userDataReportService = inject(UserDataReportService);
  private readonly inAppNotifications = inject(InAppNotificationService, {
    optional: true,
  });

  isExportingUserData = false;
  showPersonalAttendanceModal = false;
  attendanceParticipantId = "";
  attendanceParticipantName = "";

  searchTerm: string = "";
  /** Mostrar solo las cuentas pendientes de aprobación (HU-12, HU-38). */
  soloPendientes = false;
  private busquedaTimer?: ReturnType<typeof setTimeout>;
  selectedRole: string = "Todos los roles";
  currentUserRoleId: string = "";
  currentUserId: string = "";
  isVolunteerOnly: boolean = false;

  readonly rolesList: string[] = [
    "Todos los roles",
    "Participante",
    "Voluntario",
    "Docente",
    "Responsable",
    "Empresa",
  ];

  showNewUserModal: boolean = false;
  showNewUserPassword: boolean = false;
  newUserSubmitted: boolean = false;
  newUserTouched: Partial<Record<NewUserFieldName, boolean>> = {};
  newUserForm: any = {
    first_name: "",
    last_name: "",
    email: "",
    phone: "",
    password: "",
    role_id: "",
    dni: "",
    address: "",
  };
  availableNewRoles: string[] = [];
  availableNewRoleCards: NewUserRoleCard[] = [];
  /** approval_status con el que se abrió la edición (para saber si cambió). */
  originalApprovalStatus = "";
  editUserSubmitted = false;
  editUserTouched: Partial<Record<EditUserFieldName, boolean>> = {};

  users: DashboardUser[] = [];
  filteredUsers: DashboardUser[] = [];

  showDetailModal: boolean = false;
  showEditModal: boolean = false;
  selectedUser: DashboardUser | null = null;
  externalTeacherMaterials: ContenidoDocente[] = [];
  loadingExternalMaterials = false;
  companyActiveOffers: JobOffer[] = [];
  loadingCompanyOffers = false;
  editForm: any = {};
  participantDocuments: any[] = [];
  uploadingDocument: boolean = false;
  editingDocId: string | null = null;
  editingDocName: string = "";
  editingDocFile: File | null = null;

  ngOnInit() {
    this.checkCurrentUserPermissions();
  }

  /** "approved" o "rejected" si la edición decide sobre una cuenta pendiente. */
  approvalDecision(): "approved" | "rejected" | null {
    const nuevo = this.editForm?.approval_status;
    if (!this.isRolePending(this.originalApprovalStatus)) return null;
    return nuevo === "approved" || nuevo === "rejected" ? nuevo : null;
  }

  isRolePending(status?: string): boolean {
    if (!status) return false;
    const s = status.toLowerCase();
    return s === "pending" || s === "pendiente";
  }

  private checkCurrentUserPermissions() {
    this.authService.isAuthenticated().subscribe({
      next: (me) => {
        this.currentUserId = me.user?.user_id || (me as any).user_id || "";
        const roleId = (me.role_id ?? me.user?.role_id ?? "").toLowerCase();
        this.currentUserRoleId = roleId;
        this.isVolunteerOnly =
          roleId === "role_volunteer" ||
          roleId === "voluntario" ||
          roleId === "volunteer";

        this.loadUsers();
      },
      error: () => {
        // Fallback for standalone/demo execution
        this.loadUsers();
      },
    });
  }

  /** Reintento desde el estado de error. */
  reload() {
    this.loadUsers();
  }

  private loadUsers() {
    this.loading = true;
    this.loadError = "";
    this.usersService.listUsers({ q: this.searchTerm }).subscribe({
      next: (data: User[]) => {
        this.users = (data ?? []).map((u) => this.mapUserToDashboardUser(u));
        this.loading = false;
        this.filterUsers();
      },
      error: (err) => {
        console.error("Error loading users:", err);
        this.loading = false;
        this.loadError =
          err?.message || "No se pudo obtener el listado de usuarios.";
        this.users = [];
        this.filterUsers();
      },
    });
  }

  private mapUserToDashboardUser(u: User): DashboardUser {
    const roleName = this.formatRoleName(u.role?.name ?? u.role_id);
    const fullName =
      `${u.first_name || ""} ${u.last_name || ""}`.trim() || u.email;

    // Real status mapped to Spanish for UI
    const displayStatus = formatUserStatusLabel(u.status);

    return {
      id: u.user_id,
      name: fullName,
      email: u.email || "-",
      phone: u.phone || "-",
      role: roleName,
      status: displayStatus,
      roleApprovalStatus: (u as any).role_approval_status,
      image_url: u.image_url,
      originalUser: u,
    };
  }

  private formatRoleName(roleRaw: string): string {
    if (!roleRaw) return "Participante";
    const r = roleRaw.toLowerCase();
    if (r.includes("admin") || r.includes("responsable")) return "Responsable";
    if (r.includes("teacher") || r.includes("docente")) return "Docente";
    if (r.includes("volunteer") || r.includes("voluntari")) return "Voluntario";
    if (r.includes("company") || r.includes("empresa")) return "Empresa";
    return "Participante";
  }

  /**
   * El texto lo busca auth-service (`?q=`: nombre, apellido, email o
   * teléfono). Acá solo se espera a que se deje de tipear para no pedir
   * la lista en cada tecla.
   */
  buscar() {
    clearTimeout(this.busquedaTimer);
    this.busquedaTimer = setTimeout(() => this.loadUsers(), 300);
  }

  /** Filtros sobre la lista que ya mandó auth-service: excluye al usuario actual, rol elegido y restricción del voluntario. */
  filterUsers() {
    const roleFilter = this.selectedRole;

    this.filteredUsers = this.users.filter((u) => {
      // 0. Exclude the currently logged-in user from the management table
      if (this.currentUserId && u.id === this.currentUserId) {
        return false;
      }

      // 1. Volunteer role restriction enforcement
      if (this.isVolunteerOnly && u.role !== "Participante") {
        return false;
      }

      // 2. Solo pendientes de aprobación
      if (this.soloPendientes && !this.isRolePending(u.roleApprovalStatus)) {
        return false;
      }

      // 3. Dropdown role filter
      return roleFilter === "Todos los roles" || u.role === roleFilter;
    });
  }

  get newUserErrors(): NewUserValidationErrors {
    return validateNewUserForm(this.newUserForm, this.availableNewRoles);
  }

  get newUserPasswordRequirements(): PasswordRequirementsState {
    return evaluatePasswordRequirements(this.newUserForm.password);
  }

  get isNewUserFormValid(): boolean {
    return Object.keys(this.newUserErrors).length === 0;
  }

  markNewUserTouched(field: NewUserFieldName): void {
    this.newUserTouched[field] = true;
  }

  showNewUserFieldError(field: NewUserFieldName): boolean {
    return Boolean(
      this.newUserErrors[field] &&
      (this.newUserSubmitted || this.newUserTouched[field]),
    );
  }

  toggleNewUserPasswordVisibility(): void {
    this.showNewUserPassword = !this.showNewUserPassword;
  }

  onNewUserRoleSelected(roleId: string): void {
    this.newUserForm.role_id = roleId;
    this.markNewUserTouched("role_id");
  }

  openNewUserModal() {
    this.showNewUserPassword = false;
    this.newUserSubmitted = false;
    this.newUserTouched = {};

    if (this.isVolunteerOnly) {
      // auth-service solo deja al voluntario crear participantes (HU-07):
      // ofrecer otros roles terminaba en un error al guardar.
      this.availableNewRoles = ["role_participant"];
    } else {
      this.availableNewRoles = [
        "role_participant",
        "role_volunteer",
        "role_teacher",
        ROLE_TEACHER_EXTERNAL,
        "role_company",
        "role_admin",
      ];
    }

    this.availableNewRoleCards = NEW_USER_ROLE_CARDS.filter((card) =>
      this.availableNewRoles.includes(card.value),
    );

    this.newUserForm = {
      first_name: "",
      last_name: "",
      email: "",
      phone: "",
      password: "",
      role_id: this.availableNewRoles[0] ?? "",
      dni: "",
      address: "",
    };

    this.showNewUserModal = true;
  }

  /** Nombre visible del rol en el alta. */
  newRoleLabel(roleId: string): string {
    return NEW_ROLE_LABELS[roleId] ?? this.formatRoleName(roleId);
  }

  formatUserStatus(raw?: string | null): string {
    return formatUserStatusLabel(raw);
  }

  formatApprovalStatus(raw?: string | null): string {
    return formatApprovalStatusLabel(raw);
  }

  formatGender(raw?: string | null): string {
    return formatGenderLabel(raw);
  }

  get editUserErrors(): EditUserValidationErrors {
    if (this.approvalDecision() === "rejected") {
      return {};
    }
    return validateEditUserForm(
      this.editForm,
      this.selectedUser?.originalUser?.role_id,
    );
  }

  get isEditUserFormValid(): boolean {
    return Object.keys(this.editUserErrors).length === 0;
  }

  markEditUserTouched(field: EditUserFieldName): void {
    this.editUserTouched[field] = true;
  }

  showEditUserFieldError(field: EditUserFieldName): boolean {
    return Boolean(
      this.editUserErrors[field] &&
      (this.editUserSubmitted || this.editUserTouched[field]),
    );
  }

  submitEdit(): void {
    this.editUserSubmitted = true;
    const errors = this.editUserErrors;
    const firstError = Object.values(errors)[0];
    if (firstError) {
      this.messages.add({
        severity: "warn",
        summary: "Revisá los datos del usuario",
        detail: firstError,
      });
      return;
    }
    this.saveEdit();
  }

  createUser() {
    this.newUserSubmitted = true;

    if (
      !String(this.newUserForm.first_name ?? "").trim() ||
      !String(this.newUserForm.last_name ?? "").trim() ||
      !String(this.newUserForm.email ?? "").trim() ||
      !String(this.newUserForm.phone ?? "").trim() ||
      !this.newUserForm.password ||
      !this.newUserForm.role_id
    ) {
      this.messages.add({
        severity: "warn",
        summary: "Faltan datos",
        detail: "Completar todos los campos obligatorios para continuar",
      });
      return;
    }

    const participantError = validateNewParticipant(this.newUserForm);
    if (participantError) {
      this.messages.add({
        severity: "warn",
        summary: "Faltan datos del participante",
        detail: participantError,
      });
      return;
    }

    const validationErrors = validateNewUserForm(
      this.newUserForm,
      this.availableNewRoles,
    );
    const firstError = Object.values(validationErrors)[0];
    if (firstError) {
      this.messages.add({
        severity: "warn",
        summary: "Revisá los datos del usuario",
        detail: firstError,
      });
      return;
    }

    // "Docente externo" no es un rol aparte: es role_teacher con
    // is_external (columna que ya existe en teachers).
    const esExterno = this.newUserForm.role_id === ROLE_TEACHER_EXTERNAL;
    const payload: Record<string, string | boolean> = {
      first_name: sanitizeTextInput(this.newUserForm.first_name),
      last_name: sanitizeTextInput(this.newUserForm.last_name),
      email: sanitizeEmailInput(this.newUserForm.email),
      phone: sanitizePhoneInput(this.newUserForm.phone),
      password: this.newUserForm.password,
      role_id: esExterno ? "role_teacher" : this.newUserForm.role_id,
    };
    if (esExterno) payload["is_external"] = true;
    if (this.newUserForm.role_id === "role_participant") {
      payload["dni"] = String(this.newUserForm.dni ?? "").trim();
      payload["address"] = sanitizeTextInput(this.newUserForm.address);
    }

    this.usersService.createUser(payload).subscribe({
      next: () => {
        this.messages.add({
          severity: "success",
          summary: "Listo",
          detail: "Usuario creado correctamente",
        });
        this.showNewUserModal = false;
        this.loadUsers();
      },
      error: (err: any) => {
        console.error("Error creating user:", err);
        const errorMsg =
          err.message ||
          err.error?.message ||
          err.error?.error ||
          "Hubo un error al crear el usuario. Por favor verifica los datos e intentalo de nuevo.";
        this.messages.add({
          severity: "error",
          summary: "No se pudo crear el usuario",
          detail: errorMsg,
        });
      },
    });
  }

  openUserDetail(user: DashboardUser) {
    this.selectedUser = user;
    this.fetchUserDetails(user, false, () => {
      this.showDetailModal = true;
    });
  }

  openEditUser(user: DashboardUser, event: Event) {
    event.stopPropagation();

    // Verificación de seguridad: Voluntarios solo pueden editar participantes
    if (
      this.isVolunteerOnly &&
      user.originalUser?.role_id !== "role_participant"
    ) {
      this.messages.add({
        severity: "info",
        summary: "Sin permiso",
        detail: "Como voluntario solo podés editar participantes.",
      });
      return;
    }

    this.showDetailModal = false;
    this.selectedUser = user;
    this.cancelEditDocument();
    this.editUserSubmitted = false;
    this.editUserTouched = {};

    const rawStatus = String(user.originalUser?.status || "active")
      .trim()
      .toLowerCase();
    const userStatusRaw =
      rawStatus === "blocked" || rawStatus === "suspended"
        ? "blocked"
        : "active";
    this.editForm = {
      first_name: user.originalUser?.first_name || "",
      last_name: user.originalUser?.last_name || "",
      phone: user.originalUser?.phone || "",
      status: userStatusRaw,
    };

    this.fetchUserDetails(user, true, () => {
      this.showEditModal = true;
    });
  }

  private fetchUserDetails(
    user: DashboardUser,
    populateEditForm: boolean = false,
    onComplete?: () => void,
  ) {
    if (!user.originalUser?.user_id) {
      if (onComplete) onComplete();
      return;
    }
    const userId = user.originalUser.user_id;
    const isParticipant =
      user.originalUser.role_id === "role_participant" ||
      user.role === "Participante";
    const isTeacher = user.originalUser.role_id === "role_teacher";
    const isCompany = user.originalUser.role_id === "role_company";

    this.externalTeacherMaterials = [];
    this.loadingExternalMaterials = false;
    this.companyActiveOffers = [];
    this.loadingCompanyOffers = false;

    this.usersService.getUserProfile(userId).subscribe({
      next: (profile) => {
        user.profileData = profile;
        if (populateEditForm && profile.role_data) {
          // Fusionar los datos del rol en el editForm para los inputs correspondientes
          this.editForm = {
            ...this.editForm,
            ...profile.role_data,
          };

          // "accepted" es el valor legado de aprobación (hay perfiles
          // guardados así); el select solo ofrece "approved".
          if (this.editForm.approval_status === "accepted") {
            this.editForm.approval_status = "approved";
          }
          this.originalApprovalStatus = this.editForm.approval_status ?? "";

          if (this.editForm.birthdate) {
            this.editForm.birthdate = new Date(this.editForm.birthdate)
              .toISOString()
              .split("T")[0];
          }
        }

        const participantId = profile.role_data?.participant_id;
        if (participantId) {
          this.usersService.getParticipantDocuments(participantId).subscribe({
            next: (docs) => (this.participantDocuments = docs || []),
            error: (err) => console.error("Error fetching docs", err),
          });
        } else {
          this.participantDocuments = [];
        }

        if (isParticipant) {
          this.loadParticipantEnrollments(user, participantId || userId);
          this.rxResumeService.getUserResumeByAdmin(userId).subscribe({
            next: (resume) => {
              const cvPic = resume?.data?.basics?.picture;
              if (cvPic) {
                user.image_url = cvPic;
                if (user.profileData?.role_data) {
                  user.profileData.role_data.image_url = cvPic;
                }
                if (populateEditForm) {
                  this.editForm.image_url = cvPic;
                }
              }
            },
            error: () => {},
          });
        }

        if (isTeacher) {
          this.loadTeacherResources(user, userId);
        }

        if (isCompany) {
          this.loadCompanyActiveOffers(user, userId);
        }

        if (onComplete) onComplete();
      },
      error: (err) => {
        console.error("Error fetching user profile:", err);
        if (isParticipant) {
          this.loadParticipantEnrollments(user, userId);
        }
        if (isTeacher) {
          this.loadTeacherResources(user, userId);
        }
        if (isCompany) {
          this.loadCompanyActiveOffers(user, userId);
        }
        if (onComplete) onComplete();
      },
    });
  }

  /** Returns whether the given user has the company role. */
  isCompanyUser(user: DashboardUser | null): boolean {
    return user?.originalUser?.role_id === "role_company";
  }

  /** Navigates from the user detail modal to the course detail page for the current role. */
  navigateToCourse(item: {
    id?: string;
    cursoId?: string;
    curso_id?: string;
  }): void {
    const courseId = String(
      item?.cursoId ?? item?.curso_id ?? item?.id ?? "",
    ).trim();
    if (!courseId) return;
    this.showDetailModal = false;
    void this.router.navigate(["/dashboard/cursos", courseId]);
  }

  /** Navigates from an external teacher's detail modal to the community library moderation view. */
  navigateToExternalMaterial(mat: ContenidoDocente): void {
    this.showDetailModal = false;
    void this.router.navigate(["/dashboard/contenido-docente"], {
      queryParams: { estado: mat.estadoModeracion },
    });
  }

  /** Navigates from a company's detail modal to the job offers view filtered to the selected active offer. */
  navigateToJobOffer(offer: JobOffer): void {
    this.showDetailModal = false;
    void this.router.navigate(["/dashboard/ofertas"], {
      queryParams: {
        estado: "Activa",
        q: offer.titulo?.trim() || undefined,
      },
    });
  }

  /** Returns whether the given user is an external teacher (community library uploader). */
  isExternalTeacher(user: DashboardUser | null): boolean {
    if (!user || user.originalUser?.role_id !== "role_teacher") {
      return false;
    }
    return Boolean(
      user.profileData?.role_data?.is_external ??
      user.originalUser?.role_data?.is_external,
    );
  }

  /** Shows associated courses only for participants and internal teachers. */
  shouldShowAssociatedCourses(user: DashboardUser | null): boolean {
    if (!user) return false;
    const roleId = user.originalUser?.role_id ?? "";
    if (roleId === "role_participant") return true;
    if (roleId === "role_teacher") return !this.isExternalTeacher(user);
    return false;
  }

  formatMaterialModerationStatus(estado: EstadoModeracion): string {
    switch (estado) {
      case "aprobado":
        return "Aprobado";
      case "rechazado":
        return "Rechazado";
      default:
        return "Pendiente";
    }
  }

  private loadTeacherResources(user: DashboardUser, userId: string): void {
    if (this.isExternalTeacher(user)) {
      user.coursesList = [];
      this.loadExternalTeacherMaterials(userId);
      return;
    }
    this.educationService.getTeacherCourses(userId).subscribe({
      next: (courses) => {
        user.coursesList = courses || [];
      },
      error: (err) => console.error("Error fetching teacher courses:", err),
    });
  }

  private loadExternalTeacherMaterials(teacherUserId: string): void {
    if (!this.contenidosService || this.isVolunteerOnly) {
      this.externalTeacherMaterials = [];
      this.loadingExternalMaterials = false;
      return;
    }
    this.loadingExternalMaterials = true;
    this.contenidosService.listar().subscribe({
      next: (items) => {
        if (this.selectedUser?.originalUser?.user_id !== teacherUserId) {
          return;
        }
        this.externalTeacherMaterials = (items ?? []).filter(
          (item) => item.docenteId === teacherUserId,
        );
        this.loadingExternalMaterials = false;
      },
      error: (err) => {
        console.error("Error fetching external teacher materials:", err);
        this.externalTeacherMaterials = [];
        this.loadingExternalMaterials = false;
      },
    });
  }

  private isOfferActive(offer: JobOffer): boolean {
    const status = String(offer.estado ?? "")
      .trim()
      .toLowerCase();
    if (status !== "activa" && status !== "active") {
      return false;
    }
    if (!offer.fecha_limite) {
      return true;
    }
    const deadline = new Date(offer.fecha_limite);
    if (Number.isNaN(deadline.getTime())) {
      return true;
    }
    return deadline.getTime() >= Date.now();
  }

  private loadCompanyActiveOffers(user: DashboardUser, userId: string): void {
    if (!this.jobOfferService) {
      this.companyActiveOffers = [];
      this.loadingCompanyOffers = false;
      return;
    }
    const companyId = String(
      user.profileData?.role_data?.company_id ??
        user.originalUser?.role_data?.company_id ??
        "",
    ).trim();

    this.loadingCompanyOffers = true;
    this.jobOfferService.getOffers().subscribe({
      next: (offers) => {
        if (this.selectedUser?.originalUser?.user_id !== userId) {
          return;
        }
        this.companyActiveOffers = (offers ?? []).filter(
          (offer) =>
            this.isOfferActive(offer) &&
            (offer.empresa_id === userId ||
              (companyId !== "" && offer.empresa_id === companyId)),
        );
        this.loadingCompanyOffers = false;
      },
      error: (err) => {
        console.error("Error fetching company active offers:", err);
        this.companyActiveOffers = [];
        this.loadingCompanyOffers = false;
      },
    });
  }

  private loadParticipantEnrollments(
    user: DashboardUser,
    participantOrUserId: string,
  ) {
    this.educationService
      .getParticipantEnrollments(participantOrUserId)
      .subscribe({
        next: (enrollments) => {
          user.coursesList = (enrollments || []).filter(
            (e) => e.estado !== "baja",
          );
        },
        error: (err) => console.error("Error fetching enrollments:", err),
      });
  }

  /**
   * Cuentas pendientes que quien está mirando puede aprobar o rechazar:
   * admin, cualquiera; voluntario, solo participantes (igual que el
   * backend, canApprove).
   */
  get pendientes(): DashboardUser[] {
    return this.users.filter((u) => this.puedeAprobar(u));
  }

  puedeAprobar(user: DashboardUser): boolean {
    if (!this.isRolePending(user.roleApprovalStatus)) return false;
    if (user.originalUser?.role_id === "role_admin") return false;
    return !this.isVolunteerOnly || user.role === "Participante";
  }

  togglePendientes() {
    this.soloPendientes = !this.soloPendientes;
    this.filterUsers();
  }

  /** HU-12 y HU-38: aprobar o rechazar una cuenta desde la lista. */
  decidirAprobacion(
    user: DashboardUser,
    decision: "approved" | "rejected",
    event: Event,
  ) {
    event.stopPropagation();
    const userId = user.originalUser?.user_id;
    if (!userId) return;
    const aprobar = decision === "approved";
    this.confirmation.confirm({
      header: aprobar ? "Aprobar cuenta" : "Rechazar cuenta",
      message: aprobar
        ? `¿Aprobar la cuenta de ${user.name} (${user.role})? Va a poder iniciar sesión y recibe un email de aviso.`
        : `¿Rechazar y eliminar la cuenta de ${user.name} (${user.role})? Se eliminará del sistema y recibe un email de aviso.`,
      icon: aprobar ? "pi pi-check-circle" : "pi pi-exclamation-triangle",
      acceptLabel: aprobar ? "Aprobar" : "Rechazar",
      rejectLabel: "Cancelar",
      acceptButtonStyleClass: aprobar ? "p-button-success" : "p-button-danger",
      rejectButtonStyleClass: "p-button-text",
      defaultFocus: "reject",
      accept: () => {
        this.usersService.setApproval(userId, decision).subscribe({
          next: () => {
            this.messages.add({
              severity: "success",
              summary: aprobar ? "Cuenta aprobada" : "Cuenta rechazada",
              detail: aprobar
                ? `${user.name} recibe un email con la novedad.`
                : `La cuenta de ${user.name} fue eliminada y recibe un email de aviso.`,
            });
            this.loadUsers();
          },
          error: (err: Error) =>
            this.messages.add({
              severity: "error",
              summary: aprobar
                ? "No se pudo aprobar la cuenta"
                : "No se pudo rechazar la cuenta",
              detail: err.message,
            }),
        });
      },
    });
  }

  deleteUser(user: DashboardUser, event: Event) {
    event.stopPropagation();
    const userId = user.originalUser?.user_id;
    if (!userId) return;

    const isParticipant = user.originalUser?.role_id === "role_participant";
    const docWarning = isParticipant
      ? " Se eliminarán también los documentos adjuntos de este participante."
      : "";

    this.confirmation.confirm({
      header: "Eliminar usuario",
      message: `¿Seguro que querés eliminar a ${user.name}? Esta acción no se puede deshacer.${docWarning}`,
      icon: "pi pi-exclamation-triangle",
      acceptLabel: "Eliminar",
      rejectLabel: "Cancelar",
      acceptButtonStyleClass: "p-button-danger",
      rejectButtonStyleClass: "p-button-text",
      defaultFocus: "reject",
      accept: () => {
        this.usersService.deleteUser(userId).subscribe({
          next: () => {
            this.messages.add({
              severity: "success",
              summary: "Listo",
              detail: "El usuario se eliminó correctamente",
            });
            this.loadUsers();
          },
          error: (err: Error) => {
            this.messages.add({
              severity: "error",
              summary: "No se pudo eliminar el usuario",
              detail: err.message,
            });
          },
        });
      },
    });
  }

  uploadingPicture = false;

  resolveImageUrl(url?: string): string {
    return this.imageService.resolveImageUrl(url);
  }

  canEditPicture(): boolean {
    if (!this.selectedUser) return false;
    const isParticipant =
      this.selectedUser.originalUser?.role_id === "role_participant" ||
      this.selectedUser.role === "Participante";
    return (
      isParticipant &&
      (this.currentUserRoleId === "role_admin" ||
        this.currentUserRoleId === "admin" ||
        this.isVolunteerOnly)
    );
  }

  onDetailPictureSelected(event: any) {
    const file = event.target?.files?.[0];
    if (file && this.selectedUser?.originalUser?.user_id) {
      // HU-11: tipo y tamaño (el backend también lo controla).
      const invalida = validarFotoPerfil(file);
      if (invalida) {
        this.messages.add({
          severity: "warn",
          summary: "Imagen no válida",
          detail: invalida,
        });
        return;
      }
      this.uploadingPicture = true;
      const userId = this.selectedUser.originalUser.user_id;

      this.rxResumeService.uploadUserPictureByAdmin(userId, file).subscribe({
        next: (resume) => {
          this.uploadingPicture = false;
          const newPic = resume.data?.basics?.picture;
          if (newPic && this.selectedUser) {
            this.selectedUser.image_url = newPic;
            if (this.selectedUser.profileData?.role_data) {
              this.selectedUser.profileData.role_data.image_url = newPic;
            }
            const inList = this.users.find((u) => u.id === userId);
            if (inList) inList.image_url = newPic;

            const partId =
              this.selectedUser.profileData?.role_data?.participant_id;
            if (partId) {
              this.usersService
                .updateRoleData("participants", partId, { image_url: newPic })
                .subscribe({
                  error: (err) =>
                    console.error("Error sincronizando imagen en rol:", err),
                });
            }
          }
        },
        error: (err) => {
          console.error("Error al subir foto:", err);
          this.uploadingPicture = false;
          this.messages.add({
            severity: "error",
            summary: "No se pudo subir la foto",
            detail: err.message || "Probá de nuevo en unos minutos.",
          });
        },
      });
    }
  }

  onPictureSelected(event: any) {
    const file = event.target.files[0];
    if (file && this.selectedUser?.originalUser?.user_id) {
      const invalida = validarFotoPerfil(file);
      if (invalida) {
        this.messages.add({
          severity: "warn",
          summary: "Imagen no válida",
          detail: invalida,
        });
        return;
      }
      this.uploadingPicture = true;
      this.rxResumeService
        .uploadUserPictureByAdmin(this.selectedUser.originalUser.user_id, file)
        .subscribe({
          next: (resume) => {
            this.uploadingPicture = false;
            if (resume.data?.basics?.picture) {
              this.editForm.image_url = resume.data.basics.picture;
              // Update immediately in db
              this.saveEdit();
            }
          },
          error: (err) => {
            console.error("Error al subir foto:", err);
            this.uploadingPicture = false;
            this.messages.add({
              severity: "error",
              summary: "No se pudo subir la foto",
              detail: err.message || "Probá de nuevo en unos minutos.",
            });
          },
        });
    }
  }

  saveEdit() {
    if (!this.selectedUser?.originalUser?.user_id) return;

    const userId = this.selectedUser.originalUser.user_id;
    const roleId = this.selectedUser.originalUser.role_id;

    if (this.approvalDecision() === "rejected") {
      const target = this.selectedUser;
      this.confirmation.confirm({
        header: "Rechazar cuenta",
        message: `¿Rechazar y eliminar la cuenta de ${target.name} (${target.role})? Se eliminará del sistema y recibe un email de aviso.`,
        icon: "pi pi-exclamation-triangle",
        acceptLabel: "Rechazar",
        rejectLabel: "Cancelar",
        acceptButtonStyleClass: "p-button-danger",
        rejectButtonStyleClass: "p-button-text",
        defaultFocus: "reject",
        accept: () => {
          this.usersService.setApproval(userId, "rejected").subscribe({
            next: () => {
              this.messages.add({
                severity: "success",
                summary: "Cuenta rechazada",
                detail: `La cuenta de ${target.name} fue eliminada y recibe un email de aviso.`,
              });
              this.showEditModal = false;
              this.loadUsers();
            },
            error: (err: Error) =>
              this.messages.add({
                severity: "error",
                summary: "No se pudo rechazar la cuenta",
                detail: err.message,
              }),
          });
        },
      });
      return;
    }

    // 1. Actualizar usuario general
    const userPayload = {
      first_name: sanitizeTextInput(this.editForm.first_name),
      last_name: sanitizeTextInput(this.editForm.last_name),
      phone: sanitizePhoneInput(this.editForm.phone),
      status: this.editForm.status,
    };

    this.usersService.updateUser(userId, userPayload).subscribe({
      next: () => {
        // 2. Si hay rol específico, actualizar la información del rol
        if (roleId && roleId !== "role_admin" && roleId !== "admin") {
          this.updateRoleSpecificData(userId, roleId);
        } else {
          this.finishSave();
        }
      },
      error: (err) => {
        console.error("Error updating user:", err);
        this.messages.add({
          severity: "error",
          summary: "No se pudieron guardar los cambios",
          detail: err.message,
        });
      },
    });
  }

  private getRoleTableName(roleId: string): string {
    const tableMap: Record<string, string> = {
      role_participant: "participants",
      participant: "participants",
      role_company: "companies",
      company: "companies",
      role_teacher: "teachers",
      teacher: "teachers",
      role_volunteer: "volunteers",
      volunteer: "volunteers",
    };
    return tableMap[roleId] || "";
  }

  private buildParticipantPayload(): Record<string, any> {
    const raw = this.editForm;
    const payload: Record<string, any> = {
      birthdate: raw.birthdate
        ? new Date(raw.birthdate).toISOString()
        : undefined,
      dni: String(raw.dni ?? "").trim(),
      address: raw.address ? sanitizeTextInput(raw.address) : "",
      gender: raw.gender || "",
      emergency_contact_name: raw.emergency_contact_name
        ? sanitizeTextInput(raw.emergency_contact_name)
        : "",
      emergency_contact_phone: raw.emergency_contact_phone
        ? sanitizePhoneInput(raw.emergency_contact_phone)
        : "",
      image_url: raw.image_url || "",
    };

    if (raw.approval_status) {
      payload["approval_status"] = raw.approval_status;
      if (raw.approval_status === "approved" && this.currentUserId) {
        payload["approved_by"] = this.currentUserId;
      }
    }
    return payload;
  }

  private buildGenericRolePayload(): Record<string, any> {
    const rolePayload: any = { ...this.editForm };
    delete rolePayload.first_name;
    delete rolePayload.last_name;
    delete rolePayload.phone;
    delete rolePayload.status;

    if (typeof rolePayload.business_name === "string") {
      rolePayload.business_name = sanitizeTextInput(rolePayload.business_name);
    }
    if (typeof rolePayload.cuit === "string") {
      rolePayload.cuit = rolePayload.cuit.trim();
    }
    if (typeof rolePayload.specialization === "string") {
      rolePayload.specialization = sanitizeTextInput(
        rolePayload.specialization,
      );
    }

    if (rolePayload.approval_status === "approved" && this.currentUserId) {
      rolePayload.approved_by = this.currentUserId;
    }
    rolePayload.birthdate = rolePayload.birthdate
      ? new Date(rolePayload.birthdate).toISOString()
      : null;

    return rolePayload;
  }

  private updateRoleSpecificData(userId: string, roleId: string) {
    const tableName = this.getRoleTableName(roleId);
    if (!tableName) {
      this.finishSave();
      return;
    }

    const idKeyMap: Record<string, string> = {
      participants: "participant_id",
      companies: "company_id",
      teachers: "teacher_id",
      volunteers: "volunteer_id",
    };
    const key = idKeyMap[tableName];

    if (key && !this.editForm[key]) {
      this.finishSave();
      return;
    }

    const targetRoleId = key ? this.editForm[key] : userId;
    const rolePayload =
      tableName === "participants"
        ? this.buildParticipantPayload()
        : this.buildGenericRolePayload();

    // HU-12 y HU-38: aprobar o rechazar una cuenta pendiente va por
    // PATCH /users/{id}/approval, que además manda el email al usuario.
    const decision = this.approvalDecision();
    if (decision) {
      delete rolePayload["approval_status"];
      delete rolePayload["approved_by"];
    }

    this.usersService
      .updateRoleData(tableName, targetRoleId, rolePayload)
      .subscribe({
        next: () => {
          if (!decision) {
            this.finishSave();
            return;
          }
          this.usersService.setApproval(userId, decision).subscribe({
            next: () => this.finishSave(),
            error: (err: Error) =>
              this.messages.add({
                severity: "error",
                summary:
                  decision === "rejected"
                    ? "No se pudo rechazar la cuenta"
                    : "No se pudo aprobar la cuenta",
                detail: err.message,
              }),
          });
        },
        error: (err) => {
          console.error("Error updating role data:", err);
          this.messages.add({
            severity: "error",
            summary: "No se pudo guardar la información del rol",
            detail: err.message,
          });
        },
      });
  }

  private finishSave() {
    this.messages.add({
      severity: "success",
      summary: "Listo",
      detail: "Cambios guardados correctamente",
    });
    this.showEditModal = false;
    this.loadUsers(); // Recargar la lista para reflejar los cambios
  }

  goToEditCV(user: DashboardUser) {
    if (user?.originalUser?.user_id) {
      void this.router.navigate(["/dashboard/cv"], {
        queryParams: { userId: user.originalUser.user_id },
      });
    }
  }

  /** Returns whether the current staff user may export the target user's personal data PDF. */
  canExportUserData(user: DashboardUser | null): boolean {
    if (!user) return false;
    const role = this.currentUserRoleId;
    if (role === "role_admin" || role === "admin" || role === "role_dev") {
      return true;
    }
    if (this.isVolunteerOnly) {
      const targetRoleId = user.originalUser?.role_id ?? "";
      return (
        targetRoleId === "role_participant" || user.role === "Participante"
      );
    }
    return false;
  }

  /** Downloads the selected user's personal data report PDF using the shared report flow. */
  async exportSelectedUserData(): Promise<void> {
    const target = this.selectedUser;
    if (
      !target ||
      this.isExportingUserData ||
      !this.canExportUserData(target)
    ) {
      return;
    }

    const userId = target.originalUser?.user_id || target.id;
    if (!userId) return;

    this.isExportingUserData = true;
    try {
      const profileData =
        target.profileData ||
        (await firstValueFrom(this.usersService.getUserProfile(userId)));
      target.profileData = profileData;

      let docs = this.participantDocuments;
      const participantId = profileData?.role_data?.participant_id as
        string | undefined;
      if (participantId && !docs?.length) {
        docs =
          (await firstValueFrom(
            this.usersService
              .getParticipantDocuments(participantId)
              .pipe(catchError(() => of([]))),
          )) || [];
      }

      await this.userDataReportService.exportUserDataByStaff(
        profileData,
        docs || [],
      );
      this.messages.add({
        severity: "success",
        summary: "Informe generado",
        detail: `Se descargó el informe de datos personales de ${target.name}.`,
      });
    } catch (err: any) {
      console.error("Error al generar el informe de datos:", err);
      this.messages.add({
        severity: "error",
        summary: "No se pudo generar el informe",
        detail: err?.message || "Volvé a intentar en unos minutos.",
      });
    } finally {
      this.isExportingUserData = false;
    }
  }

  /** Opens the consolidated personal attendance modal for a participant. */
  async openPersonalAttendance(user: DashboardUser | null): Promise<void> {
    if (
      !user ||
      user.originalUser?.role_id !== "role_participant" ||
      !this.canExportUserData(user)
    ) {
      return;
    }
    const userId = user.originalUser?.user_id || user.id;
    if (!userId) return;

    let participantId = user.profileData?.role_data?.participant_id as
      string | undefined;
    if (!participantId && !user.profileData) {
      try {
        const profile = await firstValueFrom(
          this.usersService.getUserProfile(userId),
        );
        user.profileData = profile;
        participantId = profile?.role_data?.participant_id as
          string | undefined;
      } catch {
        // Fallback to userId if profile lookup fails temporarily.
      }
    }

    this.attendanceParticipantId = participantId || userId;
    this.attendanceParticipantName = user.name || "";
    this.showPersonalAttendanceModal = true;
  }

  openPersonalAttendanceFullPage(): void {
    if (!this.attendanceParticipantId) return;
    this.showPersonalAttendanceModal = false;
    this.showDetailModal = false;
    void this.router.navigate(["/dashboard/asistencia-personal"], {
      queryParams: {
        participanteId: this.attendanceParticipantId,
        nombre: this.attendanceParticipantName || undefined,
      },
    });
  }

  onDocumentSelected(event: any) {
    const file = event.target.files[0];
    const participantId =
      this.selectedUser?.profileData?.role_data?.participant_id;
    if (file && file.size > 5 * 1024 * 1024) {
      // HU-11: máximo 5 MB.
      this.messages.add({
        severity: "warn",
        summary: "Archivo muy grande",
        detail: "El documento no debe superar los 5 MB.",
      });
      event.target.value = "";
      return;
    }
    if (file && participantId) {
      this.uploadingDocument = true;
      this.usersService
        .uploadParticipantDocument(participantId, file, file.name)
        .subscribe({
          next: (doc) => {
            this.uploadingDocument = false;
            if (doc) {
              this.participantDocuments.push(doc);
            }
            event.target.value = ""; // Reset input
          },
          error: (err) => {
            console.error("Error al subir documento:", err);
            this.uploadingDocument = false;
            const resolved = resolveHttpErrorMessage(
              err,
              "No pudimos subir el documento",
            );
            this.inAppNotifications?.pushError(
              resolved.title,
              resolved.message,
            );
          },
        });
    }
  }

  startEditDocument(doc: any) {
    this.editingDocId = doc.id;
    this.editingDocName = doc.name || "";
    this.editingDocFile = null;
  }

  cancelEditDocument() {
    this.editingDocId = null;
    this.editingDocName = "";
    this.editingDocFile = null;
  }

  onEditDocFileSelected(event: any) {
    this.editingDocFile = event.target?.files?.[0] || null;
  }

  saveEditDocument(docId: string) {
    const participantId =
      this.selectedUser?.profileData?.role_data?.participant_id;
    if (!participantId) return;

    if (!this.editingDocName.trim()) {
      this.inAppNotifications?.pushWarning(
        "Nombre obligatorio",
        "El nombre del documento no puede estar vacío.",
      );
      return;
    }

    this.uploadingDocument = true;
    this.usersService
      .updateParticipantDocument(
        participantId,
        docId,
        this.editingDocFile || undefined,
        this.editingDocName.trim(),
      )
      .subscribe({
        next: (updatedDoc) => {
          this.uploadingDocument = false;
          const idx = this.participantDocuments.findIndex(
            (d) => d.id === docId,
          );
          if (idx !== -1) {
            this.participantDocuments[idx] = updatedDoc;
          }
          this.cancelEditDocument();
        },
        error: (err) => {
          console.error("Error al actualizar documento:", err);
          this.uploadingDocument = false;
          const resolved = resolveHttpErrorMessage(
            err,
            "No pudimos actualizar el documento",
          );
          this.inAppNotifications?.pushError(resolved.title, resolved.message);
        },
      });
  }

  deleteDocument(docId: string) {
    const participantId =
      this.selectedUser?.profileData?.role_data?.participant_id;
    if (
      participantId &&
      confirm("¿Estás seguro de que deseas eliminar este documento?")
    ) {
      this.usersService
        .deleteParticipantDocument(participantId, docId)
        .subscribe({
          next: () => {
            this.participantDocuments = this.participantDocuments.filter(
              (d) => d.id !== docId,
            );
            if (this.editingDocId === docId) {
              this.cancelEditDocument();
            }
          },
          error: (err) => {
            console.error("Error al eliminar documento:", err);
            const resolved = resolveHttpErrorMessage(
              err,
              "No pudimos eliminar el documento",
            );
            this.inAppNotifications?.pushError(
              resolved.title,
              resolved.message,
            );
          },
        });
    }
  }

  downloadDocument(docId: string, docName: string, event: Event) {
    event.preventDefault(); // Prevent navigating to href
    const participantId =
      this.selectedUser?.profileData?.role_data?.participant_id;
    if (participantId) {
      this.usersService
        .downloadParticipantDocument(participantId, docId)
        .subscribe({
          next: (blob: Blob) => {
            const url = window.URL.createObjectURL(blob);
            const a = document.createElement("a");
            a.href = url;
            a.download = docName;
            document.body.appendChild(a);
            a.click();
            window.URL.revokeObjectURL(url);
            a.remove();
          },
          error: (err) => {
            console.error("Error al descargar documento:", err);
            const resolved = resolveHttpErrorMessage(
              err,
              "No pudimos descargar el documento",
            );
            this.inAppNotifications?.pushError(
              resolved.title,
              resolved.message,
            );
          },
        });
    }
  }
}

/**
 * HU-07 y HU-01: el alta de un participante exige Gmail, DNI (7 u 8
 * números), dirección y teléfono. Devuelve el mensaje de error o "".
 */
export function validateNewParticipant(form: {
  role_id?: string;
  email?: string;
  dni?: string;
  address?: string;
  phone?: string;
}): string {
  if (form.role_id !== "role_participant") return "";
  const email = String(form.email ?? "")
    .trim()
    .toLowerCase();
  if (!email.endsWith("@gmail.com")) {
    return "El correo del participante tiene que ser una cuenta de Gmail (@gmail.com).";
  }
  if (!/^\d{7,8}$/.test(String(form.dni ?? "").trim())) {
    return "El DNI es obligatorio y debe tener 7 u 8 números, sin puntos.";
  }
  if (String(form.address ?? "").trim().length < 3) {
    return "La dirección es obligatoria.";
  }
  if (!String(form.phone ?? "").trim()) {
    return "El teléfono es obligatorio.";
  }
  return "";
}

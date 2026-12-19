import { Component, OnInit, inject } from "@angular/core";
import { CommonModule } from "@angular/common";
import {
  AbstractControlOptions,
  FormBuilder,
  FormGroup,
  FormsModule,
  ReactiveFormsModule,
  Validators,
} from "@angular/forms";
import { from, switchMap } from "rxjs";
import { signInWithGooglePopupLazy } from "../../../shared/utils/firebase-lazy";
import { ProfileService } from "../../../services/profile.service";
import { ProfileResponse } from "../../../core/models/auth.model";
import { generateQRCodeSVG } from "../../../shared/utils/qr-code.util";
import {
  LucideAngularModule,
  User as UserIcon,
  Shield,
  Briefcase,
  Lock,
  CircleCheck,
  CircleAlert,
  Eye,
  EyeOff,
  Link,
  Unlink,
  Download,
  Trash2,
  ShieldAlert,
  ShieldCheck,
  FileText,
  Smartphone,
  Mail,
  Copy,
} from "lucide-angular";
import { DialogModule } from "primeng/dialog";
import { RxResumeService } from "../../../services/rxresume.service";
import { UsersService } from "../../../services/users.service";
import { UserDataReportService } from "../../../services/user-data-report.service";
import { ImageService } from "../../../services/image.service";
import { InAppNotificationService } from "../../../services/in-app-notification.service";
import { resolveHttpErrorMessage } from "../../../shared/utils/error-messages.util";
import {
  ACCEPT_FOTO,
  validarFotoPerfil,
} from "../../../shared/utils/foto-perfil";

@Component({
  selector: "app-mi-perfil",
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    ReactiveFormsModule,
    LucideAngularModule,
    DialogModule,
  ],
  templateUrl: "./mi-perfil.component.html",
  styleUrls: ["./mi-perfil.component.css"],
})
export class MiPerfilComponent implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly profileService = inject(ProfileService);
  private readonly rxResumeService = inject(RxResumeService);
  private readonly usersService = inject(UsersService);
  private readonly userDataReportService = inject(UserDataReportService);
  private readonly imageService = inject(ImageService);
  private readonly inAppNotifications = inject(InAppNotificationService, {
    optional: true,
  });

  resolveImageUrl(url?: string | boolean | null): string {
    return this.imageService.resolveImageUrl(url);
  }

  readonly UserIcon = UserIcon;
  readonly ShieldIcon = Shield;
  readonly ShieldCheckIcon = ShieldCheck;
  readonly BriefcaseIcon = Briefcase;
  readonly LockIcon = Lock;
  readonly CheckCircleIcon = CircleCheck;
  readonly AlertCircleIcon = CircleAlert;
  readonly EyeIcon = Eye;
  readonly EyeOffIcon = EyeOff;
  readonly LinkIcon = Link;
  readonly UnlinkIcon = Unlink;
  readonly DownloadIcon = Download;
  readonly TrashIcon = Trash2;
  readonly ShieldAlertIcon = ShieldAlert;
  readonly FileTextIcon = FileText;
  readonly SmartphoneIcon = Smartphone;
  readonly MailIcon = Mail;
  readonly CopyIcon = Copy;

  isExported = false;
  isExporting = false;

  profileData: ProfileResponse | null = null;
  loading = true;
  error = "";

  googleLoading = false;
  googleSuccess = "";
  googleError = "";

  passwordForm: FormGroup;
  passwordLoading = false;
  passwordSuccess = "";
  passwordError = "";

  showOldPassword = false;
  showNewPassword = false;

  participantDocuments: any[] = [];
  uploadingDocument = false;
  showConfirmPassword = false;

  isEditingProfile = false;
  profileForm!: FormGroup;
  profileUpdateLoading = false;
  profileUpdateSuccess = "";
  profileUpdateError = "";

  // 2FA state
  showTwofaSetupModal = false;
  showTwofaDisableModal = false;
  twofaStep: "select" | "verify" = "select";
  twofaMethod: "email" | "totp" = "totp";
  twofaSecret = "";
  twofaQrDataUrl = "";
  twofaCode = "";
  twofaDisablePassword = "";
  twofaDisableCode = "";
  twofaLoading = false;
  twofaError = "";
  twofaSuccess = "";
  twofaResentMessage = "";
  copiedSecret = false;
  deviceRevokedMessage = "";

  constructor() {
    this.passwordForm = this.fb.group(
      {
        oldPassword: ["", Validators.required],
        newPassword: ["", [Validators.required, Validators.minLength(8)]],
        confirmPassword: ["", Validators.required],
      },
      { validators: [this.passwordMatchValidator] } as AbstractControlOptions,
    );
  }

  ngOnInit() {
    this.loadProfile();
  }

  loadProfile() {
    this.profileService.getMyProfile().subscribe({
      next: (data) => {
        this.profileData = data;
        this.initProfileForm();
        if (data.role_data?.["participant_id"]) {
          this.usersService
            .getParticipantDocuments(data.role_data["participant_id"] as string)
            .subscribe({
              next: (docs) => (this.participantDocuments = docs || []),
              error: (err) => console.error("Error fetching docs", err),
            });
        }
        this.loading = false;
      },
      error: (_err) => {
        this.error = "Error al cargar el perfil";
        this.loading = false;
      },
    });
  }

  initProfileForm() {
    if (!this.profileData) return;
    const user = this.profileData.user;
    const roleData = this.profileData.role_data || {};

    const controls: any = {
      email: [user.email || "", [Validators.required, Validators.email]],
      phone: [user.phone || ""],
    };

    const role = user.role_id;
    if (role === "role_company") {
      if (this.canEditCompanyFields()) {
        controls["cuit"] = [roleData["cuit"] || ""];
        controls["business_name"] = [roleData["business_name"] || ""];
      }
    } else if (role === "role_participant") {
      controls["image_url"] = [user.image_url || roleData["image_url"] || ""];
      controls["emergency_contact_name"] = [
        roleData["emergency_contact_name"] || "",
      ];
      controls["emergency_contact_phone"] = [
        roleData["emergency_contact_phone"] || "",
      ];
      controls["address"] = [roleData["address"] || ""];
    } else if (role === "role_teacher") {
      controls["specialization"] = [roleData["specialization"] || ""];
    }

    this.profileForm = this.fb.group(controls);
  }

  canEditCompanyFields(): boolean {
    if (!this.profileData?.role_data) return false;
    const status = this.profileData.role_data["approval_status"];
    const cuit = this.profileData.role_data["cuit"];
    const businessName = this.profileData.role_data["business_name"];
    return status === "pending" || !cuit || !businessName;
  }

  toggleEditProfile() {
    this.isEditingProfile = !this.isEditingProfile;
    if (!this.isEditingProfile && this.profileData) {
      this.initProfileForm();
      this.profileUpdateSuccess = "";
      this.profileUpdateError = "";
    }
  }

  saveProfile() {
    if (this.profileForm.invalid) return;
    this.profileUpdateLoading = true;
    this.profileUpdateSuccess = "";
    this.profileUpdateError = "";

    const data = this.profileForm.value;

    this.profileService.updateProfile(data).subscribe({
      next: () => {
        this.profileUpdateSuccess = "Perfil actualizado correctamente.";
        this.profileUpdateLoading = false;
        this.isEditingProfile = false;
        this.loadProfile();
      },
      error: (err) => {
        this.profileUpdateError =
          err.error?.error || "Error al actualizar el perfil.";
        this.profileUpdateLoading = false;
      },
    });
  }

  uploadingPicture = false;
  readonly acceptFoto = ACCEPT_FOTO;

  onPictureSelected(event: any) {
    const file = event.target.files[0];
    if (file) {
      const invalida = validarFotoPerfil(file);
      if (invalida) {
        this.profileUpdateError = invalida;
        event.target.value = "";
        return;
      }
      this.profileUpdateError = "";
      this.uploadingPicture = true;
      this.rxResumeService.uploadPicture(file).subscribe({
        next: (resume) => {
          this.uploadingPicture = false;
          if (resume.data?.basics?.picture) {
            this.profileForm.patchValue({
              image_url: resume.data.basics.picture,
            });
            this.saveProfile();
          }
        },
        error: (err) => {
          console.error("Error al subir foto:", err);
          this.uploadingPicture = false;
          this.profileUpdateError =
            "No pudimos subir la foto. Revisá que sea una imagen JPG, PNG, WEBP o GIF de hasta 5 MB.";
        },
      });
    }
  }

  onDocumentSelected(event: any) {
    const file = event.target.files[0];
    const participantId = this.profileData?.role_data?.[
      "participant_id"
    ] as string;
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
            event.target.value = "";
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

  deleteDocument(docId: string) {
    const participantId = this.profileData?.role_data?.[
      "participant_id"
    ] as string;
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
    event.preventDefault();
    const participantId = this.profileData?.role_data?.[
      "participant_id"
    ] as string;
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

  getRoleName(roleId?: string): string {
    if (!roleId) return "";
    const roleMap: Record<string, string> = {
      role_participant: "Participante",
      role_company: "Empresa",
      role_teacher: "Docente",
      role_volunteer: "Voluntario",
      role_admin: "Responsable",
      role_dev: "Desarrollador",
      participant: "Participante",
      company: "Empresa",
      teacher: "Docente",
      volunteer: "Voluntario",
      admin: "Responsable",
      dev: "Desarrollador",
    };
    return roleMap[roleId.toLowerCase()] || roleId;
  }

  /** Estado de la cuenta en castellano (auth guarda active/pending/blocked). */
  estadoCuenta(status: string | null | undefined): string {
    const estados: Record<string, string> = {
      active: "Activa",
      pending: "Pendiente",
      blocked: "Bloqueada",
    };
    const s = String(status ?? "").toLowerCase();
    return estados[s] ?? (status || "—");
  }

  getRoleKeyLabel(key: string): string {
    return this.userDataReportService.getRoleKeyLabel(key);
  }

  formatRoleValue(
    key: string,
    value: string | boolean | null | undefined,
  ): string {
    return this.userDataReportService.formatRoleValue(key, value);
  }

  passwordMatchValidator(g: FormGroup) {
    return g.get("newPassword")?.value === g.get("confirmPassword")?.value
      ? null
      : { mismatch: true };
  }

  togglePasswordVisibility(field: "old" | "new" | "confirm") {
    if (field === "old") this.showOldPassword = !this.showOldPassword;
    if (field === "new") this.showNewPassword = !this.showNewPassword;
    if (field === "confirm")
      this.showConfirmPassword = !this.showConfirmPassword;
  }

  changePassword() {
    if (this.passwordForm.invalid) return;

    this.passwordLoading = true;
    this.passwordSuccess = "";
    this.passwordError = "";

    const { oldPassword, newPassword } = this.passwordForm.value;

    this.profileService.updateMyPassword(oldPassword, newPassword).subscribe({
      next: () => {
        this.passwordSuccess = "Contraseña actualizada correctamente.";
        this.passwordForm.reset();
        this.passwordLoading = false;
      },
      error: (err) => {
        this.passwordError =
          err.error?.error || "Error al actualizar la contraseña.";
        this.passwordLoading = false;
      },
    });
  }

  linkGoogle() {
    this.googleLoading = true;
    this.googleSuccess = "";
    this.googleError = "";

    from(signInWithGooglePopupLazy())
      .pipe(
        switchMap(({ idToken, googleId }) =>
          this.profileService.linkGoogleAccount(idToken, googleId),
        ),
      )
      .subscribe({
        next: () => {
          this.googleSuccess = "Cuenta de Google vinculada correctamente.";
          this.googleLoading = false;
          this.loadProfile();
        },
        error: (err) => {
          this.googleError =
            err.error?.error || "Error al vincular la cuenta de Google.";
          this.googleLoading = false;
        },
      });
  }

  unlinkGoogle() {
    this.googleLoading = true;
    this.googleSuccess = "";
    this.googleError = "";

    this.profileService.unlinkGoogleAccount().subscribe({
      next: () => {
        this.googleSuccess = "Cuenta de Google desvinculada correctamente.";
        this.googleLoading = false;
        this.loadProfile();
      },
      error: (err) => {
        this.googleError =
          err.error?.error || "Error al desvincular la cuenta de Google.";
        this.googleLoading = false;
      },
    });
  }

  async exportUserData(): Promise<void> {
    if (!this.profileData || this.isExporting) return;

    this.isExporting = true;
    try {
      await this.userDataReportService.exportMyData(
        this.profileData,
        this.participantDocuments,
      );
      this.isExported = true;
      setTimeout(() => (this.isExported = false), 5000);
    } catch (err) {
      console.error("Error al generar el informe en PDF:", err);
    } finally {
      this.isExporting = false;
    }
  }

  // ─── 2FA Methods ─────────────────────────────────────────────────────────────

  openTwofaSetup(): void {
    this.twofaStep = "select";
    this.twofaMethod = "totp";
    this.twofaSecret = "";
    this.twofaQrDataUrl = "";
    this.twofaCode = "";
    this.twofaError = "";
    this.twofaSuccess = "";
    this.twofaResentMessage = "";
    this.copiedSecret = false;
    this.showTwofaSetupModal = true;
  }

  closeTwofaSetup(): void {
    this.showTwofaSetupModal = false;
    this.twofaLoading = false;
    this.twofaError = "";
    this.twofaResentMessage = "";
  }

  selectTwofaMethod(method: "email" | "totp"): void {
    this.twofaMethod = method;
    this.twofaError = "";
    this.twofaResentMessage = "";
    this.twofaLoading = true;

    this.profileService.setupTwoFactor(method).subscribe({
      next: (res) => {
        this.twofaLoading = false;
        this.twofaStep = "verify";
        if (method === "totp" && res.secret && res.otpauth_url) {
          this.twofaSecret = res.secret;
          const svg = generateQRCodeSVG(res.otpauth_url, 180);
          this.twofaQrDataUrl = `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
        }
      },
      error: (err) => {
        this.twofaLoading = false;
        this.twofaError =
          err.message || "Error al iniciar la configuración de 2FA.";
      },
    });
  }

  resendTwofaEmailCode(): void {
    this.twofaError = "";
    this.twofaResentMessage = "";
    this.twofaLoading = true;

    this.profileService.setupTwoFactor("email").subscribe({
      next: () => {
        this.twofaLoading = false;
        this.twofaResentMessage =
          "Se reenvió un nuevo código de 6 dígitos a tu correo.";
      },
      error: (err) => {
        this.twofaLoading = false;
        this.twofaError =
          err.message || "Error al reenviar el código de verificación.";
      },
    });
  }

  confirmEnableTwofa(): void {
    if (this.twofaCode?.trim().length !== 6) return;
    this.twofaLoading = true;
    this.twofaError = "";
    this.twofaResentMessage = "";

    this.profileService
      .enableTwoFactor(this.twofaMethod, this.twofaCode.trim())
      .subscribe({
        next: () => {
          this.twofaLoading = false;
          this.showTwofaSetupModal = false;
          this.twofaSuccess =
            "Autenticación de dos factores activada con éxito.";
          if (this.profileData?.user) {
            this.profileData.user.twofa_enabled = true;
            this.profileData.user.twofa_method = this.twofaMethod;
          }
          setTimeout(() => {
            this.twofaSuccess = "";
          }, 4000);
        },
        error: (err) => {
          this.twofaLoading = false;
          this.twofaError =
            err.message || "Código incorrecto. Verificá e intentá nuevamente.";
        },
      });
  }

  copySecret(): void {
    if (!this.twofaSecret) return;
    void navigator.clipboard
      .writeText(this.twofaSecret)
      .then(() => {
        this.copiedSecret = true;
        setTimeout(() => {
          this.copiedSecret = false;
        }, 2500);
      })
      .catch(() => {
        // Ignore clipboard write failure
      });
  }

  openTwofaDisable(): void {
    this.twofaDisablePassword = "";
    this.twofaDisableCode = "";
    this.twofaError = "";
    this.showTwofaDisableModal = true;
  }

  closeTwofaDisable(): void {
    this.showTwofaDisableModal = false;
    this.twofaLoading = false;
    this.twofaError = "";
  }

  confirmDisableTwofa(): void {
    this.twofaLoading = true;
    this.twofaError = "";

    this.profileService
      .disableTwoFactor(this.twofaDisablePassword, this.twofaDisableCode)
      .subscribe({
        next: () => {
          this.twofaLoading = false;
          this.showTwofaDisableModal = false;
          this.twofaSuccess =
            "Autenticación de dos factores desactivada exitosamente.";
          if (this.profileData?.user) {
            this.profileData.user.twofa_enabled = false;
            this.profileData.user.twofa_method = undefined;
          }
          setTimeout(() => {
            this.twofaSuccess = "";
          }, 4000);
        },
        error: (err) => {
          this.twofaLoading = false;
          this.twofaError =
            err.message ||
            "Error al desactivar 2FA. Verificá tu contraseña o código.";
        },
      });
  }

  revokeTrustedDevice(): void {
    this.profileService.revokeTrustedDevice().subscribe({
      next: (res) => {
        this.deviceRevokedMessage =
          res.message || "Dispositivo de confianza olvidado exitosamente.";
        setTimeout(() => {
          this.deviceRevokedMessage = "";
        }, 4000);
      },
      error: (err) => {
        this.twofaError = err.message || "Error al olvidar dispositivo.";
      },
    });
  }
}

import { Routes } from "@angular/router";
import { calendarGuard } from "./core/guards/calendar.guard";
import { authGuard } from "./core/guards/auth.guard";
import { guestGuard } from "./core/guards/guest.guard";
import { adminGuard } from "./core/guards/admin.guard";
import { adminOrVolunteerGuard } from "./core/guards/admin-volunteer.guard";
import { anyTeacherGuard, teacherGuard } from "./core/guards/teacher.guard";
import { participantGuard } from "./core/guards/participant.guard";
import { rolesGuard } from "./core/guards/roles.guard";

export const routes: Routes = [
  {
    path: "",
    loadComponent: () =>
      import("./pages/landing/landing.component").then(
        (m) => m.LandingComponent,
      ),
  },
  {
    path: "login",
    loadComponent: () =>
      import("./pages/login/login.component").then((m) => m.LoginComponent),
    canActivate: [guestGuard],
  },
  {
    path: "register",
    loadComponent: () =>
      import("./pages/register/register.component").then(
        (m) => m.RegisterComponent,
      ),
    canActivate: [guestGuard],
  },
  {
    path: "cv-public/:id",
    loadComponent: () =>
      import("./pages/cv-public/cv-public.component").then(
        (m) => m.CvPublicComponent,
      ),
  },
  {
    path: "pending-approval",
    loadComponent: () =>
      import("./pages/pending-approval/pending-approval.component").then(
        (m) => m.PendingApprovalComponent,
      ),
  },
  {
    path: "account-notice",
    loadComponent: () =>
      import("./pages/account-notice/account-notice.component").then(
        (m) => m.AccountNoticeComponent,
      ),
  },
  {
    path: "verify-email",
    loadComponent: () =>
      import("./pages/verify-email/verify-email.component").then(
        (m) => m.VerifyEmailComponent,
      ),
  },
  {
    path: "change-password",
    loadComponent: () =>
      import("./pages/change-password/change-password.component").then(
        (m) => m.ChangePasswordComponent,
      ),
  },
  {
    path: "verificar-email",
    redirectTo: "verify-email",
    pathMatch: "full",
  },
  {
    path: "select-role",
    loadComponent: () =>
      import("./pages/select-role/select-role.component").then(
        (m) => m.SelectRoleComponent,
      ),
  },
  {
    path: "privacidad",
    loadComponent: () =>
      import("./pages/privacy-policy/privacy-policy.component").then(
        (m) => m.PrivacyPolicyComponent,
      ),
  },
  {
    path: "politica-privacidad",
    redirectTo: "privacidad",
    pathMatch: "full",
  },
  {
    path: "terminos",
    loadComponent: () =>
      import("./pages/terms-conditions/terms-conditions.component").then(
        (m) => m.TermsConditionsComponent,
      ),
  },
  {
    path: "terminos-condiciones",
    redirectTo: "terminos",
    pathMatch: "full",
  },
  {
    path: "cookies",
    loadComponent: () =>
      import("./pages/cookie-policy/cookie-policy.component").then(
        (m) => m.CookiePolicyComponent,
      ),
  },
  {
    path: "cookie-policy",
    redirectTo: "cookies",
    pathMatch: "full",
  },
  {
    path: "contacto",
    loadComponent: () =>
      import("./pages/contacto/contacto.component").then(
        (m) => m.ContactoComponent,
      ),
  },
  {
    // Campañas publicadas, sin iniciar sesión (HU-50, HU-51).
    path: "campanas-publico",
    loadComponent: () =>
      import("./pages/campanas-publico/campanas-publico.component").then(
        (m) => m.CampanasPublicoComponent,
      ),
  },
  {
    path: "mi-cuenta",
    redirectTo: "dashboard/mi-perfil",
    pathMatch: "prefix",
  },
  {
    path: "dashboard",
    loadComponent: () =>
      import("./pages/dashboard/dashboard.component").then(
        (m) => m.DashboardComponent,
      ),
    canActivate: [authGuard],
    children: [
      {
        path: "",
        pathMatch: "full",
        loadComponent: () =>
          import("./pages/dashboard/inicio/inicio.component").then(
            (m) => m.InicioComponent,
          ),
      },
      {
        path: "mi-perfil",
        loadComponent: () =>
          import("./pages/dashboard/mi-perfil/mi-perfil.component").then(
            (m) => m.MiPerfilComponent,
          ),
      },
      {
        path: "cursos",
        loadComponent: () =>
          import("./pages/dashboard/cursos/cursos.component").then(
            (m) => m.CursosComponent,
          ),
      },
      {
        // Detalle del curso con sus actividades y entregas. El componente
        // decide la vista por rol (gestión / docente / participante) y el
        // backend valida el acceso a cada curso.
        path: "cursos/:id",
        loadComponent: () =>
          import("./pages/dashboard/curso-detalle/curso-detalle.component").then(
            (m) => m.CursoDetalleComponent,
          ),
      },
      {
        path: "gestion-cursos",
        canActivate: [adminGuard],
        loadComponent: () =>
          import("./pages/dashboard/admin-cursos/admin-cursos.component").then(
            (m) => m.AdminCursosComponent,
          ),
      },
      {
        path: "mis-contenidos",
        canActivate: [anyTeacherGuard],
        loadComponent: () =>
          import("./pages/dashboard/mis-contenidos/mis-contenidos.component").then(
            (m) => m.MisContenidosComponent,
          ),
      },
      {
        path: "contenido-docente",
        canActivate: [adminGuard],
        loadComponent: () =>
          import("./pages/dashboard/contenido-docente/contenido-docente.component").then(
            (m) => m.ContenidoDocenteComponent,
          ),
      },
      {
        path: "mis-cursos",
        canActivate: [teacherGuard],
        loadComponent: () =>
          import("./pages/dashboard/mis-cursos/mis-cursos.component").then(
            (m) => m.MisCursosComponent,
          ),
      },
      {
        // HU-06: guards por rol (el backend igual valida cada pedido).
        path: "ofertas",
        canActivate: [
          rolesGuard(
            "role_admin",
            "role_volunteer",
            "role_participant",
            "role_company",
          ),
        ],
        loadComponent: () =>
          import("./pages/dashboard/ofertas/ofertas.component").then(
            (m) => m.OfertasComponent,
          ),
      },
      {
        path: "cv",
        canActivate: [
          rolesGuard("role_participant", "role_admin", "role_volunteer"),
        ],
        loadComponent: () =>
          import("./pages/dashboard/cv/cv.component").then(
            (m) => m.CvComponent,
          ),
      },
      {
        path: "usuarios",
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/usuarios/usuarios.component").then(
            (m) => m.UsuariosComponent,
          ),
      },
      {
        path: "seguimiento",
        canActivate: [rolesGuard("role_admin", "role_volunteer")],
        loadComponent: () =>
          import("./pages/dashboard/seguimiento/seguimiento.component").then(
            (m) => m.SeguimientoComponent,
          ),
      },
      {
        path: "asistencia",
        canActivate: [teacherGuard],
        loadComponent: () =>
          import("./pages/dashboard/asistencia/asistencia.component").then(
            (m) => m.AsistenciaComponent,
          ),
      },
      {
        path: "inscripciones",
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/inscripciones/inscripciones.component").then(
            (m) => m.InscripcionesComponent,
          ),
      },
      {
        path: "asistencia-cursos",
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/asistencia-cursos/asistencia-cursos.component").then(
            (m) => m.AsistenciaCursosComponent,
          ),
      },
      {
        path: "asistencia-general",
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/asistencia-general/asistencia-general.component").then(
            (m) => m.AsistenciaGeneralComponent,
          ),
      },
      {
        path: "asistencia-personal",
        canActivate: [
          rolesGuard("role_admin", "role_volunteer", "role_teacher"),
        ],
        loadComponent: () =>
          import("./pages/dashboard/asistencia-personal/asistencia-personal.component").then(
            (m) => m.AsistenciaPersonalComponent,
          ),
      },
      {
        path: "promocion-humana",
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/promocion-humana/promocion-humana.component").then(
            (m) => m.PromocionHumanaComponent,
          ),
      },
      {
        path: "promocion-humana/participantes/:participanteId",
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/promocion-humana/ficha/ficha.component").then(
            (m) => m.FichaComponent,
          ),
      },
      {
        path: "mi-proceso",
        canActivate: [participantGuard],
        loadComponent: () =>
          import("./pages/dashboard/mi-proceso/mi-proceso.component").then(
            (m) => m.MiProcesoComponent,
          ),
      },
      {
        path: "campanas",
        // Gestión de campañas: administración y voluntariado (HU-06).
        canActivate: [adminOrVolunteerGuard],
        loadComponent: () =>
          import("./pages/dashboard/campanas/campanas.component").then(
            (m) => m.CampanasComponent,
          ),
      },
      {
        path: "calendario",
        canActivate: [calendarGuard],
        loadComponent: () =>
          import("./pages/dashboard/calendario/calendario.component").then(
            (m) => m.CalendarioComponent,
          ),
      },
      {
        path: "notificaciones",
        loadComponent: () =>
          import("./pages/dashboard/notificaciones/notificaciones.component").then(
            (m) => m.NotificacionesComponent,
          ),
      },
      {
        path: "indicadores",
        canActivate: [adminGuard],
        loadComponent: () =>
          import("./pages/dashboard/indicadores/dashboard-page.component").then(
            (m) => m.DashboardPageComponent,
          ),
      },
      {
        // Registro de auditoría (HU-30, HU-35): solo administración.
        path: "auditoria",
        canActivate: [adminGuard],
        loadComponent: () =>
          import("./pages/dashboard/auditoria/auditoria.component").then(
            (m) => m.AuditoriaComponent,
          ),
      },
      {
        // HU-06: matriz de roles y permisos (solo lectura, solo admin).
        path: "permisos",
        canActivate: [adminGuard],
        loadComponent: () =>
          import("./pages/dashboard/permisos/permisos.component").then(
            (m) => m.PermisosComponent,
          ),
      },
      {
        path: "ayuda",
        loadComponent: () =>
          import("./pages/dashboard/ayuda/ayuda.component").then(
            (m) => m.AyudaComponent,
          ),
      },
    ],
  },
  {
    path: "400",
    redirectTo: "404",
    pathMatch: "full",
  },
  {
    path: "404",
    loadComponent: () =>
      import("./pages/not-found/not-found.component").then(
        (m) => m.NotFoundComponent,
      ),
  },
  {
    path: "not-found",
    redirectTo: "404",
    pathMatch: "full",
  },
  {
    path: "500",
    loadComponent: () =>
      import("./pages/server-error/server-error.component").then(
        (m) => m.ServerErrorComponent,
      ),
  },
  {
    path: "server-error",
    redirectTo: "500",
    pathMatch: "full",
  },
  {
    path: "error",
    redirectTo: "500",
    pathMatch: "full",
  },
  {
    path: "**",
    loadComponent: () =>
      import("./pages/not-found/not-found.component").then(
        (m) => m.NotFoundComponent,
      ),
  },
];

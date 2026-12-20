import {
  HttpInterceptorFn,
  HttpRequest,
  HttpResponse,
} from "@angular/common/http";
import { inject } from "@angular/core";
import { of } from "rxjs";
import { isMockAuthEnabled, MockAuthService } from "./mock-auth.state";
import {
  MOCK_ACTIVITIES,
  MOCK_AUDITORIA_API,
  MOCK_BIBLIOTECA,
  MOCK_CAMPAIGNS,
  MOCK_COMPLETED_COURSES,
  MOCK_CONTENIDOS_DOCENTES,
  MOCK_COURSES,
  MOCK_DASHBOARD_AREAS,
  MOCK_DASHBOARD_DATA,
  MOCK_DESCARGAS,
  MOCK_DRAFT_COURSES,
  MOCK_ENROLLMENTS,
  MOCK_EVENTS,
  MOCK_FICHA_DETALLE,
  MOCK_GENERAL_ATTENDANCE,
  MOCK_HISTORIAL_CURSO,
  MOCK_HITOS,
  MOCK_HP_BUSQUEDA,
  MOCK_INVITABLES,
  MOCK_JOB_APPLICATIONS,
  MOCK_JOB_OFFERS,
  MOCK_MATERIALS,
  MOCK_MI_LINEA,
  MOCK_PARTICIPANTES_RESUMEN,
  MOCK_PARTICIPANT_DOCUMENTS,
  MOCK_PARTICIPANT_SKILLS,
  MOCK_PERSONAL_ATTENDANCE_REPORT,
  MOCK_REPORTES,
  MOCK_RESUME,
  MOCK_SKILLS,
  MOCK_SUBMISSIONS,
  MOCK_TRAINING_AREAS,
  MOCK_USER_COURSES_MAP,
  MOCK_USERS,
} from "./mock-data";

function ok<T>(body: T, url: string) {
  return of(new HttpResponse({ status: 200, url, body }));
}

function resolvePathname(reqUrl: string): string | null {
  try {
    const origin =
      typeof window !== "undefined"
        ? window.location.origin
        : "http://localhost";
    return new URL(reqUrl, origin).pathname;
  } catch {
    return null;
  }
}

function resolveUsers(
  req: HttpRequest<unknown>,
  activeRoleId: string,
): HttpResponse<unknown> {
  const q = (req.params.get("q") ?? "").trim().toLowerCase();
  const role = (req.params.get("role") ?? "").trim();
  let users = MOCK_USERS;
  if (activeRoleId === "role_volunteer") {
    users = users.filter((u) => u.role_id === "role_participant");
  }
  if (role) {
    users = users.filter((u) => u.role_id === role);
  }
  if (q) {
    users = users.filter((u) =>
      `${u.first_name} ${u.last_name} ${u.email}`.toLowerCase().includes(q),
    );
  }
  return new HttpResponse({
    status: 200,
    url: req.url,
    body: { success: true, data: users },
  });
}

type RouteResolver = (
  req: HttpRequest<unknown>,
  pathname: string,
  method: string,
  mockAuth: MockAuthService,
) => unknown;

interface PatternRoute {
  pattern: RegExp;
  resolve: (pathname: string, method: string) => unknown;
}

const EDUCATION_EXACT_ROUTES = new Map<string, (method: string) => unknown>([
  ["/api/salud", () => ({ status: "ok", service: "education-mock" })],
  ["/api/areas-formativas", () => MOCK_TRAINING_AREAS],
  ["/api/materiales", () => MOCK_MATERIALS],
  ["/api/habilidades", () => MOCK_SKILLS],
  ["/api/asistencia-general/reporte", () => []],
  ["/api/asistencia-general", () => MOCK_GENERAL_ATTENDANCE],
  ["/api/biblioteca/descargas", () => MOCK_DESCARGAS],
  ["/api/biblioteca", () => MOCK_BIBLIOTECA],
  ["/api/participantes", () => MOCK_PARTICIPANTES_RESUMEN],
  ["/api/participante/habilidades", () => MOCK_PARTICIPANT_SKILLS],
  ["/api/participante/cursos-finalizados", () => MOCK_COMPLETED_COURSES],
  ["/api/participante/cursos", () => MOCK_COURSES.slice(0, 2)],
  ["/api/auditoria", () => MOCK_AUDITORIA_API],
  [
    "/api/cursos",
    (method) => (method === "GET" ? MOCK_COURSES : MOCK_COURSES[0]),
  ],
  ["/api/cursos/borradores", () => MOCK_DRAFT_COURSES],
  [
    "/api/docente/cursos",
    (method) => (method === "GET" ? MOCK_COURSES : MOCK_COURSES[0]),
  ],
  ["/api/docente/cursos/borradores", () => []],
]);

const EDUCATION_PATTERN_ROUTES: readonly PatternRoute[] = [
  {
    pattern: /^\/api\/participante\/cursos\/[^/]+$/,
    resolve: () => ({
      curso: MOCK_COURSES[0],
      actividades: MOCK_ACTIVITIES,
      progreso: {
        actividadesTotal: MOCK_ACTIVITIES.length,
        actividadesCompletadas: 1,
        porcentaje: 50,
      },
    }),
  },
  {
    pattern: /^\/api\/participants\/[^/]+\/habilidades$/,
    resolve: () => MOCK_PARTICIPANT_SKILLS,
  },
  {
    pattern: /^\/api\/participants\/[^/]+\/cursos-finalizados$/,
    resolve: () => MOCK_COMPLETED_COURSES,
  },
  {
    pattern: /^\/api\/participants\/[^/]+\/inscripciones$/,
    resolve: () => MOCK_ENROLLMENTS,
  },
  {
    pattern: /^\/api\/participants\/[^/]+\/cursos$/,
    resolve: () => MOCK_COURSES.slice(0, 2),
  },
  {
    pattern: /^\/api\/participants\/[^/]+\/asistencia$/,
    resolve: () => MOCK_HISTORIAL_CURSO,
  },
  {
    pattern: /^\/api\/participants\/[^/]+\/asistencia-personal$/,
    resolve: () => MOCK_PERSONAL_ATTENDANCE_REPORT,
  },
  {
    pattern: /^\/api\/public\/cv\/[^/]+$/,
    resolve: () => ({
      habilidades: MOCK_PARTICIPANT_SKILLS.map((s) => s.nombre),
      cursosFinalizados: MOCK_COMPLETED_COURSES,
    }),
  },
  {
    pattern: /^\/api\/docentes\/[^/]+\/cursos$/,
    resolve: (_p, method) =>
      method === "GET" ? MOCK_COURSES : MOCK_COURSES[0],
  },
  {
    pattern: /^\/api\/(?:docente\/)?cursos\/[^/]+\/actividades$/,
    resolve: (_p, method) =>
      method === "GET" ? MOCK_ACTIVITIES : MOCK_ACTIVITIES[0],
  },
  {
    pattern: /^\/api\/(?:docente\/)?cursos\/[^/]+\/inscripciones$/,
    resolve: (pathname, method) => {
      const cursoId = pathname.split("/").at(-2);
      const byCourse = MOCK_ENROLLMENTS.filter((e) => e.cursoId === cursoId);
      return method === "GET" ? byCourse : MOCK_ENROLLMENTS[0];
    },
  },
  {
    pattern: /^\/api\/docente\/cursos\/[^/]+\/inscriptos$/,
    resolve: () => MOCK_ENROLLMENTS,
  },
  {
    pattern: /^\/api\/cursos\/[^/]+\/inscriptos-activos$/,
    resolve: () => ({ total: MOCK_ENROLLMENTS.length }),
  },
  {
    pattern: /^\/api\/(?:docente\/)?cursos\/[^/]+\/progreso$/,
    resolve: () => [],
  },
  {
    pattern: /^\/api\/cursos\/[^/]+\/habilidades$/,
    resolve: () => ({ habilidades: MOCK_SKILLS, porActividad: {} }),
  },
  {
    pattern: /^\/api\/(?:docente\/)?cursos\/[^/]+$/,
    resolve: (pathname) => {
      const id = pathname.split("/").pop();
      const all = [...MOCK_COURSES, ...MOCK_DRAFT_COURSES];
      return all.find((c) => c.id === id) ?? MOCK_COURSES[0];
    },
  },
  {
    pattern: /^\/api\/(?:docente\/)?actividades\/[^/]+\/entregas$/,
    resolve: () => MOCK_SUBMISSIONS,
  },
];

function resolveBulkUserCoursesMock(body: unknown) {
  const rawIds =
    body && typeof body === "object"
      ? (body as { user_ids?: unknown }).user_ids
      : undefined;
  const userIds = Array.isArray(rawIds)
    ? rawIds.filter((id): id is string => typeof id === "string")
    : [];
  return userIds.map((userId) => ({
    user_id: userId,
    courses: MOCK_USER_COURSES_MAP[userId] ?? [],
  }));
}

function resolveContenidosDocentesMock(
  method: string,
  estadoParam: string | null,
): unknown {
  if (method !== "GET") {
    return MOCK_CONTENIDOS_DOCENTES[0];
  }
  const estado = (estadoParam ?? "").trim().toLowerCase();
  if (!estado) {
    return MOCK_CONTENIDOS_DOCENTES;
  }
  return MOCK_CONTENIDOS_DOCENTES.filter((c) => c.estadoModeracion === estado);
}

function resolveEducationMock(
  pathname: string,
  method: string,
  body?: unknown,
  estadoParam: string | null = null,
): unknown {
  if (pathname === "/api/bulk-cursos-usuarios" && method === "POST") {
    return resolveBulkUserCoursesMock(body);
  }
  const exact = EDUCATION_EXACT_ROUTES.get(pathname);
  if (exact) {
    return exact(method);
  }
  if (pathname.startsWith("/api/contenidos-docentes")) {
    return resolveContenidosDocentesMock(method, estadoParam);
  }
  if (pathname.startsWith("/api/comentarios")) {
    return method === "GET" ? [] : { ok: true };
  }
  const matched = EDUCATION_PATTERN_ROUTES.find((r) =>
    r.pattern.test(pathname),
  );
  if (matched) {
    return matched.resolve(pathname, method);
  }
  return method === "GET" ? [] : { ok: true };
}

function resolveAuthMock(
  req: HttpRequest<unknown>,
  pathname: string,
  method: string,
  mockAuth: MockAuthService,
): unknown {
  if (pathname === "/api/v1/auth/me") {
    return mockAuth.getMeResponse();
  }
  if (pathname === "/api/v1/auth/refresh") {
    return { token: "mock-local-token", user: mockAuth.getMeResponse().user };
  }
  if (pathname === "/api/v1/auth/logout") {
    try {
      localStorage.removeItem("isAuthenticated");
    } catch {
      // Ignore storage errors.
    }
    return { message: "Sesión simulada cerrada" };
  }
  if (pathname === "/api/v1/auth/auditoria") {
    return MOCK_AUDITORIA_API;
  }
  if (pathname === "/api/v1/profile/me") {
    if (method === "PUT") {
      const body =
        req.body && typeof req.body === "object"
          ? (req.body as Record<string, unknown>)
          : {};
      return { ...mockAuth.getMeResponse().user, ...body };
    }
    return mockAuth.getProfileResponse();
  }
  return undefined;
}

function resolveUsersMutationMock(
  pathname: string,
  method: string,
  body: unknown,
): unknown {
  const payload = body && typeof body === "object" ? body : {};
  const approvalMatch = /^\/api\/v1\/users\/([^/]+)\/approval$/.exec(pathname);
  if (approvalMatch && method === "PATCH") {
    const user =
      MOCK_USERS.find((u) => u.user_id === approvalMatch[1]) ?? MOCK_USERS[0];
    return { success: true, data: { ...user, ...payload } };
  }
  if (/^\/api\/v1\/users\/[^/]+$/.test(pathname)) {
    const userId = pathname.split("/")[4];
    const user = MOCK_USERS.find((u) => u.user_id === userId) ?? MOCK_USERS[0];
    if (method === "DELETE") {
      return { success: true };
    }
    return { success: true, data: { ...user, ...payload } };
  }
  return undefined;
}

function resolveUsersMock(
  req: HttpRequest<unknown>,
  pathname: string,
  method: string,
  mockAuth: MockAuthService,
): unknown {
  if (pathname === "/api/v1/users/invitables") {
    return { success: true, data: MOCK_INVITABLES };
  }
  if (pathname === "/api/v1/users/me/devices") {
    return {};
  }
  if (/^\/api\/v1\/participants\/[^/]+\/documents$/.test(pathname)) {
    return method === "GET"
      ? { success: true, data: MOCK_PARTICIPANT_DOCUMENTS }
      : { success: true, data: MOCK_PARTICIPANT_DOCUMENTS[0] };
  }
  if (/^\/api\/v1\/users\/[^/]+\/profile$/.test(pathname)) {
    const userId = pathname.split("/")[4];
    const user = MOCK_USERS.find((u) => u.user_id === userId) ?? MOCK_USERS[0];
    return { success: true, data: { user, role_data: user.role_data ?? {} } };
  }
  if (pathname === "/api/v1/users") {
    return method === "GET"
      ? resolveUsers(req, mockAuth.getActiveOption().roleId).body
      : { success: true, data: MOCK_USERS[0] };
  }
  return resolveUsersMutationMock(pathname, method, req.body);
}

const V1_EXACT_ROUTES = new Map<string, (method: string) => unknown>([
  ["/api/v1/dashboard/areas", () => MOCK_DASHBOARD_AREAS],
  ["/api/v1/dashboard/resumen", () => MOCK_DASHBOARD_DATA],
  [
    "/api/v1/dashboard/reportes",
    (method) => (method === "GET" ? MOCK_REPORTES : MOCK_REPORTES[0]),
  ],
  [
    "/api/v1/campaigns/publicas",
    () => {
      const published = MOCK_CAMPAIGNS.filter((c) => c.estado === "publicada");
      return { items: published, total: published.length };
    },
  ],
  ["/api/v1/campaigns/auditoria", () => MOCK_AUDITORIA_API],
  ["/api/v1/labor-integration/auditoria", () => MOCK_AUDITORIA_API],
  ["/api/v1/human-promotion/participantes", () => MOCK_HP_BUSQUEDA],
  ["/api/v1/human-promotion/fichas", () => MOCK_FICHA_DETALLE],
  ["/api/v1/human-promotion/mi-linea-de-tiempo", () => MOCK_MI_LINEA],
  ["/api/v1/human-promotion/auditoria", () => MOCK_AUDITORIA_API],
  ["/api/v1/rxresume/auditoria", () => MOCK_AUDITORIA_API],
  ["/api/v1/rxresume/participants", () => [MOCK_RESUME]],
]);

const V1_PATTERN_ROUTES: readonly PatternRoute[] = [
  {
    pattern: /^\/api\/v1\/labor-integration\/offers\/[^/]+\/applications$/,
    resolve: () => MOCK_JOB_APPLICATIONS,
  },
  {
    pattern: /^\/api\/v1\/human-promotion\/fichas\/[^/]+\/hitos$/,
    resolve: (_p, method) => (method === "GET" ? MOCK_HITOS : MOCK_HITOS[0]),
  },
  {
    pattern: /^\/api\/v1\/human-promotion\/fichas\/[^/]+\/actividad$/,
    resolve: () => MOCK_MI_LINEA.actividad,
  },
  {
    pattern: /^\/api\/v1\/campaigns/,
    resolve: (_p, method) =>
      method === "GET"
        ? MOCK_CAMPAIGNS
        : { mensaje: "Acción simulada (mock)", campana: MOCK_CAMPAIGNS[0] },
  },
  {
    pattern: /^\/api\/v1\/labor-integration\/offers/,
    resolve: (_p, method) =>
      method === "GET" ? MOCK_JOB_OFFERS : MOCK_JOB_OFFERS[0],
  },
  {
    pattern: /^\/api\/v1\/calendar\/events/,
    resolve: (_p, method) => (method === "GET" ? MOCK_EVENTS : MOCK_EVENTS[0]),
  },
  {
    pattern: /^\/api\/v1\/rxresume\/.*\/pdf-status$/,
    resolve: () => ({ ready: true }),
  },
  {
    pattern: /^\/api\/v1\/rxresume\//,
    resolve: () => MOCK_RESUME,
  },
];

function resolveV1DomainMock(
  _req: HttpRequest<unknown>,
  pathname: string,
  method: string,
): unknown {
  const exact = V1_EXACT_ROUTES.get(pathname);
  if (exact) {
    return exact(method);
  }
  const matched = V1_PATTERN_ROUTES.find((r) => r.pattern.test(pathname));
  return matched ? matched.resolve(pathname, method) : undefined;
}

const MOCK_HANDLERS: readonly RouteResolver[] = [
  resolveAuthMock,
  resolveUsersMock,
  resolveV1DomainMock,
];

/**
 * Localhost-only HTTP mock interceptor. Returns immediately when `mockAuth` is disabled
 * or outside localhost so production, staging, and local real-backend modes are untouched.
 */
export const mockHttpInterceptor: HttpInterceptorFn = (req, next) => {
  if (!isMockAuthEnabled()) {
    return next(req);
  }

  const pathname = resolvePathname(req.url);
  if (!pathname?.startsWith("/api/")) {
    return next(req);
  }

  const mockAuth = inject(MockAuthService);
  const method = req.method.toUpperCase();

  for (const handler of MOCK_HANDLERS) {
    const result = handler(req, pathname, method, mockAuth);
    if (result !== undefined) {
      return ok(result, req.url);
    }
  }

  return ok(
    resolveEducationMock(pathname, method, req.body, req.params.get("estado")),
    req.url,
  );
};

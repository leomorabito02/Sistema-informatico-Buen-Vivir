import { Injectable, isDevMode, signal } from "@angular/core";
import { environment } from "../../../environments/environment";
import { MeResponse, ProfileResponse, User } from "../models/auth.model";

export type MockRoleKey =
  | "role_admin"
  | "role_volunteer"
  | "role_teacher"
  | "role_teacher_external"
  | "role_participant"
  | "role_company"
  | "role_dev";

export interface MockRoleOption {
  key: MockRoleKey;
  label: string;
  roleId: string;
  isExternal?: boolean;
  user: User;
}

const LOCAL_HOSTNAMES = new Set(["localhost", "127.0.0.1", "[::1]"]);
const MOCK_ROLE_STORAGE_KEY = "bv_mock_role";
const DEFAULT_MOCK_ROLE: MockRoleKey = "role_admin";
const AUTH_LOCAL_FLAG_KEY = "isAuthenticated";

/**
 * Returns true only when the dedicated `mock` build configuration is active,
 * Angular is running in dev mode, and the browser hostname is strictly localhost.
 */
export function isMockAuthEnabled(
  hostname: string | undefined = typeof window !== "undefined"
    ? window.location.hostname
    : undefined,
  mockFlag: boolean = Boolean(environment.mockAuth),
  devMode: boolean = isDevMode(),
): boolean {
  if (!mockFlag || !devMode || !hostname) {
    return false;
  }
  return LOCAL_HOSTNAMES.has(hostname.toLowerCase());
}

function buildMockUser(
  overrides: Partial<User> & {
    user_id: string;
    first_name: string;
    last_name: string;
    email: string;
    role_id: string;
    role_name: string;
  },
): User {
  const { role_name, ...userFields } = overrides;
  const now = "2026-01-15T10:00:00Z";
  return {
    phone: "+54 9 351 555-0100",
    status: "active",
    twofa_enabled: false,
    is_email_verified: true,
    created_at: now,
    updated_at: now,
    role: {
      role_id: userFields.role_id,
      name: role_name,
    },
    ...userFields,
  };
}

export const MOCK_ROLES: readonly MockRoleOption[] = [
  {
    key: "role_admin",
    label: "Responsable",
    roleId: "role_admin",
    user: buildMockUser({
      user_id: "mock-user-admin",
      first_name: "Lucía",
      last_name: "Mendoza",
      email: "admin.mock@buenvivir.local",
      role_id: "role_admin",
      role_name: "Administrador",
    }),
  },
  {
    key: "role_volunteer",
    label: "Voluntariado",
    roleId: "role_volunteer",
    user: buildMockUser({
      user_id: "mock-user-volunteer",
      first_name: "Martín",
      last_name: "Soria",
      email: "voluntariado.mock@buenvivir.local",
      role_id: "role_volunteer",
      role_name: "Voluntario",
      role_data: {
        approval_status: "approved",
        approval_date: "2026-01-16T10:00:00Z",
        approved_by: "mock-user-admin",
      },
    }),
  },
  {
    key: "role_teacher",
    label: "Docente interno",
    roleId: "role_teacher",
    isExternal: false,
    user: buildMockUser({
      user_id: "mock-user-teacher",
      first_name: "Sofía",
      last_name: "Herrera",
      email: "docente.mock@buenvivir.local",
      role_id: "role_teacher",
      role_name: "Docente",
      role_data: {
        specialization: "Desarrollo web y herramientas digitales",
        is_external: false,
      },
    }),
  },
  {
    key: "role_teacher_external",
    label: "Docente externo",
    roleId: "role_teacher",
    isExternal: true,
    user: buildMockUser({
      user_id: "mock-user-teacher-ext",
      first_name: "Diego",
      last_name: "Peralta",
      email: "docente.ext.mock@buenvivir.local",
      role_id: "role_teacher",
      role_name: "Docente externo",
      role_data: {
        specialization: "Comunicación comunitaria",
        is_external: true,
      },
    }),
  },
  {
    key: "role_participant",
    label: "Participante",
    roleId: "role_participant",
    user: buildMockUser({
      user_id: "mock-user-participant",
      first_name: "Valentina",
      last_name: "Ríos",
      email: "participante.mock@buenvivir.local",
      role_id: "role_participant",
      role_name: "Participante",
      role_data: {
        dni: "40123456",
        birthdate: "1998-05-14",
        address: "Av. Colón 1250, Córdoba",
        gender: "Femenino",
        emergency_contact_name: "Marta Ríos",
        emergency_contact_phone: "+54 9 351 555-0199",
      },
    }),
  },
  {
    key: "role_company",
    label: "Empresa",
    roleId: "role_company",
    user: buildMockUser({
      user_id: "mock-user-company",
      first_name: "Recursos",
      last_name: "Solares SA",
      email: "empresa.mock@buenvivir.local",
      role_id: "role_company",
      role_name: "Empresa",
      role_data: {
        business_name: "Solares SA",
        cuit: "30-71234567-8",
        approval_status: "approved",
      },
    }),
  },
  {
    key: "role_dev",
    label: "Desarrollo",
    roleId: "role_dev",
    user: buildMockUser({
      user_id: "mock-user-dev",
      first_name: "Alex",
      last_name: "Dev",
      email: "dev.mock@buenvivir.local",
      role_id: "role_dev",
      role_name: "Desarrollo",
    }),
  },
];

function isValidMockRoleKey(value: string | null): value is MockRoleKey {
  return MOCK_ROLES.some((r) => r.key === value);
}

function readStoredMockRole(): MockRoleKey {
  if (typeof sessionStorage === "undefined") {
    return DEFAULT_MOCK_ROLE;
  }
  try {
    const saved = sessionStorage.getItem(MOCK_ROLE_STORAGE_KEY);
    return isValidMockRoleKey(saved) ? saved : DEFAULT_MOCK_ROLE;
  } catch {
    return DEFAULT_MOCK_ROLE;
  }
}

@Injectable({ providedIn: "root" })
export class MockAuthService {
  readonly roles = MOCK_ROLES;
  readonly activeRoleKey = signal<MockRoleKey>(readStoredMockRole());

  getActiveOption(): MockRoleOption {
    const key = this.activeRoleKey();
    return MOCK_ROLES.find((r) => r.key === key) ?? MOCK_ROLES[0];
  }

  getMeResponse(): MeResponse {
    const active = this.getActiveOption();
    return {
      user: { ...active.user },
      role_id: active.roleId,
      approval_status: "approved",
      user_status: "active",
      is_external: Boolean(active.isExternal),
    };
  }

  getProfileResponse(): ProfileResponse {
    const active = this.getActiveOption();
    return {
      user: { ...active.user },
      role_data: active.user.role_data ? { ...active.user.role_data } : {},
    };
  }

  selectRole(key: MockRoleKey): void {
    if (!isMockAuthEnabled()) {
      return;
    }
    this.activeRoleKey.set(key);
    try {
      sessionStorage.setItem(MOCK_ROLE_STORAGE_KEY, key);
      localStorage.setItem(AUTH_LOCAL_FLAG_KEY, "true");
    } catch {
      // Ignore storage errors in restricted contexts.
    }
    const path = window.location.pathname;
    if (path === "/login" || path === "/register" || path === "/") {
      window.location.assign("/dashboard");
      return;
    }
    window.location.reload();
  }

  ensureLocalAuthFlag(): void {
    if (!isMockAuthEnabled()) {
      return;
    }
    try {
      localStorage.setItem(AUTH_LOCAL_FLAG_KEY, "true");
    } catch {
      // Ignore storage errors in restricted contexts.
    }
  }
}

let fetchPatched = false;

function extractRequestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

/**
 * Installs localhost-only mock state before initial route activation and intercepts
 * `fetch` exclusively for `/api/v1/notifications*` (used by NotificationsService).
 */
export function initMockAuth(
  mockNotificationsFactory?: (pathname: string, method: string) => unknown,
): void {
  if (!isMockAuthEnabled()) {
    return;
  }
  try {
    localStorage.setItem(AUTH_LOCAL_FLAG_KEY, "true");
  } catch {
    // Ignore storage errors in restricted contexts.
  }

  if (
    fetchPatched ||
    typeof window === "undefined" ||
    typeof window.fetch !== "function" ||
    !mockNotificationsFactory
  ) {
    return;
  }

  const originalFetch = window.fetch.bind(window);
  window.fetch = async (
    input: RequestInfo | URL,
    init?: RequestInit,
  ): Promise<Response> => {
    const rawUrl = extractRequestUrl(input);
    let pathname = "";
    try {
      pathname = new URL(rawUrl, window.location.origin).pathname;
    } catch {
      return originalFetch(input, init);
    }

    if (!pathname.startsWith("/api/v1/notifications")) {
      return originalFetch(input, init);
    }

    const method = (init?.method ?? "GET").toUpperCase();
    const body = mockNotificationsFactory(pathname, method);
    return new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  };
  fetchPatched = true;
}

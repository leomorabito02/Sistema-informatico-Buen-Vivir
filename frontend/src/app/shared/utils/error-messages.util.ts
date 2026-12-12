import { HttpErrorResponse } from "@angular/common/http";

export type PushErrorCode =
  | "unsupported"
  | "ios_pwa_required"
  | "insecure_context"
  | "permission_denied"
  | "permission_dismissed"
  | "missing_vapid"
  | "sw_registration_failed"
  | "token_failed"
  | "device_registration_failed"
  | "unknown";

export interface SpanishErrorDetail {
  title: string;
  message: string;
}

const KNOWN_ENGLISH_ERROR_MAP: ReadonlyArray<{
  pattern: RegExp;
  detail: SpanishErrorDetail;
}> = [
  {
    pattern: /failed to fetch|networkerror|network request failed|load failed/i,
    detail: {
      title: "Sin conexión con el servidor",
      message:
        "No pudimos conectarnos con el servidor. Verificá tu conexión a internet e intentá nuevamente.",
    },
  },
  {
    pattern: /missing notification id/i,
    detail: {
      title: "Notificación no válida",
      message: "Falta el identificador de la notificación solicitada.",
    },
  },
  {
    pattern: /notification not found/i,
    detail: {
      title: "Notificación no encontrada",
      message: "La notificación ya no existe o fue eliminada.",
    },
  },
  {
    pattern: /invalid request body|failed to read request body/i,
    detail: {
      title: "Datos inválidos",
      message: "No pudimos procesar los datos enviados. Intentá nuevamente.",
    },
  },
  {
    pattern: /category is required|invalid.*category/i,
    detail: {
      title: "Categoría inválida",
      message: "La categoría de notificación indicada no es válida.",
    },
  },
  {
    pattern: /user_id is required/i,
    detail: {
      title: "Sesión requerida",
      message: "No pudimos identificar tu cuenta. Iniciá sesión nuevamente.",
    },
  },
  {
    pattern: /unauthorized|missing authentication|unauthenticated/i,
    detail: {
      title: "Sesión expirada",
      message:
        "Tu sesión venció o no está autorizada. Iniciá sesión nuevamente.",
    },
  },
  {
    pattern: /forbidden|permission denied|access denied/i,
    detail: {
      title: "Acceso denegado",
      message: "No tenés permisos para realizar esta acción.",
    },
  },
  {
    pattern: /too many requests|rate limit/i,
    detail: {
      title: "Demasiados intentos",
      message:
        "Realizaste muchas solicitudes seguidas. Esperá unos segundos y volvé a intentar.",
    },
  },
  {
    pattern: /timeout|timed out|deadline exceeded/i,
    detail: {
      title: "Tiempo de espera agotado",
      message:
        "El servidor tardó demasiado en responder. Intentá nuevamente en unos instantes.",
    },
  },
  {
    pattern:
      /internal server error|bad gateway|service unavailable|gateway timeout/i,
    detail: {
      title: "Problema en el servidor",
      message:
        "Ocurrió un inconveniente temporal en el servidor. Intentá nuevamente en unos instantes.",
    },
  },
  {
    pattern: /failed to load notifications/i,
    detail: {
      title: "Error al cargar notificaciones",
      message:
        "No pudimos cargar tus notificaciones en este momento. Intentá nuevamente.",
    },
  },
  {
    pattern: /failed to fetch notification detail/i,
    detail: {
      title: "Error al abrir la notificación",
      message: "No pudimos cargar el detalle de la notificación.",
    },
  },
  {
    pattern: /failed to mark notification as read/i,
    detail: {
      title: "No se pudo actualizar",
      message:
        "No pudimos marcar la notificación como leída. Intentá nuevamente.",
    },
  },
  {
    pattern: /failed to mark all as read/i,
    detail: {
      title: "No se pudieron actualizar",
      message:
        "No pudimos marcar todas las notificaciones como leídas. Intentá nuevamente.",
    },
  },
  {
    pattern: /failed to delete notification/i,
    detail: {
      title: "Error al eliminar",
      message: "No pudimos eliminar la notificación. Intentá nuevamente.",
    },
  },
  {
    pattern: /failed to (load|initialize|update|save).*preference/i,
    detail: {
      title: "Error en preferencias",
      message:
        "No pudimos actualizar tus preferencias de notificación. Intentá nuevamente.",
    },
  },
];

const HTTP_STATUS_MAP: Readonly<Record<number, SpanishErrorDetail>> = {
  0: {
    title: "Sin conexión con el servidor",
    message:
      "No pudimos comunicarnos con el servidor. Verificá tu conexión a internet e intentá nuevamente.",
  },
  400: {
    title: "Solicitud inválida",
    message:
      "Algunos datos enviados no son válidos. Revisá la información e intentá nuevamente.",
  },
  401: {
    title: "Sesión no autorizada",
    message: "Tu sesión expiró o no es válida. Iniciá sesión nuevamente.",
  },
  403: {
    title: "Acceso denegado",
    message: "No tenés permisos para realizar esta acción.",
  },
  404: {
    title: "Recurso no encontrado",
    message: "No encontramos el elemento solicitado en el servidor.",
  },
  408: {
    title: "Tiempo de espera agotado",
    message:
      "La solicitud tardó demasiado en responder. Intentá nuevamente en unos segundos.",
  },
  409: {
    title: "Conflicto de datos",
    message:
      "La acción no pudo completarse porque el recurso ya existe o fue modificado.",
  },
  413: {
    title: "Archivo demasiado grande",
    message: "El archivo supera el tamaño máximo permitido.",
  },
  422: {
    title: "Datos incompletos o inválidos",
    message: "Revisá los campos ingresados antes de volver a intentar.",
  },
  423: {
    title: "Cuenta temporalmente bloqueada",
    message:
      "La cuenta se encuentra bloqueada temporalmente. Intentá más tarde o contactá al centro.",
  },
  429: {
    title: "Demasiadas solicitudes",
    message:
      "Hiciste demasiados intentos en poco tiempo. Esperá unos instantes antes de volver a intentar.",
  },
  500: {
    title: "Error del servidor",
    message:
      "Ocurrió un problema inesperado en el servidor. Intentá nuevamente en unos instantes.",
  },
  502: {
    title: "Servicio temporalmente no disponible",
    message:
      "Uno de los servicios no respondió correctamente. Intentá nuevamente en unos segundos.",
  },
  503: {
    title: "Servicio en mantenimiento",
    message:
      "El servicio no está disponible en este momento. Intentá nuevamente más tarde.",
  },
  504: {
    title: "Demora del servidor",
    message:
      "El servidor tardó demasiado en responder. Intentá nuevamente en unos instantes.",
  },
};

const PUSH_ERROR_MAP: Readonly<Record<PushErrorCode, SpanishErrorDetail>> = {
  unsupported: {
    title: "Notificaciones del navegador no disponibles",
    message:
      "Este navegador no admite notificaciones del dispositivo. Igual vas a recibir todos los avisos dentro del sistema.",
  },
  ios_pwa_required: {
    title: "Instalá la aplicación para activar avisos",
    message:
      "En iPhone o iPad primero agregá Buen Vivir a tu pantalla de inicio y abrila desde ahí para habilitar las notificaciones del dispositivo.",
  },
  insecure_context: {
    title: "Conexión segura requerida",
    message:
      "Las notificaciones del navegador solo funcionan en conexiones seguras (HTTPS).",
  },
  permission_denied: {
    title: "Notificaciones bloqueadas en el navegador",
    message:
      "Bloqueaste el permiso para este sitio. Para activarlas, habilitalas desde el ícono de configuración o candado junto a la dirección web.",
  },
  permission_dismissed: {
    title: "Permiso no confirmado",
    message:
      "Cerraste la solicitud sin aceptar. Podés activar las notificaciones cuando quieras desde esta pantalla.",
  },
  missing_vapid: {
    title: "Notificaciones no configuradas",
    message:
      "La clave de notificaciones push no está configurada en este entorno. Seguís recibiendo avisos dentro del sistema.",
  },
  sw_registration_failed: {
    title: "Error al iniciar el servicio de avisos",
    message:
      "No pudimos registrar el servicio de notificaciones en tu navegador. Recargá la página e intentá nuevamente.",
  },
  token_failed: {
    title: "No pudimos activar este dispositivo",
    message:
      "Ocurrió un problema al conectar con el servicio de notificaciones. Verificá tu conexión e intentá nuevamente.",
  },
  device_registration_failed: {
    title: "Dispositivo no guardado",
    message:
      "Activaste el permiso, pero no pudimos registrar este dispositivo en el servidor. Intentá nuevamente en unos instantes.",
  },
  unknown: {
    title: "Error al activar notificaciones",
    message:
      "Ocurrió un error inesperado al configurar las notificaciones del navegador. Intentá nuevamente.",
  },
};

/**
 * Resolves a push/FCM failure code and optional raw Firebase/browser error into
 * a clear, user-facing Spanish title and message.
 */
export function resolvePushErrorMessage(
  code: PushErrorCode,
  rawError?: unknown,
): SpanishErrorDetail {
  const firebaseCode = extractFirebaseErrorCode(rawError);
  if (
    firebaseCode === "messaging/permission-blocked" ||
    firebaseCode === "messaging/notifications-blocked"
  ) {
    return PUSH_ERROR_MAP.permission_denied;
  }
  if (firebaseCode === "messaging/unsupported-browser") {
    return PUSH_ERROR_MAP.unsupported;
  }
  if (firebaseCode === "messaging/failed-service-worker-registration") {
    return PUSH_ERROR_MAP.sw_registration_failed;
  }
  if (
    firebaseCode === "messaging/token-subscribe-failed" ||
    firebaseCode === "messaging/token-subscribe-no-token"
  ) {
    return PUSH_ERROR_MAP.token_failed;
  }

  return PUSH_ERROR_MAP[code] ?? PUSH_ERROR_MAP.unknown;
}

/**
 * Normalizes any HTTP, fetch, or runtime error into a clear Spanish message,
 * translating known English backend/network strings and avoiding raw technical leaks.
 */
export function resolveHttpErrorMessage(
  error: unknown,
  fallbackTitle?: string,
): SpanishErrorDetail {
  const status = extractHttpStatus(error);
  const rawMessage = extractRawMessage(error);

  if (rawMessage) {
    const translated = translateKnownEnglishMessage(rawMessage);
    if (translated) {
      return fallbackTitle
        ? { title: fallbackTitle, message: translated.message }
        : translated;
    }

    if (!looksLikeRawTechnicalOrEnglishError(rawMessage)) {
      const base =
        status !== null && HTTP_STATUS_MAP[status]
          ? HTTP_STATUS_MAP[status]
          : { title: "Error inesperado", message: rawMessage };
      return {
        title: fallbackTitle || base.title,
        message: rawMessage,
      };
    }
  }

  if (status !== null) {
    const mapped =
      HTTP_STATUS_MAP[status] ??
      (status >= 500 ? HTTP_STATUS_MAP[500] : HTTP_STATUS_MAP[400]);
    return {
      title: fallbackTitle || mapped.title,
      message: mapped.message,
    };
  }

  return {
    title: fallbackTitle || "Error inesperado",
    message:
      "Ocurrió un inconveniente inesperado. Por favor, intentá nuevamente.",
  };
}

/**
 * Builds a Spanish Error from a non-OK Fetch API response without leaking raw English status texts.
 */
export async function buildFetchSpanishError(
  res: Response,
  fallbackTitle?: string,
): Promise<Error & { status: number; title: string }> {
  let bodyMessage = "";
  try {
    const contentType = res.headers.get("content-type") ?? "";
    if (contentType.includes("application/json")) {
      const data = (await res.clone().json()) as {
        message?: unknown;
        error?: unknown;
      };
      if (typeof data?.message === "string" && data.message.trim()) {
        bodyMessage = data.message.trim();
      } else if (typeof data?.error === "string" && data.error.trim()) {
        bodyMessage = data.error.trim();
      }
    } else {
      const text = (await res.clone().text()).trim();
      if (text && text.length < 240 && !text.startsWith("<")) {
        bodyMessage = text;
      }
    }
  } catch {
    // Ignore unreadable error bodies and fall back to status mapping.
  }

  const resolved = resolveHttpErrorMessage(
    { status: res.status, message: bodyMessage },
    fallbackTitle,
  );
  return Object.assign(new Error(resolved.message), {
    status: res.status,
    title: resolved.title,
  });
}

function extractFirebaseErrorCode(error: unknown): string {
  if (error && typeof error === "object" && "code" in error) {
    const code = (error as { code?: unknown }).code;
    if (typeof code === "string") {
      return code;
    }
  }
  return "";
}

function extractHttpStatus(error: unknown): number | null {
  if (error instanceof HttpErrorResponse) {
    return error.status;
  }
  if (error && typeof error === "object" && "status" in error) {
    const status = (error as { status?: unknown }).status;
    if (typeof status === "number" && Number.isFinite(status)) {
      return status;
    }
  }
  return null;
}

function pickTrimmedString(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

function extractMessageFromBody(body: unknown): string {
  if (typeof body === "string") {
    const trimmed = body.trim();
    return trimmed && !trimmed.startsWith("<") ? trimmed : "";
  }
  if (!body || typeof body !== "object") {
    return "";
  }
  const record = body as { message?: unknown; error?: unknown };
  return pickTrimmedString(record.message) || pickTrimmedString(record.error);
}

function extractRawMessage(error: unknown): string {
  if (typeof error === "string") {
    return error.trim();
  }
  if (error instanceof HttpErrorResponse) {
    return extractMessageFromBody(error.error);
  }
  if (!error || typeof error !== "object") {
    return "";
  }
  const record = error as { error?: unknown; message?: unknown };
  return (
    extractMessageFromBody(record.error) || pickTrimmedString(record.message)
  );
}

function translateKnownEnglishMessage(
  rawMessage: string,
): SpanishErrorDetail | null {
  for (const entry of KNOWN_ENGLISH_ERROR_MAP) {
    if (entry.pattern.test(rawMessage)) {
      return entry.detail;
    }
  }
  return null;
}

function looksLikeRawTechnicalOrEnglishError(message: string): boolean {
  return (
    /^http\s+failure\s+response/i.test(message) ||
    /^failed to\s+/i.test(message) ||
    /\bHTTP\s+\d{3}\b/.test(message) ||
    /^(typeerror|syntaxerror|referenceerror|aborterror|domexception)\b/i.test(
      message,
    ) ||
    /(?:\bunexpected token\b|\bcannot read propert|\bsql:|\bpq:|\brpc error:|\bdial tcp\b|\beof\b)/i.test(
      message,
    ) ||
    /^[A-Z0-9_]{4,}$/.test(message)
  );
}

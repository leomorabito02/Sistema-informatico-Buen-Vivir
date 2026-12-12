import {
  HttpContextToken,
  HttpInterceptorFn,
  HttpErrorResponse,
  HttpHeaders,
} from "@angular/common/http";
import { inject } from "@angular/core";
import { Router } from "@angular/router";
import { catchError, throwError } from "rxjs";
import { AlertService } from "../../services/alert.service";
import { NetworkStatusService } from "../../services/network-status.service";
import { resolveHttpErrorMessage } from "../../shared/utils/error-messages.util";

export const SKIP_GLOBAL_ERROR_HEADER = "X-Skip-Global-Error";
export const SKIP_GLOBAL_ERROR_CONTEXT = new HttpContextToken<boolean>(
  () => false,
);
export const SKIP_500_REDIRECT_CONTEXT = new HttpContextToken<boolean>(
  () => false,
);

/**
 * Utility helper to create headers with the skip-global-error flag.
 */
export function withSkipGlobalError(
  headers?: HttpHeaders | Record<string, string | string[]>,
): { headers: HttpHeaders } {
  let httpHeaders =
    headers instanceof HttpHeaders ? headers : new HttpHeaders(headers);
  return { headers: httpHeaders.set(SKIP_GLOBAL_ERROR_HEADER, "true") };
}

function handleForbidden(
  error: HttpErrorResponse,
  router: Router,
  alertService: AlertService,
): void {
  const errorCode = error.error?.error || error.error?.code || "";
  const message = error.error?.message || "";

  if (
    errorCode === "EMAIL_NOT_VERIFIED" ||
    message.includes("verificar tu correo")
  ) {
    const email = error.error?.email || "";
    if (email) {
      void router.navigate(["/verify-email"], { queryParams: { email } });
    } else {
      void router.navigate(["/verify-email"]);
    }
    return;
  }

  if (
    errorCode === "ACCOUNT_PENDING_APPROVAL" ||
    message.includes("pendiente de aprobación")
  ) {
    void router.navigate(["/pending-approval"]);
    return;
  }

  if (
    errorCode === "ACCOUNT_REJECTED" ||
    errorCode === "ACCOUNT_BLOCKED" ||
    message.includes("bloqueada")
  ) {
    void router.navigate(["/account-notice"]);
    return;
  }

  const resolved = resolveHttpErrorMessage(error, "Acceso denegado");
  alertService.showForbiddenDialog(resolved.message);
}

function navigateToNotFound(router: Router): void {
  void router.navigate(["/404"]);
}

function notifyNotFound(
  error: HttpErrorResponse,
  alertService: AlertService,
): void {
  const resolved = resolveHttpErrorMessage(error, "Recurso no encontrado");
  alertService.showError(resolved.title, resolved.message);
}

/**
 * Muestra la pantalla de error sin cambiar la URL: así "Reintentar" (y F5)
 * recargan la página donde estaba el usuario, no `/500`.
 */
function navigateToServerError(router: Router): void {
  void router.navigate(["/500"], { skipLocationChange: true });
}

function notifyServerError(
  error: HttpErrorResponse,
  alertService: AlertService,
): void {
  const resolved = resolveHttpErrorMessage(
    error,
    "Error inesperado del servidor",
  );
  alertService.showServerErrorDialog(resolved.message);
}

function notifyResolvedError(
  error: HttpErrorResponse,
  alertService: AlertService,
): void {
  const resolved = resolveHttpErrorMessage(error);
  alertService.showError(resolved.title, resolved.message);
}

function handleServerStatusError(
  req: Parameters<HttpInterceptorFn>[0],
  error: HttpErrorResponse,
  router: Router,
  alertService: AlertService,
): void {
  const skip500Redirect =
    req.headers.has("X-Skip-500-Redirect") ||
    req.context.get(SKIP_500_REDIRECT_CONTEXT);
  if (req.method === "GET" && !skip500Redirect) {
    navigateToServerError(router);
    return;
  }
  notifyServerError(error, alertService);
}

function handleHttpError(
  req: Parameters<HttpInterceptorFn>[0],
  error: HttpErrorResponse,
  router: Router,
  alertService: AlertService,
  networkStatus: NetworkStatusService,
): void {
  if (error.status === 0) {
    if (networkStatus.isOnline()) {
      alertService.showOfflineToast();
    }
    return;
  }
  if (error.status === 403) {
    handleForbidden(error, router, alertService);
    return;
  }
  if (error.status === 404) {
    if (req.headers.has("X-Redirect-On-404")) {
      navigateToNotFound(router);
    } else {
      notifyNotFound(error, alertService);
    }
    return;
  }
  if (error.status === 408 || error.status === 413) {
    notifyResolvedError(error, alertService);
    return;
  }
  if (error.status === 429) {
    alertService.showRateLimitDialog();
    return;
  }
  if (error.status >= 500 && error.status <= 504) {
    handleServerStatusError(req, error, router, alertService);
  }
}

/**
 * Global HTTP Error Interceptor.
 * Catches HTTP error statuses and redirects to dedicated views (404, 500, verify-email, etc.)
 * or triggers global modal dialogs / toasts (429, 403, network failure).
 */
export const errorInterceptor: HttpInterceptorFn = (req, next) => {
  const router = inject(Router);
  const alertService = inject(AlertService);
  const networkStatus = inject(NetworkStatusService);

  return next(req).pipe(
    catchError((error: HttpErrorResponse) => {
      const skipGlobalError =
        req.headers.has(SKIP_GLOBAL_ERROR_HEADER) ||
        req.context.get(SKIP_GLOBAL_ERROR_CONTEXT);
      if (!skipGlobalError) {
        handleHttpError(req, error, router, alertService, networkStatus);
      }
      return throwError(() => error);
    }),
  );
};

import { CanActivateFn, Router } from "@angular/router";
import { inject } from "@angular/core";
import { catchError, map, of } from "rxjs";
import { AuthService } from "../../services/auth.service";
import { MeResponse } from "../models/auth.model";

/** Calendario (HU-63): todos los roles menos el docente externo. */
export const calendarGuard: CanActivateFn = () => {
  const authService = inject(AuthService);
  const router = inject(Router);

  if (!authService.isLocallyAuthenticated()) {
    return router.createUrlTree(["/login"]);
  }

  return authService.isAuthenticated().pipe(
    map((res: MeResponse) => {
      const roleId = res.role_id ?? res.user?.role_id ?? "";
      if (roleId === "role_teacher" && res.is_external) {
        return router.createUrlTree(["/dashboard/mis-contenidos"]);
      }
      return true;
    }),
    catchError(() => of(router.createUrlTree(["/login"]))),
  );
};

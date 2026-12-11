import {
  ApplicationConfig,
  provideZoneChangeDetection,
  isDevMode,
} from "@angular/core";
import {
  provideRouter,
  withInMemoryScrolling,
  withViewTransitions,
} from "@angular/router";
import { provideHttpClient, withInterceptors } from "@angular/common/http";
import { provideServiceWorker } from "@angular/service-worker";
import { provideAnimationsAsync } from "@angular/platform-browser/animations/async"; // NOSONAR: required by PrimeNG 19 dialogs/toasts until PrimeNG 20+
import { providePrimeNG } from "primeng/config";
import { BuenVivirPreset } from "./theme/buen-vivir.preset";
import { TRADUCCION_PRIMENG } from "./theme/primeng-traduccion";
import { routes } from "./app.routes";
import { authInterceptor } from "./core/interceptors/auth.interceptor";
import { errorInterceptor } from "./core/interceptors/error.interceptor";
import { MessageService } from "primeng/api";

export const appConfig: ApplicationConfig = {
  providers: [
    provideZoneChangeDetection({ eventCoalescing: true }),
    MessageService,
    provideRouter(
      routes,
      withInMemoryScrolling({
        scrollPositionRestoration: "top",
        anchorScrolling: "enabled",
      }),
      // Fundido corto al cambiar de pantalla (ver ::view-transition en
      // styles.css). Sin soporte del navegador, navega igual que antes.
      withViewTransitions(),
    ),
    provideHttpClient(withInterceptors([authInterceptor, errorInterceptor])),
    // PrimeNG 19 (p-dialog, p-toast) aún usa triggers de @angular/animations;
    // carga diferida hasta migrar a PrimeNG 20+.
    provideAnimationsAsync(), // NOSONAR: required by PrimeNG 19 dialogs/toasts until PrimeNG 20+
    provideServiceWorker("ngsw-worker.js", {
      enabled: !isDevMode(),
      registrationStrategy: "registerWhenStable:30000",
    }),
    providePrimeNG({
      theme: {
        preset: BuenVivirPreset,
        options: {
          darkModeSelector: "none",
        },
      },
      translation: TRADUCCION_PRIMENG,
    }),
  ],
};

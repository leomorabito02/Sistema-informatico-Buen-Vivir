import { HttpClient, HttpErrorResponse } from "@angular/common/http";
import { Injectable, inject } from "@angular/core";
import { Observable, catchError, map, throwError } from "rxjs";
import { environment } from "../../environments/environment";
import { withSkipGlobalError } from "../core/interceptors/error.interceptor";

/** Respuesta de un invitado a un evento. */
export type RespuestaEvento = "pendiente" | "aceptado" | "rechazado";

export interface Evento {
  id: string;
  title: string;
  description: string;
  location: string;
  starts_at: string;
  ends_at: string;
  creator_name: string;
  can_edit: boolean;
  /** Respuesta del usuario, si está invitado al evento. */
  my_response?: RespuestaEvento;
  /** Solo viene si el usuario puede editar el evento. */
  recipients?: { user_id: string; name: string; response?: RespuestaEvento }[];
}

export interface EventoInput {
  title: string;
  description: string;
  location: string;
  starts_at: string;
  ends_at: string;
  recipient_ids: string[];
}

export interface Invitado {
  user_id: string;
  nombre: string;
  role_id?: string;
}

/** Calendario (HU-63 a HU-65). */
@Injectable({ providedIn: "root" })
export class CalendarService {
  private readonly http = inject(HttpClient);
  private readonly api = `${environment.apiUrl ?? ""}/api/v1`;
  private readonly eventos = `${this.api}/calendar/events`;

  /** Los errores los muestra la pantalla: no hace falta el aviso global. */
  private readonly opciones = {
    ...withSkipGlobalError(),
    withCredentials: true,
  };

  listar(desde: Date, hasta: Date): Observable<Evento[]> {
    const params = { from: desde.toISOString(), to: hasta.toISOString() };
    return this.http
      .get<Evento[]>(this.eventos, { ...this.opciones, params })
      .pipe(catchError(this.handleError));
  }

  crear(e: EventoInput): Observable<Evento> {
    return this.http
      .post<Evento>(this.eventos, e, this.opciones)
      .pipe(catchError(this.handleError));
  }

  editar(id: string, e: EventoInput): Observable<Evento> {
    return this.http
      .put<Evento>(this.url(id), e, this.opciones)
      .pipe(catchError(this.handleError));
  }

  eliminar(id: string): Observable<void> {
    return this.http
      .delete<void>(this.url(id), this.opciones)
      .pipe(catchError(this.handleError));
  }

  /** El invitado acepta o rechaza el evento. */
  responder(
    id: string,
    respuesta: Exclude<RespuestaEvento, "pendiente">,
  ): Observable<Evento> {
    return this.http
      .put<Evento>(
        `${this.url(id)}/response`,
        { response: respuesta },
        this.opciones,
      )
      .pipe(catchError(this.handleError));
  }

  /** Usuarios habilitados cuyo nombre contiene el texto (HU-64). */
  buscarInvitados(q: string): Observable<Invitado[]> {
    return this.http
      .get<{
        data?: Invitado[];
      }>(`${this.api}/users/invitables`, { ...this.opciones, params: { q } })
      .pipe(
        map((res) => res.data ?? []),
        catchError(this.handleError),
      );
  }

  private url(id: string): string {
    return `${this.eventos}/${encodeURIComponent(id)}`;
  }

  private readonly handleError = (error: HttpErrorResponse) => {
    const body = error.error as { error?: string } | string | null;
    let message = "No se pudo completar la operación. Probá de nuevo.";
    if (body && typeof body === "object" && body.error) {
      message = body.error;
    } else if (error.status === 401) {
      message = "Tu sesión expiró o no es válida. Volvé a iniciar sesión.";
    }
    return throwError(() => new Error(message));
  };
}

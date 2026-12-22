package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"buenvivir/notifications/internal/events"
	"buenvivir/notifications/internal/middlewares"
	"buenvivir/notifications/internal/models"
	"buenvivir/notifications/internal/repositories"
	"buenvivir/notifications/internal/services"
)

const maxCalendarBody = 64 << 10

// CalendarController expone el calendario (HU-63 a HU-65).
type CalendarController struct {
	service *services.CalendarService
}

func NewCalendarController(service *services.CalendarService) *CalendarController {
	return &CalendarController{service: service}
}

type calendarRequest struct {
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Location     string    `json:"location"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
	RecipientIDs []string  `json:"recipient_ids"`
}

type calendarRecipientDTO struct {
	UserID   string `json:"user_id"`
	Name     string `json:"name"`
	Response string `json:"response"`
}

type calendarResponseRequest struct {
	Response string `json:"response"`
}

// calendarEventDTO lleva los destinatarios solo si quien consulta puede editar el evento.
type calendarEventDTO struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Location    string    `json:"location"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	CreatorName string    `json:"creator_name"`
	CanEdit     bool      `json:"can_edit"`
	// MyResponse es la respuesta de quien consulta, si está invitado.
	MyResponse string                 `json:"my_response,omitempty"`
	Recipients []calendarRecipientDTO `json:"recipients,omitempty"`
}

func toCalendarDTO(ev *models.CalendarEvent, r *http.Request) calendarEventDTO {
	userID, _ := middlewares.GetUserID(r.Context())
	out := calendarEventDTO{
		ID: ev.ID, Title: ev.Title, Description: ev.Description, Location: ev.Location,
		StartsAt: ev.StartsAt.UTC(), EndsAt: ev.EndsAt.UTC(), CreatorName: ev.CreatorName,
		CanEdit: ev.CreatorID == userID && services.CanManageCalendar(middlewares.GetUserRole(r.Context())),
	}
	for _, rec := range ev.Recipients {
		if rec.UserID == userID {
			out.MyResponse = rec.Response
		}
		if out.CanEdit {
			out.Recipients = append(out.Recipients, calendarRecipientDTO{UserID: rec.UserID, Name: rec.Name, Response: rec.Response})
		}
	}
	return out
}

// Access deja pasar a los usuarios del calendario; con manage, solo a quienes gestionan
// eventos. El docente externo nunca entra.
func (c *CalendarController) Access(manage bool, next http.HandlerFunc) http.Handler {
	return middlewares.AuthHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if middlewares.IsExternal(r.Context()) || (manage && !services.CanManageCalendar(middlewares.GetUserRole(r.Context()))) {
			calendarJSON(w, http.StatusForbidden, map[string]string{"error": "No tenés permiso para esta acción."})
			return
		}
		next(w, r)
	}))
}

// List responde GET /api/v1/calendar/events?from=&to= (fechas RFC 3339).
func (c *CalendarController) List(w http.ResponseWriter, r *http.Request) {
	from, errFrom := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, errTo := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil {
		calendarJSON(w, http.StatusBadRequest, map[string]string{"error": "El período es inválido."})
		return
	}
	userID, _ := middlewares.GetUserID(r.Context())
	evs, err := c.service.List(r.Context(), userID, from, to)
	if err != nil {
		calendarError(w, err)
		return
	}
	out := make([]calendarEventDTO, 0, len(evs))
	for i := range evs {
		out = append(out, toCalendarDTO(&evs[i], r))
	}
	calendarJSON(w, http.StatusOK, out)
}

func (c *CalendarController) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeCalendar(w, r)
	if !ok {
		return
	}
	userID, _ := middlewares.GetUserID(r.Context())
	ev, err := c.service.Create(r.Context(), userID, in)
	if err != nil {
		calendarError(w, err)
		return
	}
	calendarJSON(w, http.StatusCreated, toCalendarDTO(ev, r))
}

func (c *CalendarController) Update(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeCalendar(w, r)
	if !ok {
		return
	}
	userID, _ := middlewares.GetUserID(r.Context())
	ev, err := c.service.Update(r.Context(), r.PathValue("id"), userID, in)
	if err != nil {
		calendarError(w, err)
		return
	}
	calendarJSON(w, http.StatusOK, toCalendarDTO(ev, r))
}

func (c *CalendarController) Delete(w http.ResponseWriter, r *http.Request) {
	userID, _ := middlewares.GetUserID(r.Context())
	if err := c.service.Delete(r.Context(), r.PathValue("id"), userID); err != nil {
		calendarError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Respond responde PUT /api/v1/calendar/events/{id}/response: el invitado acepta o
// rechaza el evento ({"response": "aceptado" | "rechazado"}).
func (c *CalendarController) Respond(w http.ResponseWriter, r *http.Request) {
	var req calendarResponseRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCalendarBody)).Decode(&req); err != nil {
		calendarJSON(w, http.StatusBadRequest, map[string]string{"error": "La respuesta es inválida."})
		return
	}
	userID, _ := middlewares.GetUserID(r.Context())
	ev, err := c.service.Respond(r.Context(), r.PathValue("id"), userID, req.Response)
	if err != nil {
		calendarError(w, err)
		return
	}
	calendarJSON(w, http.StatusOK, toCalendarDTO(ev, r))
}

// Reminders responde POST /internal/calendar/reminders, que llama la tarea programada.
func (c *CalendarController) Reminders(verifier events.Verifier) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if verifier != nil {
			if err := verifier.Verify(r); err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		n, err := c.service.SendReminders(r.Context())
		if err != nil {
			slog.Error("calendario: fallaron recordatorios", slog.String("error", err.Error()))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"reminded":%d}`, n)
	})
}

func decodeCalendar(w http.ResponseWriter, r *http.Request) (services.CalendarInput, bool) {
	var req calendarRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCalendarBody)).Decode(&req); err != nil {
		calendarJSON(w, http.StatusBadRequest, map[string]string{"error": "Los datos del evento son inválidos."})
		return services.CalendarInput{}, false
	}
	return services.CalendarInput(req), true
}

func calendarError(w http.ResponseWriter, err error) {
	status, msg := http.StatusInternalServerError, "No se pudo completar la operación."
	var invalid services.CalendarValidationError
	switch {
	case errors.As(err, &invalid):
		status, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, services.ErrCalendarForbidden):
		status, msg = http.StatusForbidden, err.Error()
	case errors.Is(err, repositories.ErrEventNotFound):
		status, msg = http.StatusNotFound, "El evento no existe."
	case errors.Is(err, services.ErrCalendarDirectory):
		status, msg = http.StatusServiceUnavailable, err.Error()
	default:
		slog.Error("calendario: error interno", slog.String("error", err.Error()))
	}
	calendarJSON(w, status, map[string]string{"error": msg})
}

func calendarJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

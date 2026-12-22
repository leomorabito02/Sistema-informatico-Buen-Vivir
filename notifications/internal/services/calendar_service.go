package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"buenvivir/notifications/internal/clients"
	"buenvivir/notifications/internal/models"
	"buenvivir/notifications/internal/repositories"
	"buenvivir/notifications/internal/rules"
)

const (
	maxEventTitle       = 120
	maxEventLocation    = 200
	maxEventDescription = 1000
	maxEventRecipients  = 100
	reminderWindow      = 24 * time.Hour
)

var (
	ErrCalendarForbidden = errors.New("solo quien creó el evento puede modificarlo o eliminarlo")
	ErrCalendarDirectory = errors.New("no se pudieron verificar los destinatarios, probá de nuevo")
)

// CalendarValidationError es un dato inválido del evento; el texto se muestra al usuario.
type CalendarValidationError string

func (e CalendarValidationError) Error() string { return string(e) }

// horaArgentina es fija (UTC-3): no depende de que el contenedor tenga zonas horarias.
var horaArgentina = time.FixedZone("ART", -3*60*60)

// CalendarInput son los datos con los que se crea o edita un evento.
type CalendarInput struct {
	Title        string
	Description  string
	Location     string
	StartsAt     time.Time
	EndsAt       time.Time
	RecipientIDs []string
}

// CalendarNotifier guarda y envía los avisos del calendario.
type CalendarNotifier func(ctx context.Context, plans []rules.NotificationPlan) error

// CalendarService maneja los eventos del calendario y sus avisos (HU-63 a HU-65).
type CalendarService struct {
	repo      repositories.CalendarRepository
	directory clients.InvitadoDirectory
	notify    CalendarNotifier
	now       func() time.Time
}

func NewCalendarService(repo repositories.CalendarRepository, directory clients.InvitadoDirectory, notify CalendarNotifier) *CalendarService {
	return &CalendarService{repo: repo, directory: directory, notify: notify, now: time.Now}
}

// CanManageCalendar indica si el rol puede crear, editar y eliminar eventos (HU-64).
func CanManageCalendar(role string) bool {
	switch role {
	case "role_admin", "role_dev", "role_volunteer", "role_teacher":
		return true
	}
	return false
}

// List devuelve los eventos del período que el usuario creó o en los que es destinatario.
func (s *CalendarService) List(ctx context.Context, userID string, from, to time.Time) ([]models.CalendarEvent, error) {
	if !to.After(from) {
		return nil, CalendarValidationError("El período es inválido.")
	}
	return s.repo.FindVisible(ctx, userID, from, to)
}

// Create guarda un evento nuevo y avisa a los destinatarios.
func (s *CalendarService) Create(ctx context.Context, userID string, in CalendarInput) (*models.CalendarEvent, error) {
	in, err := validateEvent(in, userID)
	if err != nil {
		return nil, err
	}
	names, err := s.names(ctx, append([]string{userID}, in.RecipientIDs...))
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	ev := &models.CalendarEvent{ID: generateEntityID("evt"), CreatorID: userID, CreatorName: names[userID], CreatedAt: now, UpdatedAt: now}
	if ev.CreatorName == "" {
		ev.CreatorName = "Centro Buen Vivir"
	}
	if err := applyInput(ev, in, names, nil); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, ev); err != nil {
		return nil, err
	}
	s.send(ctx, invitation(ev, recipientIDs(ev)))
	return ev, nil
}

// Update modifica un evento propio. Avisa la invitación a los destinatarios nuevos, la
// cancelación a los que se quitaron y, si cambió algún dato, la modificación al resto.
func (s *CalendarService) Update(ctx context.Context, id, userID string, in CalendarInput) (*models.CalendarEvent, error) {
	before, err := s.own(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if in, err = validateEvent(in, userID); err != nil {
		return nil, err
	}
	names, err := s.names(ctx, in.RecipientIDs)
	if err != nil {
		return nil, err
	}

	already := map[string]models.CalendarEventRecipient{}
	for _, r := range before.Recipients {
		already[r.UserID] = r
	}
	ev := *before
	if err := applyInput(&ev, in, names, already); err != nil {
		return nil, err
	}
	if !ev.StartsAt.Equal(before.StartsAt) {
		ev.RemindedAt = nil
	}
	// Si cambió el horario, quienes ya habían respondido tienen que volver a confirmar.
	newSchedule := !ev.StartsAt.Equal(before.StartsAt) || !ev.EndsAt.Equal(before.EndsAt)
	if newSchedule {
		for i := range ev.Recipients {
			ev.Recipients[i].Response = models.CalendarResponsePending
			ev.Recipients[i].RespondedAt = nil
		}
	}
	ev.UpdatedAt = s.now().UTC()
	if err := s.repo.Save(ctx, &ev); err != nil {
		return nil, err
	}

	var added, kept, removed []string
	for _, r := range ev.Recipients {
		if _, ok := already[r.UserID]; ok {
			kept = append(kept, r.UserID)
			delete(already, r.UserID)
		} else {
			added = append(added, r.UserID)
		}
	}
	for uid := range already {
		removed = append(removed, uid)
	}
	changed := ev.Title != before.Title || ev.Description != before.Description || ev.Location != before.Location ||
		!ev.StartsAt.Equal(before.StartsAt) || !ev.EndsAt.Equal(before.EndsAt)
	if !changed {
		kept = nil
	}
	changedMsg := "El evento cambió. Es el " + cuando(&ev) + "."
	if newSchedule {
		changedMsg += " Confirmá de nuevo si vas a ir."
	}
	s.send(ctx,
		invitation(&ev, added),
		eventPlan(&ev, "modificado", "Evento modificado: "+ev.Title, changedMsg, kept),
		eventPlan(before, "cancelado", "Evento cancelado: "+before.Title, "Ya no estás entre los invitados al evento del "+cuando(before)+".", removed),
	)
	return &ev, nil
}

// Delete elimina un evento propio y avisa la cancelación a los destinatarios.
func (s *CalendarService) Delete(ctx context.Context, id, userID string) error {
	ev, err := s.own(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.send(ctx, eventPlan(ev, "cancelado", "Evento cancelado: "+ev.Title, "Se canceló el evento del "+cuando(ev)+".", recipientIDs(ev)))
	return nil
}

// SendReminders avisa, una sola vez, los eventos que empiezan dentro de las próximas 24
// horas. Devuelve cuántos eventos recordó.
func (s *CalendarService) SendReminders(ctx context.Context) (int, error) {
	now := s.now().UTC()
	evs, err := s.repo.FindToRemind(ctx, now, now.Add(reminderWindow))
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for i := range evs {
		ev := &evs[i]
		claimed, err := s.repo.ClaimReminder(ctx, ev.ID, now)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !claimed {
			continue
		}
		p := eventPlan(ev, "recordatorio", "Recordatorio: "+ev.Title, "El evento es el "+cuando(ev)+".", attendeeIDs(ev))
		if err := s.notify(ctx, []rules.NotificationPlan{p}); err != nil {
			errs = append(errs, err, s.repo.ReleaseReminder(ctx, ev.ID))
			continue
		}
		sent++
	}
	return sent, errors.Join(errs...)
}

// Respond guarda si un invitado acepta o rechaza el evento y le avisa a quien lo creó.
// Solo responden los invitados, y no se puede responder un evento que ya terminó.
func (s *CalendarService) Respond(ctx context.Context, id, userID, response string) (*models.CalendarEvent, error) {
	if response != models.CalendarResponseAccepted && response != models.CalendarResponseRejected {
		return nil, CalendarValidationError("La respuesta tiene que ser aceptar o rechazar.")
	}
	ev, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i, r := range ev.Recipients {
		if r.UserID == userID {
			idx = i
			break
		}
	}
	if idx < 0 {
		if ev.CreatorID == userID {
			return nil, CalendarValidationError("Quien creó el evento no responde la invitación.")
		}
		return nil, repositories.ErrEventNotFound
	}
	now := s.now().UTC()
	if !ev.EndsAt.After(now) {
		return nil, CalendarValidationError("El evento ya terminó.")
	}
	previous := ev.Recipients[idx].Response
	if err := s.repo.SetResponse(ctx, id, userID, response, now); err != nil {
		return nil, err
	}
	ev.Recipients[idx].Response = response
	ev.Recipients[idx].RespondedAt = &now

	if previous != response {
		verb := "aceptó"
		if response == models.CalendarResponseRejected {
			verb = "rechazó"
		}
		name := ev.Recipients[idx].Name
		s.send(ctx, eventPlan(ev, "respuesta", name+" "+verb+" la invitación: "+ev.Title,
			name+" "+verb+" la invitación al evento del "+cuando(ev)+".", []string{ev.CreatorID}))
	}
	return ev, nil
}

// own devuelve el evento si lo creó el usuario. A quien no lo ve le responde que no existe.
func (s *CalendarService) own(ctx context.Context, id, userID string) (*models.CalendarEvent, error) {
	ev, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if ev.CreatorID == userID {
		return ev, nil
	}
	for _, r := range ev.Recipients {
		if r.UserID == userID {
			return nil, ErrCalendarForbidden
		}
	}
	return nil, repositories.ErrEventNotFound
}

func (s *CalendarService) names(ctx context.Context, ids []string) (map[string]string, error) {
	if s.directory == nil {
		return nil, ErrCalendarDirectory
	}
	names, err := s.directory.Invitables(ctx, ids)
	if err != nil {
		slog.Error("calendario: no se pudo consultar a auth", slog.String("error", err.Error()))
		return nil, ErrCalendarDirectory
	}
	return names, nil
}

// send manda los avisos. El evento ya quedó guardado: si un aviso falla, solo se registra.
func (s *CalendarService) send(ctx context.Context, plans ...rules.NotificationPlan) {
	var out []rules.NotificationPlan
	for _, p := range plans {
		if len(p.RecipientUserIDs) > 0 {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return
	}
	if err := s.notify(ctx, out); err != nil {
		slog.Error("calendario: no se pudieron guardar los avisos", slog.String("error", err.Error()))
	}
}

func validateEvent(in CalendarInput, creatorID string) (CalendarInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Location = strings.TrimSpace(in.Location)
	seen := map[string]bool{"": true, creatorID: true}
	var ids []string
	for _, id := range in.RecipientIDs {
		if id = strings.TrimSpace(id); !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	in.RecipientIDs = ids

	switch {
	case in.Title == "":
		return in, CalendarValidationError("El título es obligatorio.")
	case utf8.RuneCountInString(in.Title) > maxEventTitle:
		return in, CalendarValidationError(fmt.Sprintf("El título admite hasta %d caracteres.", maxEventTitle))
	case utf8.RuneCountInString(in.Location) > maxEventLocation:
		return in, CalendarValidationError(fmt.Sprintf("La ubicación admite hasta %d caracteres.", maxEventLocation))
	case utf8.RuneCountInString(in.Description) > maxEventDescription:
		return in, CalendarValidationError(fmt.Sprintf("La descripción admite hasta %d caracteres.", maxEventDescription))
	case in.StartsAt.IsZero() || in.EndsAt.IsZero():
		return in, CalendarValidationError("La fecha y hora de inicio y de fin son obligatorias.")
	case !in.EndsAt.After(in.StartsAt):
		return in, CalendarValidationError("El fin tiene que ser posterior al inicio.")
	case len(ids) == 0:
		return in, CalendarValidationError("Elegí al menos un destinatario.")
	case len(ids) > maxEventRecipients:
		return in, CalendarValidationError(fmt.Sprintf("Cada evento admite hasta %d destinatarios.", maxEventRecipients))
	}
	return in, nil
}

// applyInput vuelca los datos en el evento. Solo acepta destinatarios habilitados (names)
// o que ya lo eran (already); a estos últimos les conserva la respuesta.
func applyInput(ev *models.CalendarEvent, in CalendarInput, names map[string]string, already map[string]models.CalendarEventRecipient) error {
	recipients := make([]models.CalendarEventRecipient, 0, len(in.RecipientIDs))
	for _, id := range in.RecipientIDs {
		rec := models.CalendarEventRecipient{EventID: ev.ID, UserID: id, Response: models.CalendarResponsePending}
		prev, wasInvited := already[id]
		if wasInvited {
			rec.Name, rec.Response, rec.RespondedAt = prev.Name, prev.Response, prev.RespondedAt
		}
		if name, ok := names[id]; ok {
			rec.Name = name
		} else if !wasInvited {
			return CalendarValidationError("Alguno de los destinatarios no está habilitado.")
		}
		if rec.Response == "" {
			rec.Response = models.CalendarResponsePending
		}
		recipients = append(recipients, rec)
	}
	ev.Title, ev.Description, ev.Location = in.Title, in.Description, in.Location
	ev.StartsAt, ev.EndsAt = in.StartsAt.UTC(), in.EndsAt.UTC()
	ev.Recipients = recipients
	return nil
}

func recipientIDs(ev *models.CalendarEvent) []string {
	ids := make([]string, 0, len(ev.Recipients))
	for _, r := range ev.Recipients {
		ids = append(ids, r.UserID)
	}
	return ids
}

// attendeeIDs son los invitados que no rechazaron el evento: a ellos se les recuerda.
func attendeeIDs(ev *models.CalendarEvent) []string {
	ids := make([]string, 0, len(ev.Recipients))
	for _, r := range ev.Recipients {
		if r.Response != models.CalendarResponseRejected {
			ids = append(ids, r.UserID)
		}
	}
	return ids
}

func cuando(ev *models.CalendarEvent) string {
	return ev.StartsAt.In(horaArgentina).Format("02/01/2006 a las 15:04")
}

func invitation(ev *models.CalendarEvent, userIDs []string) rules.NotificationPlan {
	return eventPlan(ev, "creado", "Nuevo evento: "+ev.Title, ev.CreatorName+" te invitó a un evento el "+cuando(ev)+".", userIDs)
}

// eventPlan arma el aviso de un evento: en la aplicación y push, sin email.
func eventPlan(ev *models.CalendarEvent, kind, title, message string, userIDs []string) rules.NotificationPlan {
	actionURL := "/dashboard/calendario?fecha=" + ev.StartsAt.In(horaArgentina).Format("2006-01-02")
	return rules.NotificationPlan{
		SourceService:    "calendar",
		EventType:        "calendario." + kind,
		Category:         models.CategoryCalendar,
		Priority:         models.PriorityNormal,
		AudienceType:     rules.AudienceIndividual,
		RecipientUserIDs: userIDs,
		Title:            title,
		Message:          message,
		ActionURL:        &actionURL,
		SendInApp:        true,
		SendPush:         true,
		DedupeKey:        generateEntityID("cal-" + kind),
	}
}

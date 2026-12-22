package repositories

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"buenvivir/notifications/internal/crypto"
	"buenvivir/notifications/internal/models"

	"gorm.io/gorm"
)

// ErrEventNotFound señala que el evento del calendario no existe.
var ErrEventNotFound = errors.New("evento no encontrado")

// CalendarRepository guarda los eventos del calendario con sus destinatarios.
type CalendarRepository interface {
	// FindVisible devuelve los eventos que tocan el período y que el usuario creó o en
	// los que es destinatario.
	FindVisible(ctx context.Context, userID string, from, to time.Time) ([]models.CalendarEvent, error)
	FindByID(ctx context.Context, id string) (*models.CalendarEvent, error)
	// Save crea el evento o reemplaza el que tenga el mismo id, con sus destinatarios.
	Save(ctx context.Context, ev *models.CalendarEvent) error
	Delete(ctx context.Context, id string) error
	// FindToRemind devuelve los eventos sin recordatorio que empiezan entre from y to.
	FindToRemind(ctx context.Context, from, to time.Time) ([]models.CalendarEvent, error)
	// ClaimReminder marca el recordatorio como enviado. Devuelve false si otro proceso ya
	// lo había marcado.
	ClaimReminder(ctx context.Context, id string, at time.Time) (bool, error)
	ReleaseReminder(ctx context.Context, id string) error
	// SetResponse guarda la respuesta de un invitado. Devuelve ErrEventNotFound si el
	// usuario no está invitado a ese evento.
	SetResponse(ctx context.Context, eventID, userID, response string, at time.Time) error
}

type calendarRepository struct {
	db     *gorm.DB
	cipher crypto.Cipher
}

// NewCalendarRepository usa la base, o la memoria si no hay base configurada.
func NewCalendarRepository(db *gorm.DB, cipher crypto.Cipher) CalendarRepository {
	if db == nil {
		return NewMemoryCalendarRepository()
	}
	return &calendarRepository{db: db, cipher: cipher}
}

// eventFields enumera los textos cifrados de un evento con su contexto de cifrado.
func eventFields(ev *models.CalendarEvent) map[string]*string {
	aad := "calendar_events:" + ev.ID + ":"
	fields := map[string]*string{
		aad + "title":        &ev.Title,
		aad + "description":  &ev.Description,
		aad + "location":     &ev.Location,
		aad + "creator_name": &ev.CreatorName,
	}
	for i := range ev.Recipients {
		fields[aad+"recipient:"+ev.Recipients[i].UserID] = &ev.Recipients[i].Name
	}
	return fields
}

// EncryptEvent devuelve una copia del evento con los textos cifrados.
func EncryptEvent(c crypto.Cipher, ev *models.CalendarEvent) (*models.CalendarEvent, error) {
	cp := *ev
	cp.Recipients = append([]models.CalendarEventRecipient(nil), ev.Recipients...)
	if c == nil {
		return &cp, nil
	}
	for aad, field := range eventFields(&cp) {
		if *field == "" {
			continue
		}
		enc, err := c.Encrypt(*field, aad)
		if err != nil {
			return nil, err
		}
		*field = enc
	}
	return &cp, nil
}

// DecryptEvents descifra los textos de los eventos en el lugar.
func DecryptEvents(c crypto.Cipher, evs []models.CalendarEvent) error {
	if c == nil {
		return nil
	}
	for i := range evs {
		for aad, field := range eventFields(&evs[i]) {
			if *field == "" {
				continue
			}
			dec, err := c.DecryptOrPlaintext(*field, aad)
			if err != nil {
				return err
			}
			*field = dec
		}
	}
	return nil
}

func (r *calendarRepository) find(q *gorm.DB) ([]models.CalendarEvent, error) {
	var evs []models.CalendarEvent
	if err := q.Preload("Recipients").Order("starts_at").Find(&evs).Error; err != nil {
		return nil, err
	}
	return evs, DecryptEvents(r.cipher, evs)
}

func (r *calendarRepository) FindVisible(ctx context.Context, userID string, from, to time.Time) ([]models.CalendarEvent, error) {
	invited := r.db.Model(&models.CalendarEventRecipient{}).Select("event_id").Where("user_id = ?", userID)
	return r.find(r.db.WithContext(ctx).
		Where("starts_at < ? AND ends_at > ?", to, from).
		Where("(creator_id = ? OR id IN (?))", userID, invited))
}

func (r *calendarRepository) FindByID(ctx context.Context, id string) (*models.CalendarEvent, error) {
	evs, err := r.find(r.db.WithContext(ctx).Where("id = ?", id))
	if err != nil {
		return nil, err
	}
	if len(evs) == 0 {
		return nil, ErrEventNotFound
	}
	return &evs[0], nil
}

func (r *calendarRepository) Save(ctx context.Context, ev *models.CalendarEvent) error {
	enc, err := EncryptEvent(r.cipher, ev)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Recipients").Save(enc).Error; err != nil {
			return err
		}
		if err := tx.Where("event_id = ?", ev.ID).Delete(&models.CalendarEventRecipient{}).Error; err != nil {
			return err
		}
		return tx.Create(&enc.Recipients).Error
	})
}

func (r *calendarRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("event_id = ?", id).Delete(&models.CalendarEventRecipient{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&models.CalendarEvent{}).Error
	})
}

func (r *calendarRepository) FindToRemind(ctx context.Context, from, to time.Time) ([]models.CalendarEvent, error) {
	return r.find(r.db.WithContext(ctx).Where("reminded_at IS NULL AND starts_at > ? AND starts_at <= ?", from, to))
}

func (r *calendarRepository) ClaimReminder(ctx context.Context, id string, at time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Model(&models.CalendarEvent{}).
		Where("id = ? AND reminded_at IS NULL", id).UpdateColumn("reminded_at", at)
	return res.RowsAffected == 1, res.Error
}

func (r *calendarRepository) ReleaseReminder(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&models.CalendarEvent{}).
		Where("id = ?", id).UpdateColumn("reminded_at", nil).Error
}

func (r *calendarRepository) SetResponse(ctx context.Context, eventID, userID, response string, at time.Time) error {
	res := r.db.WithContext(ctx).Model(&models.CalendarEventRecipient{}).
		Where("event_id = ? AND user_id = ?", eventID, userID).
		Updates(map[string]any{"response": response, "responded_at": at})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrEventNotFound
	}
	return nil
}

type memoryCalendarRepository struct {
	mu  sync.Mutex
	evs map[string]models.CalendarEvent
}

func NewMemoryCalendarRepository() CalendarRepository {
	return &memoryCalendarRepository{evs: map[string]models.CalendarEvent{}}
}

func (m *memoryCalendarRepository) filter(keep func(models.CalendarEvent) bool) []models.CalendarEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []models.CalendarEvent
	for _, ev := range m.evs {
		if keep(ev) {
			out = append(out, ev)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartsAt.Before(out[j].StartsAt) })
	return out
}

func (m *memoryCalendarRepository) FindVisible(_ context.Context, userID string, from, to time.Time) ([]models.CalendarEvent, error) {
	return m.filter(func(ev models.CalendarEvent) bool {
		visible := ev.CreatorID == userID
		for _, rec := range ev.Recipients {
			visible = visible || rec.UserID == userID
		}
		return visible && ev.StartsAt.Before(to) && ev.EndsAt.After(from)
	}), nil
}

func (m *memoryCalendarRepository) FindByID(_ context.Context, id string) (*models.CalendarEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.evs[id]
	if !ok {
		return nil, ErrEventNotFound
	}
	return &ev, nil
}

func (m *memoryCalendarRepository) Save(_ context.Context, ev *models.CalendarEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evs[ev.ID] = *ev
	return nil
}

func (m *memoryCalendarRepository) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.evs, id)
	return nil
}

func (m *memoryCalendarRepository) FindToRemind(_ context.Context, from, to time.Time) ([]models.CalendarEvent, error) {
	return m.filter(func(ev models.CalendarEvent) bool {
		return ev.RemindedAt == nil && ev.StartsAt.After(from) && !ev.StartsAt.After(to)
	}), nil
}

func (m *memoryCalendarRepository) ClaimReminder(_ context.Context, id string, at time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.evs[id]
	if !ok || ev.RemindedAt != nil {
		return false, nil
	}
	ev.RemindedAt = &at
	m.evs[id] = ev
	return true, nil
}

func (m *memoryCalendarRepository) ReleaseReminder(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ev, ok := m.evs[id]; ok {
		ev.RemindedAt = nil
		m.evs[id] = ev
	}
	return nil
}

func (m *memoryCalendarRepository) SetResponse(_ context.Context, eventID, userID, response string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.evs[eventID]
	if !ok {
		return ErrEventNotFound
	}
	recipients := append([]models.CalendarEventRecipient(nil), ev.Recipients...)
	for i := range recipients {
		if recipients[i].UserID == userID {
			recipients[i].Response = response
			recipients[i].RespondedAt = &at
			ev.Recipients = recipients
			m.evs[eventID] = ev
			return nil
		}
	}
	return ErrEventNotFound
}

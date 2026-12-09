package models

import "time"

// CalendarEvent es un evento del calendario (HU-63 a HU-65). Los textos se guardan cifrados.
type CalendarEvent struct {
	ID          string    `gorm:"primaryKey;size:64"`
	Title       string    `gorm:"type:text;not null"`
	Description string    `gorm:"type:text;not null"`
	Location    string    `gorm:"type:text;not null"`
	StartsAt    time.Time `gorm:"not null;index"`
	EndsAt      time.Time `gorm:"not null;index"`
	CreatorID   string    `gorm:"size:64;not null;index"`
	CreatorName string    `gorm:"type:text;not null"`
	// RemindedAt es cuándo se mandó el recordatorio de las 24 horas (nil: todavía no).
	RemindedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time

	Recipients []CalendarEventRecipient `gorm:"foreignKey:EventID"`
}

// CalendarEventRecipient es un destinatario de un evento. Name se guarda cifrado.
type CalendarEventRecipient struct {
	EventID string `gorm:"primaryKey;size:64"`
	UserID  string `gorm:"primaryKey;size:64;index"`
	Name    string `gorm:"type:text;not null"`
}

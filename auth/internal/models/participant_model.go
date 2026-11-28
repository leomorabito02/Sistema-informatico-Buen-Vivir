package models

import (
	"time"

	"gorm.io/gorm"
)


type Participant struct {
	ParticipantID         string                `json:"participant_id" gorm:"primaryKey"`
	UserID                string                `json:"user_id" gorm:"not null;unique"`
	User                  *User                 `json:"user,omitempty"`
	Birthdate             time.Time             `json:"birthdate"`
	BirthdateEnc          string                `json:"-" gorm:"column:birthdate_enc;type:text"`
	DNI                   string                `json:"dni" gorm:"type:text"`
	Address               string                `json:"address" gorm:"type:text"`
	Gender                string                `json:"gender" gorm:"type:text"`
	ImageURL              string                `json:"image_url" gorm:"type:text"`
	Documents             []ParticipantDocument `json:"documents,omitempty" gorm:"foreignKey:ParticipantID;references:ParticipantID"`
	EmergencyContactName  string                `json:"emergency_contact_name" gorm:"type:text"`
	EmergencyContactPhone string                `json:"emergency_contact_phone" gorm:"type:text"`
	ApprovalStatus        string                `json:"approval_status" gorm:"not null"`
	ApprovalDate          *time.Time            `json:"approval_date"`
	CreatedAt             time.Time             `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt             time.Time             `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt             gorm.DeletedAt        `json:"-" gorm:"index"`
	ApprovedBy            *string               `json:"approved_by" gorm:"index"`
	Approver              *User                 `gorm:"foreignKey:ApprovedBy" json:"approver,omitempty"`
}
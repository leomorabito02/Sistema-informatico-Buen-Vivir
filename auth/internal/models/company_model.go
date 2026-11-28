package models

import (
	"time"

	"gorm.io/gorm"
)

type Company struct {
	CompanyID      string         `gorm:"primaryKey" json:"company_id"`
	UserID         string         `json:"user_id" gorm:"not null;unique"`
	User           *User          `json:"user,omitempty"`
	BusinessName   string         `json:"business_name" gorm:"type:text"`
	Cuit           string         `json:"cuit" gorm:"type:text"`
	CuitHash       string         `json:"-" gorm:"column:cuit_hash;size:64;index"`
	ApprovalStatus string         `json:"approval_status" gorm:"not null"`
	ApprovalDate   *time.Time     `json:"approval_date"`
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
	ApprovedBy     *string        `json:"approved_by" gorm:"index"`
	Approver       *User          `gorm:"foreignKey:ApprovedBy" json:"approver,omitempty"`
}


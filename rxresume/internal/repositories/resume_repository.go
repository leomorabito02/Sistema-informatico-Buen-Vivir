package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"buenvivir/rxresume/internal/crypto"
	"buenvivir/rxresume/internal/models"
	"gorm.io/gorm"
)

type ResumeRepository interface {
	FindByUserID(ctx context.Context, userID string) (*models.Resume, error)
	FindAllParticipants(ctx context.Context) ([]models.Resume, error)
	Save(ctx context.Context, resume *models.Resume) error
	Delete(ctx context.Context, id string) error
	Transaction(ctx context.Context, fn func(repo ResumeRepository) error) error
}

type resumeRepository struct {
	db     *gorm.DB
	cipher crypto.Cipher
}

func NewResumeRepository(db *gorm.DB, c ...crypto.Cipher) ResumeRepository {
	var cip crypto.Cipher
	if len(c) > 0 {
		cip = c[0]
	}
	return &resumeRepository{db: db, cipher: cip}
}

func resumeFieldAAD(resumeID, field string) string {
	return "resumes:" + resumeID + ":" + field
}

// EncryptResumeCopy returns a shallow copy of r with encrypted DataEnc, PDFURL, and PublicURL.
func EncryptResumeCopy(c crypto.Cipher, r *models.Resume) (*models.Resume, error) {
	if c == nil || r == nil {
		return r, nil
	}
	cp := *r
	var err error
	if cp.PDFURL, err = c.Encrypt(r.PDFURL, resumeFieldAAD(r.ID, "pdf_url")); err != nil {
		return nil, err
	}
	if cp.PublicURL, err = c.Encrypt(r.PublicURL, resumeFieldAAD(r.ID, "public_url")); err != nil {
		return nil, err
	}
	rawJSON, err := json.Marshal(r.Data)
	if err != nil {
		return nil, fmt.Errorf("marshal resume data: %w", err)
	}
	if cp.DataEnc, err = c.Encrypt(string(rawJSON), resumeFieldAAD(r.ID, "data")); err != nil {
		return nil, err
	}
	cp.Data = models.ResumeData{}
	return &cp, nil
}

// DecryptResumeInPlace decrypts sensitive resume fields and JSON payload in place.
func DecryptResumeInPlace(c crypto.Cipher, r *models.Resume) error {
	if c == nil || r == nil {
		return nil
	}
	var err error
	if r.PDFURL, err = c.DecryptOrPlaintext(r.PDFURL, resumeFieldAAD(r.ID, "pdf_url")); err != nil {
		return fmt.Errorf("decrypt resume %s pdf_url: %w", r.ID, err)
	}
	if r.PublicURL, err = c.DecryptOrPlaintext(r.PublicURL, resumeFieldAAD(r.ID, "public_url")); err != nil {
		return fmt.Errorf("decrypt resume %s public_url: %w", r.ID, err)
	}
	if r.DataEnc != "" {
		rawJSON, decErr := c.Decrypt(r.DataEnc, resumeFieldAAD(r.ID, "data"))
		if decErr != nil {
			return fmt.Errorf("decrypt resume %s data: %w", r.ID, decErr)
		}
		var data models.ResumeData
		if err := json.Unmarshal([]byte(rawJSON), &data); err != nil {
			return fmt.Errorf("unmarshal decrypted resume %s data: %w", r.ID, err)
		}
		r.Data = data
		r.DataEnc = ""
	}
	return nil
}

// FindByUserID retrieves the resume belonging to the specified user_id.
func (r *resumeRepository) FindByUserID(ctx context.Context, userID string) (*models.Resume, error) {
	var resume models.Resume
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&resume).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if err := DecryptResumeInPlace(r.cipher, &resume); err != nil {
		return nil, err
	}
	return &resume, nil
}

// FindAllParticipants returns all stored resumes in the system.
func (r *resumeRepository) FindAllParticipants(ctx context.Context) ([]models.Resume, error) {
	var resumes []models.Resume
	err := r.db.WithContext(ctx).Order("updated_at desc").Find(&resumes).Error
	if err != nil {
		return nil, err
	}
	for i := range resumes {
		if err := DecryptResumeInPlace(r.cipher, &resumes[i]); err != nil {
			return nil, err
		}
	}
	return resumes, nil
}

// Save creates or updates a resume entry in the database.
func (r *resumeRepository) Save(ctx context.Context, resume *models.Resume) error {
	enc, err := EncryptResumeCopy(r.cipher, resume)
	if err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Save(enc).Error; err != nil {
		return err
	}
	resume.CreatedAt = enc.CreatedAt
	resume.UpdatedAt = enc.UpdatedAt
	return nil
}

// Delete removes a resume entry by ID.
func (r *resumeRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&models.Resume{}).Error
}

// Transaction executes a function within a database transaction.
func (r *resumeRepository) Transaction(ctx context.Context, fn func(repo ResumeRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &resumeRepository{db: tx, cipher: r.cipher}
		return fn(txRepo)
	})
}

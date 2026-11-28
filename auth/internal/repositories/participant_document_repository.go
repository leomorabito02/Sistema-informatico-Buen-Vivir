package repositories

import (
	"context"

	"auth/internal/crypto"
	"auth/internal/models"

	"gorm.io/gorm"
)

type ParticipantDocumentRepository interface {
	Create(ctx context.Context, doc *models.ParticipantDocument) error
	GetByID(ctx context.Context, id string) (*models.ParticipantDocument, error)
	GetByParticipantID(ctx context.Context, participantID string) ([]models.ParticipantDocument, error)
	Update(ctx context.Context, doc *models.ParticipantDocument) error
	Delete(ctx context.Context, id string) error
}

type participantDocumentRepository struct {
	db     *gorm.DB
	cipher crypto.Cipher
}

func NewParticipantDocumentRepository(db *gorm.DB, c ...crypto.Cipher) ParticipantDocumentRepository {
	return &participantDocumentRepository{db: db, cipher: firstCipher(c)}
}

func (r *participantDocumentRepository) Create(ctx context.Context, doc *models.ParticipantDocument) error {
	enc, err := EncryptParticipantDocCopy(r.cipher, doc)
	if err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Create(enc).Error; err != nil {
		return err
	}
	doc.CreatedAt = enc.CreatedAt
	doc.UpdatedAt = enc.UpdatedAt
	return nil
}

func (r *participantDocumentRepository) GetByID(ctx context.Context, id string) (*models.ParticipantDocument, error) {
	var doc models.ParticipantDocument
	err := r.db.WithContext(ctx).First(&doc, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	if err := DecryptParticipantDocInPlace(r.cipher, &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func (r *participantDocumentRepository) GetByParticipantID(ctx context.Context, participantID string) ([]models.ParticipantDocument, error) {
	var docs []models.ParticipantDocument
	err := r.db.WithContext(ctx).Where("participant_id = ?", participantID).Find(&docs).Error
	if err != nil {
		return nil, err
	}
	for i := range docs {
		if err := DecryptParticipantDocInPlace(r.cipher, &docs[i]); err != nil {
			return nil, err
		}
	}
	return docs, nil
}

func (r *participantDocumentRepository) Update(ctx context.Context, doc *models.ParticipantDocument) error {
	enc, err := EncryptParticipantDocCopy(r.cipher, doc)
	if err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Save(enc).Error; err != nil {
		return err
	}
	doc.UpdatedAt = enc.UpdatedAt
	return nil
}

func (r *participantDocumentRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Delete(&models.ParticipantDocument{}, "id = ?", id).Error
}

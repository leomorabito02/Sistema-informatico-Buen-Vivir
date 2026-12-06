package repositories

import (
	"context"
	"errors"

	"auth/internal/crypto"
	"auth/internal/models"
	"gorm.io/gorm"
)

type ParticipantRepository interface {
	FindByID(ctx context.Context, id string) (*models.Participant, error)
	FindAll(ctx context.Context) ([]models.Participant, error)
	Create(ctx context.Context, participant *models.Participant) error
	Update(ctx context.Context, participant *models.Participant) error
	Delete(ctx context.Context, id string) error
}

type participantRepository struct {
	db       *gorm.DB
	cipher   crypto.Cipher
	onMutate func()
}

func NewParticipantRepository(db *gorm.DB, c ...crypto.Cipher) ParticipantRepository {
	return &participantRepository{db: db, cipher: firstCipher(c)}
}

// SetParticipantRepoInvalidator attaches a callback to evict participant directory cache after mutations.
func SetParticipantRepoInvalidator(repo ParticipantRepository, fn func()) {
	if r, ok := repo.(*participantRepository); ok {
		r.onMutate = fn
	}
}

func (r *participantRepository) FindByID(ctx context.Context, id string) (*models.Participant, error) {
	var participant models.Participant
	if err := r.db.WithContext(ctx).Where("participant_id = ?", id).Or("user_id = ?", id).First(&participant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("participante no encontrado")
		}
		return nil, err
	}
	if err := DecryptParticipantInPlace(r.cipher, &participant); err != nil {
		return nil, err
	}
	return &participant, nil
}

func (r *participantRepository) FindAll(ctx context.Context) ([]models.Participant, error) {
	var participants []models.Participant
	// Solo participantes cuyo usuario sigue activo: un usuario dado de baja no
	// tiene nombre que mostrar.
	err := r.db.WithContext(ctx).
		Select("participants.*").
		Joins("JOIN users ON users.user_id = participants.user_id AND "+queryUsersNotDeleted).
		Find(&participants).Error
	if err != nil {
		return nil, err
	}
	for i := range participants {
		if err := DecryptParticipantInPlace(r.cipher, &participants[i]); err != nil {
			return nil, err
		}
	}
	return participants, nil
}

func (r *participantRepository) Create(ctx context.Context, participant *models.Participant) error {
	enc, err := EncryptParticipantCopy(r.cipher, participant)
	if err != nil {
		return err
	}
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		if err := tx.Create(enc).Error; err != nil {
			return err
		}
		participant.CreatedAt = enc.CreatedAt
		participant.UpdatedAt = enc.UpdatedAt
		return nil
	})
	if err == nil && r.onMutate != nil {
		r.onMutate()
	}
	return err
}

func (r *participantRepository) Update(ctx context.Context, participant *models.Participant) error {
	enc, err := EncryptParticipantCopy(r.cipher, participant)
	if err != nil {
		return err
	}
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		if err := tx.Save(enc).Error; err != nil {
			return err
		}
		participant.UpdatedAt = enc.UpdatedAt
		return nil
	})
	if err == nil && r.onMutate != nil {
		r.onMutate()
	}
	return err
}

func (r *participantRepository) Delete(ctx context.Context, id string) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		return tx.Where("participant_id = ?", id).Delete(&models.Participant{}).Error
	})
	if err == nil && r.onMutate != nil {
		r.onMutate()
	}
	return err
}

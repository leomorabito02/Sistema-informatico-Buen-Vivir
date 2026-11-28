package repositories

import (
	"context"
	"errors"

	"auth/internal/crypto"
	"auth/internal/models"
	"gorm.io/gorm"
)

type CompanyRepository interface {
	FindByID(ctx context.Context, id string) (*models.Company, error)
	FindAll(ctx context.Context) ([]models.Company, error)
	Create(ctx context.Context, company *models.Company) error
	Update(ctx context.Context, company *models.Company) error
	Delete(ctx context.Context, id string) error
}

type companyRepository struct {
	db     *gorm.DB
	cipher crypto.Cipher
}

func NewCompanyRepository(db *gorm.DB, c ...crypto.Cipher) CompanyRepository {
	return &companyRepository{db: db, cipher: firstCipher(c)}
}

func (r *companyRepository) FindByID(ctx context.Context, id string) (*models.Company, error) {
	var company models.Company
	if err := r.db.WithContext(ctx).Where("company_id = ?", id).Or("user_id = ?", id).First(&company).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("empresa no encontrada")
		}
		return nil, err
	}
	if err := DecryptCompanyInPlace(r.cipher, &company); err != nil {
		return nil, err
	}
	return &company, nil
}

func (r *companyRepository) FindAll(ctx context.Context) ([]models.Company, error) {
	var companies []models.Company
	if err := r.db.WithContext(ctx).Find(&companies).Error; err != nil {
		return nil, err
	}
	for i := range companies {
		if err := DecryptCompanyInPlace(r.cipher, &companies[i]); err != nil {
			return nil, err
		}
	}
	return companies, nil
}

func (r *companyRepository) Create(ctx context.Context, company *models.Company) error {
	enc, err := EncryptCompanyCopy(r.cipher, company)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		if err := tx.Create(enc).Error; err != nil {
			return err
		}
		company.CreatedAt = enc.CreatedAt
		company.UpdatedAt = enc.UpdatedAt
		return nil
	})
}

func (r *companyRepository) Update(ctx context.Context, company *models.Company) error {
	enc, err := EncryptCompanyCopy(r.cipher, company)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		if err := tx.Save(enc).Error; err != nil {
			return err
		}
		company.UpdatedAt = enc.UpdatedAt
		return nil
	})
}

func (r *companyRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		return tx.Where("company_id = ?", id).Delete(&models.Company{}).Error
	})
}

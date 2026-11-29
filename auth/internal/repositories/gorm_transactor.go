package repositories

import (
	"context"
	"fmt"
	"strings"
	"time"

	"auth/internal/crypto"
	"auth/internal/models"
	"gorm.io/gorm"
)

const (
	queryByUserID = "user_id = ?"
	isoDateLayout = "2006-01-02"
)

type gormTransactor struct {
	db       *gorm.DB
	cipher   crypto.Cipher
	onMutate func()
}

func NewGormTransactor(db *gorm.DB, c ...crypto.Cipher) Transactor {
	return &gormTransactor{db: db, cipher: firstCipher(c)}
}

// SetTransactorInvalidator attaches a callback to evict directory cache after transactional writes.
func SetTransactorInvalidator(t Transactor, fn func()) {
	if g, ok := t.(*gormTransactor); ok {
		g.onMutate = fn
	}
}

func (g *gormTransactor) RunInTx(ctx context.Context, fn func(tx Tx) error) error {
	err := g.db.WithContext(ctx).Transaction(func(dbTx *gorm.DB) error {
		return fn(&gormTx{tx: dbTx, cipher: g.cipher})
	})
	if err == nil && g.onMutate != nil {
		g.onMutate()
	}
	return err
}

type gormTx struct {
	tx     *gorm.DB
	cipher crypto.Cipher
}

func (g *gormTx) Create(value any) error {
	if g.cipher != nil {
		switch v := value.(type) {
		case *models.User:
			enc, err := EncryptUserCopy(g.cipher, v)
			if err != nil {
				return err
			}
			if err := g.tx.Create(enc).Error; err != nil {
				return err
			}
			v.CreatedAt = enc.CreatedAt
			v.UpdatedAt = enc.UpdatedAt
			return nil
		case *models.Participant:
			enc, err := EncryptParticipantCopy(g.cipher, v)
			if err != nil {
				return err
			}
			if err := g.tx.Create(enc).Error; err != nil {
				return err
			}
			v.CreatedAt = enc.CreatedAt
			v.UpdatedAt = enc.UpdatedAt
			return nil
		case *models.Company:
			enc, err := EncryptCompanyCopy(g.cipher, v)
			if err != nil {
				return err
			}
			if err := g.tx.Create(enc).Error; err != nil {
				return err
			}
			v.CreatedAt = enc.CreatedAt
			v.UpdatedAt = enc.UpdatedAt
			return nil
		}
	}
	return g.tx.Create(value).Error
}

type gormRoleProfileQuerier struct {
	db       *gorm.DB
	cipher   crypto.Cipher
	onMutate func()
}

func NewGormRoleProfileQuerier(db *gorm.DB, c ...crypto.Cipher) RoleProfileQuerier {
	return &gormRoleProfileQuerier{db: db, cipher: firstCipher(c)}
}

// SetRoleProfileQuerierInvalidator attaches a callback to evict directory cache after profile updates.
func SetRoleProfileQuerierInvalidator(q RoleProfileQuerier, fn func()) {
	if r, ok := q.(*gormRoleProfileQuerier); ok {
		r.onMutate = fn
	}
}

func (q *gormRoleProfileQuerier) GetApprovalStatus(ctx context.Context, table, userID string) (string, error) {
	var status string
	err := q.db.WithContext(ctx).Table(table).Where(queryByUserID, userID).Select("approval_status").Scan(&status).Error
	return status, err
}

func (q *gormRoleProfileQuerier) GetIsExternal(ctx context.Context, userID string) (bool, error) {
	var isExt bool
	err := q.db.WithContext(ctx).Table("teachers").Where(queryByUserID, userID).Select("is_external").Scan(&isExt).Error
	return isExt, err
}

func (q *gormRoleProfileQuerier) GetRoleData(ctx context.Context, table, userID string) (map[string]any, error) {
	var roleData map[string]any
	err := q.db.WithContext(ctx).Table(table).Where(queryByUserID, userID).Take(&roleData).Error
	if err != nil {
		return roleData, err
	}
	if q.cipher == nil {
		return roleData, nil
	}
	if err := decryptRoleDataMap(q.cipher, table, userID, roleData); err != nil {
		return nil, err
	}
	return roleData, nil
}

func (q *gormRoleProfileQuerier) UpdateRoleData(ctx context.Context, table, userID string, data map[string]any) error {
	if q.cipher == nil {
		return q.db.WithContext(ctx).Table(table).Where(queryByUserID, userID).Updates(data).Error
	}

	encData := make(map[string]any, len(data)+2)
	for k, v := range data {
		encData[k] = v
	}

	switch table {
	case "participants":
		var pid string
		if err := q.db.WithContext(ctx).Table("participants").Where(queryByUserID, userID).Select("participant_id").Scan(&pid).Error; err != nil {
			return err
		}
		if err := encryptParticipantMap(q.cipher, pid, userID, encData); err != nil {
			return err
		}
	case "companies":
		var cid string
		if err := q.db.WithContext(ctx).Table("companies").Where(queryByUserID, userID).Select("company_id").Scan(&cid).Error; err != nil {
			return err
		}
		if err := encryptCompanyMap(q.cipher, cid, encData); err != nil {
			return err
		}
	}

	err := q.db.WithContext(ctx).Table(table).Where(queryByUserID, userID).Updates(encData).Error
	if err == nil && q.onMutate != nil {
		q.onMutate()
	}
	return err
}

func decryptRoleDataMap(c crypto.Cipher, table, userID string, data map[string]any) error {
	switch table {
	case "participants":
		return decryptParticipantRoleData(c, userID, data)
	case "companies":
		return decryptCompanyRoleData(c, data)
	}
	return nil
}

func decryptParticipantRoleData(c crypto.Cipher, userID string, data map[string]any) error {
	pid, _ := data["participant_id"].(string)
	for _, field := range []string{"dni", "address", "gender", "emergency_contact_name", "emergency_contact_phone"} {
		if err := decryptMapStringField(c, data, field, participantFieldAAD(pid, field), "participants"); err != nil {
			return err
		}
	}
	if err := decryptMapStringField(c, data, "image_url", participantImageAAD(userID), "participants"); err != nil {
		return err
	}
	if rawEnc, ok := data["birthdate_enc"].(string); ok && rawEnc != "" {
		dec, err := c.DecryptOrPlaintext(rawEnc, participantFieldAAD(pid, "birthdate"))
		if err != nil {
			return fmt.Errorf("decrypt role data participants.birthdate: %w", err)
		}
		if t, parseErr := time.Parse(isoDateLayout, dec); parseErr == nil {
			data["birthdate"] = t
		}
	}
	delete(data, "birthdate_enc")
	return nil
}

func decryptCompanyRoleData(c crypto.Cipher, data map[string]any) error {
	cid, _ := data["company_id"].(string)
	for _, field := range []string{"business_name", "cuit"} {
		if err := decryptMapStringField(c, data, field, companyFieldAAD(cid, field), "companies"); err != nil {
			return err
		}
	}
	delete(data, "cuit_hash")
	return nil
}

func decryptMapStringField(c crypto.Cipher, data map[string]any, field, aad, table string) error {
	raw, ok := data[field].(string)
	if !ok || raw == "" {
		return nil
	}
	dec, err := c.DecryptOrPlaintext(raw, aad)
	if err != nil {
		return fmt.Errorf("decrypt role data %s.%s: %w", table, field, err)
	}
	data[field] = dec
	return nil
}

func encryptParticipantMap(c crypto.Cipher, pid, userID string, data map[string]any) error {
	for _, field := range []string{"dni", "address", "gender", "emergency_contact_name", "emergency_contact_phone"} {
		if err := encryptMapStringField(c, data, field, participantFieldAAD(pid, field)); err != nil {
			return err
		}
	}
	if err := encryptMapStringField(c, data, "image_url", participantImageAAD(userID)); err != nil {
		return err
	}
	return encryptParticipantBirthdate(c, pid, data)
}

func encryptMapStringField(c crypto.Cipher, data map[string]any, field, aad string) error {
	raw, ok := data[field].(string)
	if !ok {
		return nil
	}
	enc, err := c.Encrypt(raw, aad)
	if err != nil {
		return err
	}
	data[field] = enc
	return nil
}

func encryptParticipantBirthdate(c crypto.Cipher, pid string, data map[string]any) error {
	rawBirth, exists := data["birthdate"]
	if !exists {
		return nil
	}
	iso := extractBirthdateISO(rawBirth)
	if iso == "" {
		return nil
	}
	enc, err := c.Encrypt(iso, participantFieldAAD(pid, "birthdate"))
	if err != nil {
		return err
	}
	data["birthdate_enc"] = enc
	data["birthdate"] = time.Time{}
	return nil
}

func extractBirthdateISO(rawBirth any) string {
	switch b := rawBirth.(type) {
	case time.Time:
		if !b.IsZero() {
			return b.UTC().Format(isoDateLayout)
		}
	case *time.Time:
		if b != nil && !b.IsZero() {
			return b.UTC().Format(isoDateLayout)
		}
	case string:
		trimmed := strings.TrimSpace(b)
		if len(trimmed) >= 10 {
			return trimmed[:10]
		}
	}
	return ""
}

func encryptCompanyMap(c crypto.Cipher, cid string, data map[string]any) error {
	if raw, ok := data["business_name"].(string); ok {
		enc, err := c.Encrypt(raw, companyFieldAAD(cid, "business_name"))
		if err != nil {
			return err
		}
		data["business_name"] = enc
	}
	if raw, ok := data["cuit"].(string); ok {
		enc, err := c.Encrypt(raw, companyFieldAAD(cid, "cuit"))
		if err != nil {
			return err
		}
		data["cuit"] = enc
		data["cuit_hash"] = c.BlindIndex(strings.TrimSpace(raw), "companies.cuit")
	}
	return nil
}

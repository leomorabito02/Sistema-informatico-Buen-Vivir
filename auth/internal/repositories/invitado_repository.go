package repositories

import (
	"context"

	"auth/internal/crypto"

	"gorm.io/gorm"
)

// Invitado es un usuario que puede ser invitado a un evento del calendario.
type Invitado struct {
	UserID    string
	FirstName string
	LastName  string
	RoleID    string
}

// InvitadoRepository lista los usuarios que pueden ser invitados a un evento (HU-64).
type InvitadoRepository interface {
	FindInvitables(ctx context.Context) ([]Invitado, error)
}

type invitadoRepository struct {
	db     *gorm.DB
	cipher crypto.Cipher
}

func NewInvitadoRepository(db *gorm.DB, c ...crypto.Cipher) InvitadoRepository {
	return &invitadoRepository{db: db, cipher: firstCipher(c)}
}

// FindInvitables devuelve las cuentas que hoy pueden entrar al sistema: activas, con el
// email verificado y aprobadas. El docente externo no usa el calendario.
func (r *invitadoRepository) FindInvitables(ctx context.Context) ([]Invitado, error) {
	var rows []Invitado
	err := r.db.WithContext(ctx).Raw(`
		SELECT u.user_id, u.first_name, u.last_name, u.role_id
		FROM users u
		WHERE u.deleted_at IS NULL AND u.status = 'active' AND u.is_email_verified
		  AND (u.role_id = 'role_admin'
		    OR (u.role_id = 'role_participant' AND EXISTS (SELECT 1 FROM participants p WHERE p.user_id = u.user_id AND p.deleted_at IS NULL AND p.approval_status IN ('approved', 'accepted')))
		    OR (u.role_id = 'role_volunteer' AND EXISTS (SELECT 1 FROM volunteers v WHERE v.user_id = u.user_id AND v.deleted_at IS NULL AND v.approval_status IN ('approved', 'accepted')))
		    OR (u.role_id = 'role_company' AND EXISTS (SELECT 1 FROM companies c WHERE c.user_id = u.user_id AND c.deleted_at IS NULL AND c.approval_status IN ('approved', 'accepted')))
		    OR (u.role_id = 'role_teacher' AND EXISTS (SELECT 1 FROM teachers t WHERE t.user_id = u.user_id AND t.deleted_at IS NULL AND t.approval_status IN ('approved', 'accepted') AND t.is_external IS NOT TRUE)))`).
		Scan(&rows).Error
	if err != nil || r.cipher == nil {
		return rows, err
	}
	for i := range rows {
		u := &rows[i]
		if u.FirstName, err = r.cipher.DecryptOrPlaintext(u.FirstName, userFieldAAD(u.UserID, "first_name")); err != nil {
			return nil, err
		}
		if u.LastName, err = r.cipher.DecryptOrPlaintext(u.LastName, userFieldAAD(u.UserID, "last_name")); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

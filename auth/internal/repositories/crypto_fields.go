package repositories

import (
	"fmt"
	"strings"
	"time"

	"auth/internal/crypto"
	"auth/internal/models"
)

func firstCipher(ciphers []crypto.Cipher) crypto.Cipher {
	if len(ciphers) > 0 {
		return ciphers[0]
	}
	return nil
}

func userFieldAAD(userID, field string) string {
	return "users:" + userID + ":" + field
}

func participantFieldAAD(participantID, field string) string {
	return "participants:" + participantID + ":" + field
}

func participantImageAAD(userID string) string {
	return "participants_user:" + userID + ":image_url"
}

func participantDocFieldAAD(docID, field string) string {
	return "participant_documents:" + docID + ":" + field
}

func companyFieldAAD(companyID, field string) string {
	return "companies:" + companyID + ":" + field
}

func auditIPAAD(action, resource string) string {
	return "auditoria:" + action + ":" + resource + ":ip"
}

// EncryptUserCopy returns a shallow copy of u with all sensitive fields encrypted and blind indexes computed.
func EncryptUserCopy(c crypto.Cipher, u *models.User) (*models.User, error) {
	if c == nil || u == nil {
		return u, nil
	}
	cp := *u
	var err error
	if cp.FirstName, err = c.Encrypt(u.FirstName, userFieldAAD(u.UserID, "first_name")); err != nil {
		return nil, err
	}
	if cp.LastName, err = c.Encrypt(u.LastName, userFieldAAD(u.UserID, "last_name")); err != nil {
		return nil, err
	}
	if cp.Email, err = c.Encrypt(u.Email, userFieldAAD(u.UserID, "email")); err != nil {
		return nil, err
	}
	cp.EmailHash = c.BlindIndex(crypto.NormalizeEmail(u.Email), "users.email")
	if cp.Phone, err = c.Encrypt(u.Phone, userFieldAAD(u.UserID, "phone")); err != nil {
		return nil, err
	}
	if cp.GoogleAuthID, err = c.Encrypt(u.GoogleAuthID, userFieldAAD(u.UserID, "google_auth_id")); err != nil {
		return nil, err
	}
	cp.GoogleAuthIDHash = c.BlindIndex(strings.TrimSpace(u.GoogleAuthID), "users.google_auth_id")
	if cp.TwofaSecret, err = c.Encrypt(u.TwofaSecret, userFieldAAD(u.UserID, "twofa_secret")); err != nil {
		return nil, err
	}
	return &cp, nil
}

// DecryptUserInPlace decrypts sensitive fields on u in place (supporting legacy plaintext during migration).
func DecryptUserInPlace(c crypto.Cipher, u *models.User) error {
	if c == nil || u == nil {
		return nil
	}
	var err error
	if u.FirstName, err = c.DecryptOrPlaintext(u.FirstName, userFieldAAD(u.UserID, "first_name")); err != nil {
		return fmt.Errorf("decrypt user %s first_name: %w", u.UserID, err)
	}
	if u.LastName, err = c.DecryptOrPlaintext(u.LastName, userFieldAAD(u.UserID, "last_name")); err != nil {
		return fmt.Errorf("decrypt user %s last_name: %w", u.UserID, err)
	}
	if u.Email, err = c.DecryptOrPlaintext(u.Email, userFieldAAD(u.UserID, "email")); err != nil {
		return fmt.Errorf("decrypt user %s email: %w", u.UserID, err)
	}
	if u.Phone, err = c.DecryptOrPlaintext(u.Phone, userFieldAAD(u.UserID, "phone")); err != nil {
		return fmt.Errorf("decrypt user %s phone: %w", u.UserID, err)
	}
	if u.GoogleAuthID, err = c.DecryptOrPlaintext(u.GoogleAuthID, userFieldAAD(u.UserID, "google_auth_id")); err != nil {
		return fmt.Errorf("decrypt user %s google_auth_id: %w", u.UserID, err)
	}
	if u.TwofaSecret, err = c.DecryptOrPlaintext(u.TwofaSecret, userFieldAAD(u.UserID, "twofa_secret")); err != nil {
		return fmt.Errorf("decrypt user %s twofa_secret: %w", u.UserID, err)
	}
	if u.ImageURL != "" {
		if u.ImageURL, err = c.DecryptOrPlaintext(u.ImageURL, participantImageAAD(u.UserID)); err != nil {
			return fmt.Errorf("decrypt user %s image_url: %w", u.UserID, err)
		}
	}
	return nil
}

// EncryptParticipantCopy returns a shallow copy of p with all sensitive fields encrypted.
func EncryptParticipantCopy(c crypto.Cipher, p *models.Participant) (*models.Participant, error) {
	if c == nil || p == nil {
		return p, nil
	}
	cp := *p
	var err error
	if cp.DNI, err = c.Encrypt(p.DNI, participantFieldAAD(p.ParticipantID, "dni")); err != nil {
		return nil, err
	}
	if cp.Address, err = c.Encrypt(p.Address, participantFieldAAD(p.ParticipantID, "address")); err != nil {
		return nil, err
	}
	if cp.Gender, err = c.Encrypt(p.Gender, participantFieldAAD(p.ParticipantID, "gender")); err != nil {
		return nil, err
	}
	if cp.ImageURL, err = c.Encrypt(p.ImageURL, participantImageAAD(p.UserID)); err != nil {
		return nil, err
	}
	if cp.EmergencyContactName, err = c.Encrypt(p.EmergencyContactName, participantFieldAAD(p.ParticipantID, "emergency_contact_name")); err != nil {
		return nil, err
	}
	if cp.EmergencyContactPhone, err = c.Encrypt(p.EmergencyContactPhone, participantFieldAAD(p.ParticipantID, "emergency_contact_phone")); err != nil {
		return nil, err
	}
	if !p.Birthdate.IsZero() {
		if cp.BirthdateEnc, err = c.Encrypt(p.Birthdate.UTC().Format("2006-01-02"), participantFieldAAD(p.ParticipantID, "birthdate")); err != nil {
			return nil, err
		}
		cp.Birthdate = time.Time{}
	}
	return &cp, nil
}

// DecryptParticipantInPlace decrypts sensitive fields on p in place.
func DecryptParticipantInPlace(c crypto.Cipher, p *models.Participant) error {
	if c == nil || p == nil {
		return nil
	}
	var err error
	if p.DNI, err = c.DecryptOrPlaintext(p.DNI, participantFieldAAD(p.ParticipantID, "dni")); err != nil {
		return fmt.Errorf("decrypt participant %s dni: %w", p.ParticipantID, err)
	}
	if p.Address, err = c.DecryptOrPlaintext(p.Address, participantFieldAAD(p.ParticipantID, "address")); err != nil {
		return fmt.Errorf("decrypt participant %s address: %w", p.ParticipantID, err)
	}
	if p.Gender, err = c.DecryptOrPlaintext(p.Gender, participantFieldAAD(p.ParticipantID, "gender")); err != nil {
		return fmt.Errorf("decrypt participant %s gender: %w", p.ParticipantID, err)
	}
	if p.ImageURL, err = c.DecryptOrPlaintext(p.ImageURL, participantImageAAD(p.UserID)); err != nil {
		return fmt.Errorf("decrypt participant %s image_url: %w", p.ParticipantID, err)
	}
	if p.EmergencyContactName, err = c.DecryptOrPlaintext(p.EmergencyContactName, participantFieldAAD(p.ParticipantID, "emergency_contact_name")); err != nil {
		return fmt.Errorf("decrypt participant %s emergency_contact_name: %w", p.ParticipantID, err)
	}
	if p.EmergencyContactPhone, err = c.DecryptOrPlaintext(p.EmergencyContactPhone, participantFieldAAD(p.ParticipantID, "emergency_contact_phone")); err != nil {
		return fmt.Errorf("decrypt participant %s emergency_contact_phone: %w", p.ParticipantID, err)
	}
	if p.BirthdateEnc != "" {
		rawDate, err := c.DecryptOrPlaintext(p.BirthdateEnc, participantFieldAAD(p.ParticipantID, "birthdate"))
		if err != nil {
			return fmt.Errorf("decrypt participant %s birthdate: %w", p.ParticipantID, err)
		}
		if t, parseErr := time.Parse("2006-01-02", rawDate); parseErr == nil {
			p.Birthdate = t
		}
		p.BirthdateEnc = ""
	}
	return nil
}

// EncryptParticipantDocCopy returns a shallow copy of d with encrypted name and doc_url.
func EncryptParticipantDocCopy(c crypto.Cipher, d *models.ParticipantDocument) (*models.ParticipantDocument, error) {
	if c == nil || d == nil {
		return d, nil
	}
	cp := *d
	var err error
	if cp.Name, err = c.Encrypt(d.Name, participantDocFieldAAD(d.ID, "name")); err != nil {
		return nil, err
	}
	if cp.DocURL, err = c.Encrypt(d.DocURL, participantDocFieldAAD(d.ID, "doc_url")); err != nil {
		return nil, err
	}
	return &cp, nil
}

// DecryptParticipantDocInPlace decrypts sensitive fields on d in place.
func DecryptParticipantDocInPlace(c crypto.Cipher, d *models.ParticipantDocument) error {
	if c == nil || d == nil {
		return nil
	}
	var err error
	if d.Name, err = c.DecryptOrPlaintext(d.Name, participantDocFieldAAD(d.ID, "name")); err != nil {
		return fmt.Errorf("decrypt participant_document %s name: %w", d.ID, err)
	}
	if d.DocURL, err = c.DecryptOrPlaintext(d.DocURL, participantDocFieldAAD(d.ID, "doc_url")); err != nil {
		return fmt.Errorf("decrypt participant_document %s doc_url: %w", d.ID, err)
	}
	return nil
}

// EncryptCompanyCopy returns a shallow copy of comp with encrypted business_name and cuit + cuit_hash.
func EncryptCompanyCopy(c crypto.Cipher, comp *models.Company) (*models.Company, error) {
	if c == nil || comp == nil {
		return comp, nil
	}
	cp := *comp
	var err error
	if cp.BusinessName, err = c.Encrypt(comp.BusinessName, companyFieldAAD(comp.CompanyID, "business_name")); err != nil {
		return nil, err
	}
	if cp.Cuit, err = c.Encrypt(comp.Cuit, companyFieldAAD(comp.CompanyID, "cuit")); err != nil {
		return nil, err
	}
	cp.CuitHash = c.BlindIndex(strings.TrimSpace(comp.Cuit), "companies.cuit")
	return &cp, nil
}

// DecryptCompanyInPlace decrypts sensitive fields on comp in place.
func DecryptCompanyInPlace(c crypto.Cipher, comp *models.Company) error {
	if c == nil || comp == nil {
		return nil
	}
	var err error
	if comp.BusinessName, err = c.DecryptOrPlaintext(comp.BusinessName, companyFieldAAD(comp.CompanyID, "business_name")); err != nil {
		return fmt.Errorf("decrypt company %s business_name: %w", comp.CompanyID, err)
	}
	if comp.Cuit, err = c.DecryptOrPlaintext(comp.Cuit, companyFieldAAD(comp.CompanyID, "cuit")); err != nil {
		return fmt.Errorf("decrypt company %s cuit: %w", comp.CompanyID, err)
	}
	return nil
}

// EncryptAuditLogCopy returns a shallow copy of a with encrypted IP.
func EncryptAuditLogCopy(c crypto.Cipher, a *models.AuditLog) (*models.AuditLog, error) {
	if c == nil || a == nil {
		return a, nil
	}
	cp := *a
	var err error
	if cp.IP, err = c.Encrypt(a.IP, auditIPAAD(a.Accion, a.Recurso)); err != nil {
		return nil, err
	}
	return &cp, nil
}

// DecryptAuditLogInPlace decrypts IP on a in place.
func DecryptAuditLogInPlace(c crypto.Cipher, a *models.AuditLog) error {
	if c == nil || a == nil {
		return nil
	}
	var err error
	if a.IP, err = c.DecryptOrPlaintext(a.IP, auditIPAAD(a.Accion, a.Recurso)); err != nil {
		return fmt.Errorf("decrypt audit_log %d ip: %w", a.ID, err)
	}
	return nil
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u",
	"à", "a", "è", "e", "ì", "i", "ò", "o", "ù", "u",
	"â", "a", "ê", "e", "î", "i", "ô", "o", "û", "u",
	"ä", "a", "ë", "e", "ï", "i", "ö", "o",
)

func foldSearchText(s string) string {
	return accentReplacer.Replace(strings.ToLower(strings.TrimSpace(s)))
}

package repositories

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"auth/internal/crypto"
	"gorm.io/gorm"
)

const participantDirectoryCacheTTL = 60 * time.Second

// ParticipantProfileRow es la vista de solo lectura de un participante
// con su nombre (join participants + users) que consumen otros servicios por gRPC.
type ParticipantProfileRow struct {
	ParticipantID  string
	UserID         string
	FirstName      string
	LastName       string
	Birthdate      time.Time
	BirthdateEnc   string
	ApprovalStatus string
}

// UserSummaryRow es el nombre visible de un usuario.
type UserSummaryRow struct {
	UserID    string
	FirstName string
	LastName  string
}

// ErrParticipantProfileNotFound señala que no hay participante para el id pedido.
var ErrParticipantProfileNotFound = errors.New("participante no encontrado")

// ParticipantDirectoryRepository agrupa las consultas de solo lectura que necesita
// Promoción Humana (ficha, búsqueda y línea de tiempo).
type ParticipantDirectoryRepository interface {
	FindProfileByParticipantID(ctx context.Context, participantID string) (*ParticipantProfileRow, error)
	FindProfileByUserID(ctx context.Context, userID string) (*ParticipantProfileRow, error)
	SearchProfiles(ctx context.Context, query string, limit int) ([]ParticipantProfileRow, error)
	FindUserSummaries(ctx context.Context, userIDs []string) ([]UserSummaryRow, error)
}

type participantDirectoryRepository struct {
	db        *gorm.DB
	cipher    crypto.Cipher
	mu        sync.RWMutex
	cached    []ParticipantProfileRow
	cachedAt  time.Time
	cacheTTL  time.Duration
}

func NewParticipantDirectoryRepository(db *gorm.DB, c ...crypto.Cipher) ParticipantDirectoryRepository {
	return &participantDirectoryRepository{
		db:       db,
		cipher:   firstCipher(c),
		cacheTTL: participantDirectoryCacheTTL,
	}
}

// InvalidateParticipantDirectoryCache clears the Option C1 in-memory search cache.
func InvalidateParticipantDirectoryCache(repo ParticipantDirectoryRepository) {
	if r, ok := repo.(*participantDirectoryRepository); ok {
		r.InvalidateCache()
	}
}

func (r *participantDirectoryRepository) InvalidateCache() {
	r.mu.Lock()
	r.cached = nil
	r.cachedAt = time.Time{}
	r.mu.Unlock()
}

const (
	participantProfileSelectLegacy    = "participants.participant_id, participants.user_id, users.first_name, users.last_name, participants.birthdate, participants.approval_status"
	participantProfileSelectEncrypted = "participants.participant_id, participants.user_id, users.first_name, users.last_name, participants.birthdate, participants.birthdate_enc, participants.approval_status"
)

func (r *participantDirectoryRepository) profileQuery(ctx context.Context) *gorm.DB {
	sel := participantProfileSelectLegacy
	if r.cipher != nil {
		sel = participantProfileSelectEncrypted
	}
	return r.db.WithContext(ctx).
		Table("participants").
		Select(sel).
		Joins("JOIN users ON users.user_id = participants.user_id AND users.deleted_at IS NULL").
		Where("participants.deleted_at IS NULL")
}

func (r *participantDirectoryRepository) decryptProfileRow(row *ParticipantProfileRow) error {
	if r.cipher == nil || row == nil {
		return nil
	}
	var err error
	if row.FirstName, err = r.cipher.DecryptOrPlaintext(row.FirstName, userFieldAAD(row.UserID, "first_name")); err != nil {
		return err
	}
	if row.LastName, err = r.cipher.DecryptOrPlaintext(row.LastName, userFieldAAD(row.UserID, "last_name")); err != nil {
		return err
	}
	if row.BirthdateEnc != "" {
		raw, err := r.cipher.DecryptOrPlaintext(row.BirthdateEnc, participantFieldAAD(row.ParticipantID, "birthdate"))
		if err != nil {
			return err
		}
		if t, parseErr := time.Parse("2006-01-02", raw); parseErr == nil {
			row.Birthdate = t
		}
		row.BirthdateEnc = ""
	}
	return nil
}

func (r *participantDirectoryRepository) FindProfileByParticipantID(ctx context.Context, participantID string) (*ParticipantProfileRow, error) {
	var rows []ParticipantProfileRow
	if err := r.profileQuery(ctx).Where("participants.participant_id = ?", participantID).Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrParticipantProfileNotFound
	}
	if err := r.decryptProfileRow(&rows[0]); err != nil {
		return nil, err
	}
	return &rows[0], nil
}

func (r *participantDirectoryRepository) FindProfileByUserID(ctx context.Context, userID string) (*ParticipantProfileRow, error) {
	var rows []ParticipantProfileRow
	if err := r.profileQuery(ctx).Where("participants.user_id = ?", userID).Limit(1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrParticipantProfileNotFound
	}
	if err := r.decryptProfileRow(&rows[0]); err != nil {
		return nil, err
	}
	return &rows[0], nil
}

// SearchProfiles implements Option C1 when encryption is active: loads active participants
// into a short-TTL cache, decrypts names in memory, accent-folds and filters in Go.
func (r *participantDirectoryRepository) SearchProfiles(ctx context.Context, query string, limit int) ([]ParticipantProfileRow, error) {
	if r.cipher == nil {
		pattern := "%" + escapeLike(query) + "%"
		var rows []ParticipantProfileRow
		err := r.profileQuery(ctx).
			Where(
				"users.first_name ILIKE ? ESCAPE '\\' OR users.last_name ILIKE ? ESCAPE '\\' OR (users.first_name || ' ' || users.last_name) ILIKE ? ESCAPE '\\'",
				pattern, pattern, pattern,
			).
			Order("users.last_name, users.first_name").
			Limit(limit).
			Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		return rows, nil
	}

	all, err := r.loadAllProfilesCached(ctx)
	if err != nil {
		return nil, err
	}
	needle := foldSearchText(query)
	matched := make([]ParticipantProfileRow, 0, len(all))
	for _, row := range all {
		if needle != "" {
			fn := foldSearchText(row.FirstName)
			ln := foldSearchText(row.LastName)
			full := fn + " " + ln
			rev := ln + " " + fn
			if !strings.Contains(fn, needle) && !strings.Contains(ln, needle) && !strings.Contains(full, needle) && !strings.Contains(rev, needle) {
				continue
			}
		}
		matched = append(matched, row)
	}
	sort.Slice(matched, func(i, j int) bool {
		li, lj := foldSearchText(matched[i].LastName), foldSearchText(matched[j].LastName)
		if li != lj {
			return li < lj
		}
		return foldSearchText(matched[i].FirstName) < foldSearchText(matched[j].FirstName)
	})
	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, nil
}

func (r *participantDirectoryRepository) loadAllProfilesCached(ctx context.Context) ([]ParticipantProfileRow, error) {
	r.mu.RLock()
	if r.cached != nil && time.Since(r.cachedAt) < r.cacheTTL {
		cp := make([]ParticipantProfileRow, len(r.cached))
		copy(cp, r.cached)
		r.mu.RUnlock()
		return cp, nil
	}
	r.mu.RUnlock()

	var rows []ParticipantProfileRow
	if err := r.profileQuery(ctx).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		if err := r.decryptProfileRow(&rows[i]); err != nil {
			return nil, err
		}
	}

	r.mu.Lock()
	r.cached = rows
	r.cachedAt = time.Now()
	r.mu.Unlock()

	cp := make([]ParticipantProfileRow, len(rows))
	copy(cp, rows)
	return cp, nil
}

func (r *participantDirectoryRepository) FindUserSummaries(ctx context.Context, userIDs []string) ([]UserSummaryRow, error) {
	if len(userIDs) == 0 {
		return []UserSummaryRow{}, nil
	}
	var rows []UserSummaryRow
	err := r.db.WithContext(ctx).
		Table("users").
		Select("user_id, first_name, last_name").
		Where("user_id IN ? AND deleted_at IS NULL", userIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if r.cipher != nil {
		for i := range rows {
			if rows[i].FirstName, err = r.cipher.DecryptOrPlaintext(rows[i].FirstName, userFieldAAD(rows[i].UserID, "first_name")); err != nil {
				return nil, err
			}
			if rows[i].LastName, err = r.cipher.DecryptOrPlaintext(rows[i].LastName, userFieldAAD(rows[i].UserID, "last_name")); err != nil {
				return nil, err
			}
		}
	}
	return rows, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

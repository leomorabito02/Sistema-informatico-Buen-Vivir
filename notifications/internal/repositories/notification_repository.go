package repositories

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"buenvivir/notifications/internal/crypto"
	"buenvivir/notifications/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	queryRecipientAndUser = "recipient_id = ? AND user_id = ?"
	queryRecipientByID    = "recipient_id = ?"
)

// NotificationRepository defines persistence operations for notifications, recipients, and user preferences.
type NotificationRepository interface {
	FindByUserID(ctx context.Context, userID string) ([]*models.Notification, error)
	CreateNotification(ctx context.Context, notification *models.Notification) error
	CreateRecipients(ctx context.Context, recipients []models.NotificationRecipient) error
	FindRecipientsByUserID(ctx context.Context, userID string, limit, offset int) ([]models.NotificationRecipient, error)
	FindRecipientByID(ctx context.Context, recipientID, userID string) (*models.NotificationRecipient, error)
	CountUnreadByUserID(ctx context.Context, userID string) (int64, error)
	MarkRecipientAsRead(ctx context.Context, recipientID, userID string) error
	MarkAllRecipientsAsRead(ctx context.Context, userID string) error
	HardDeleteRecipient(ctx context.Context, recipientID, userID string) error
	FindPendingRecipients(ctx context.Context, limit int) ([]models.NotificationRecipient, error)
	UpdateDeliveryStatus(ctx context.Context, recipientID string, emailStatus, pushStatus models.DeliveryStatus, emailMsgID, pushMsgID, errorMsg *string) error
	UpdateRecipientRetry(ctx context.Context, recipientID string, attempts int, nextAttemptAt time.Time, lastError string) error
	UpdateRecipientDead(ctx context.Context, recipientID string, lastError string) error
	CreateNotificationAndRecipients(ctx context.Context, notification *models.Notification, recipients []models.NotificationRecipient) error
	GetPreference(ctx context.Context, userID string, category models.NotificationCategory) (*models.NotificationPreference, error)
	GetPreferencesByUserID(ctx context.Context, userID string) ([]models.NotificationPreference, error)
	GetPreferencesByUserIDsAndCategory(ctx context.Context, userIDs []string, category models.NotificationCategory) (map[string]*models.NotificationPreference, error)
	UpsertPreference(ctx context.Context, pref *models.NotificationPreference) error
}

type notificationRepository struct {
	db     *gorm.DB
	cipher crypto.Cipher
}

// NewNotificationRepository returns a GORM-backed implementation if db is provided, otherwise falls back to in-memory.
func NewNotificationRepository(db *gorm.DB, c ...crypto.Cipher) NotificationRepository {
	if db == nil {
		return NewMemoryNotificationRepository()
	}
	var cip crypto.Cipher
	if len(c) > 0 {
		cip = c[0]
	}
	return &notificationRepository{db: db, cipher: cip}
}

func notifFieldAAD(notifID, field string) string {
	return "notifications:" + notifID + ":" + field
}

func recipientErrorAAD(recipientID string) string {
	return "notification_recipients:" + recipientID + ":error_message"
}

// EncryptNotificationCopy returns a shallow copy of n with encrypted title, message, action_url, and data_enc.
func EncryptNotificationCopy(c crypto.Cipher, n *models.Notification) (*models.Notification, error) {
	if c == nil || n == nil {
		return n, nil
	}
	cp := *n
	var err error
	if cp.Title, err = c.Encrypt(n.Title, notifFieldAAD(n.ID, "title")); err != nil {
		return nil, err
	}
	if cp.Message, err = c.Encrypt(n.Message, notifFieldAAD(n.ID, "message")); err != nil {
		return nil, err
	}
	if n.ActionURL != nil && *n.ActionURL != "" {
		encURL, encErr := c.Encrypt(*n.ActionURL, notifFieldAAD(n.ID, "action_url"))
		if encErr != nil {
			return nil, encErr
		}
		cp.ActionURL = &encURL
	}
	if n.Data != "" && n.Data != "{}" {
		if cp.DataEnc, err = c.Encrypt(n.Data, notifFieldAAD(n.ID, "data")); err != nil {
			return nil, err
		}
		cp.Data = "{}"
	}
	return &cp, nil
}

// DecryptNotificationInPlace decrypts sensitive notification fields in place.
func DecryptNotificationInPlace(c crypto.Cipher, n *models.Notification) error {
	if c == nil || n == nil {
		return nil
	}
	var err error
	if n.Title, err = c.DecryptOrPlaintext(n.Title, notifFieldAAD(n.ID, "title")); err != nil {
		return err
	}
	if n.Message, err = c.DecryptOrPlaintext(n.Message, notifFieldAAD(n.ID, "message")); err != nil {
		return err
	}
	if n.ActionURL != nil && *n.ActionURL != "" {
		decURL, decErr := c.DecryptOrPlaintext(*n.ActionURL, notifFieldAAD(n.ID, "action_url"))
		if decErr != nil {
			return decErr
		}
		n.ActionURL = &decURL
	}
	if n.DataEnc != "" {
		decData, decErr := c.Decrypt(n.DataEnc, notifFieldAAD(n.ID, "data"))
		if decErr != nil {
			return decErr
		}
		n.Data = decData
		n.DataEnc = ""
	}
	return nil
}

func encryptRecipientsCopy(c crypto.Cipher, recs []models.NotificationRecipient) ([]models.NotificationRecipient, error) {
	if c == nil || len(recs) == 0 {
		return recs, nil
	}
	out := make([]models.NotificationRecipient, len(recs))
	for i, rec := range recs {
		cp := rec
		if rec.ErrorMessage != nil && *rec.ErrorMessage != "" {
			enc, err := c.Encrypt(*rec.ErrorMessage, recipientErrorAAD(rec.RecipientID))
			if err != nil {
				return nil, err
			}
			cp.ErrorMessage = &enc
		}
		out[i] = cp
	}
	return out, nil
}

func decryptRecipientInPlace(c crypto.Cipher, rec *models.NotificationRecipient) error {
	if c == nil || rec == nil {
		return nil
	}
	if rec.ErrorMessage != nil && *rec.ErrorMessage != "" {
		dec, err := c.DecryptOrPlaintext(*rec.ErrorMessage, recipientErrorAAD(rec.RecipientID))
		if err != nil {
			return err
		}
		rec.ErrorMessage = &dec
	}
	if rec.Notification != nil {
		if err := DecryptNotificationInPlace(c, rec.Notification); err != nil {
			return err
		}
	}
	return nil
}

func (r *notificationRepository) FindByUserID(ctx context.Context, userID string) ([]*models.Notification, error) {
	recipients, err := r.FindRecipientsByUserID(ctx, userID, 50, 0)
	if err != nil {
		return nil, err
	}
	result := make([]*models.Notification, 0, len(recipients))
	for _, rec := range recipients {
		if rec.Notification != nil {
			n := *rec.Notification
			n.ID = rec.NotificationID
			n.UserID = rec.UserID
			n.Message = rec.Notification.Message
			n.Read = rec.IsRead
			result = append(result, &n)
		}
	}
	return result, nil
}

func (r *notificationRepository) CreateNotification(ctx context.Context, notification *models.Notification) error {
	if notification == nil {
		return errors.New("notification cannot be nil")
	}
	enc, err := EncryptNotificationCopy(r.cipher, notification)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		return tx.Create(enc).Error
	})
}

func (r *notificationRepository) CreateRecipients(ctx context.Context, recipients []models.NotificationRecipient) error {
	if len(recipients) == 0 {
		return nil
	}
	enc, err := encryptRecipientsCopy(r.cipher, recipients)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		return tx.Create(&enc).Error
	})
}

func (r *notificationRepository) FindRecipientsByUserID(ctx context.Context, userID string, limit, offset int) ([]models.NotificationRecipient, error) {
	var list []models.NotificationRecipient
	query := r.db.WithContext(ctx).
		Joins("JOIN notifications ON notifications.id = notification_recipients.notification_id").
		Preload("Notification").
		Where("notification_recipients.user_id = ? AND notifications.send_in_app = ?", userID, true).
		Order("notification_recipients.created_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	err := query.Find(&list).Error
	if err != nil {
		return nil, err
	}
	for i := range list {
		if err := decryptRecipientInPlace(r.cipher, &list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (r *notificationRepository) FindRecipientByID(ctx context.Context, recipientID, userID string) (*models.NotificationRecipient, error) {
	var recipient models.NotificationRecipient
	err := r.db.WithContext(ctx).
		Preload("Notification").
		Where(queryRecipientAndUser, recipientID, userID).
		First(&recipient).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("notification not found")
		}
		return nil, err
	}
	if err := decryptRecipientInPlace(r.cipher, &recipient); err != nil {
		return nil, err
	}
	return &recipient, nil
}

func (r *notificationRepository) CountUnreadByUserID(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&models.NotificationRecipient{}).
		Joins("JOIN notifications ON notifications.id = notification_recipients.notification_id").
		Where("notification_recipients.user_id = ? AND notification_recipients.is_read = ? AND notifications.send_in_app = ?", userID, false, true).
		Count(&count).Error
	return count, err
}

func (r *notificationRepository) MarkRecipientAsRead(ctx context.Context, recipientID, userID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		now := time.Now()
		res := tx.Model(&models.NotificationRecipient{}).
			Where(queryRecipientAndUser, recipientID, userID).
			Updates(map[string]interface{}{
				"is_read": true,
				"read_at": &now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("recipient record not found")
		}
		return nil
	})
}

func (r *notificationRepository) MarkAllRecipientsAsRead(ctx context.Context, userID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		now := time.Now()
		return tx.Model(&models.NotificationRecipient{}).
			Where("user_id = ? AND is_read = ?", userID, false).
			Updates(map[string]interface{}{
				"is_read": true,
				"read_at": &now,
			}).Error
	})
}

func (r *notificationRepository) HardDeleteRecipient(ctx context.Context, recipientID, userID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		res := tx.Unscoped().
			Where(queryRecipientAndUser, recipientID, userID).
			Delete(&models.NotificationRecipient{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("recipient record not found")
		}
		return nil
	})
}

func decryptRecipientErrorBestEffort(c crypto.Cipher, rec *models.NotificationRecipient) {
	if rec.ErrorMessage == nil || *rec.ErrorMessage == "" {
		return
	}
	if dec, err := c.DecryptOrPlaintext(*rec.ErrorMessage, recipientErrorAAD(rec.RecipientID)); err == nil {
		rec.ErrorMessage = &dec
		return
	}
	rec.ErrorMessage = nil
}

// DecryptPendingRecipients decrypts a batch of pending recipients in place without
// letting a single undecryptable record or a shared GORM Preload pointer abort the batch.
func DecryptPendingRecipients(c crypto.Cipher, pending []models.NotificationRecipient) {
	if c == nil || len(pending) == 0 {
		return
	}
	type notifDecryptResult struct {
		notif models.Notification
		err   error
	}
	cache := make(map[*models.Notification]notifDecryptResult, len(pending))

	for i := range pending {
		rec := &pending[i]
		decryptRecipientErrorBestEffort(c, rec)
		if rec.Notification == nil {
			continue
		}
		origPtr := rec.Notification
		res, seen := cache[origPtr]
		if !seen {
			cp := *origPtr
			err := DecryptNotificationInPlace(c, &cp)
			res = notifDecryptResult{notif: cp, err: err}
			cache[origPtr] = res
		}
		if res.err != nil {
			rec.DecryptError = res.err.Error()
			rec.Notification = nil
			continue
		}
		notifCopy := res.notif
		rec.Notification = &notifCopy
	}
}

func (r *notificationRepository) FindPendingRecipients(ctx context.Context, limit int) ([]models.NotificationRecipient, error) {
	var pending []models.NotificationRecipient
	now := time.Now().UTC()
	query := r.db.WithContext(ctx).
		Joins("LEFT JOIN notifications ON notifications.id = notification_recipients.notification_id").
		Preload("Notification").
		Where("(notification_recipients.email_status = ? OR notification_recipients.push_status = ?) AND (notification_recipients.next_attempt_at IS NULL OR notification_recipients.next_attempt_at <= ?)",
			models.DeliveryStatusPending, models.DeliveryStatusPending, now).
		Order("COALESCE(notifications.is_critical, false) DESC, notification_recipients.created_at ASC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	err := query.Find(&pending).Error
	if err != nil {
		return nil, err
	}
	DecryptPendingRecipients(r.cipher, pending)
	return pending, nil
}

func (r *notificationRepository) UpdateRecipientRetry(ctx context.Context, recipientID string, attempts int, nextAttemptAt time.Time, lastError string) error {
	storedErr := lastError
	if r.cipher != nil && lastError != "" {
		enc, err := r.cipher.Encrypt(lastError, recipientErrorAAD(recipientID))
		if err != nil {
			return err
		}
		storedErr = enc
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&models.NotificationRecipient{}).
			Where(queryRecipientByID, recipientID).
			Updates(map[string]interface{}{
				"attempts":        attempts,
				"next_attempt_at": nextAttemptAt,
				"error_message":   storedErr,
			}).Error
	})
}

func (r *notificationRepository) UpdateRecipientDead(ctx context.Context, recipientID string, lastError string) error {
	storedErr := lastError
	if r.cipher != nil && lastError != "" {
		enc, err := r.cipher.Encrypt(lastError, recipientErrorAAD(recipientID))
		if err != nil {
			return err
		}
		storedErr = enc
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&models.NotificationRecipient{}).
			Where(queryRecipientByID, recipientID).
			Updates(map[string]interface{}{
				"email_status":  models.DeliveryStatusDead,
				"push_status":   models.DeliveryStatusDead,
				"error_message": storedErr,
			}).Error
	})
}

func (r *notificationRepository) CreateNotificationAndRecipients(ctx context.Context, notification *models.Notification, recipients []models.NotificationRecipient) error {
	if notification == nil {
		return errors.New("notification cannot be nil")
	}
	encNotif, err := EncryptNotificationCopy(r.cipher, notification)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		toInsert := make([]models.NotificationRecipient, 0, len(recipients))
		for _, rec := range recipients {
			if rec.DedupeKey != "" {
				var exists int64
				if err := tx.Model(&models.NotificationRecipient{}).
					Where("user_id = ? AND dedupe_key = ?", rec.UserID, rec.DedupeKey).
					Count(&exists).Error; err != nil {
					return fmt.Errorf("failed to check dedupe key: %w", err)
				}
				if exists > 0 {
					continue
				}
			}
			toInsert = append(toInsert, rec)
		}
		if len(recipients) > 0 && len(toInsert) == 0 {
			return nil
		}
		if err := tx.Create(encNotif).Error; err != nil {
			return fmt.Errorf("failed to create notification: %w", err)
		}
		if len(toInsert) > 0 {
			encRecs, encErr := encryptRecipientsCopy(r.cipher, toInsert)
			if encErr != nil {
				return encErr
			}
			if err := tx.Create(&encRecs).Error; err != nil {
				return fmt.Errorf("failed to create recipients: %w", err)
			}
		}
		return nil
	})
}

func (r *notificationRepository) UpdateDeliveryStatus(
	ctx context.Context,
	recipientID string,
	emailStatus, pushStatus models.DeliveryStatus,
	emailMsgID, pushMsgID, errorMsg *string,
) error {
	storedErrMsg := errorMsg
	if r.cipher != nil && errorMsg != nil && *errorMsg != "" {
		enc, err := r.cipher.Encrypt(*errorMsg, recipientErrorAAD(recipientID))
		if err != nil {
			return err
		}
		storedErrMsg = &enc
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		updates := map[string]interface{}{
			"email_status": emailStatus,
			"push_status":  pushStatus,
		}
		if emailMsgID != nil {
			updates["email_message_id"] = emailMsgID
		}
		if pushMsgID != nil {
			updates["push_message_id"] = pushMsgID
		}
		if storedErrMsg != nil {
			updates["error_message"] = storedErrMsg
		}
		return tx.Model(&models.NotificationRecipient{}).
			Where(queryRecipientByID, recipientID).
			Updates(updates).Error
	})
}

func (r *notificationRepository) GetPreference(ctx context.Context, userID string, category models.NotificationCategory) (*models.NotificationPreference, error) {
	var pref models.NotificationPreference
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND category = ?", userID, category).
		First(&pref).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &pref, nil
}

func (r *notificationRepository) GetPreferencesByUserID(ctx context.Context, userID string) ([]models.NotificationPreference, error) {
	var list []models.NotificationPreference
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("category ASC").
		Find(&list).Error
	return list, err
}

func (r *notificationRepository) GetPreferencesByUserIDsAndCategory(ctx context.Context, userIDs []string, category models.NotificationCategory) (map[string]*models.NotificationPreference, error) {
	result := make(map[string]*models.NotificationPreference, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	var list []models.NotificationPreference
	err := r.db.WithContext(ctx).
		Where("user_id IN ? AND category = ?", userIDs, category).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	for i := range list {
		result[list[i].UserID] = &list[i]
	}
	return result, nil
}

func (r *notificationRepository) UpsertPreference(ctx context.Context, pref *models.NotificationPreference) error {
	if pref == nil {
		return errors.New("preference cannot be nil")
	}
	if pref.ID == "" {
		pref.ID = generatePrefID()
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			if rec := recover(); rec != nil {
				tx.Rollback()
			}
		}()
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "category"}},
			DoUpdates: clause.AssignmentColumns([]string{"email_enabled", "push_enabled", "in_app_enabled", "updated_at"}),
		}).Create(pref).Error
	})
}

// Memory fallback implementation for isolated local testing without a database
type memoryNotificationRepository struct {
	mu            sync.RWMutex
	notifications map[string]*models.Notification
	recipients    []models.NotificationRecipient
	preferences   map[string]*models.NotificationPreference
}

// NewMemoryNotificationRepository returns an in-memory repository for development fallback and unit tests.
func NewMemoryNotificationRepository() NotificationRepository {
	return &memoryNotificationRepository{
		notifications: make(map[string]*models.Notification),
		preferences:   make(map[string]*models.NotificationPreference),
	}
}

func (m *memoryNotificationRepository) FindByUserID(_ context.Context, userID string) ([]*models.Notification, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*models.Notification
	for _, rec := range m.recipients {
		if rec.UserID == userID {
			if n, ok := m.notifications[rec.NotificationID]; ok {
				cp := *n
				cp.ID = rec.NotificationID
				cp.UserID = rec.UserID
				cp.Message = n.Message
				cp.Read = rec.IsRead
				result = append(result, &cp)
			}
		}
	}
	if len(result) == 0 {
		result = append(result, &models.Notification{
			ID:        "ntf-1",
			UserID:    userID,
			Message:   "Bienvenido a la PWA Buen Vivir",
			Read:      false,
			CreatedAt: time.Now(),
		})
	}
	return result, nil
}

func (m *memoryNotificationRepository) CreateNotification(_ context.Context, n *models.Notification) error {
	if n == nil {
		return errors.New("notification cannot be nil")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notifications[n.ID] = n
	return nil
}

func (m *memoryNotificationRepository) CreateRecipients(_ context.Context, recs []models.NotificationRecipient) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recipients = append(m.recipients, recs...)
	return nil
}

func (m *memoryNotificationRepository) FindRecipientsByUserID(_ context.Context, userID string, limit, offset int) ([]models.NotificationRecipient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var list []models.NotificationRecipient
	for _, rec := range m.recipients {
		if rec.UserID == userID {
			notif := m.notifications[rec.NotificationID]
			if notif != nil && !notif.SendInApp {
				continue
			}
			recCopy := rec
			recCopy.Notification = notif
			list = append(list, recCopy)
		}
	}
	if offset > len(list) {
		return nil, nil
	}
	list = list[offset:]
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (m *memoryNotificationRepository) FindRecipientByID(_ context.Context, recipientID, userID string) (*models.NotificationRecipient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, rec := range m.recipients {
		if rec.RecipientID == recipientID && rec.UserID == userID {
			recCopy := rec
			recCopy.Notification = m.notifications[rec.NotificationID]
			return &recCopy, nil
		}
	}
	return nil, errors.New("notification not found")
}

func (m *memoryNotificationRepository) CountUnreadByUserID(_ context.Context, userID string) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var count int64
	for _, rec := range m.recipients {
		if rec.UserID == userID && !rec.IsRead {
			notif := m.notifications[rec.NotificationID]
			if notif != nil && !notif.SendInApp {
				continue
			}
			count++
		}
	}
	return count, nil
}

func (m *memoryNotificationRepository) MarkRecipientAsRead(_ context.Context, recipientID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recipients {
		if m.recipients[i].RecipientID == recipientID && m.recipients[i].UserID == userID {
			m.recipients[i].IsRead = true
			now := time.Now()
			m.recipients[i].ReadAt = &now
			return nil
		}
	}
	return errors.New("recipient record not found")
}

func (m *memoryNotificationRepository) MarkAllRecipientsAsRead(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for i := range m.recipients {
		if m.recipients[i].UserID == userID && !m.recipients[i].IsRead {
			m.recipients[i].IsRead = true
			m.recipients[i].ReadAt = &now
		}
	}
	return nil
}

func (m *memoryNotificationRepository) HardDeleteRecipient(_ context.Context, recipientID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recipients {
		if m.recipients[i].RecipientID == recipientID && m.recipients[i].UserID == userID {
			m.recipients = append(m.recipients[:i], m.recipients[i+1:]...)
			return nil
		}
	}
	return errors.New("recipient record not found")
}

func (m *memoryNotificationRepository) FindPendingRecipients(_ context.Context, limit int) ([]models.NotificationRecipient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now().UTC()
	var critical, normal []models.NotificationRecipient
	for _, rec := range m.recipients {
		if (rec.EmailStatus == models.DeliveryStatusPending || rec.PushStatus == models.DeliveryStatusPending) &&
			(rec.NextAttemptAt == nil || rec.NextAttemptAt.Before(now) || rec.NextAttemptAt.Equal(now)) {
			recCopy := rec
			if n := m.notifications[rec.NotificationID]; n != nil {
				nCopy := *n
				recCopy.Notification = &nCopy
			}
			if recCopy.Notification != nil && recCopy.Notification.IsCritical {
				critical = append(critical, recCopy)
			} else {
				normal = append(normal, recCopy)
			}
		}
	}
	pending := append(critical, normal...)
	if limit > 0 && len(pending) > limit {
		pending = pending[:limit]
	}
	return pending, nil
}

func (m *memoryNotificationRepository) UpdateRecipientRetry(_ context.Context, recipientID string, attempts int, nextAttemptAt time.Time, lastError string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recipients {
		if m.recipients[i].RecipientID == recipientID {
			m.recipients[i].Attempts = attempts
			m.recipients[i].NextAttemptAt = &nextAttemptAt
			m.recipients[i].ErrorMessage = &lastError
			return nil
		}
	}
	return errors.New("recipient not found")
}

func (m *memoryNotificationRepository) UpdateRecipientDead(_ context.Context, recipientID string, lastError string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recipients {
		if m.recipients[i].RecipientID == recipientID {
			m.recipients[i].EmailStatus = models.DeliveryStatusDead
			m.recipients[i].PushStatus = models.DeliveryStatusDead
			m.recipients[i].ErrorMessage = &lastError
			return nil
		}
	}
	return errors.New("recipient not found")
}

func (m *memoryNotificationRepository) hasRecipientDedupeKey(userID, dedupeKey string) bool {
	if dedupeKey == "" {
		return false
	}
	for _, existing := range m.recipients {
		if existing.UserID == userID && existing.DedupeKey == dedupeKey {
			return true
		}
	}
	return false
}

func (m *memoryNotificationRepository) CreateNotificationAndRecipients(ctx context.Context, notification *models.Notification, recipients []models.NotificationRecipient) error {
	if notification == nil {
		return errors.New("notification cannot be nil")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	toInsert := make([]models.NotificationRecipient, 0, len(recipients))
	for _, rec := range recipients {
		if m.hasRecipientDedupeKey(rec.UserID, rec.DedupeKey) {
			continue
		}
		toInsert = append(toInsert, rec)
	}
	// Mismo criterio que la versión de Postgres: sin destinatarios nuevos
	// no se guarda la notificación.
	if len(recipients) > 0 && len(toInsert) == 0 {
		return nil
	}
	m.notifications[notification.ID] = notification
	m.recipients = append(m.recipients, toInsert...)
	return nil
}

func (m *memoryNotificationRepository) UpdateDeliveryStatus(
	_ context.Context,
	recipientID string,
	emailStatus, pushStatus models.DeliveryStatus,
	emailMsgID, pushMsgID, errorMsg *string,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recipients {
		if m.recipients[i].RecipientID == recipientID {
			m.recipients[i].EmailStatus = emailStatus
			m.recipients[i].PushStatus = pushStatus
			m.recipients[i].EmailMessageID = emailMsgID
			m.recipients[i].PushMessageID = pushMsgID
			m.recipients[i].ErrorMessage = errorMsg
			return nil
		}
	}
	return errors.New("recipient record not found")
}

func (m *memoryNotificationRepository) GetPreference(_ context.Context, userID string, category models.NotificationCategory) (*models.NotificationPreference, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	key := userID + ":" + string(category)
	if p, ok := m.preferences[key]; ok {
		return p, nil
	}
	return nil, nil
}

func (m *memoryNotificationRepository) GetPreferencesByUserID(_ context.Context, userID string) ([]models.NotificationPreference, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var list []models.NotificationPreference
	for _, p := range m.preferences {
		if p.UserID == userID {
			list = append(list, *p)
		}
	}
	return list, nil
}

func (m *memoryNotificationRepository) GetPreferencesByUserIDsAndCategory(_ context.Context, userIDs []string, category models.NotificationCategory) (map[string]*models.NotificationPreference, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make(map[string]*models.NotificationPreference, len(userIDs))
	for _, uid := range userIDs {
		key := uid + ":" + string(category)
		if p, ok := m.preferences[key]; ok {
			result[uid] = p
		}
	}
	return result, nil
}

func (m *memoryNotificationRepository) UpsertPreference(_ context.Context, pref *models.NotificationPreference) error {
	if pref == nil {
		return errors.New("preference cannot be nil")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if pref.ID == "" {
		pref.ID = generatePrefID()
	}
	key := pref.UserID + ":" + string(pref.Category)
	m.preferences[key] = pref
	return nil
}

func generatePrefID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("prf-%s", hex.EncodeToString(b))
}

package delivery_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"buenvivir/notifications/internal/clients"
	"buenvivir/notifications/internal/delivery"
	"buenvivir/notifications/internal/events"
	"buenvivir/notifications/internal/models"
	"buenvivir/notifications/internal/repositories"
	"buenvivir/notifications/internal/services"
	"buenvivir/notifications/internal/templates"
)

type mockEmailService struct {
	sendErr error
	sentMsgs []services.EmailMessage
}

func (m *mockEmailService) SendEmail(_ context.Context, msg services.EmailMessage) (string, error) {
	if m.sendErr != nil {
		return "", m.sendErr
	}
	m.sentMsgs = append(m.sentMsgs, msg)
	return "msg-id-123", nil
}

type mockPushService struct {
	sendErr   error
	sentCount int
}

func (m *mockPushService) SendMulticast(_ context.Context, tokens []string, _, _ string, _ map[string]string) (*services.MulticastResult, error) {
	if m.sendErr != nil {
		return nil, m.sendErr
	}
	m.sentCount += len(tokens)
	return &services.MulticastResult{SuccessCount: len(tokens)}, nil
}

type mockAuthClient struct {
	tokens            []string
	getUserContactErr error
}

func (m *mockAuthClient) GetUserDeviceTokens(_ context.Context, _ string) ([]string, error) {
	return m.tokens, nil
}
func (m *mockAuthClient) RevokeDeviceTokens(_ context.Context, _ string, _ []string) error {
	return nil
}
func (m *mockAuthClient) GetCampaignRecipients(_ context.Context) ([]clients.RecipientContact, error) {
	return nil, nil
}
func (m *mockAuthClient) IsUserEmailVerified(_ context.Context, _ string) (bool, error) {
	return true, nil
}
func (m *mockAuthClient) GetUserContact(_ context.Context, userID string) (*clients.RecipientContact, error) {
	if m.getUserContactErr != nil {
		return nil, m.getUserContactErr
	}
	return &clients.RecipientContact{
		UserID:          userID,
		Email:           "user@example.com",
		FirstName:       "Juan",
		LastName:        "Perez",
		IsEmailVerified: true,
	}, nil
}
func (m *mockAuthClient) GetActiveUserIDsByRoles(_ context.Context, _ []string) ([]string, error) {
	return nil, nil
}
func (m *mockAuthClient) GetParticipantUserID(_ context.Context, _ string) (string, error) {
	return "usr-resolved", nil
}
func (m *mockAuthClient) IssueActionLink(_ context.Context, _, _, _ string) (string, error) {
	return "https://example.com/action", nil
}
func (m *mockAuthClient) Close() error { return nil }

func TestDeliveryWorker_Flush_Success(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{}
	pushSvc := &mockPushService{}
	authCl := &mockAuthClient{tokens: []string{"fcm-tok-1"}}

	notif := &models.Notification{
		ID:        "ntf-1",
		Category:  models.CategoryEducation,
		Title:     "Test Title",
		Message:   "Test Message",
		SendEmail: true,
		SendPush:  true,
	}
	_ = repo.CreateNotification(context.Background(), notif)

	rec := models.NotificationRecipient{
		RecipientID:    "rcp-1",
		NotificationID: notif.ID,
		UserID:         "usr-1",
		EmailStatus:    models.DeliveryStatusPending,
		PushStatus:     models.DeliveryStatusPending,
	}
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{rec})

	worker := delivery.NewWorker(repo, emailSvc, pushSvc, authCl, nil, nil)

	// Act
	count, err := worker.Flush(context.Background())

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 processed recipient, got %d", count)
	}

	saved, err := repo.FindRecipientByID(context.Background(), "rcp-1", "usr-1")
	if err != nil {
		t.Fatalf("failed to find recipient: %v", err)
	}
	if saved.EmailStatus != models.DeliveryStatusSent || saved.PushStatus != models.DeliveryStatusSent {
		t.Errorf("expected both channels sent, got email=%s push=%s", saved.EmailStatus, saved.PushStatus)
	}
}

func TestDeliveryWorker_Flush_RetryOnTransientFailure(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{sendErr: errors.New("smtp connection failed")}
	authCl := &mockAuthClient{}

	notif := &models.Notification{
		ID:        "ntf-2",
		Category:  models.CategoryEducation,
		Title:     "Alert",
		Message:   "Message",
		SendEmail: true,
	}
	_ = repo.CreateNotification(context.Background(), notif)

	rec := models.NotificationRecipient{
		RecipientID:    "rcp-2",
		NotificationID: notif.ID,
		UserID:         "usr-2",
		EmailStatus:    models.DeliveryStatusPending,
		Attempts:       0,
	}
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{rec})

	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, nil, nil)
	worker.Now = func() time.Time { return time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC) }

	// Act
	_, err := worker.Flush(context.Background())

	// Assert
	if err != nil {
		t.Fatalf("unexpected flush error: %v", err)
	}

	saved, _ := repo.FindRecipientByID(context.Background(), "rcp-2", "usr-2")
	if saved.Attempts != 1 {
		t.Errorf("expected attempts = 1, got %d", saved.Attempts)
	}
	if saved.NextAttemptAt == nil || !saved.NextAttemptAt.After(worker.Now()) {
		t.Errorf("expected NextAttemptAt to be set in the future, got %v", saved.NextAttemptAt)
	}
}

func TestDeliveryWorker_Flush_DeadStatusAfterMaxAttempts(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{sendErr: errors.New("fatal provider rejected")}
	authCl := &mockAuthClient{}

	notif := &models.Notification{
		ID:        "ntf-3",
		Category:  models.CategoryEducation,
		Title:     "Alert",
		Message:   "Message",
		SendEmail: true,
	}
	_ = repo.CreateNotification(context.Background(), notif)

	rec := models.NotificationRecipient{
		RecipientID:    "rcp-3",
		NotificationID: notif.ID,
		UserID:         "usr-3",
		EmailStatus:    models.DeliveryStatusPending,
		Attempts:       4, // Next attempt is 5, which reaches defaultMaxAttempts (5)
	}
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{rec})

	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, nil, nil)

	// Act
	_, err := worker.Flush(context.Background())

	// Assert
	if err != nil {
		t.Fatalf("unexpected flush error: %v", err)
	}

	saved, _ := repo.FindRecipientByID(context.Background(), "rcp-3", "usr-3")
	if saved.EmailStatus != models.DeliveryStatusDead {
		t.Errorf("expected EmailStatus dead, got %s", saved.EmailStatus)
	}
}

func TestDeliveryWorker_FlushHandler(t *testing.T) {
	repo := repositories.NewMemoryNotificationRepository()
	worker := delivery.NewWorker(repo, nil, nil, nil, nil, nil)

	verifier := events.NoVerifier{}
	handler := worker.FlushHandler(verifier)

	req := httptest.NewRequest("POST", "/internal/delivery/flush", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK, got %d", rec.Code)
	}
}

func TestDeliveryWorker_Flush_IssueActionLinkOnDemand(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{}
	authCl := &mockAuthClient{}

	notif := &models.Notification{
		ID:        "ntf-sec-1",
		Category:  models.CategorySecurity,
		Title:     "Verifica tu correo",
		Message:   "Por favor verifica tu correo",
		SendEmail: true,
		Data:      `{"request_id":"req-999","tipo":"verificacion","template_id":"email_verification"}`,
	}
	_ = repo.CreateNotification(context.Background(), notif)

	rec := models.NotificationRecipient{
		RecipientID:    "rcp-sec-1",
		NotificationID: notif.ID,
		UserID:         "usr-sec-1",
		EmailStatus:    models.DeliveryStatusPending,
	}
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{rec})

	tmplEngine, err := templates.NewTemplateEngine()
	if err != nil {
		t.Fatalf("failed to create template engine: %v", err)
	}
	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, tmplEngine, nil)

	// Act
	n, err := worker.Flush(context.Background())

	// Assert
	if err != nil || n != 1 {
		t.Fatalf("expected flush 1 recipient, got %d, err: %v", n, err)
	}
	if len(emailSvc.sentMsgs) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(emailSvc.sentMsgs))
	}
	if !strings.Contains(emailSvc.sentMsgs[0].Html, "https://example.com/action") {
		t.Errorf("expected html to contain action url, got: %s", emailSvc.sentMsgs[0].Html)
	}
}

func TestDeliveryWorker_InlineFlushEnabled(t *testing.T) {
	t.Run("disabled by default locally", func(t *testing.T) {
		// Arrange
		t.Setenv("K_SERVICE", "")
		t.Setenv("DELIVERY_INLINE_FLUSH", "")

		// Act & Assert
		if delivery.InlineFlushEnabled() {
			t.Fatal("expected inline flush disabled by default")
		}
	})

	t.Run("enabled automatically on Cloud Run", func(t *testing.T) {
		// Arrange
		t.Setenv("K_SERVICE", "notifications-testing")
		t.Setenv("DELIVERY_INLINE_FLUSH", "")

		// Act & Assert
		if !delivery.InlineFlushEnabled() {
			t.Fatal("expected inline flush enabled when K_SERVICE is set")
		}
	})

	t.Run("explicit false overrides K_SERVICE", func(t *testing.T) {
		// Arrange
		t.Setenv("K_SERVICE", "notifications-testing")
		t.Setenv("DELIVERY_INLINE_FLUSH", "false")

		// Act & Assert
		if delivery.InlineFlushEnabled() {
			t.Fatal("expected explicit false to disable inline flush")
		}
	})

	t.Run("explicit true enables locally", func(t *testing.T) {
		// Arrange
		t.Setenv("K_SERVICE", "")
		t.Setenv("DELIVERY_INLINE_FLUSH", "true")

		// Act & Assert
		if !delivery.InlineFlushEnabled() {
			t.Fatal("expected explicit true to enable inline flush")
		}
	})
}

func TestDeliveryWorker_NotifyInlineAndShutdown(t *testing.T) {
	// Arrange
	t.Setenv("K_SERVICE", "notifications-testing")
	t.Setenv("DELIVERY_INLINE_FLUSH", "")

	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{}
	authCl := &mockAuthClient{}

	notif := &models.Notification{
		ID:        "ntf-inline-1",
		Category:  models.CategoryEducation,
		Title:     "Inline Title",
		Message:   "Inline Message",
		SendEmail: true,
	}
	_ = repo.CreateNotification(context.Background(), notif)
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{{
		RecipientID:    "rcp-inline-1",
		NotificationID: notif.ID,
		UserID:         "usr-inline-1",
		EmailStatus:    models.DeliveryStatusPending,
	}})

	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, nil, nil)

	// Act
	worker.NotifyInline(context.Background())
	worker.Shutdown(context.Background())

	// Assert
	saved, err := repo.FindRecipientByID(context.Background(), "rcp-inline-1", "usr-inline-1")
	if err != nil {
		t.Fatalf("failed to find recipient: %v", err)
	}
	if saved.EmailStatus != models.DeliveryStatusSent {
		t.Fatalf("expected email sent inline, got %s", saved.EmailStatus)
	}

	var nilWorker *delivery.Worker
	nilWorker.Notify()
	nilWorker.NotifyInline(context.Background())
	nilWorker.Shutdown(context.Background())
}

func TestDeliveryWorker_Flush_RetriesOnGetUserContactError(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{}
	authCl := &mockAuthClient{getUserContactErr: errors.New("auth-service responded HTTP 401")}

	notif := &models.Notification{
		ID:         "ntf-contact-err",
		Category:   models.CategorySecurity,
		Title:      "Verifica tu correo",
		Message:    "Código de seguridad",
		SendEmail:  true,
		IsCritical: true,
	}
	_ = repo.CreateNotification(context.Background(), notif)
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{{
		RecipientID:    "rcp-contact-err",
		NotificationID: notif.ID,
		UserID:         "usr-contact-err",
		EmailStatus:    models.DeliveryStatusPending,
		Attempts:       0,
	}})

	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, nil, nil)
	worker.Now = func() time.Time { return time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC) }

	// Act
	_, err := worker.Flush(context.Background())

	// Assert
	if err != nil {
		t.Fatalf("unexpected flush error: %v", err)
	}
	saved, err := repo.FindRecipientByID(context.Background(), "rcp-contact-err", "usr-contact-err")
	if err != nil {
		t.Fatalf("failed to find recipient: %v", err)
	}
	if saved.EmailStatus == models.DeliveryStatusSkipped {
		t.Fatalf("expected failed/retryable status instead of skipped when GetUserContact fails")
	}
	if saved.Attempts != 1 || saved.NextAttemptAt == nil {
		t.Errorf("expected retry scheduled (attempts=1, NextAttemptAt set), got attempts=%d next=%v", saved.Attempts, saved.NextAttemptAt)
	}
}

func TestDeliveryWorker_PartialFailure_KeepsFailedEmailPendingForRetry(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{sendErr: errors.New("429 rate limit exceeded")}
	pushSvc := &mockPushService{}
	authCl := &mockAuthClient{tokens: []string{"tok-1"}}

	notif := &models.Notification{
		ID:        "ntf-camp-partial",
		Category:  models.CategoryCampaigns,
		Title:     "Nueva campaña comunitaria",
		Message:   "Se ha registrado una nueva campaña comunitaria.",
		SendEmail: true,
		SendPush:  true,
	}
	_ = repo.CreateNotification(context.Background(), notif)
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{{
		RecipientID:    "rcp-camp-1",
		NotificationID: notif.ID,
		UserID:         "usr-camp-1",
		EmailStatus:    models.DeliveryStatusPending,
		PushStatus:     models.DeliveryStatusPending,
	}})

	worker := delivery.NewWorker(repo, emailSvc, pushSvc, authCl, nil, nil)
	worker.EmailInterval = 0
	worker.Now = func() time.Time { return time.Now().UTC().Add(-time.Hour) }

	// Act 1: email fails (429), push succeeds
	if _, err := worker.Flush(context.Background()); err != nil {
		t.Fatalf("unexpected flush 1 error: %v", err)
	}
	afterFirst, _ := repo.FindRecipientByID(context.Background(), "rcp-camp-1", "usr-camp-1")
	if afterFirst.PushStatus != models.DeliveryStatusSent {
		t.Fatalf("expected push sent after first flush, got %s", afterFirst.PushStatus)
	}
	if afterFirst.EmailStatus != models.DeliveryStatusPending {
		t.Fatalf("expected failed email to stay pending for retry, got %s", afterFirst.EmailStatus)
	}

	// Act 2: Resend recovers, next flush retries ONLY email
	emailSvc.sendErr = nil
	if _, err := worker.Flush(context.Background()); err != nil {
		t.Fatalf("unexpected flush 2 error: %v", err)
	}

	// Assert
	afterSecond, _ := repo.FindRecipientByID(context.Background(), "rcp-camp-1", "usr-camp-1")
	if afterSecond.EmailStatus != models.DeliveryStatusSent {
		t.Errorf("expected email sent on retry, got %s", afterSecond.EmailStatus)
	}
	if len(emailSvc.sentMsgs) != 1 {
		t.Errorf("expected 1 email sent on retry, got %d", len(emailSvc.sentMsgs))
	}
	if pushSvc.sentCount != 1 {
		t.Errorf("expected push not to be duplicated on retry (count=1), got %d", pushSvc.sentCount)
	}
}

func TestDeliveryWorker_Flush_IsolatesDecryptErrorAndDeliversPasswordRecovery(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{}
	authCl := &mockAuthClient{}

	recoveryNotif := &models.Notification{
		ID:         "ntf-recovery-1",
		Category:   models.CategorySecurity,
		Title:      "Recuperación de contraseña - Buen Vivir",
		Message:    "Recibimos una solicitud para restablecer tu contraseña.",
		SendEmail:  true,
		IsCritical: true,
		Data:       `{"request_id":"pr-abc123","tipo":"recuperacion_password","template_id":"password_recovery"}`,
	}
	_ = repo.CreateNotification(context.Background(), recoveryNotif)
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{
		{
			RecipientID:    "rcp-poison-1",
			NotificationID: "ntf-missing",
			UserID:         "usr-old",
			EmailStatus:    models.DeliveryStatusPending,
			DecryptError:   "invalid ciphertext",
		},
		{
			RecipientID:    "rcp-recovery-1",
			NotificationID: recoveryNotif.ID,
			UserID:         "usr-recovery",
			EmailStatus:    models.DeliveryStatusPending,
		},
	})

	tmplEngine, err := templates.NewTemplateEngine()
	if err != nil {
		t.Fatalf("failed to create template engine: %v", err)
	}
	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, tmplEngine, nil)
	worker.EmailInterval = 0

	// Act
	processed, err := worker.Flush(context.Background())

	// Assert
	if err != nil {
		t.Fatalf("unexpected flush error: %v", err)
	}
	if processed != 2 {
		t.Fatalf("expected 2 processed recipients, got %d", processed)
	}
	poison, err := repo.FindRecipientByID(context.Background(), "rcp-poison-1", "usr-old")
	if err != nil {
		t.Fatalf("failed to find poison recipient: %v", err)
	}
	if poison.EmailStatus != models.DeliveryStatusDead {
		t.Errorf("expected poison recipient dead, got %s", poison.EmailStatus)
	}
	recovery, err := repo.FindRecipientByID(context.Background(), "rcp-recovery-1", "usr-recovery")
	if err != nil {
		t.Fatalf("failed to find recovery recipient: %v", err)
	}
	if recovery.EmailStatus != models.DeliveryStatusSent {
		t.Errorf("expected recovery recipient sent, got %s", recovery.EmailStatus)
	}
	if len(emailSvc.sentMsgs) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(emailSvc.sentMsgs))
	}
	if !strings.Contains(emailSvc.sentMsgs[0].Html, "https://example.com/action") ||
		!strings.Contains(emailSvc.sentMsgs[0].Html, "Solicitud de restablecimiento de contraseña") {
		t.Errorf("expected rendered password recovery email with action link, got: %s", emailSvc.sentMsgs[0].Html)
	}
}

func TestDeliveryWorker_Flush_RendersSpanishCategoryInCampaignEmail(t *testing.T) {
	// Arrange
	repo := repositories.NewMemoryNotificationRepository()
	emailSvc := &mockEmailService{}
	authCl := &mockAuthClient{}

	notif := &models.Notification{
		ID:            "ntf-camp-es",
		SourceService: "campaigns",
		Category:      models.CategoryCampaigns,
		Title:         "Nueva campaña comunitaria",
		Message:       "Se ha registrado una nueva campaña comunitaria.",
		SendEmail:     true,
	}
	_ = repo.CreateNotification(context.Background(), notif)
	_ = repo.CreateRecipients(context.Background(), []models.NotificationRecipient{{
		RecipientID:    "rcp-camp-es",
		NotificationID: notif.ID,
		UserID:         "usr-camp-es",
		EmailStatus:    models.DeliveryStatusPending,
	}})

	tmplEngine, err := templates.NewTemplateEngine()
	if err != nil {
		t.Fatalf("failed to create template engine: %v", err)
	}
	worker := delivery.NewWorker(repo, emailSvc, nil, authCl, tmplEngine, nil)
	worker.EmailInterval = 0

	// Act
	processed, err := worker.Flush(context.Background())

	// Assert
	if err != nil || processed != 1 {
		t.Fatalf("expected 1 processed recipient, got %d, err=%v", processed, err)
	}
	if len(emailSvc.sentMsgs) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(emailSvc.sentMsgs))
	}
	if !strings.Contains(emailSvc.sentMsgs[0].Html, "Campañas") {
		t.Errorf("expected rendered email to contain Spanish category 'Campañas'")
	}
	if strings.Contains(emailSvc.sentMsgs[0].Html, "&#9888; campaigns") {
		t.Errorf("expected rendered email not to contain raw category 'campaigns'")
	}
}

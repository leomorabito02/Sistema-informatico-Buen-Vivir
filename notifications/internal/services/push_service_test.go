package services

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"testing"

	"firebase.google.com/go/v4/messaging"
)

type mockFCMClient struct {
	batchResp *messaging.BatchResponse
	err       error
	lastMsg   *messaging.MulticastMessage
}

func (m *mockFCMClient) SendEachForMulticast(ctx context.Context, message *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
	m.lastMsg = message
	if m.err != nil {
		return nil, m.err
	}
	return m.batchResp, nil
}

func TestSendMulticast_EmptyTokens(t *testing.T) {
	// Arrange
	mockClient := &mockFCMClient{}
	svc, err := NewPushServiceWithClient(mockClient)
	if err != nil {
		t.Fatalf("unexpected init error: %v", err)
	}

	// Act
	res, err := svc.SendMulticast(context.Background(), []string{}, "Title", "Body", nil)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SuccessCount != 0 || len(res.InvalidTokens) != 0 {
		t.Errorf("expected empty result, got %+v", res)
	}
}

func TestSendMulticast_SuccessAndInvalidTokens(t *testing.T) {
	// Arrange
	unregisteredErr := errors.New("registration-token-not-registered: token is no longer valid")
	otherErr := errors.New("internal server error")

	mockClient := &mockFCMClient{
		batchResp: &messaging.BatchResponse{
			SuccessCount: 1,
			FailureCount: 2,
			Responses: []*messaging.SendResponse{
				{
					Success:   true,
					MessageID: "projects/test/messages/msg-1",
				},
				{
					Success: false,
					Error:   unregisteredErr,
				},
				{
					Success: false,
					Error:   otherErr,
				},
			},
		},
	}

	svc, err := NewPushServiceWithClient(mockClient)
	if err != nil {
		t.Fatalf("unexpected init error: %v", err)
	}

	tokens := []string{"token-valid", "token-unregistered", "token-other-err"}

	// Act
	res, err := svc.SendMulticast(context.Background(), tokens, "Title", "Body", map[string]string{"key": "value"})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SuccessCount != 1 {
		t.Errorf("expected 1 success, got %d", res.SuccessCount)
	}
	if res.FailureCount != 2 {
		t.Errorf("expected 2 failures, got %d", res.FailureCount)
	}
	if len(res.InvalidTokens) != 1 || res.InvalidTokens[0] != "token-unregistered" {
		t.Errorf("expected ['token-unregistered'], got %v", res.InvalidTokens)
	}
}

func TestSendMulticast_ClientError(t *testing.T) {
	// Arrange
	expectedErr := errors.New("network failure")
	mockClient := &mockFCMClient{err: expectedErr}
	svc, err := NewPushServiceWithClient(mockClient)
	if err != nil {
		t.Fatalf("unexpected init error: %v", err)
	}

	// Act
	res, err := svc.SendMulticast(context.Background(), []string{"token-1"}, "Title", "Body", nil)

	// Assert
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if res != nil {
		t.Errorf("expected nil result on error, got %+v", res)
	}
}

func TestResolveFirebaseClientOptions_Base64OverridesAndUnsetsLegacyPath(t *testing.T) {
	// Arrange
	rawJSON := `{"type":"service_account","project_id":"ceibuenvivir"}`
	encoded := base64.StdEncoding.EncodeToString([]byte(rawJSON))
	t.Setenv("FIREBASE_CREDENTIALS_BASE64", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64", encoded)
	t.Setenv("FIREBASE_CREDENTIALS_JSON", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "./stale-creds.json")

	// Act
	opts, err := resolveFirebaseClientOptions()

	// Assert
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(opts) != 1 {
		t.Fatalf("expected 1 option, got %d", len(opts))
	}
	if got := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); got != "" {
		t.Fatalf("expected GOOGLE_APPLICATION_CREDENTIALS to be unset, got %q", got)
	}
}

func TestResolveFirebaseClientOptions_InvalidBase64(t *testing.T) {
	// Arrange
	t.Setenv("FIREBASE_CREDENTIALS_BASE64", "not-valid-base64!!!")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64", "")

	// Act
	_, err := resolveFirebaseClientOptions()

	// Assert
	if err == nil {
		t.Fatal("expected error for invalid base64")
	}
}

func TestSendMulticast_WebpushMetadataAndSafeLink(t *testing.T) {
	// Arrange
	mockClient := &mockFCMClient{
		batchResp: &messaging.BatchResponse{
			SuccessCount: 1,
			Responses:    []*messaging.SendResponse{{Success: true, MessageID: "m1"}},
		},
	}
	svc, err := NewPushServiceWithClient(mockClient)
	if err != nil {
		t.Fatalf("unexpected init error: %v", err)
	}

	// Act
	_, err = svc.SendMulticast(context.Background(), []string{"tok-1"}, "Título", "Cuerpo", map[string]string{
		"notification_id": "ntf-77",
		"action_url":      "/dashboard/cursos/1",
	})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mockClient.lastMsg == nil || mockClient.lastMsg.Webpush == nil || mockClient.lastMsg.Webpush.Notification == nil {
		t.Fatal("expected Webpush notification payload")
	}
	if got := mockClient.lastMsg.Webpush.Notification.Icon; got != "/assets/icons/icon-192x192.png" {
		t.Errorf("expected PWA icon, got %q", got)
	}
	if got := mockClient.lastMsg.Webpush.Notification.Tag; got != "ntf-77" {
		t.Errorf("expected tag ntf-77, got %q", got)
	}
	if mockClient.lastMsg.Webpush.FCMOptions == nil || mockClient.lastMsg.Webpush.FCMOptions.Link != "/dashboard/cursos/1" {
		t.Errorf("expected safe relative FCMOptions.Link, got %+v", mockClient.lastMsg.Webpush.FCMOptions)
	}
}

package repositories

import (
	"context"
	"time"

	"auth/internal/crypto"
	"cloud.google.com/go/firestore"
)

const deviceAADPrefix = "devices:"

type DeviceToken struct {
	Token     string    `json:"token" firestore:"token"`
	UserAgent string    `json:"userAgent" firestore:"userAgent"`
	UpdatedAt time.Time `json:"updatedAt" firestore:"updatedAt"`
}

type DeviceRepository interface {
	RegisterDevice(ctx context.Context, userID, token, userAgent string) error
	GetUserTokens(ctx context.Context, userID string) ([]string, error)
	DeleteDeviceTokens(ctx context.Context, userID string, tokens []string) error
}

type firestoreDeviceRepository struct {
	client *firestore.Client
	cipher crypto.Cipher
}

func NewFirestoreDeviceRepository(client *firestore.Client, c ...crypto.Cipher) DeviceRepository {
	return &firestoreDeviceRepository{client: client, cipher: firstCipher(c)}
}

func (r *firestoreDeviceRepository) RegisterDevice(ctx context.Context, userID, token, userAgent string) error {
	if r.client == nil {
		return nil
	}
	docID := token
	storedToken := token
	storedUA := userAgent

	if r.cipher != nil {
		docID = r.cipher.BlindIndex(token, "devices.token")
		var err error
		if storedToken, err = r.cipher.Encrypt(token, deviceAADPrefix+userID+":token"); err != nil {
			return err
		}
		if storedUA, err = r.cipher.Encrypt(userAgent, deviceAADPrefix+userID+":userAgent"); err != nil {
			return err
		}
	}

	device := DeviceToken{
		Token:     storedToken,
		UserAgent: storedUA,
		UpdatedAt: time.Now(),
	}
	_, err := r.client.Collection("users").Doc(userID).Collection("devices").Doc(docID).Set(ctx, device)
	return err
}

func (r *firestoreDeviceRepository) GetUserTokens(ctx context.Context, userID string) ([]string, error) {
	if r.client == nil || userID == "" {
		return nil, nil
	}
	docs, err := r.client.Collection("users").Doc(userID).Collection("devices").Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	tokens := make([]string, 0, len(docs))
	for _, doc := range docs {
		if r.cipher == nil {
			tokens = append(tokens, doc.Ref.ID)
			continue
		}
		var d DeviceToken
		if err := doc.DataTo(&d); err == nil && d.Token != "" {
			plain, decErr := r.cipher.DecryptOrPlaintext(d.Token, deviceAADPrefix+userID+":token")
			if decErr == nil && plain != "" {
				tokens = append(tokens, plain)
				continue
			}
		}
		// Legacy fallback where token was stored only as document ID.
		if !r.cipher.IsEncrypted(doc.Ref.ID) {
			tokens = append(tokens, doc.Ref.ID)
		}
	}
	return tokens, nil
}

func (r *firestoreDeviceRepository) DeleteDeviceTokens(ctx context.Context, userID string, tokens []string) error {
	if r.client == nil || userID == "" || len(tokens) == 0 {
		return nil
	}
	return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		col := r.client.Collection("users").Doc(userID).Collection("devices")
		for _, t := range tokens {
			if err := r.deleteDeviceTokenTx(tx, col, t); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *firestoreDeviceRepository) deleteDeviceTokenTx(tx *firestore.Transaction, col *firestore.CollectionRef, token string) error {
	if token == "" {
		return nil
	}
	if r.cipher != nil {
		hashedID := r.cipher.BlindIndex(token, "devices.token")
		if err := tx.Delete(col.Doc(hashedID)); err != nil {
			return err
		}
	}
	return tx.Delete(col.Doc(token))
}

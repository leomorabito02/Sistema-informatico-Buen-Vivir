package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"buenvivir/notifications/internal/crypto"
	"buenvivir/notifications/internal/models"
	"buenvivir/notifications/internal/transport"
)

const aadPrefixNotifications = "notifications:"

func transformNotificationRow(kr *crypto.KeyRing, mode string, n *models.Notification) (map[string]any, bool, error) {
	titleAAD := aadPrefixNotifications + n.ID + ":title"
	msgAAD := aadPrefixNotifications + n.ID + ":message"
	urlAAD := aadPrefixNotifications + n.ID + ":action_url"
	dataAAD := aadPrefixNotifications + n.ID + ":data"

	if mode == crypto.BackfillModeVerify {
		return nil, false, verifyNotificationRow(kr, n, titleAAD, msgAAD, urlAAD, dataAAD)
	}

	updates := map[string]any{}
	if err := reencryptStringField(kr, "title", n.Title, titleAAD, updates); err != nil {
		return nil, false, err
	}
	if err := reencryptStringField(kr, "message", n.Message, msgAAD, updates); err != nil {
		return nil, false, err
	}
	if n.ActionURL != nil && *n.ActionURL != "" {
		if err := reencryptStringField(kr, "action_url", *n.ActionURL, urlAAD, updates); err != nil {
			return nil, false, err
		}
	}
	if err := reencryptNotificationData(kr, n, dataAAD, updates); err != nil {
		return nil, false, err
	}
	return updates, len(updates) > 0, nil
}

func verifyNotificationRow(kr *crypto.KeyRing, n *models.Notification, titleAAD, msgAAD, urlAAD, dataAAD string) error {
	if err := crypto.VerifyEncryptedString(kr, n.Title, titleAAD); err != nil {
		return fmt.Errorf("title: %w", err)
	}
	if err := crypto.VerifyEncryptedString(kr, n.Message, msgAAD); err != nil {
		return fmt.Errorf("message: %w", err)
	}
	if n.ActionURL != nil && *n.ActionURL != "" {
		if err := crypto.VerifyEncryptedString(kr, *n.ActionURL, urlAAD); err != nil {
			return fmt.Errorf("action_url: %w", err)
		}
	}
	if n.DataEnc != "" {
		if err := crypto.VerifyEncryptedString(kr, n.DataEnc, dataAAD); err != nil {
			return fmt.Errorf("data_enc: %w", err)
		}
		return nil
	}
	if n.Data != "" && n.Data != "{}" {
		return fmt.Errorf("data_enc missing while plaintext data is populated")
	}
	return nil
}

func reencryptStringField(kr *crypto.KeyRing, col, val, aad string, updates map[string]any) error {
	enc, ch, err := crypto.ReencryptString(kr, val, aad)
	if err != nil {
		return fmt.Errorf("%s: %w", col, err)
	}
	if ch {
		updates[col] = enc
	}
	return nil
}

func reencryptNotificationData(kr *crypto.KeyRing, n *models.Notification, dataAAD string, updates map[string]any) error {
	if n.DataEnc != "" {
		return reencryptStringField(kr, "data_enc", n.DataEnc, dataAAD, updates)
	}
	if n.Data != "" && n.Data != "{}" {
		enc, _, err := crypto.ReencryptString(kr, n.Data, dataAAD)
		if err != nil {
			return fmt.Errorf("data: %w", err)
		}
		updates["data_enc"] = enc
		updates["data"] = "{}"
	}
	return nil
}

func transformRecipientRow(kr *crypto.KeyRing, mode string, r *models.NotificationRecipient) (map[string]any, bool, error) {
	if r.ErrorMessage == nil || *r.ErrorMessage == "" {
		return nil, false, nil
	}
	aad := "notification_recipients:" + r.RecipientID + ":error_message"
	if mode == crypto.BackfillModeVerify {
		return nil, false, crypto.VerifyEncryptedString(kr, *r.ErrorMessage, aad)
	}
	enc, ch, err := crypto.ReencryptString(kr, *r.ErrorMessage, aad)
	if err != nil || !ch {
		return nil, false, err
	}
	return map[string]any{"error_message": enc}, true, nil
}

func backfillNotifications(db *gorm.DB, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "notifications", Resource: "postgres:notifications", Mode: opts.Mode, DryRun: opts.DryRun}
	var rows []models.Notification
	res := db.Unscoped().FindInBatches(&rows, opts.BatchSize, func(_ *gorm.DB, _ int) error {
		for i := range rows {
			stats.Scanned++
			up, ch, err := transformNotificationRow(kr, opts.Mode, &rows[i])
			if err != nil {
				stats.Failed++
				slog.Error("notification backfill error", slog.String("id", rows[i].ID), slog.String("error", err.Error()))
				continue
			}
			if opts.Mode == crypto.BackfillModeVerify {
				stats.Verified++
				continue
			}
			if !ch {
				stats.Skipped++
				continue
			}
			if !opts.DryRun {
				if err := db.Unscoped().Model(&models.Notification{}).Where("id = ?", rows[i].ID).Updates(up).Error; err != nil {
					stats.Failed++
					continue
				}
			}
			stats.Updated++
		}
		return nil
	})
	return stats, res.Error
}

func backfillRecipients(db *gorm.DB, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "notifications", Resource: "postgres:notification_recipients", Mode: opts.Mode, DryRun: opts.DryRun}
	var rows []models.NotificationRecipient
	res := db.Unscoped().FindInBatches(&rows, opts.BatchSize, func(_ *gorm.DB, _ int) error {
		for i := range rows {
			stats.Scanned++
			up, ch, err := transformRecipientRow(kr, opts.Mode, &rows[i])
			if err != nil {
				stats.Failed++
				continue
			}
			if opts.Mode == crypto.BackfillModeVerify {
				stats.Verified++
				continue
			}
			if !ch {
				stats.Skipped++
				continue
			}
			if !opts.DryRun {
				if err := db.Unscoped().Model(&models.NotificationRecipient{}).Where("recipient_id = ?", rows[i].RecipientID).Updates(up).Error; err != nil {
					stats.Failed++
					continue
				}
			}
			stats.Updated++
		}
		return nil
	})
	return stats, res.Error
}

func cutoverSQL() string {
	return strings.Join([]string{
		"-- Phase A (before backfill): ensure text columns and data_enc exist",
		"ALTER TABLE notifications ADD COLUMN IF NOT EXISTS data_enc text;",
		"ALTER TABLE notifications ALTER COLUMN title TYPE text, ALTER COLUMN message TYPE text, ALTER COLUMN action_url TYPE text;",
		"ALTER TABLE notification_recipients ALTER COLUMN error_message TYPE text;",
		"-- Phase C (after verify succeeds): clear residual plaintext JSONB",
		"UPDATE notifications SET data = '{}'::jsonb WHERE data_enc IS NOT NULL AND data_enc <> '';",
	}, "\n")
}

func main() {
	opts, err := crypto.ParseBackfillFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid flags: %v\n", err)
		os.Exit(2)
	}
	if opts.Mode == crypto.BackfillModeCutoverSQL {
		fmt.Println(cutoverSQL())
		return
	}
	if strings.TrimSpace(os.Getenv("ALLOW_PLAINTEXT_FALLBACK")) == "" {
		_ = os.Setenv("ALLOW_PLAINTEXT_FALLBACK", "true")
	}

	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL_NOTIFICATIONS"))
	if err := transport.ValidatePostgresDSN(dsn, os.Getenv("APP_ENV")); err != nil {
		fmt.Fprintf(os.Stderr, "invalid DATABASE_URL_NOTIFICATIONS: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	kr, err := crypto.LoadKeyRingFromEnv(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load keyring: %v\n", err)
		os.Exit(1)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect postgres: %v\n", err)
		os.Exit(1)
	}

	failed := 0
	s1, err := backfillNotifications(db, kr, opts)
	fmt.Println(s1.FormatJSON())
	if err != nil || s1.Failed > 0 {
		failed++
	}
	s2, err := backfillRecipients(db, kr, opts)
	fmt.Println(s2.FormatJSON())
	if err != nil || s2.Failed > 0 {
		failed++
	}
	if failed > 0 {
		os.Exit(1)
	}
}

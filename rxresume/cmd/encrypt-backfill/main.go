package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"buenvivir/rxresume/internal/config"
	"buenvivir/rxresume/internal/crypto"
	"buenvivir/rxresume/internal/models"
	"buenvivir/rxresume/internal/transport"
)

const aadPrefixResumes = "resumes:"

func transformResumeRow(kr *crypto.KeyRing, mode string, r *models.Resume) (map[string]any, bool, error) {
	dataAAD := aadPrefixResumes + r.ID + ":data"
	if mode == crypto.BackfillModeVerify {
		return nil, false, verifyResumeRow(kr, r, dataAAD)
	}

	updates := map[string]any{}
	if err := reencryptResumeData(kr, r, dataAAD, updates); err != nil {
		return nil, false, err
	}

	for _, spec := range []struct {
		col string
		val string
		aad string
	}{
		{"pdf_url", r.PDFURL, aadPrefixResumes + r.ID + ":pdf_url"},
		{"public_url", r.PublicURL, aadPrefixResumes + r.ID + ":public_url"},
	} {
		enc, ch, err := crypto.ReencryptString(kr, spec.val, spec.aad)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", spec.col, err)
		}
		if ch {
			updates[spec.col] = enc
		}
	}
	return updates, len(updates) > 0, nil
}

func verifyResumeRow(kr *crypto.KeyRing, r *models.Resume, dataAAD string) error {
	if err := crypto.VerifyEncryptedString(kr, r.DataEnc, dataAAD); err != nil {
		return fmt.Errorf("data_enc: %w", err)
	}
	if r.DataEnc == "" {
		raw, _ := json.Marshal(r.Data)
		if len(raw) > 2 && string(raw) != "{}" {
			return fmt.Errorf("data_enc is empty while plaintext data JSONB is populated")
		}
	}
	if err := crypto.VerifyEncryptedString(kr, r.PDFURL, aadPrefixResumes+r.ID+":pdf_url"); err != nil {
		return fmt.Errorf("pdf_url: %w", err)
	}
	if err := crypto.VerifyEncryptedString(kr, r.PublicURL, aadPrefixResumes+r.ID+":public_url"); err != nil {
		return fmt.Errorf("public_url: %w", err)
	}
	return nil
}

func reencryptResumeData(kr *crypto.KeyRing, r *models.Resume, dataAAD string, updates map[string]any) error {
	if r.DataEnc != "" {
		enc, ch, err := crypto.ReencryptString(kr, r.DataEnc, dataAAD)
		if err != nil {
			return fmt.Errorf("reencrypt data_enc: %w", err)
		}
		if ch {
			updates["data_enc"] = enc
		}
		return nil
	}
	raw, err := json.Marshal(r.Data)
	if err != nil {
		return fmt.Errorf("marshal data: %w", err)
	}
	enc, _, err := crypto.ReencryptString(kr, string(raw), dataAAD)
	if err != nil {
		return fmt.Errorf("encrypt data: %w", err)
	}
	updates["data_enc"] = enc
	updates["data"] = models.ResumeData{}
	return nil
}

func transformAuditRow(kr *crypto.KeyRing, mode string, e *models.AuditEntry) (map[string]any, bool, error) {
	if e.IP == "" {
		return nil, false, nil
	}
	aad := "auditoria_rxresume:" + e.Accion + ":ip"
	if mode == crypto.BackfillModeVerify {
		return nil, false, crypto.VerifyEncryptedString(kr, e.IP, aad)
	}
	enc, ch, err := crypto.ReencryptString(kr, e.IP, aad)
	if err != nil || !ch {
		return nil, false, err
	}
	return map[string]any{"ip": enc}, true, nil
}

func runResumesBackfill(db *gorm.DB, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "rxresume", Resource: "postgres:resumes", Mode: opts.Mode, DryRun: opts.DryRun}
	var rows []models.Resume
	res := db.Unscoped().FindInBatches(&rows, opts.BatchSize, func(_ *gorm.DB, _ int) error {
		for i := range rows {
			stats.Scanned++
			updates, changed, err := transformResumeRow(kr, opts.Mode, &rows[i])
			if err != nil {
				stats.Failed++
				slog.Error("resume backfill error", slog.String("id", rows[i].ID), slog.String("error", err.Error()))
				continue
			}
			if opts.Mode == crypto.BackfillModeVerify {
				stats.Verified++
				continue
			}
			if !changed {
				stats.Skipped++
				continue
			}
			if !opts.DryRun {
				if err := db.Unscoped().Model(&models.Resume{}).Where("id = ?", rows[i].ID).Updates(updates).Error; err != nil {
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

func runAuditBackfill(db *gorm.DB, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "rxresume", Resource: "postgres:auditoria_rxresume", Mode: opts.Mode, DryRun: opts.DryRun}
	var rows []models.AuditEntry
	res := db.Unscoped().FindInBatches(&rows, opts.BatchSize, func(_ *gorm.DB, _ int) error {
		for i := range rows {
			stats.Scanned++
			updates, changed, err := transformAuditRow(kr, opts.Mode, &rows[i])
			if err != nil {
				stats.Failed++
				continue
			}
			if opts.Mode == crypto.BackfillModeVerify {
				stats.Verified++
				continue
			}
			if !changed {
				stats.Skipped++
				continue
			}
			if !opts.DryRun {
				if err := db.Unscoped().Model(&models.AuditEntry{}).Where("id = ?", rows[i].ID).Updates(updates).Error; err != nil {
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

func runGCSBackfill(ctx context.Context, client *storage.Client, bucketName string, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "rxresume", Resource: "gcs:" + bucketName, Mode: opts.Mode, DryRun: opts.DryRun}
	bucket := client.Bucket(bucketName)
	for _, prefix := range []string{"pdfs/", "resumes/", "pictures/"} {
		if err := runGCSPrefixBackfill(ctx, bucket, bucketName, prefix, kr, opts, &stats); err != nil {
			return stats, err
		}
	}
	return stats, nil
}

func runGCSPrefixBackfill(ctx context.Context, bucket *storage.BucketHandle, bucketName, prefix string, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) error {
	it := bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.HasSuffix(attrs.Name, "/") {
			continue
		}
		stats.Scanned++
		processGCSObject(ctx, bucket, bucketName, attrs, kr, opts, stats)
	}
}

func processGCSObject(ctx context.Context, bucket *storage.BucketHandle, bucketName string, attrs *storage.ObjectAttrs, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) {
	aad := bucketName + "/" + attrs.Name
	if opts.Mode == crypto.BackfillModeVerify {
		if _, ok := crypto.StreamHeaderFromMetadata(attrs.Metadata); !ok {
			stats.Failed++
			return
		}
		stats.Verified++
		return
	}
	rc, err := bucket.Object(attrs.Name).NewReader(ctx)
	if err != nil {
		stats.Failed++
		return
	}
	raw, readErr := io.ReadAll(rc)
	_ = rc.Close()
	if readErr != nil {
		stats.Failed++
		return
	}
	enc, meta, changed, err := crypto.ReencryptBlob(kr, raw, attrs.ContentType, attrs.Metadata, aad)
	if err != nil {
		stats.Failed++
		return
	}
	if !changed {
		stats.Skipped++
		return
	}
	if !opts.DryRun && !writeEncryptedGCSObject(ctx, bucket, attrs.Name, enc, meta) {
		stats.Failed++
		return
	}
	stats.Updated++
}

func writeEncryptedGCSObject(ctx context.Context, bucket *storage.BucketHandle, name string, enc []byte, meta map[string]string) bool {
	w := bucket.Object(name).NewWriter(ctx)
	w.ContentType = "application/octet-stream"
	w.Metadata = meta
	if _, err := w.Write(enc); err != nil {
		_ = w.Close()
		return false
	}
	return w.Close() == nil
}

func cutoverSQL() string {
	return strings.Join([]string{
		"-- Phase A (before backfill): ensure text columns exist on rxresume DB",
		"ALTER TABLE resumes ADD COLUMN IF NOT EXISTS data_enc text;",
		"ALTER TABLE resumes ALTER COLUMN pdf_url TYPE text, ALTER COLUMN public_url TYPE text;",
		"ALTER TABLE auditoria_rxresume ALTER COLUMN ip TYPE text;",
		"-- Phase C (after verify succeeds): clear residual plaintext JSONB",
		"UPDATE resumes SET data = '{}'::jsonb WHERE data_enc IS NOT NULL AND data_enc <> '';",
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

	ctx := context.Background()
	kr, err := crypto.LoadKeyRingFromEnv(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load keyring: %v\n", err)
		os.Exit(1)
	}
	cfg := config.LoadConfig()
	if err := transport.ValidatePostgresDSN(cfg.DatabaseURL, cfg.AppEnv); err != nil {
		fmt.Fprintf(os.Stderr, "invalid postgres dsn: %v\n", err)
		os.Exit(1)
	}
	db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect postgres: %v\n", err)
		os.Exit(1)
	}

	failed := 0
	s1, err := runResumesBackfill(db, kr, opts)
	fmt.Println(s1.FormatJSON())
	if err != nil || s1.Failed > 0 {
		failed++
	}
	s2, err := runAuditBackfill(db, kr, opts)
	fmt.Println(s2.FormatJSON())
	if err != nil || s2.Failed > 0 {
		failed++
	}

	failed += runGCSBackfillStep(ctx, cfg, kr, opts)

	if failed > 0 {
		os.Exit(1)
	}
}

func runGCSBackfillStep(ctx context.Context, cfg *config.Config, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	if opts.SkipGCS || cfg.GCPBucketName == "" {
		return 0
	}
	var clientOpts []option.ClientOption
	if cfg.ApplicationCreds != "" {
		clientOpts = append(clientOpts, option.WithCredentialsFile(cfg.ApplicationCreds)) //nolint:staticcheck
	}
	gcsClient, err := storage.NewClient(ctx, clientOpts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gcs client: %v\n", err)
		os.Exit(1)
	}
	s3, err := runGCSBackfill(ctx, gcsClient, cfg.GCPBucketName, kr, opts)
	_ = gcsClient.Close()
	fmt.Println(s3.FormatJSON())
	if err != nil || s3.Failed > 0 {
		return 1
	}
	return 0
}

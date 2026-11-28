package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"cloud.google.com/go/firestore"
	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"

	"buenvivir/dashboard/internal/config"
	"buenvivir/dashboard/internal/crypto"
	"buenvivir/dashboard/internal/reportes"
)

func transformReportDoc(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error) {
	fields := []string{"generado_por_nombre", "url_archivo"}
	updates := map[string]any{}
	for _, f := range fields {
		raw, _ := data[f].(string)
		if raw == "" {
			continue
		}
		aad := reportes.Collection + ":" + docID + ":" + f
		if mode == crypto.BackfillModeVerify {
			if err := crypto.VerifyEncryptedString(kr, raw, aad); err != nil {
				return nil, false, fmt.Errorf("%s: %w", f, err)
			}
			continue
		}
		enc, changed, err := crypto.ReencryptString(kr, raw, aad)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", f, err)
		}
		if changed {
			updates[f] = enc
		}
	}
	return updates, len(updates) > 0, nil
}

func runFirestoreBackfill(ctx context.Context, client *firestore.Client, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "dashboard",
		Resource: "firestore:" + reportes.Collection,
		Mode:     opts.Mode,
		DryRun:   opts.DryRun,
	}
	iter := client.Collection(reportes.Collection).Documents(ctx)
	defer iter.Stop()
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return stats, err
		}
		stats.Scanned++
		processReportSnapshot(ctx, snap, kr, opts, &stats)
	}
	return stats, nil
}

func processReportSnapshot(ctx context.Context, snap *firestore.DocumentSnapshot, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) {
	updates, changed, err := transformReportDoc(kr, opts.Mode, snap.Ref.ID, snap.Data())
	if err != nil {
		stats.Failed++
		slog.Error("report doc backfill error", slog.String("doc_id", snap.Ref.ID), slog.String("error", err.Error()))
		return
	}
	if opts.Mode == crypto.BackfillModeVerify {
		stats.Verified++
		return
	}
	if !changed {
		stats.Skipped++
		return
	}
	if !opts.DryRun && !applyFirestoreUpdates(ctx, snap, updates) {
		stats.Failed++
		return
	}
	stats.Updated++
}

func applyFirestoreUpdates(ctx context.Context, snap *firestore.DocumentSnapshot, updates map[string]any) bool {
	fsUpdates := make([]firestore.Update, 0, len(updates))
	for k, v := range updates {
		fsUpdates = append(fsUpdates, firestore.Update{Path: k, Value: v})
	}
	_, err := snap.Ref.Update(ctx, fsUpdates)
	return err == nil
}

func runGCSBackfill(ctx context.Context, client *storage.Client, bucketName string, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "dashboard",
		Resource: "gcs:" + bucketName + "/reportes/",
		Mode:     opts.Mode,
		DryRun:   opts.DryRun,
	}
	bucket := client.Bucket(bucketName)
	it := bucket.Objects(ctx, &storage.Query{Prefix: "reportes/"})
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return stats, err
		}
		if strings.HasSuffix(attrs.Name, "/") {
			continue
		}
		stats.Scanned++
		processGCSObject(ctx, bucket, bucketName, attrs, kr, opts, &stats)
	}
	return stats, nil
}

func processGCSObject(ctx context.Context, bucket *storage.BucketHandle, bucketName string, attrs *storage.ObjectAttrs, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) {
	aad := bucketName + "/" + attrs.Name
	if opts.Mode == crypto.BackfillModeVerify {
		if _, ok := crypto.StreamHeaderFromMetadata(attrs.Metadata); !ok {
			stats.Failed++
			slog.Error("unencrypted GCS object", slog.String("object", attrs.Name))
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
		slog.Error("gcs reencrypt error", slog.String("object", attrs.Name), slog.String("error", err.Error()))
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

func main() {
	opts, err := crypto.ParseBackfillFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid flags: %v\n", err)
		os.Exit(2)
	}
	if opts.Mode == crypto.BackfillModeCutoverSQL {
		fmt.Println("-- dashboard uses Firestore + GCS only; no SQL cutover DDL required.")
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
	failed := runFirestoreBackfillStep(ctx, kr, opts)
	failed += runGCSBackfillStep(ctx, cfg.ReportesBucket, kr, opts)

	if failed > 0 {
		os.Exit(1)
	}
}

func runFirestoreBackfillStep(ctx context.Context, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	if opts.SkipFirestore {
		return 0
	}
	var fsClient *firestore.Client
	var err error
	if dbID := strings.TrimSpace(os.Getenv("FIRESTORE_DATABASE")); dbID != "" && dbID != "(default)" {
		fsClient, err = firestore.NewClientWithDatabase(ctx, firestore.DetectProjectID, dbID)
	} else {
		fsClient, err = firestore.NewClient(ctx, firestore.DetectProjectID)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "firestore client: %v\n", err)
		os.Exit(1)
	}
	stats, err := runFirestoreBackfill(ctx, fsClient, kr, opts)
	_ = fsClient.Close()
	fmt.Println(stats.FormatJSON())
	if err != nil || stats.Failed > 0 {
		return 1
	}
	return 0
}

func runGCSBackfillStep(ctx context.Context, bucket string, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	if opts.SkipGCS || bucket == "" {
		return 0
	}
	gcsClient, err := storage.NewClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gcs client: %v\n", err)
		os.Exit(1)
	}
	stats, err := runGCSBackfill(ctx, gcsClient, bucket, kr, opts)
	_ = gcsClient.Close()
	fmt.Println(stats.FormatJSON())
	if err != nil || stats.Failed > 0 {
		return 1
	}
	return 0
}

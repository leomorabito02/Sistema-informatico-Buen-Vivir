package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"

	"buenvivir/labor-integration/internal/config"
	"buenvivir/labor-integration/internal/crypto"
	"buenvivir/labor-integration/internal/repositories"
)

func transformAuditEntry(kr *crypto.KeyRing, mode string, data map[string]any) (map[string]any, bool, error) {
	ip, _ := data["ip"].(string)
	if ip == "" {
		return nil, false, nil
	}
	accion, _ := data["accion"].(string)
	recurso, _ := data["recurso"].(string)
	aad := repositories.AuditCollection + ":" + accion + ":" + recurso + ":ip"

	if mode == crypto.BackfillModeVerify {
		return nil, false, crypto.VerifyEncryptedString(kr, ip, aad)
	}
	enc, changed, err := crypto.ReencryptString(kr, ip, aad)
	if err != nil || !changed {
		return nil, false, err
	}
	return map[string]any{"ip": enc}, true, nil
}

func runBackfill(ctx context.Context, client *firestore.Client, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "labor-integration",
		Resource: "firestore:" + repositories.AuditCollection,
		Mode:     opts.Mode,
		DryRun:   opts.DryRun,
	}
	iter := client.Collection(repositories.AuditCollection).Documents(ctx)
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
		processAuditSnapshot(ctx, snap, kr, opts, &stats)
	}
	return stats, nil
}

func processAuditSnapshot(ctx context.Context, snap *firestore.DocumentSnapshot, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) {
	updates, changed, err := transformAuditEntry(kr, opts.Mode, snap.Data())
	if err != nil {
		stats.Failed++
		slog.Error("audit backfill error", slog.String("doc_id", snap.Ref.ID), slog.String("error", err.Error()))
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
	if _, err := snap.Ref.Update(ctx, fsUpdates); err != nil {
		slog.Error("audit update error", slog.String("doc_id", snap.Ref.ID), slog.String("error", err.Error()))
		return false
	}
	return true
}

func main() {
	opts, err := crypto.ParseBackfillFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid flags: %v\n", err)
		os.Exit(2)
	}
	if opts.Mode == crypto.BackfillModeCutoverSQL {
		fmt.Println("-- labor-integration uses Firestore only; no SQL cutover DDL required.")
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
	fsClient, err := config.NewFirestoreClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "firestore client: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = fsClient.Close() }()

	stats, err := runBackfill(ctx, fsClient, kr, opts)
	fmt.Println(stats.FormatJSON())
	if err != nil || stats.Failed > 0 {
		os.Exit(1)
	}
}

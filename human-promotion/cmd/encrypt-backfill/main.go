package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"

	"buenvivir/human-promotion/internal/audit"
	"buenvivir/human-promotion/internal/crypto"
	"buenvivir/human-promotion/internal/repositories"
)

const (
	fichasCollection      = "fichas_proceso_personal"
	hitosCollection       = "hitos"
	lineaTiempoCollection = "linea_tiempo"
)

type docTransform func(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error)

func transformFichaDoc(kr *crypto.KeyRing, mode, _ string, data map[string]any) (map[string]any, bool, error) {
	partID, _ := data["participante_id"].(string)
	updates := map[string]any{}
	for _, field := range []string{"situacion_actual", "avances"} {
		raw, _ := data[field].(string)
		if raw == "" {
			continue
		}
		aad := "ficha:" + partID + ":" + field
		if mode == crypto.BackfillModeVerify {
			if err := crypto.VerifyEncryptedString(kr, raw, aad); err != nil {
				return nil, false, fmt.Errorf("%s: %w", field, err)
			}
			continue
		}
		enc, changed, err := crypto.ReencryptString(kr, raw, aad)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", field, err)
		}
		if changed {
			updates[field] = enc
		}
	}
	return updates, len(updates) > 0, nil
}

func transformHitoDoc(kr *crypto.KeyRing, mode, _ string, data map[string]any) (map[string]any, bool, error) {
	fichaID, _ := data["ficha_id"].(string)
	raw, _ := data["descripcion"].(string)
	if raw == "" {
		return nil, false, nil
	}
	aad := "hito:" + fichaID + ":descripcion"
	if mode == crypto.BackfillModeVerify {
		return nil, false, crypto.VerifyEncryptedString(kr, raw, aad)
	}
	enc, changed, err := crypto.ReencryptString(kr, raw, aad)
	if err != nil || !changed {
		return nil, false, err
	}
	return map[string]any{"descripcion": enc}, true, nil
}

func transformLineaTiempoDoc(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error) {
	raw, _ := data["descripcion"].(string)
	if raw == "" {
		return nil, false, nil
	}
	aad := "linea_tiempo:" + docID + ":descripcion"
	if mode == crypto.BackfillModeVerify {
		return nil, false, crypto.VerifyEncryptedString(kr, raw, aad)
	}
	enc, changed, err := crypto.ReencryptString(kr, raw, aad)
	if err != nil || !changed {
		return nil, false, err
	}
	return map[string]any{"descripcion": enc}, true, nil
}

func isForeignEducationAuditResource(recurso string) bool {
	return recurso == "curso" || recurso == "asistencia_general"
}

func transformAuditDoc(kr *crypto.KeyRing, mode, _ string, data map[string]any) (map[string]any, bool, error) {
	recurso, _ := data["recurso"].(string)
	if isForeignEducationAuditResource(recurso) {
		return nil, false, fmt.Errorf("foreign education audit record (recurso=%s) in auditoria; run education encrypt-backfill first", recurso)
	}
	raw, _ := data["ip"].(string)
	if raw == "" {
		return nil, false, nil
	}
	accion, _ := data["accion"].(string)
	aad := audit.IPAAD(accion, recurso)
	if mode == crypto.BackfillModeVerify {
		return nil, false, crypto.VerifyEncryptedString(kr, raw, aad)
	}
	enc, changed, err := crypto.ReencryptString(kr, raw, aad)
	if err != nil || !changed {
		return nil, false, err
	}
	return map[string]any{"ip": enc}, true, nil
}

func backfillCollection(ctx context.Context, client *firestore.Client, collection string, fn docTransform, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "human-promotion",
		Resource: "firestore:" + collection,
		Mode:     opts.Mode,
		DryRun:   opts.DryRun,
	}
	iter := client.Collection(collection).Documents(ctx)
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
		processCollectionSnapshot(ctx, collection, snap, fn, kr, opts, &stats)
	}
	return stats, nil
}

func processCollectionSnapshot(ctx context.Context, collection string, snap *firestore.DocumentSnapshot, fn docTransform, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) {
	updates, changed, err := fn(kr, opts.Mode, snap.Ref.ID, snap.Data())
	if err != nil {
		stats.Failed++
		slog.Error("backfill error", slog.String("collection", collection), slog.String("doc_id", snap.Ref.ID), slog.String("error", err.Error()))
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

func main() {
	opts, err := crypto.ParseBackfillFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid flags: %v\n", err)
		os.Exit(2)
	}
	if opts.Mode == crypto.BackfillModeCutoverSQL {
		fmt.Println("-- human-promotion uses Firestore only; no SQL cutover DDL required.")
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
	fsClient, err := repositories.NewFirestoreClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "firestore client: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = fsClient.Close() }()

	targets := []struct {
		col string
		fn  docTransform
	}{
		{fichasCollection, transformFichaDoc},
		{hitosCollection, transformHitoDoc},
		{lineaTiempoCollection, transformLineaTiempoDoc},
		{audit.Collection, transformAuditDoc},
	}

	failed := 0
	for _, t := range targets {
		stats, err := backfillCollection(ctx, fsClient, t.col, t.fn, kr, opts)
		fmt.Println(stats.FormatJSON())
		if err != nil || stats.Failed > 0 {
			failed++
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
}

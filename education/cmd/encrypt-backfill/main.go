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

	"buenvivir/education/internal/audit"
	"buenvivir/education/internal/config"
	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/repositories"
)

const (
	colDescargas         = "descargas_biblioteca"
	colAsistenciaGeneral = "asistencia_general"
	colEntregas          = "entregas"
	colComentarios       = "comentarios"
)

type docTransform func(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error)

func transformDescargaDoc(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error) {
	return transformStringFields(kr, mode, colDescargas, docID, data, []string{"nombre", "apellido", "email", "telefono"})
}

func transformAsistenciaDoc(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error) {
	return transformStringFields(kr, mode, colAsistenciaGeneral, docID, data, []string{"observacion"})
}

func transformComentarioDoc(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error) {
	return transformStringFields(kr, mode, colComentarios, docID, data, []string{"nombre_autor", "apellido_autor"})
}

func transformAuditDoc(kr *crypto.KeyRing, mode, _ string, data map[string]any) (map[string]any, bool, error) {
	raw, _ := data["ip"].(string)
	if raw == "" {
		return nil, false, nil
	}
	accion, _ := data["accion"].(string)
	recurso, _ := data["recurso"].(string)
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

func transformEntregaDoc(kr *crypto.KeyRing, mode, docID string, data map[string]any) (map[string]any, bool, error) {
	updates := map[string]any{}
	if err := transformEntregaTexto(kr, mode, docID, data, updates); err != nil {
		return nil, false, err
	}
	if err := transformEntregaArchivos(kr, mode, docID, data, updates); err != nil {
		return nil, false, err
	}
	return updates, len(updates) > 0, nil
}

func transformEntregaTexto(kr *crypto.KeyRing, mode, docID string, data, updates map[string]any) error {
	texto, _ := data["texto"].(string)
	if texto == "" {
		return nil
	}
	aad := colEntregas + ":" + docID + ":texto"
	if mode == crypto.BackfillModeVerify {
		if err := crypto.VerifyEncryptedString(kr, texto, aad); err != nil {
			return fmt.Errorf("texto: %w", err)
		}
		return nil
	}
	enc, ch, err := crypto.ReencryptString(kr, texto, aad)
	if err != nil {
		return fmt.Errorf("texto: %w", err)
	}
	if ch {
		updates["texto"] = enc
	}
	return nil
}

func transformEntregaArchivos(kr *crypto.KeyRing, mode, docID string, data, updates map[string]any) error {
	rawFiles, ok := data["archivos"].([]any)
	if !ok || len(rawFiles) == 0 {
		return nil
	}
	filesChanged := false
	outFiles := make([]any, len(rawFiles))
	for i, item := range rawFiles {
		out, ch, err := transformArchivoItem(kr, mode, docID, i, item)
		if err != nil {
			return err
		}
		if ch {
			filesChanged = true
		}
		outFiles[i] = out
	}
	if filesChanged {
		updates["archivos"] = outFiles
	}
	return nil
}

func transformArchivoItem(kr *crypto.KeyRing, mode, docID string, idx int, item any) (any, bool, error) {
	m, ok := item.(map[string]any)
	if !ok {
		return item, false, nil
	}
	cp := make(map[string]any, len(m))
	for k, v := range m {
		cp[k] = v
	}
	changed := false
	for _, spec := range []struct {
		key string
		aad string
	}{
		{"nombre", colEntregas + ":" + docID + ":archivo_nombre"},
		{"ruta", colEntregas + ":" + docID + ":archivo_ruta"},
	} {
		val, _ := cp[spec.key].(string)
		if val == "" {
			continue
		}
		if mode == crypto.BackfillModeVerify {
			if err := crypto.VerifyEncryptedString(kr, val, spec.aad); err != nil {
				return nil, false, fmt.Errorf("archivos[%d].%s: %w", idx, spec.key, err)
			}
			continue
		}
		enc, ch, err := crypto.ReencryptString(kr, val, spec.aad)
		if err != nil {
			return nil, false, fmt.Errorf("archivos[%d].%s: %w", idx, spec.key, err)
		}
		if ch {
			cp[spec.key] = enc
			changed = true
		}
	}
	return cp, changed, nil
}

func transformStringFields(kr *crypto.KeyRing, mode, col, docID string, data map[string]any, fields []string) (map[string]any, bool, error) {
	updates := map[string]any{}
	for _, f := range fields {
		raw, _ := data[f].(string)
		if raw == "" {
			continue
		}
		aad := col + ":" + docID + ":" + f
		if mode == crypto.BackfillModeVerify {
			if err := crypto.VerifyEncryptedString(kr, raw, aad); err != nil {
				return nil, false, fmt.Errorf("%s: %w", f, err)
			}
			continue
		}
		enc, ch, err := crypto.ReencryptString(kr, raw, aad)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", f, err)
		}
		if ch {
			updates[f] = enc
		}
	}
	return updates, len(updates) > 0, nil
}

func backfillCollection(ctx context.Context, client *firestore.Client, collection string, fn docTransform, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "education",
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

func runGCSBackfill(ctx context.Context, client *storage.Client, bucketName string, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "education",
		Resource: "gcs:" + bucketName + "/entregas/",
		Mode:     opts.Mode,
		DryRun:   opts.DryRun,
	}
	bucket := client.Bucket(bucketName)
	it := bucket.Objects(ctx, &storage.Query{Prefix: "entregas/"})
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

func main() {
	opts, err := crypto.ParseBackfillFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid flags: %v\n", err)
		os.Exit(2)
	}
	if opts.Mode == crypto.BackfillModeCutoverSQL {
		fmt.Println("-- education uses Firestore + GCS only; no SQL cutover DDL required.")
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
	cfg, err := config.LoadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}
	googleCreds, err := repositories.GoogleCredentialsJSON()
	if err != nil {
		fmt.Fprintf(os.Stderr, "google credentials: %v\n", err)
		os.Exit(1)
	}

	failed := runFirestoreBackfills(ctx, kr, opts)
	failed += runGCSBackfillStep(ctx, cfg.EntregasBucket, googleCreds, kr, opts)

	if failed > 0 {
		os.Exit(1)
	}
}

func isEducationAuditResource(recurso string) bool {
	return recurso == audit.RecursoCurso || recurso == audit.RecursoAsistenciaGeneral
}

func migrateLegacyAuditCollection(ctx context.Context, client *firestore.Client, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{
		Service:  "education",
		Resource: "firestore:" + audit.LegacyCollection + "->" + audit.Collection,
		Mode:     opts.Mode,
		DryRun:   opts.DryRun,
	}
	iter := client.Collection(audit.LegacyCollection).Documents(ctx)
	defer iter.Stop()
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return stats, err
		}
		data := snap.Data()
		recurso, _ := data["recurso"].(string)
		if !isEducationAuditResource(recurso) {
			continue
		}
		stats.Scanned++
		if opts.Mode == crypto.BackfillModeVerify {
			stats.Failed++
			slog.Error("unmigrated education audit record in legacy collection", slog.String("doc_id", snap.Ref.ID), slog.String("recurso", recurso))
			continue
		}
		moved, err := prepareMigratedEducationAuditDoc(kr, data)
		if err != nil {
			stats.Failed++
			slog.Error("legacy audit migration error", slog.String("doc_id", snap.Ref.ID), slog.String("error", err.Error()))
			continue
		}
		if !opts.DryRun {
			destRef := client.Collection(audit.Collection).Doc(snap.Ref.ID)
			if err := client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
				if err := tx.Set(destRef, moved); err != nil {
					return err
				}
				return tx.Delete(snap.Ref)
			}); err != nil {
				stats.Failed++
				slog.Error("legacy audit atomic move error", slog.String("doc_id", snap.Ref.ID), slog.String("error", err.Error()))
				continue
			}
		}
		stats.Updated++
	}
	return stats, nil
}

func prepareMigratedEducationAuditDoc(kr *crypto.KeyRing, data map[string]any) (map[string]any, error) {
	cloned := make(map[string]any, len(data))
	for k, v := range data {
		cloned[k] = v
	}
	raw, _ := cloned["ip"].(string)
	if raw == "" {
		return cloned, nil
	}
	accion, _ := cloned["accion"].(string)
	recurso, _ := cloned["recurso"].(string)
	enc, _, err := crypto.ReencryptString(kr, raw, audit.IPAAD(accion, recurso))
	if err != nil {
		return nil, err
	}
	cloned["ip"] = enc
	return cloned, nil
}

func runFirestoreBackfills(ctx context.Context, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	if opts.SkipFirestore {
		return 0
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
		{colDescargas, transformDescargaDoc},
		{colAsistenciaGeneral, transformAsistenciaDoc},
		{colEntregas, transformEntregaDoc},
		{colComentarios, transformComentarioDoc},
		{audit.Collection, transformAuditDoc},
	}
	failed := 0
	if migStats, migErr := migrateLegacyAuditCollection(ctx, fsClient, kr, opts); migErr != nil || migStats.Failed > 0 {
		fmt.Println(migStats.FormatJSON())
		failed++
	} else {
		fmt.Println(migStats.FormatJSON())
	}
	for _, t := range targets {
		stats, err := backfillCollection(ctx, fsClient, t.col, t.fn, kr, opts)
		fmt.Println(stats.FormatJSON())
		if err != nil || stats.Failed > 0 {
			failed++
		}
	}
	return failed
}

func runGCSBackfillStep(ctx context.Context, bucket string, googleCreds []byte, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	if opts.SkipGCS || bucket == "" {
		return 0
	}
	_, storageClient, err := repositories.NewGCSFileStorage(ctx, bucket, googleCreds)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gcs client: %v\n", err)
		os.Exit(1)
	}
	if storageClient == nil {
		return 0
	}
	defer func() { _ = storageClient.Close() }()
	stats, err := runGCSBackfill(ctx, storageClient, bucket, kr, opts)
	fmt.Println(stats.FormatJSON())
	if err != nil || stats.Failed > 0 {
		return 1
	}
	return 0
}

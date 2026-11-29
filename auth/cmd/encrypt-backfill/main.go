package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"auth/internal/crypto"
	"auth/internal/models"
	"auth/internal/repositories"
	"auth/internal/transport"
)

const (
	aadPrefixUsers        = "users:"
	aadPrefixParticipants = "participants:"
	aadPrefixTwofa        = "twofa_challenges:"
	aadPrefixAudit        = "auditoria:"
)

type encryptedField struct {
	col string
	val string
	aad string
}

func verifyEncryptedFields(kr *crypto.KeyRing, fields []encryptedField) error {
	for _, f := range fields {
		if err := crypto.VerifyEncryptedString(kr, f.val, f.aad); err != nil {
			return fmt.Errorf("%s: %w", f.col, err)
		}
	}
	return nil
}

func reencryptFields(kr *crypto.KeyRing, fields []encryptedField, updates map[string]any) error {
	for _, f := range fields {
		enc, ch, err := crypto.ReencryptString(kr, f.val, f.aad)
		if err != nil {
			return fmt.Errorf("%s: %w", f.col, err)
		}
		if ch {
			updates[f.col] = enc
		}
	}
	return nil
}

func transformUserRow(kr *crypto.KeyRing, mode string, u *models.User) (map[string]any, bool, error) {
	updates := map[string]any{}
	emailAAD := aadPrefixUsers + u.UserID + ":email"
	googleAAD := aadPrefixUsers + u.UserID + ":google_auth_id"

	plainEmail, err := kr.DecryptOrPlaintext(u.Email, emailAAD)
	if err != nil {
		return nil, false, fmt.Errorf("email decrypt: %w", err)
	}
	wantEmailHash := kr.BlindIndex(crypto.NormalizeEmail(plainEmail), "users.email")

	plainGoogle, err := kr.DecryptOrPlaintext(u.GoogleAuthID, googleAAD)
	if err != nil {
		return nil, false, fmt.Errorf("google_auth_id decrypt: %w", err)
	}
	wantGoogleHash := kr.BlindIndex(strings.TrimSpace(plainGoogle), "users.google_auth_id")

	fields := []encryptedField{
		{"first_name", u.FirstName, aadPrefixUsers + u.UserID + ":first_name"},
		{"last_name", u.LastName, aadPrefixUsers + u.UserID + ":last_name"},
		{"email", u.Email, emailAAD},
		{"phone", u.Phone, aadPrefixUsers + u.UserID + ":phone"},
		{"google_auth_id", u.GoogleAuthID, googleAAD},
		{"twofa_secret", u.TwofaSecret, aadPrefixUsers + u.UserID + ":twofa_secret"},
	}

	if mode == crypto.BackfillModeVerify {
		if err := verifyEncryptedFields(kr, fields); err != nil {
			return nil, false, err
		}
		if plainEmail != "" && u.EmailHash != wantEmailHash {
			return nil, false, fmt.Errorf("email_hash mismatch")
		}
		if plainGoogle != "" && u.GoogleAuthIDHash != wantGoogleHash {
			return nil, false, fmt.Errorf("google_auth_id_hash mismatch")
		}
		return nil, false, nil
	}

	if err := reencryptFields(kr, fields, updates); err != nil {
		return nil, false, err
	}
	if plainEmail != "" && u.EmailHash != wantEmailHash {
		updates["email_hash"] = wantEmailHash
	}
	if plainGoogle != "" && u.GoogleAuthIDHash != wantGoogleHash {
		updates["google_auth_id_hash"] = wantGoogleHash
	}
	return updates, len(updates) > 0, nil
}

func transformParticipantRow(kr *crypto.KeyRing, mode string, p *models.Participant) (map[string]any, bool, error) {
	updates := map[string]any{}
	fields := []encryptedField{
		{"dni", p.DNI, aadPrefixParticipants + p.ParticipantID + ":dni"},
		{"address", p.Address, aadPrefixParticipants + p.ParticipantID + ":address"},
		{"gender", p.Gender, aadPrefixParticipants + p.ParticipantID + ":gender"},
		{"image_url", p.ImageURL, "participants_user:" + p.UserID + ":image_url"},
		{"emergency_contact_name", p.EmergencyContactName, aadPrefixParticipants + p.ParticipantID + ":emergency_contact_name"},
		{"emergency_contact_phone", p.EmergencyContactPhone, aadPrefixParticipants + p.ParticipantID + ":emergency_contact_phone"},
	}
	birthAAD := aadPrefixParticipants + p.ParticipantID + ":birthdate"

	if mode == crypto.BackfillModeVerify {
		if err := verifyEncryptedFields(kr, fields); err != nil {
			return nil, false, err
		}
		return nil, false, verifyParticipantBirthdate(kr, p, birthAAD)
	}

	if err := reencryptFields(kr, fields, updates); err != nil {
		return nil, false, err
	}
	if err := reencryptParticipantBirthdate(kr, p, birthAAD, updates); err != nil {
		return nil, false, err
	}
	return updates, len(updates) > 0, nil
}

func verifyParticipantBirthdate(kr *crypto.KeyRing, p *models.Participant, birthAAD string) error {
	if p.BirthdateEnc != "" {
		if err := crypto.VerifyEncryptedString(kr, p.BirthdateEnc, birthAAD); err != nil {
			return fmt.Errorf("birthdate_enc: %w", err)
		}
		return nil
	}
	if !p.Birthdate.IsZero() {
		return fmt.Errorf("birthdate_enc missing while plaintext birthdate is set")
	}
	return nil
}

func reencryptParticipantBirthdate(kr *crypto.KeyRing, p *models.Participant, birthAAD string, updates map[string]any) error {
	if p.BirthdateEnc != "" {
		enc, ch, err := crypto.ReencryptString(kr, p.BirthdateEnc, birthAAD)
		if err != nil {
			return fmt.Errorf("birthdate_enc: %w", err)
		}
		if ch {
			updates["birthdate_enc"] = enc
		}
		return nil
	}
	if !p.Birthdate.IsZero() {
		iso := p.Birthdate.UTC().Format("2006-01-02")
		enc, _, err := crypto.ReencryptString(kr, iso, birthAAD)
		if err != nil {
			return fmt.Errorf("birthdate: %w", err)
		}
		updates["birthdate_enc"] = enc
	}
	return nil
}

func transformParticipantDocRow(kr *crypto.KeyRing, mode string, d *models.ParticipantDocument) (map[string]any, bool, error) {
	updates := map[string]any{}
	for _, f := range []struct {
		col string
		val string
	}{
		{"name", d.Name},
		{"doc_url", d.DocURL},
	} {
		aad := "participant_documents:" + d.ID + ":" + f.col
		if mode == crypto.BackfillModeVerify {
			if err := crypto.VerifyEncryptedString(kr, f.val, aad); err != nil {
				return nil, false, fmt.Errorf("%s: %w", f.col, err)
			}
			continue
		}
		enc, ch, err := crypto.ReencryptString(kr, f.val, aad)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", f.col, err)
		}
		if ch {
			updates[f.col] = enc
		}
	}
	return updates, len(updates) > 0, nil
}

func transformCompanyRow(kr *crypto.KeyRing, mode string, c *models.Company) (map[string]any, bool, error) {
	updates := map[string]any{}
	cuitAAD := "companies:" + c.CompanyID + ":cuit"
	nameAAD := "companies:" + c.CompanyID + ":business_name"
	plainCuit, err := kr.DecryptOrPlaintext(c.Cuit, cuitAAD)
	if err != nil {
		return nil, false, fmt.Errorf("cuit decrypt: %w", err)
	}
	wantHash := kr.BlindIndex(strings.TrimSpace(plainCuit), "companies.cuit")

	if mode == crypto.BackfillModeVerify {
		if err := crypto.VerifyEncryptedString(kr, c.BusinessName, nameAAD); err != nil {
			return nil, false, fmt.Errorf("business_name: %w", err)
		}
		if err := crypto.VerifyEncryptedString(kr, c.Cuit, cuitAAD); err != nil {
			return nil, false, fmt.Errorf("cuit: %w", err)
		}
		if plainCuit != "" && c.CuitHash != wantHash {
			return nil, false, fmt.Errorf("cuit_hash mismatch")
		}
		return nil, false, nil
	}

	if enc, ch, err := crypto.ReencryptString(kr, c.BusinessName, nameAAD); err != nil {
		return nil, false, err
	} else if ch {
		updates["business_name"] = enc
	}
	if enc, ch, err := crypto.ReencryptString(kr, c.Cuit, cuitAAD); err != nil {
		return nil, false, err
	} else if ch {
		updates["cuit"] = enc
	}
	if plainCuit != "" && c.CuitHash != wantHash {
		updates["cuit_hash"] = wantHash
	}
	return updates, len(updates) > 0, nil
}

func transformTwofaRow(kr *crypto.KeyRing, mode string, rec *models.TwofaChallengeRecord) (map[string]any, bool, error) {
	updates := map[string]any{}
	emailAAD := aadPrefixTwofa + rec.Nonce + ":email"
	plainEmail, err := kr.DecryptOrPlaintext(rec.Email, emailAAD)
	if err != nil {
		return nil, false, err
	}
	wantHash := kr.BlindIndex(crypto.NormalizeEmail(plainEmail), "twofa_challenges.email")

	fields := []encryptedField{
		{"email", rec.Email, emailAAD},
		{"code", rec.Code, aadPrefixTwofa + rec.Nonce + ":code"},
		{"secret", rec.Secret, aadPrefixTwofa + rec.Nonce + ":secret"},
	}
	if mode == crypto.BackfillModeVerify {
		if err := verifyEncryptedFields(kr, fields); err != nil {
			return nil, false, err
		}
		if plainEmail != "" && rec.EmailHash != wantHash {
			return nil, false, fmt.Errorf("email_hash mismatch")
		}
		return nil, false, nil
	}
	if err := reencryptFields(kr, fields, updates); err != nil {
		return nil, false, err
	}
	if plainEmail != "" && rec.EmailHash != wantHash {
		updates["email_hash"] = wantHash
	}
	return updates, len(updates) > 0, nil
}

func transformDeviceDoc(kr *crypto.KeyRing, mode, userID, docID string, d repositories.DeviceToken) (newDocID string, out repositories.DeviceToken, changed bool, err error) {
	tokenAAD := "devices:" + userID + ":token"
	uaAAD := "devices:" + userID + ":userAgent"

	rawToken := d.Token
	if rawToken == "" {
		rawToken = docID
	}
	plainToken, err := kr.DecryptOrPlaintext(rawToken, tokenAAD)
	if err != nil {
		return "", repositories.DeviceToken{}, false, fmt.Errorf("token decrypt: %w", err)
	}
	wantDocID := kr.BlindIndex(plainToken, "devices.token")

	if mode == crypto.BackfillModeVerify {
		if docID != wantDocID {
			return "", repositories.DeviceToken{}, false, fmt.Errorf("device doc id is not HMAC-keyed")
		}
		if err := crypto.VerifyEncryptedString(kr, d.Token, tokenAAD); err != nil {
			return "", repositories.DeviceToken{}, false, err
		}
		if err := crypto.VerifyEncryptedString(kr, d.UserAgent, uaAAD); err != nil {
			return "", repositories.DeviceToken{}, false, err
		}
		return docID, d, false, nil
	}

	encToken, tokCh, err := crypto.ReencryptString(kr, rawToken, tokenAAD)
	if err != nil {
		return "", repositories.DeviceToken{}, false, err
	}
	encUA, uaCh, err := crypto.ReencryptString(kr, d.UserAgent, uaAAD)
	if err != nil {
		return "", repositories.DeviceToken{}, false, err
	}
	out = repositories.DeviceToken{
		Token:     encToken,
		UserAgent: encUA,
		UpdatedAt: d.UpdatedAt,
	}
	if out.UpdatedAt.IsZero() {
		out.UpdatedAt = time.Now().UTC()
	}
	return wantDocID, out, docID != wantDocID || tokCh || uaCh, nil
}

func cutoverSQL(duplicateCompanies int64) string {
	lines := []string{
		"-- Phase A (before backfill): widen encrypted columns & add blind-index / shadow columns",
		"ALTER TABLE users ADD COLUMN IF NOT EXISTS email_hash varchar(64), ADD COLUMN IF NOT EXISTS google_auth_id_hash varchar(64);",
		"ALTER TABLE users ALTER COLUMN first_name TYPE text, ALTER COLUMN last_name TYPE text, ALTER COLUMN email TYPE text, ALTER COLUMN phone TYPE text, ALTER COLUMN google_auth_id TYPE text, ALTER COLUMN twofa_secret TYPE text;",
		"ALTER TABLE participants ADD COLUMN IF NOT EXISTS birthdate_enc text;",
		"ALTER TABLE participants ALTER COLUMN dni TYPE text, ALTER COLUMN address TYPE text, ALTER COLUMN gender TYPE text, ALTER COLUMN image_url TYPE text, ALTER COLUMN emergency_contact_name TYPE text, ALTER COLUMN emergency_contact_phone TYPE text;",
		"ALTER TABLE participant_documents ALTER COLUMN name TYPE text, ALTER COLUMN doc_url TYPE text;",
		"ALTER TABLE companies ADD COLUMN IF NOT EXISTS cuit_hash varchar(64);",
		"ALTER TABLE companies ALTER COLUMN business_name TYPE text, ALTER COLUMN cuit TYPE text;",
		"ALTER TABLE twofa_challenges ADD COLUMN IF NOT EXISTS email_hash varchar(64);",
		"ALTER TABLE twofa_challenges ALTER COLUMN email TYPE text, ALTER COLUMN code TYPE text, ALTER COLUMN secret TYPE text;",
		"ALTER TABLE auditoria ALTER COLUMN ip TYPE text;",
		"",
		"-- Phase C (after --mode verify passes with 0 failures):",
		"CREATE INDEX IF NOT EXISTS idx_users_email_hash ON users(email_hash);",
		"CREATE INDEX IF NOT EXISTS idx_users_google_auth_id_hash ON users(google_auth_id_hash);",
		"CREATE INDEX IF NOT EXISTS idx_twofa_challenges_email_hash ON twofa_challenges(email_hash);",
		"UPDATE participants SET birthdate = NULL WHERE birthdate_enc IS NOT NULL AND birthdate_enc <> '';",
	}
	if duplicateCompanies == 0 {
		lines = append(lines, "CREATE UNIQUE INDEX IF NOT EXISTS idx_companies_cuit_hash_unique ON companies(cuit_hash) WHERE cuit_hash IS NOT NULL AND cuit_hash <> '';")
	} else {
		lines = append(lines, fmt.Sprintf("-- WARNING: %d duplicate companies.cuit_hash values detected; resolve duplicates before creating UNIQUE index.", duplicateCompanies))
	}
	return strings.Join(lines, "\n")
}

// backfillTable runs batched idempotent backfill or verification over a GORM model table.
func backfillTable[T any](
	db *gorm.DB,
	kr *crypto.KeyRing,
	opts crypto.BackfillOptions,
	resource, pkCol string,
	pkFn func(*T) string,
	transform func(*crypto.KeyRing, string, *T) (map[string]any, bool, error),
) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "auth", Resource: "postgres:" + resource, Mode: opts.Mode, DryRun: opts.DryRun}
	var rows []T
	res := db.Unscoped().FindInBatches(&rows, opts.BatchSize, func(_ *gorm.DB, _ int) error {
		for i := range rows {
			stats.Scanned++
			up, ch, err := transform(kr, opts.Mode, &rows[i])
			if err != nil {
				stats.Failed++
				slog.Error("table backfill error", slog.String("table", resource), slog.String("id", pkFn(&rows[i])), slog.String("error", err.Error()))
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
				var zero T
				if err := db.Unscoped().Model(&zero).Where(pkCol+" = ?", pkFn(&rows[i])).Updates(up).Error; err != nil {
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

type auditIPUpdate struct {
	id uint
	ip string
}

func transformAuditRow(kr *crypto.KeyRing, mode string, a *models.AuditLog) (string, bool, error) {
	if a.IP == "" {
		return "", false, nil
	}
	aad := aadPrefixAudit + a.Accion + ":" + a.Recurso + ":ip"
	if mode == crypto.BackfillModeVerify {
		return "", false, crypto.VerifyEncryptedString(kr, a.IP, aad)
	}
	return crypto.ReencryptString(kr, a.IP, aad)
}

func batchUpdateAuditIPs(tx *gorm.DB, updates []auditIPUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	placeholders := make([]string, len(updates))
	args := make([]any, 0, len(updates)*2)
	for i, u := range updates {
		placeholders[i] = "(CAST(? AS bigint), CAST(? AS text))"
		args = append(args, u.id, u.ip)
	}
	query := "UPDATE auditoria AS a SET ip = v.ip FROM (VALUES " + strings.Join(placeholders, ",") + ") AS v(id, ip) WHERE a.id = v.id"
	return tx.Exec(query, args...).Error
}

func backfillAuditTable(db *gorm.DB, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "auth", Resource: "postgres:auditoria", Mode: opts.Mode, DryRun: opts.DryRun}
	liveWrite := opts.Mode == crypto.BackfillModeEncrypt && !opts.DryRun
	err := db.Transaction(func(tx *gorm.DB) error {
		if liveWrite {
			if err := tx.Exec("ALTER TABLE auditoria DISABLE TRIGGER auditoria_inmutable").Error; err != nil {
				return fmt.Errorf("disable audit immutability trigger: %w", err)
			}
		}
		var rows []models.AuditLog
		batchSize := opts.BatchSize
		if batchSize <= 0 {
			batchSize = 100
		}
		res := tx.FindInBatches(&rows, batchSize, func(_ *gorm.DB, _ int) error {
			batch := make([]auditIPUpdate, 0, len(rows))
			for i := range rows {
				stats.Scanned++
				encIP, ch, err := transformAuditRow(kr, opts.Mode, &rows[i])
				if err != nil {
					stats.Failed++
					slog.Error("audit backfill error", slog.Uint64("id", uint64(rows[i].ID)), slog.String("error", err.Error()))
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
				if liveWrite {
					batch = append(batch, auditIPUpdate{id: rows[i].ID, ip: encIP})
				} else {
					stats.Updated++
				}
			}
			if liveWrite && len(batch) > 0 {
				if err := batchUpdateAuditIPs(tx, batch); err != nil {
					stats.Failed += len(batch)
					return err
				}
				stats.Updated += len(batch)
			}
			return nil
		})
		if res.Error != nil {
			return res.Error
		}
		if liveWrite {
			if err := tx.Exec("ALTER TABLE auditoria ENABLE TRIGGER auditoria_inmutable").Error; err != nil {
				return fmt.Errorf("re-enable audit immutability trigger: %w", err)
			}
		}
		return nil
	})
	return stats, err
}

func runAllPostgresBackfills(db *gorm.DB, kr *crypto.KeyRing, opts crypto.BackfillOptions) ([]crypto.BackfillStats, int) {
	results := make([]crypto.BackfillStats, 0, 5)
	failed := 0
	collect := func(st crypto.BackfillStats, err error) {
		results = append(results, st)
		if err != nil || st.Failed > 0 {
			failed++
		}
	}
	collect(backfillTable(db, kr, opts, "users", "user_id", func(u *models.User) string { return u.UserID }, transformUserRow))
	collect(backfillTable(db, kr, opts, "participants", "participant_id", func(p *models.Participant) string { return p.ParticipantID }, transformParticipantRow))
	collect(backfillTable(db, kr, opts, "participant_documents", "id", func(d *models.ParticipantDocument) string { return d.ID }, transformParticipantDocRow))
	collect(backfillTable(db, kr, opts, "companies", "company_id", func(c *models.Company) string { return c.CompanyID }, transformCompanyRow))
	collect(backfillTable(db, kr, opts, "twofa_challenges", "nonce", func(r *models.TwofaChallengeRecord) string { return r.Nonce }, transformTwofaRow))
	return results, failed
}

func backfillDevices(ctx context.Context, client *firestore.Client, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "auth", Resource: "firestore:users/*/devices", Mode: opts.Mode, DryRun: opts.DryRun}
	userIter := client.Collection("users").DocumentRefs(ctx)
	for {
		userRef, err := userIter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return stats, err
		}
		if err := backfillUserDevices(ctx, userRef, kr, opts, &stats); err != nil {
			return stats, err
		}
	}
	return stats, nil
}

func backfillUserDevices(ctx context.Context, userRef *firestore.DocumentRef, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) error {
	devIter := userRef.Collection("devices").Documents(ctx)
	defer devIter.Stop()
	for {
		snap, err := devIter.Next()
		if err == iterator.Done {
			return nil
		}
		if err != nil {
			return err
		}
		stats.Scanned++
		processDeviceSnap(ctx, userRef, snap, kr, opts, stats)
	}
}

func processDeviceSnap(ctx context.Context, userRef *firestore.DocumentRef, snap *firestore.DocumentSnapshot, kr *crypto.KeyRing, opts crypto.BackfillOptions, stats *crypto.BackfillStats) {
	var d repositories.DeviceToken
	_ = snap.DataTo(&d)
	newID, out, ch, err := transformDeviceDoc(kr, opts.Mode, userRef.ID, snap.Ref.ID, d)
	if err != nil {
		stats.Failed++
		return
	}
	if opts.Mode == crypto.BackfillModeVerify {
		stats.Verified++
		return
	}
	if !ch {
		stats.Skipped++
		return
	}
	if !opts.DryRun {
		if _, err := userRef.Collection("devices").Doc(newID).Set(ctx, out); err != nil {
			stats.Failed++
			return
		}
		if newID != snap.Ref.ID {
			if _, err := snap.Ref.Delete(ctx); err != nil {
				stats.Failed++
				return
			}
		}
	}
	stats.Updated++
}

func backfillGCS(ctx context.Context, client *storage.Client, bucketName string, kr *crypto.KeyRing, opts crypto.BackfillOptions) (crypto.BackfillStats, error) {
	stats := crypto.BackfillStats{Service: "auth", Resource: "gcs:" + bucketName + "/documents/", Mode: opts.Mode, DryRun: opts.DryRun}
	bucket := client.Bucket(bucketName)
	it := bucket.Objects(ctx, &storage.Query{Prefix: "documents/"})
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
	enc, meta, ch, err := crypto.ReencryptBlob(kr, raw, attrs.ContentType, attrs.Metadata, aad)
	if err != nil {
		stats.Failed++
		return
	}
	if !ch {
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
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL_AUTH"))
	if opts.Mode == crypto.BackfillModeCutoverSQL {
		runCutoverSQL(dsn)
		return
	}
	if strings.TrimSpace(os.Getenv("ALLOW_PLAINTEXT_FALLBACK")) == "" {
		_ = os.Setenv("ALLOW_PLAINTEXT_FALLBACK", "true")
	}
	if err := transport.ValidatePostgresDSN(dsn, os.Getenv("APP_ENV")); err != nil {
		fmt.Fprintf(os.Stderr, "invalid DATABASE_URL_AUTH: %v\n", err)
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

	results, failed := runAllPostgresBackfills(db, kr, opts)
	for _, st := range results {
		fmt.Println(st.FormatJSON())
	}
	if opts.IncludeAuditBypass {
		auditSt, auditErr := backfillAuditTable(db, kr, opts)
		fmt.Println(auditSt.FormatJSON())
		if auditErr != nil || auditSt.Failed > 0 {
			failed++
		}
	} else {
		slog.Info("skipping immutable auditoria table (pass --include-audit-with-trigger-bypass only with explicit DBA trigger maintenance window)")
	}

	failed += runFirestoreBackfill(ctx, kr, opts)
	failed += runGCSBackfill(ctx, kr, opts)

	if failed > 0 {
		os.Exit(1)
	}
}

func runCutoverSQL(dsn string) {
	var dupCompanies int64
	if dsn != "" {
		if db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{}); err == nil {
			db.Raw(`SELECT COUNT(*) FROM (SELECT cuit_hash FROM companies WHERE cuit_hash IS NOT NULL AND cuit_hash <> '' GROUP BY cuit_hash HAVING COUNT(*) > 1) t`).Scan(&dupCompanies)
		}
	}
	fmt.Println(cutoverSQL(dupCompanies))
}

func runFirestoreBackfill(ctx context.Context, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	projectID := strings.TrimSpace(os.Getenv("GCP_PROJECT_ID"))
	if opts.SkipFirestore || projectID == "" {
		return 0
	}
	dbName := strings.TrimSpace(os.Getenv("FIRESTORE_DATABASE"))
	if dbName == "" {
		dbName = "(default)"
	}
	fsClient, err := firestore.NewClientWithDatabase(ctx, projectID, dbName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "firestore client: %v\n", err)
		os.Exit(1)
	}
	st, err := backfillDevices(ctx, fsClient, kr, opts)
	_ = fsClient.Close()
	fmt.Println(st.FormatJSON())
	if err != nil || st.Failed > 0 {
		return 1
	}
	return 0
}

func runGCSBackfill(ctx context.Context, kr *crypto.KeyRing, opts crypto.BackfillOptions) int {
	bucketName := strings.TrimSpace(os.Getenv("GCP_BUCKET_NAME"))
	if opts.SkipGCS || bucketName == "" {
		return 0
	}
	gcsClient, err := storage.NewClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gcs client: %v\n", err)
		os.Exit(1)
	}
	st, err := backfillGCS(ctx, gcsClient, bucketName, kr, opts)
	_ = gcsClient.Close()
	fmt.Println(st.FormatJSON())
	if err != nil || st.Failed > 0 {
		return 1
	}
	return 0
}

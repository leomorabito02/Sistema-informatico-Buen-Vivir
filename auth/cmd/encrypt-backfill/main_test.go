package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"auth/internal/crypto"
	"auth/internal/models"
	"auth/internal/repositories"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAuthBackfillTransforms_EncryptVerifyAndCutover(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x71}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}

	testUserTransform(t, kr)
	testParticipantTransform(t, kr)
	testParticipantDocTransform(t, kr)
	testCompanyTransform(t, kr)
	testTwofaTransform(t, kr)
	testDeviceDocTransform(t, kr)
	testCutoverSQLOutput(t)
}

func testUserTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	u := &models.User{
		UserID: "u-1", FirstName: "Ana", LastName: "Perez",
		Email: "Ana@Example.com", Phone: "11223344", GoogleAuthID: "gid-1", TwofaSecret: "JBSWY3DPEHPK3PXP",
	}
	uUp, uCh, err := transformUserRow(kr, crypto.BackfillModeEncrypt, u)
	if err != nil || !uCh || uUp["email_hash"] == "" || uUp["google_auth_id_hash"] == "" {
		t.Fatalf("transformUserRow: ch=%v up=%v err=%v", uCh, uUp, err)
	}
	u.FirstName, u.LastName = uUp["first_name"].(string), uUp["last_name"].(string)
	u.Email, u.EmailHash = uUp["email"].(string), uUp["email_hash"].(string)
	u.Phone, u.GoogleAuthID = uUp["phone"].(string), uUp["google_auth_id"].(string)
	u.GoogleAuthIDHash, u.TwofaSecret = uUp["google_auth_id_hash"].(string), uUp["twofa_secret"].(string)
	if _, ch, err := transformUserRow(kr, crypto.BackfillModeEncrypt, u); err != nil || ch {
		t.Fatalf("expected idempotent user, ch=%v err=%v", ch, err)
	}
	if _, _, err := transformUserRow(kr, crypto.BackfillModeVerify, u); err != nil {
		t.Fatalf("verify user failed: %v", err)
	}
}

func testParticipantTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	p := &models.Participant{
		ParticipantID: "p-1", UserID: "u-1", DNI: "30111222", Address: "Calle 1", Gender: "F",
		ImageURL: "https://cdn/pic.jpg", EmergencyContactName: "Luis", EmergencyContactPhone: "119999",
		Birthdate: time.Date(1995, 5, 10, 0, 0, 0, 0, time.UTC),
	}
	pUp, pCh, err := transformParticipantRow(kr, crypto.BackfillModeEncrypt, p)
	if err != nil || !pCh || pUp["birthdate_enc"] == nil {
		t.Fatalf("transformParticipantRow: ch=%v err=%v", pCh, err)
	}
	p.DNI, p.Address, p.Gender = pUp["dni"].(string), pUp["address"].(string), pUp["gender"].(string)
	p.ImageURL = pUp["image_url"].(string)
	p.EmergencyContactName, p.EmergencyContactPhone = pUp["emergency_contact_name"].(string), pUp["emergency_contact_phone"].(string)
	p.BirthdateEnc = pUp["birthdate_enc"].(string)
	if _, _, err := transformParticipantRow(kr, crypto.BackfillModeVerify, p); err != nil {
		t.Fatalf("verify participant failed: %v", err)
	}
}

func testParticipantDocTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	doc := &models.ParticipantDocument{ID: "doc-1", Name: "DNI.pdf", DocURL: "documents/u-1/dni.pdf"}
	dUp, dCh, err := transformParticipantDocRow(kr, crypto.BackfillModeEncrypt, doc)
	if err != nil || !dCh {
		t.Fatalf("transformParticipantDocRow: ch=%v err=%v", dCh, err)
	}
	doc.Name, doc.DocURL = dUp["name"].(string), dUp["doc_url"].(string)
	if _, _, err := transformParticipantDocRow(kr, crypto.BackfillModeVerify, doc); err != nil {
		t.Fatalf("verify doc failed: %v", err)
	}
}

func testCompanyTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	comp := &models.Company{CompanyID: "c-1", BusinessName: "Acme SA", Cuit: "30-71111111-9"}
	cUp, cCh, err := transformCompanyRow(kr, crypto.BackfillModeEncrypt, comp)
	if err != nil || !cCh || cUp["cuit_hash"] == "" {
		t.Fatalf("transformCompanyRow: ch=%v err=%v", cCh, err)
	}
	comp.BusinessName, comp.Cuit, comp.CuitHash = cUp["business_name"].(string), cUp["cuit"].(string), cUp["cuit_hash"].(string)
	if _, _, err := transformCompanyRow(kr, crypto.BackfillModeVerify, comp); err != nil {
		t.Fatalf("verify company failed: %v", err)
	}
}

func testTwofaTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	tf := &models.TwofaChallengeRecord{Nonce: "n-1", Email: "ana@example.com", Code: "123456", Secret: "SEC"}
	tUp, tCh, err := transformTwofaRow(kr, crypto.BackfillModeEncrypt, tf)
	if err != nil || !tCh || tUp["email_hash"] == "" {
		t.Fatalf("transformTwofaRow: ch=%v err=%v", tCh, err)
	}
	tf.Email, tf.EmailHash = tUp["email"].(string), tUp["email_hash"].(string)
	tf.Code, tf.Secret = tUp["code"].(string), tUp["secret"].(string)
	if _, _, err := transformTwofaRow(kr, crypto.BackfillModeVerify, tf); err != nil {
		t.Fatalf("verify twofa failed: %v", err)
	}
}

func testDeviceDocTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	newID, outDev, devCh, err := transformDeviceDoc(kr, crypto.BackfillModeEncrypt, "u-1", "raw-fcm-token", repositories.DeviceToken{Token: "raw-fcm-token", UserAgent: "Chrome"})
	if err != nil || !devCh || newID == "raw-fcm-token" {
		t.Fatalf("transformDeviceDoc: ch=%v newID=%q err=%v", devCh, newID, err)
	}
	if _, _, _, err := transformDeviceDoc(kr, crypto.BackfillModeVerify, "u-1", newID, outDev); err != nil {
		t.Fatalf("verify device failed: %v", err)
	}
}

func testCutoverSQLOutput(t *testing.T) {
	t.Helper()
	if !strings.Contains(cutoverSQL(0), "idx_companies_cuit_hash_unique") {
		t.Fatal("expected unique index when 0 duplicates")
	}
	if !strings.Contains(cutoverSQL(2), "WARNING: 2 duplicate") {
		t.Fatal("expected warning when duplicate companies detected")
	}
}

func TestRunAllPostgresBackfills_DryRunAndLiveWrite(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x72}, 32), true)
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}

	// Dry-run: scans 1 row per table (including soft-deleted via Unscoped), executes 0 UPDATEs.
	mock.ExpectQuery(`SELECT \* FROM "users" ORDER BY`).WillReturnRows(
		sqlmock.NewRows([]string{"user_id", "first_name", "last_name", "email"}).AddRow("u-1", "Ana", "Gomez", "ana@test.com"))
	mock.ExpectQuery(`SELECT \* FROM "participants" ORDER BY`).WillReturnRows(
		sqlmock.NewRows([]string{"participant_id", "user_id", "dni"}).AddRow("p-1", "u-1", "30111222"))
	mock.ExpectQuery(`SELECT \* FROM "participant_documents" ORDER BY`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "name", "doc_url"}).AddRow("d-1", "DNI.pdf", "docs/d1"))
	mock.ExpectQuery(`SELECT \* FROM "companies" ORDER BY`).WillReturnRows(
		sqlmock.NewRows([]string{"company_id", "business_name", "cuit"}).AddRow("c-1", "Acme", "30-111-1"))
	mock.ExpectQuery(`SELECT \* FROM "twofa_challenges" ORDER BY`).WillReturnRows(
		sqlmock.NewRows([]string{"nonce", "email", "code"}).AddRow("n-1", "ana@test.com", "123456"))

	// Act: dry-run
	results, failed := runAllPostgresBackfills(db, kr, crypto.BackfillOptions{
		Mode:      crypto.BackfillModeEncrypt,
		DryRun:    true,
		BatchSize: 10,
	})

	// Assert
	if failed != 0 || len(results) != 5 {
		t.Fatalf("dry-run failed=%d len=%d results=%+v", failed, len(results), results)
	}
	for _, st := range results {
		if st.Scanned != 1 || st.Updated != 1 || st.Failed != 0 {
			t.Fatalf("unexpected dry-run stats: %+v", st)
		}
	}

	// Live write on companies table
	mock.ExpectQuery(`SELECT \* FROM "companies"`).WillReturnRows(
		sqlmock.NewRows([]string{"company_id", "business_name", "cuit"}).AddRow("c-1", "Acme", "30-111-1"))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "companies" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	st, err := backfillTable(db, kr, crypto.BackfillOptions{
		Mode:          crypto.BackfillModeEncrypt,
		DryRun:        false,
		ConfirmBackup: true,
		BatchSize:     10,
	}, "companies", "company_id", func(c *models.Company) string { return c.CompanyID }, transformCompanyRow)
	if err != nil || st.Updated != 1 || st.Failed != 0 {
		t.Fatalf("live write failed: st=%+v err=%v", st, err)
	}

	// Verify mode on plaintext row counts failure
	mock.ExpectQuery(`SELECT \* FROM "companies"`).WillReturnRows(
		sqlmock.NewRows([]string{"company_id", "business_name", "cuit"}).AddRow("c-1", "Acme", "30-111-1"))
	vSt, err := backfillTable(db, kr, crypto.BackfillOptions{
		Mode:      crypto.BackfillModeVerify,
		DryRun:    true,
		BatchSize: 10,
	}, "companies", "company_id", func(c *models.Company) string { return c.CompanyID }, transformCompanyRow)
	if err != nil || vSt.Failed != 1 {
		t.Fatalf("expected 1 verify failure on plaintext company, got st=%+v err=%v", vSt, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations: %v", err)
	}
}

func TestBackfillAuditTable_WithTriggerBypass(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x73}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	encIP, ch, err := transformAuditRow(kr, crypto.BackfillModeEncrypt, &models.AuditLog{
		ID: 1, Accion: "login", Recurso: "auth", IP: "10.0.0.1",
	})
	if err != nil || !ch {
		t.Fatalf("transformAuditRow encrypt failed: ch=%v err=%v", ch, err)
	}
	if _, _, err := transformAuditRow(kr, crypto.BackfillModeVerify, &models.AuditLog{
		ID: 1, Accion: "login", Recurso: "auth", IP: encIP,
	}); err != nil {
		t.Fatalf("transformAuditRow verify failed: %v", err)
	}

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec(`ALTER TABLE auditoria DISABLE TRIGGER auditoria_inmutable`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT \* FROM "auditoria" ORDER BY`).WillReturnRows(
		sqlmock.NewRows([]string{"id", "accion", "recurso", "ip"}).
			AddRow(1, "login", "auth", "190.1.2.3").
			AddRow(2, "login", "auth", encIP),
	)
	mock.ExpectExec(`UPDATE auditoria AS a SET ip = v\.ip FROM \(VALUES`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`ALTER TABLE auditoria ENABLE TRIGGER auditoria_inmutable`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	// Act
	st, err := backfillAuditTable(db, kr, crypto.BackfillOptions{
		Mode:               crypto.BackfillModeEncrypt,
		DryRun:             false,
		ConfirmBackup:      true,
		BatchSize:          500,
		IncludeAuditBypass: true,
	})

	// Assert
	if err != nil || st.Scanned != 2 || st.Updated != 1 || st.Skipped != 1 || st.Failed != 0 {
		t.Fatalf("unexpected audit backfill stats: st=%+v err=%v", st, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations: %v", err)
	}
}

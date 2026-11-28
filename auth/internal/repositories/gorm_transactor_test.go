package repositories

import (
	"bytes"
	"context"
	"regexp"
	"testing"
	"time"

	"auth/internal/crypto"
	"auth/internal/models"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func openSQLMockGorm(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	gdb, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	if err != nil {
		_ = sqlDB.Close()
		t.Fatalf("gorm.Open: %v", err)
	}
	return gdb, mock, func() { _ = sqlDB.Close() }
}

func TestGormTransactor_EncryptsMapsAndRoleDataRoundtrip(t *testing.T) {
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x91}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	birth := time.Date(1992, 8, 15, 0, 0, 0, 0, time.UTC)

	testParticipantMapRoundtrip(t, kr, birth)
	testCompanyMapRoundtrip(t, kr)
}

func testParticipantMapRoundtrip(t *testing.T, kr *crypto.KeyRing, birth time.Time) {
	t.Helper()
	pMap := map[string]any{
		"participant_id":          "p-1",
		"dni":                     "35123456",
		"address":                 "Av. Siempre Viva 742",
		"gender":                  "F",
		"image_url":               "https://cdn/img.png",
		"emergency_contact_name":  "Carlos",
		"emergency_contact_phone": "11445566",
		"birthdate":               birth,
	}
	if err := encryptParticipantMap(kr, "p-1", "u-1", pMap); err != nil {
		t.Fatalf("encryptParticipantMap: %v", err)
	}
	if pMap["dni"] == "35123456" || pMap["birthdate_enc"] == "" {
		t.Fatalf("expected encrypted fields, got %+v", pMap)
	}
	if err := decryptRoleDataMap(kr, "participants", "u-1", pMap); err != nil {
		t.Fatalf("decryptRoleDataMap participants: %v", err)
	}
	if pMap["dni"] != "35123456" || pMap["address"] != "Av. Siempre Viva 742" || pMap["image_url"] != "https://cdn/img.png" {
		t.Fatalf("decrypted participant map mismatch: %+v", pMap)
	}
	if gotBirth, ok := pMap["birthdate"].(time.Time); !ok || gotBirth.Format("2006-01-02") != "1992-08-15" {
		t.Fatalf("decrypted birthdate mismatch: %v", pMap["birthdate"])
	}
	if _, exists := pMap["birthdate_enc"]; exists {
		t.Fatal("expected birthdate_enc to be removed from decrypted role data")
	}

	birthPtr := &birth
	m2 := map[string]any{"birthdate": birthPtr}
	if err := encryptParticipantMap(kr, "p-1", "u-1", m2); err != nil || m2["birthdate_enc"] == "" {
		t.Fatalf("encryptParticipantMap *time.Time: err=%v map=%+v", err, m2)
	}
	m3 := map[string]any{"birthdate": "1998-03-22T00:00:00Z"}
	if err := encryptParticipantMap(kr, "p-1", "u-1", m3); err != nil || m3["birthdate_enc"] == "" {
		t.Fatalf("encryptParticipantMap string: err=%v map=%+v", err, m3)
	}
}

func testCompanyMapRoundtrip(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	cMap := map[string]any{
		"company_id":    "c-1",
		"business_name": "Cooperativa Sur",
		"cuit":          "30-71234567-8",
	}
	if err := encryptCompanyMap(kr, "c-1", cMap); err != nil {
		t.Fatalf("encryptCompanyMap: %v", err)
	}
	if cMap["cuit_hash"] == "" || cMap["cuit"] == "30-71234567-8" {
		t.Fatalf("expected encrypted company map + cuit_hash, got %+v", cMap)
	}
	if err := decryptRoleDataMap(kr, "companies", "u-2", cMap); err != nil {
		t.Fatalf("decryptRoleDataMap companies: %v", err)
	}
	if cMap["business_name"] != "Cooperativa Sur" || cMap["cuit"] != "30-71234567-8" {
		t.Fatalf("decrypted company mismatch: %+v", cMap)
	}
	if _, exists := cMap["cuit_hash"]; exists {
		t.Fatal("expected cuit_hash removed from decrypted role data")
	}
}

func TestGormTransactor_RunInTxAndRoleProfileQuerier(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x92}, 32), true)
	db, mock, cleanup := openSQLMockGorm(t)
	defer cleanup()

	invalidated := false
	txor := NewGormTransactor(db, kr)
	SetTransactorInvalidator(txor, func() { invalidated = true })

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "users"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "participants"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "companies"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	// Act
	u := &models.User{UserID: "u-1", FirstName: "Ana", LastName: "Gomez", Email: "ana@test.com"}
	p := &models.Participant{ParticipantID: "p-1", UserID: "u-1", DNI: "30111222"}
	c := &models.Company{CompanyID: "c-1", UserID: "u-2", BusinessName: "Acme", Cuit: "30-111-1"}
	err := txor.RunInTx(context.Background(), func(tx Tx) error {
		if err := tx.Create(u); err != nil {
			return err
		}
		if err := tx.Create(p); err != nil {
			return err
		}
		return tx.Create(c)
	})

	// Assert: original structs not mutated with ciphertext, invalidator fired
	if err != nil {
		t.Fatalf("RunInTx failed: %v", err)
	}
	if !invalidated {
		t.Fatal("expected invalidator callback to fire on tx commit")
	}
	if u.Email != "ana@test.com" || p.DNI != "30111222" || c.Cuit != "30-111-1" {
		t.Fatal("expected caller models to remain plaintext after tx.Create")
	}

	// Querier: GetApprovalStatus & GetIsExternal & UpdateRoleData
	querier := NewGormRoleProfileQuerier(db, kr)
	qInvalidated := false
	SetRoleProfileQuerierInvalidator(querier, func() { qInvalidated = true })

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT approval_status FROM "participants"`)).
		WithArgs("u-1").
		WillReturnRows(sqlmock.NewRows([]string{"approval_status"}).AddRow("approved"))
	st, err := querier.GetApprovalStatus(context.Background(), "participants", "u-1")
	if err != nil || st != "approved" {
		t.Fatalf("GetApprovalStatus: st=%q err=%v", st, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT is_external FROM "teachers"`)).
		WithArgs("u-3").
		WillReturnRows(sqlmock.NewRows([]string{"is_external"}).AddRow(true))
	isExt, err := querier.GetIsExternal(context.Background(), "u-3")
	if err != nil || !isExt {
		t.Fatalf("GetIsExternal: isExt=%v err=%v", isExt, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT participant_id FROM "participants"`)).
		WithArgs("u-1").
		WillReturnRows(sqlmock.NewRows([]string{"participant_id"}).AddRow("p-1"))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "participants" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := querier.UpdateRoleData(context.Background(), "participants", "u-1", map[string]any{"address": "Nueva 123"}); err != nil {
		t.Fatalf("UpdateRoleData: %v", err)
	}
	if !qInvalidated {
		t.Fatal("expected querier invalidator to fire")
	}
}

func TestParticipantDirectory_OptionC1SearchCacheAndInvalidation(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x93}, 32), true)
	db, mock, cleanup := openSQLMockGorm(t)
	defer cleanup()

	encFirst, _ := kr.Encrypt("Sofía", userFieldAAD("u-1", "first_name"))
	encLast, _ := kr.Encrypt("Álvarez", userFieldAAD("u-1", "last_name"))
	encBirth, _ := kr.Encrypt("2000-01-20", participantFieldAAD("p-1", "birthdate"))

	encFirst2, _ := kr.Encrypt("Martín", userFieldAAD("u-2", "first_name"))
	encLast2, _ := kr.Encrypt("López", userFieldAAD("u-2", "last_name"))

	cols := []string{"participant_id", "user_id", "first_name", "last_name", "birthdate", "birthdate_enc", "approval_status"}
	mock.ExpectQuery(`SELECT participants\.participant_id`).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow("p-1", "u-1", encFirst, encLast, time.Time{}, encBirth, "approved").
			AddRow("p-2", "u-2", encFirst2, encLast2, time.Time{}, "", "approved"))

	repo := NewParticipantDirectoryRepository(db, kr)

	// Act 1: accent-folded search hits DB once and decrypts in memory
	got, err := repo.SearchProfiles(context.Background(), "sofia alv", 10)
	// Assert 1
	if err != nil || len(got) != 1 || got[0].FirstName != "Sofía" || got[0].Birthdate.Format("2006-01-02") != "2000-01-20" {
		t.Fatalf("SearchProfiles 1: got=%+v err=%v", got, err)
	}

	// Act 2: second search uses 60s cache (no second SQL query expected!)
	got2, err := repo.SearchProfiles(context.Background(), "martin", 10)
	if err != nil || len(got2) != 1 || got2[0].ParticipantID != "p-2" {
		t.Fatalf("SearchProfiles 2 (cached): got=%+v err=%v", got2, err)
	}

	// Act 3: invalidate cache clears entry
	InvalidateParticipantDirectoryCache(repo)

	// Act 4: FindProfileByParticipantID, FindProfileByUserID, FindUserSummaries
	mock.ExpectQuery(`SELECT participants\.participant_id`).
		WithArgs("p-1", 1).
		WillReturnRows(sqlmock.NewRows(cols).AddRow("p-1", "u-1", encFirst, encLast, time.Time{}, encBirth, "approved"))
	prof, err := repo.FindProfileByParticipantID(context.Background(), "p-1")
	if err != nil || prof.FirstName != "Sofía" {
		t.Fatalf("FindProfileByParticipantID: prof=%+v err=%v", prof, err)
	}

	mock.ExpectQuery(`SELECT participants\.participant_id`).
		WithArgs("u-1", 1).
		WillReturnRows(sqlmock.NewRows(cols).AddRow("p-1", "u-1", encFirst, encLast, time.Time{}, encBirth, "approved"))
	prof2, err := repo.FindProfileByUserID(context.Background(), "u-1")
	if err != nil || prof2.LastName != "Álvarez" {
		t.Fatalf("FindProfileByUserID: prof=%+v err=%v", prof2, err)
	}

	mock.ExpectQuery(`SELECT user_id, first_name, last_name FROM "users"`).
		WithArgs("u-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "first_name", "last_name"}).AddRow("u-1", encFirst, encLast))
	sums, err := repo.FindUserSummaries(context.Background(), []string{"u-1"})
	if err != nil || len(sums) != 1 || sums[0].FirstName != "Sofía" {
		t.Fatalf("FindUserSummaries: sums=%+v err=%v", sums, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations: %v", err)
	}
}

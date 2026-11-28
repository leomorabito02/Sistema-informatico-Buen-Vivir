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
	"gorm.io/gorm"
)

func TestLoginAttemptRepository_KeyedHMACGetRegisterAndReset(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x95}, 32), true)
	db, mock, cleanup := openSQLMockGorm(t)
	defer cleanup()

	repo := NewLoginAttemptRepository(db, kr)
	expectedHash := kr.BlindIndex("ana@example.com", "login_attempts.email")

	// Act & Assert 1: Get not found returns nil, nil
	mock.ExpectQuery(`SELECT \* FROM "login_attempts"`).
		WithArgs(expectedHash, 1).
		WillReturnError(gorm.ErrRecordNotFound)
	la, err := repo.Get(context.Background(), "ana@example.com")
	if err != nil || la != nil {
		t.Fatalf("Get not found: la=%v err=%v", la, err)
	}

	// Act & Assert 2: Get found
	mock.ExpectQuery(`SELECT \* FROM "login_attempts"`).
		WithArgs(expectedHash, 1).
		WillReturnRows(sqlmock.NewRows([]string{"email_hash", "failed"}).AddRow(expectedHash, 2))
	la, err = repo.Get(context.Background(), "ana@example.com")
	if err != nil || la == nil || la.Failed != 2 {
		t.Fatalf("Get found: la=%+v err=%v", la, err)
	}

	// Act & Assert 3: RegisterFailure creates & locks when reaching max
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "login_attempts"`).
		WithArgs(expectedHash, 1).
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectExec(`UPDATE "login_attempts" SET`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`INSERT INTO "login_attempts"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	locked, err := repo.RegisterFailure(context.Background(), "ana@example.com", 1, 15*time.Minute)
	if err != nil || locked == nil || locked.LockedUntil == nil || locked.Failed != 0 {
		t.Fatalf("RegisterFailure lock: locked=%+v err=%v", locked, err)
	}

	// Act & Assert 4: Reset deletes keyed hash
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM "login_attempts"`)).
		WithArgs(expectedHash).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.Reset(context.Background(), "ana@example.com"); err != nil {
		t.Fatalf("Reset: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestAuditRepository_EncryptsIPAndDecryptsListAndUserNames(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x96}, 32), true)
	db, mock, cleanup := openSQLMockGorm(t)
	defer cleanup()

	repo := NewAuditRepository(db, kr)
	now := time.Now().UTC()

	// Act 1: Create encrypts IP without mutating caller entry
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "auditoria"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	mock.ExpectCommit()

	entry := &models.AuditLog{
		UsuarioID: "u-1", Rol: "admin", Accion: "login", Recurso: "session",
		Resultado: "ok", IP: "190.10.20.30", Fecha: now,
	}
	if err := repo.Create(context.Background(), entry); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if entry.ID != 42 || entry.IP != "190.10.20.30" {
		t.Fatalf("unexpected entry after Create: %+v", entry)
	}

	// Act 2: List filters and decrypts IP
	encIP, _ := kr.Encrypt("190.10.20.30", auditIPAAD("login", "session"))
	mock.ExpectQuery(`SELECT \* FROM "auditoria"`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "usuario_id", "accion", "recurso", "resultado", "ip", "fecha"}).
			AddRow(42, "u-1", "login", "session", "ok", encIP, now))

	logs, err := repo.List(context.Background(), AuditFilter{
		Desde:   now.Add(-time.Hour),
		Hasta:   now.Add(time.Hour),
		Accion:  "login",
		Recurso: "session",
		Limit:   50,
	})
	if err != nil || len(logs) != 1 || logs[0].IP != "190.10.20.30" {
		t.Fatalf("List: logs=%+v err=%v", logs, err)
	}

	// Act 3: UserNames decrypts encrypted first_name & last_name
	emptyNames, err := repo.UserNames(context.Background(), nil)
	if err != nil || len(emptyNames) != 0 {
		t.Fatalf("UserNames empty: %v %v", emptyNames, err)
	}

	encFirst, _ := kr.Encrypt("Laura", userFieldAAD("u-1", "first_name"))
	encLast, _ := kr.Encrypt("Díaz", userFieldAAD("u-1", "last_name"))
	mock.ExpectQuery(`SELECT user_id, first_name, last_name FROM "users"`).
		WithArgs("u-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "first_name", "last_name"}).AddRow("u-1", encFirst, encLast))

	names, err := repo.UserNames(context.Background(), []string{"u-1"})
	if err != nil || names["u-1"] != "Laura Díaz" {
		t.Fatalf("UserNames: names=%+v err=%v", names, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

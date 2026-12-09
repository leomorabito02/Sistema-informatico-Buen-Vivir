package repositories_test

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"auth/internal/crypto"
	"auth/internal/models"
	"auth/internal/repositories"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCipher(t *testing.T, allowPlaintext bool) crypto.Cipher {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	for i := range key {
		key[i] = byte(i + 10)
	}
	kr, err := crypto.NewKeyRingFromSingleKey("k1", key, allowPlaintext)
	require.NoError(t, err)
	return kr
}

func TestCryptoFields_UserParticipantCompanyDocumentAuditRoundtrip(t *testing.T) {
	// Arrange
	c := newTestCipher(t, false)
	birth := time.Date(1998, 5, 14, 0, 0, 0, 0, time.UTC)

	user := &models.User{
		UserID:       "usr-1",
		FirstName:    "María",
		LastName:     "Pérez",
		Email:        "Maria@Example.com",
		Phone:        "+5491112345678",
		GoogleAuthID: "google-sub-999",
		TwofaSecret:  "JBSWY3DPEHPK3PXP",
	}
	part := &models.Participant{
		ParticipantID:         "part-1",
		UserID:                "usr-1",
		Birthdate:             birth,
		DNI:                   "40123456",
		Address:               "Av. Siempreviva 742",
		Gender:                "F",
		ImageURL:              "https://storage.googleapis.com/b/p.jpg",
		EmergencyContactName:  "Juan Pérez",
		EmergencyContactPhone: "+5491199998888",
	}
	doc := &models.ParticipantDocument{
		ID:            "pdoc-1",
		ParticipantID: "part-1",
		Name:          "DNI Frente.pdf",
		DocURL:        "https://storage.googleapis.com/b/documents/part-1/uuid.pdf",
	}
	comp := &models.Company{
		CompanyID:    "comp-1",
		UserID:       "usr-c1",
		BusinessName: "Cooperativa Buen Vivir",
		Cuit:         "30-71234567-8",
	}
	audit := &models.AuditLog{
		ID:      1,
		Accion:  "login",
		Recurso: "auth",
		IP:      "203.0.113.42",
	}

	// Act
	encUser, err := repositories.EncryptUserCopy(c, user)
	require.NoError(t, err)
	encPart, err := repositories.EncryptParticipantCopy(c, part)
	require.NoError(t, err)
	encDoc, err := repositories.EncryptParticipantDocCopy(c, doc)
	require.NoError(t, err)
	encComp, err := repositories.EncryptCompanyCopy(c, comp)
	require.NoError(t, err)
	encAudit, err := repositories.EncryptAuditLogCopy(c, audit)
	require.NoError(t, err)

	// Assert encrypted values never contain plaintext and originals stay untouched
	assert.Equal(t, "Maria@Example.com", user.Email)
	assert.True(t, strings.HasPrefix(encUser.Email, "v2:k1:"))
	assert.NotEmpty(t, encUser.EmailHash)
	assert.NotEmpty(t, encUser.GoogleAuthIDHash)
	assert.True(t, strings.HasPrefix(encUser.TwofaSecret, "v2:k1:"))
	assert.True(t, strings.HasPrefix(encPart.DNI, "v2:k1:"))
	assert.True(t, encPart.Birthdate.IsZero())
	assert.True(t, strings.HasPrefix(encPart.BirthdateEnc, "v2:k1:"))
	assert.True(t, strings.HasPrefix(encDoc.Name, "v2:k1:"))
	assert.True(t, strings.HasPrefix(encComp.Cuit, "v2:k1:"))
	assert.NotEmpty(t, encComp.CuitHash)
	assert.True(t, strings.HasPrefix(encAudit.IP, "v2:k1:"))

	// Decrypt back
	require.NoError(t, repositories.DecryptUserInPlace(c, encUser))
	require.NoError(t, repositories.DecryptParticipantInPlace(c, encPart))
	require.NoError(t, repositories.DecryptParticipantDocInPlace(c, encDoc))
	require.NoError(t, repositories.DecryptCompanyInPlace(c, encComp))
	require.NoError(t, repositories.DecryptAuditLogInPlace(c, encAudit))

	assert.Equal(t, user.Email, encUser.Email)
	assert.Equal(t, user.TwofaSecret, encUser.TwofaSecret)
	assert.Equal(t, part.DNI, encPart.DNI)
	assert.Equal(t, "1998-05-14", encPart.Birthdate.Format("2006-01-02"))
	assert.Equal(t, doc.Name, encDoc.Name)
	assert.Equal(t, comp.Cuit, encComp.Cuit)
	assert.Equal(t, audit.IP, encAudit.IP)
}

func TestParticipantDirectoryRepository_EncryptedSearchOptionC1AndCache(t *testing.T) {
	// Arrange
	db, mock := setupTestDB(t)
	c := newTestCipher(t, true)
	repo := repositories.NewParticipantDirectoryRepository(db, c)

	encFirst1, err := c.Encrypt("José", "users:u-1:first_name")
	require.NoError(t, err)
	encLast1, err := c.Encrypt("Martínez", "users:u-1:last_name")
	require.NoError(t, err)
	encBirth1, err := c.Encrypt("1995-03-20", "participants:p-1:birthdate")
	require.NoError(t, err)

	encFirst2, err := c.Encrypt("Lucía", "users:u-2:first_name")
	require.NoError(t, err)
	encLast2, err := c.Encrypt("Gómez", "users:u-2:last_name")
	require.NoError(t, err)

	// Expect only ONE DB query across two searches thanks to Option C1 TTL cache
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT participants.participant_id, participants.user_id, users.first_name, users.last_name, participants.birthdate, participants.birthdate_enc, participants.approval_status FROM "participants"`)).
		WillReturnRows(sqlmock.NewRows([]string{"participant_id", "user_id", "first_name", "last_name", "birthdate", "birthdate_enc", "approval_status"}).
			AddRow("p-1", "u-1", encFirst1, encLast1, time.Time{}, encBirth1, "approved").
			AddRow("p-2", "u-2", encFirst2, encLast2, time.Time{}, "", "approved"))

	// Act: accent-insensitive search for "jose martinez"
	rows1, err := repo.SearchProfiles(context.Background(), "jose martinez", 10)
	require.NoError(t, err)
	// Second search hits cache (no second DB query expected)
	rows2, err := repo.SearchProfiles(context.Background(), "gomez", 10)
	require.NoError(t, err)

	// Assert
	require.Len(t, rows1, 1)
	assert.Equal(t, "José", rows1[0].FirstName)
	assert.Equal(t, "Martínez", rows1[0].LastName)
	assert.Equal(t, "1995-03-20", rows1[0].Birthdate.Format("2006-01-02"))

	require.Len(t, rows2, 1)
	assert.Equal(t, "Lucía", rows2[0].FirstName)
	assert.NoError(t, mock.ExpectationsWereMet())

	// Invalidate cache and ensure next search queries DB again
	repositories.InvalidateParticipantDirectoryCache(repo)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT participants.participant_id, participants.user_id`)).
		WillReturnRows(sqlmock.NewRows([]string{"participant_id", "user_id", "first_name", "last_name", "birthdate", "birthdate_enc", "approval_status"}))
	rows3, err := repo.SearchProfiles(context.Background(), "jose", 10)
	require.NoError(t, err)
	assert.Empty(t, rows3)
}

func TestUserRepository_EncryptedBlindIndexLookup(t *testing.T) {
	// Arrange
	db, mock := setupTestDB(t)
	c := newTestCipher(t, true)
	repo := repositories.NewUserRepository(db, c)

	encEmail, err := c.Encrypt("ana@example.com", "users:usr-1:email")
	require.NoError(t, err)
	encFirst, err := c.Encrypt("Ana", "users:usr-1:first_name")
	require.NoError(t, err)
	expectedHash := c.BlindIndex("ana@example.com", "users.email")

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "users" WHERE (email_hash = $1 OR email = $2) AND "users"."deleted_at" IS NULL ORDER BY "users"."user_id" LIMIT $3`)).
		WithArgs(expectedHash, "Ana@Example.com", 1).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "first_name"}).
			AddRow("usr-1", encEmail, encFirst))

	// Act
	u, err := repo.FindByEmail(context.Background(), "Ana@Example.com")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "ana@example.com", u.Email)
	assert.Equal(t, "Ana", u.FirstName)

	// FindAllByEmail, FindAllByGoogleID, UpdatePasswordAndVerifiedByEmail, UpdateEmailVerifiedByEmail, UpdatePasswordHashByEmail, FindCampaignEligibleUsers
	invalidated := false
	repositories.SetUserRepoInvalidator(repo, func() { invalidated = true })

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "users" WHERE (email_hash = $1 OR email = $2) AND "users"."deleted_at" IS NULL`)).
		WithArgs(expectedHash, "Ana@Example.com").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "first_name"}).AddRow("usr-1", encEmail, encFirst))
	all, err := repo.FindAllByEmail(context.Background(), "Ana@Example.com")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "Ana", all[0].FirstName)

	gHash := c.BlindIndex("gid-99", "users.google_auth_id")
	encG, _ := c.Encrypt("gid-99", "users:usr-1:google_auth_id")
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "users" WHERE (google_auth_id_hash = $1 OR google_auth_id = $2) AND "users"."deleted_at" IS NULL`)).
		WithArgs(gHash, "gid-99").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "google_auth_id"}).AddRow("usr-1", encEmail, encG))
	byG, err := repo.FindAllByGoogleID(context.Background(), "gid-99")
	require.NoError(t, err)
	require.Len(t, byG, 1)
	assert.Equal(t, "gid-99", byG[0].GoogleAuthID)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, repo.UpdatePasswordAndVerifiedByEmail(context.Background(), "Ana@Example.com", "hashed-pw", true))

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, repo.UpdateEmailVerifiedByEmail(context.Background(), "Ana@Example.com", true))

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, repo.UpdatePasswordHashByEmail(context.Background(), "Ana@Example.com", "hashed-pw-2"))

	mock.ExpectQuery(`SELECT .* FROM "users"`).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "first_name", "last_name"}).AddRow("usr-1", encEmail, encFirst, ""))
	eligible, err := repo.FindCampaignEligibleUsers(context.Background())
	require.NoError(t, err)
	require.Len(t, eligible, 1)
	assert.Equal(t, "ana@example.com", eligible[0].Email)
	_ = invalidated

	// Encrypted ParticipantRepository & CompanyRepository & ParticipantDocumentRepository
	partRepo := repositories.NewParticipantRepository(db, c)
	repositories.SetParticipantRepoInvalidator(partRepo, func() {})
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "participants"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	require.NoError(t, partRepo.Create(context.Background(), &models.Participant{
		ParticipantID: "p-9", UserID: "usr-1", DNI: "33444555", Address: "Mitre 100",
	}))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "participants" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, partRepo.Update(context.Background(), &models.Participant{
		ParticipantID: "p-9", UserID: "usr-1", DNI: "33444555", Address: "Mitre 200",
	}))
	encDNI, _ := c.Encrypt("33444555", "participants:p-9:dni")
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT participants.* FROM "participants" JOIN users ON users.user_id = participants.user_id AND users.deleted_at IS NULL WHERE "participants"."deleted_at" IS NULL`)).
		WillReturnRows(sqlmock.NewRows([]string{"participant_id", "user_id", "dni"}).AddRow("p-9", "usr-1", encDNI))
	parts, err := partRepo.FindAll(context.Background())
	require.NoError(t, err)
	require.Len(t, parts, 1)
	assert.Equal(t, "33444555", parts[0].DNI)

	compRepo := repositories.NewCompanyRepository(db, c)
	encCuit, _ := c.Encrypt("30-71111111-9", "companies:c-9:cuit")
	encBiz, _ := c.Encrypt("Acme", "companies:c-9:business_name")
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "companies"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	require.NoError(t, compRepo.Create(context.Background(), &models.Company{
		CompanyID: "c-9", UserID: "usr-c", BusinessName: "Acme", Cuit: "30-71111111-9",
	}))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "companies" WHERE "companies"."deleted_at" IS NULL`)).
		WillReturnRows(sqlmock.NewRows([]string{"company_id", "user_id", "business_name", "cuit"}).AddRow("c-9", "usr-c", encBiz, encCuit))
	gotComps, err := compRepo.FindAll(context.Background())
	require.NoError(t, err)
	require.Len(t, gotComps, 1)
	assert.Equal(t, "30-71111111-9", gotComps[0].Cuit)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "companies" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, compRepo.Update(context.Background(), &models.Company{
		CompanyID: "c-9", UserID: "usr-c", BusinessName: "Acme SRL", Cuit: "30-71111111-9",
	}))

	docRepo := repositories.NewParticipantDocumentRepository(db, c)
	encDocName, _ := c.Encrypt("DNI.pdf", "participant_documents:doc-9:name")
	encDocURL, _ := c.Encrypt("documents/p-9/rand.pdf", "participant_documents:doc-9:doc_url")
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "participant_documents"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	require.NoError(t, docRepo.Create(context.Background(), &models.ParticipantDocument{
		ID: "doc-9", ParticipantID: "p-9", Name: "DNI.pdf", DocURL: "documents/p-9/rand.pdf",
	}))
	mock.ExpectQuery(`SELECT \* FROM "participant_documents" WHERE participant_id = \$1`).
		WithArgs("p-9").
		WillReturnRows(sqlmock.NewRows([]string{"id", "participant_id", "name", "doc_url"}).AddRow("doc-9", "p-9", encDocName, encDocURL))
	docs, err := docRepo.GetByParticipantID(context.Background(), "p-9")
	require.NoError(t, err)
	require.Len(t, docs, 1)
	assert.Equal(t, "DNI.pdf", docs[0].Name)
	mock.ExpectQuery(`SELECT \* FROM "participant_documents" WHERE id = \$1`).
		WithArgs("doc-9", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "participant_id", "name", "doc_url"}).AddRow("doc-9", "p-9", encDocName, encDocURL))
	gotDoc, err := docRepo.GetByID(context.Background(), "doc-9")
	require.NoError(t, err)
	assert.Equal(t, "DNI.pdf", gotDoc.Name)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "participant_documents" SET`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, docRepo.Update(context.Background(), &models.ParticipantDocument{
		ID: "doc-9", ParticipantID: "p-9", Name: "DNI2.pdf", DocURL: "documents/p-9/rand2.pdf",
	}))
}

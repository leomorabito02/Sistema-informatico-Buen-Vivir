package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"auth/internal/middlewares"
	"auth/internal/models"
	"auth/internal/services"
	"auth/internal/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type refreshFixture struct {
	users   *MockUserRepository
	tokens  *MockRefreshTokenRepository
	jwt     *MockJWTService
	querier *MockRoleProfileQuerier
	svc     services.AuthService
}

func newRefreshFixture() *refreshFixture {
	f := &refreshFixture{
		users:   new(MockUserRepository),
		tokens:  new(MockRefreshTokenRepository),
		jwt:     new(MockJWTService),
		querier: new(MockRoleProfileQuerier),
	}
	f.svc = services.NewAuthService(nil, f.querier, f.users, f.tokens, f.jwt, nil)
	return f
}

func (f *refreshFixture) givenToken(rt *models.RefreshToken) {
	f.tokens.On("FindByTokenHash", mock.Anything, utils.HashToken("old-refresh")).Return(rt, nil)
}

func TestAuthService_RefreshToken_Success(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	user := &models.User{UserID: "usr-1", RoleID: "role_participant", Status: "active", IsEmailVerified: true}
	f.users.On("FindByID", mock.Anything, "usr-1").Return(user, nil)
	f.querier.On("GetApprovalStatus", mock.Anything, "participants", "usr-1").Return("approved", nil).Maybe()
	f.tokens.On("Revoke", mock.Anything, "rt-1").Return(nil)
	f.jwt.On("GenerateTokenPair", "usr-1", "role_participant", false).Return("new-access", "new-refresh", nil)
	f.tokens.On("Create", mock.Anything, mock.AnythingOfType("*models.RefreshToken")).Return(nil)
	f.tokens.On("RevokeAllForUser", mock.Anything, "usr-1").Return(nil)
	f.tokens.On("DeleteExpired", mock.Anything).Return(nil).Maybe()

	res, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	require.NoError(t, err)
	assert.Equal(t, "new-access", res.Token)
	assert.Equal(t, "new-refresh", res.RefreshToken)
	assert.Equal(t, "active", res.UserStatus)
	f.tokens.AssertCalled(t, "Revoke", mock.Anything, "rt-1") // rotación: el viejo queda revocado
}

func TestAuthService_RefreshToken_DocenteExternoSigueExterno(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	user := &models.User{UserID: "usr-1", RoleID: "role_teacher", Status: "active", IsEmailVerified: true}
	f.users.On("FindByID", mock.Anything, "usr-1").Return(user, nil)
	f.querier.On("GetApprovalStatus", mock.Anything, "teachers", "usr-1").Return("approved", nil).Maybe()
	f.querier.On("GetIsExternal", mock.Anything, "usr-1").Return(true, nil)
	f.tokens.On("Revoke", mock.Anything, "rt-1").Return(nil)
	f.jwt.On("GenerateTokenPair", "usr-1", "role_teacher", true).Return("new-access", "new-refresh", nil)
	f.tokens.On("Create", mock.Anything, mock.AnythingOfType("*models.RefreshToken")).Return(nil)
	f.tokens.On("RevokeAllForUser", mock.Anything, "usr-1").Return(nil)
	f.tokens.On("DeleteExpired", mock.Anything).Return(nil).Maybe()

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	require.NoError(t, err)
}

func TestAuthService_RefreshToken_NotFound(t *testing.T) {
	f := newRefreshFixture()
	f.tokens.On("FindByTokenHash", mock.Anything, mock.Anything).Return(nil, errors.New("record not found"))

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.EqualError(t, err, "refresh token not found")
}

func TestAuthService_RefreshToken_Expired(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(-time.Minute)})

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.EqualError(t, err, "refresh token expired or revoked")
	f.jwt.AssertNotCalled(t, "GenerateTokenPair", mock.Anything, mock.Anything, mock.Anything)
	f.tokens.AssertNotCalled(t, "RevokeAllForUser", mock.Anything, mock.Anything)
}

// HU-04: reutilizar un refresh ya usado cierra todas las sesiones del usuario.
func TestAuthService_RefreshToken_ReuseRevokesAllSessions(t *testing.T) {
	revokedAt := time.Now().Add(-time.Minute)
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour), RevokedAt: &revokedAt})
	f.tokens.On("RevokeAllForUser", mock.Anything, "usr-1").Return(nil)

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.ErrorIs(t, err, services.ErrRefreshTokenReused)
	f.tokens.AssertCalled(t, "RevokeAllForUser", mock.Anything, "usr-1")
	f.jwt.AssertNotCalled(t, "GenerateTokenPair", mock.Anything, mock.Anything, mock.Anything)
}

func TestAuthService_RefreshToken_UserNotFound(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	f.users.On("FindByID", mock.Anything, "usr-1").Return(nil, errors.New("not found"))

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.EqualError(t, err, "user not found")
}

func TestAuthService_RefreshToken_EmailNotVerified(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	user := &models.User{UserID: "usr-1", RoleID: "role_admin", Status: "active", IsEmailVerified: false}
	f.users.On("FindByID", mock.Anything, "usr-1").Return(user, nil)

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.ErrorIs(t, err, services.ErrEmailNotVerified)
}

func TestAuthService_RefreshToken_BlockedUser(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	user := &models.User{UserID: "usr-1", RoleID: "role_admin", Status: "blocked", IsEmailVerified: true}
	f.users.On("FindByID", mock.Anything, "usr-1").Return(user, nil)

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.ErrorIs(t, err, services.ErrAccountBlocked)
}

func TestAuthService_RefreshToken_JWTError(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	f.users.On("FindByID", mock.Anything, "usr-1").Return(&models.User{UserID: "usr-1", RoleID: "role_admin", Status: "active", IsEmailVerified: true}, nil)
	f.tokens.On("Revoke", mock.Anything, "rt-1").Return(nil)
	f.jwt.On("GenerateTokenPair", "usr-1", "role_admin", false).Return("", "", errors.New("jwt error"))

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.EqualError(t, err, "jwt error")
}

func TestAuthService_RefreshToken_SaveError(t *testing.T) {
	f := newRefreshFixture()
	f.givenToken(&models.RefreshToken{RefreshTokenID: "rt-1", UserID: "usr-1", ExpiresAt: time.Now().Add(time.Hour)})
	f.users.On("FindByID", mock.Anything, "usr-1").Return(&models.User{UserID: "usr-1", RoleID: "role_admin", Status: "active", IsEmailVerified: true}, nil)
	f.tokens.On("Revoke", mock.Anything, "rt-1").Return(nil)
	f.jwt.On("GenerateTokenPair", "usr-1", "role_admin", false).Return("a", "r", nil)
	f.tokens.On("Create", mock.Anything, mock.Anything).Return(errors.New("db caída"))
	f.tokens.On("RevokeAllForUser", mock.Anything, "usr-1").Return(nil)
	f.tokens.On("DeleteExpired", mock.Anything).Return(nil).Maybe()

	_, err := f.svc.RefreshToken(context.Background(), "old-refresh")

	assert.Error(t, err)
}

func TestAuthService_GetUserProfile(t *testing.T) {
	users, querier := new(MockUserRepository), new(MockRoleProfileQuerier)
	svc := services.NewAuthService(nil, querier, users, nil, nil, nil)

	users.On("FindByID", mock.Anything, "usr-1").Return(&models.User{
		UserID: "usr-1", FirstName: "Ana", Email: "ana@x.com", RoleID: "role_participant", Status: "active",
	}, nil)
	querier.On("GetRoleData", mock.Anything, "participants", "usr-1").Return(map[string]any{"participant_id": "part-1"}, nil)

	profile, err := svc.GetUserProfile(context.Background(), "usr-1")

	require.NoError(t, err)
	user := profile["user"].(map[string]interface{})
	assert.Equal(t, "Ana", user["first_name"])
	assert.Equal(t, "ana@x.com", user["email"])
	assert.Equal(t, map[string]any{"participant_id": "part-1"}, profile["role_data"])
}

func TestAuthService_GetUserProfile_RoleTables(t *testing.T) {
	for role, table := range map[string]string{
		"role_teacher":   "teachers",
		"role_volunteer": "volunteers",
		"role_company":   "companies",
	} {
		users, querier := new(MockUserRepository), new(MockRoleProfileQuerier)
		svc := services.NewAuthService(nil, querier, users, nil, nil, nil)
		users.On("FindByID", mock.Anything, "usr-1").Return(&models.User{UserID: "usr-1", RoleID: role}, nil)
		querier.On("GetRoleData", mock.Anything, table, "usr-1").Return(nil, errors.New("sin perfil"))

		profile, err := svc.GetUserProfile(context.Background(), "usr-1")

		require.NoError(t, err, role)
		assert.NotContains(t, profile, "role_data", "un error del querier no es fatal")
		querier.AssertExpectations(t)
	}
}

func TestAuthService_GetUserProfile_AdminHasNoRoleData(t *testing.T) {
	users, querier := new(MockUserRepository), new(MockRoleProfileQuerier)
	svc := services.NewAuthService(nil, querier, users, nil, nil, nil)
	users.On("FindByID", mock.Anything, "usr-1").Return(&models.User{UserID: "usr-1", RoleID: "role_admin"}, nil)

	profile, err := svc.GetUserProfile(context.Background(), "usr-1")

	require.NoError(t, err)
	assert.NotContains(t, profile, "role_data")
	querier.AssertNotCalled(t, "GetRoleData", mock.Anything, mock.Anything, mock.Anything)
}

func TestAuthService_GetUserProfile_NotFound(t *testing.T) {
	users := new(MockUserRepository)
	svc := services.NewAuthService(nil, nil, users, nil, nil, nil)
	users.On("FindByID", mock.Anything, "zzz").Return(nil, errors.New("record not found"))

	_, err := svc.GetUserProfile(context.Background(), "zzz")

	assert.EqualError(t, err, "usuario no encontrado")
}

func TestAuthService_GetUserProfile_RBAC(t *testing.T) {
	allRoles := []string{"role_participant", "role_teacher", "role_volunteer", "role_company", "role_admin"}

	t.Run("admin accesses all roles", func(t *testing.T) {
		for _, targetRole := range allRoles {
			users := new(MockUserRepository)
			svc := services.NewAuthService(nil, nil, users, nil, nil, nil)
			users.On("FindByID", mock.Anything, "target-1").Return(&models.User{
				UserID: "target-1", RoleID: targetRole,
			}, nil)
			ctx := context.WithValue(context.Background(), middlewares.RoleIDKey, "role_admin")
			ctx = context.WithValue(ctx, middlewares.UserIDKey, "admin-1")

			profile, err := svc.GetUserProfile(ctx, "target-1")

			require.NoError(t, err, targetRole)
			assert.NotNil(t, profile)
		}
	})

	t.Run("volunteer accesses participant and self", func(t *testing.T) {
		cases := []struct {
			name       string
			targetID   string
			targetRole string
		}{
			{name: "participant", targetID: "part-1", targetRole: "role_participant"},
			{name: "self", targetID: "vol-1", targetRole: "role_volunteer"},
		}
		for _, tc := range cases {
			users := new(MockUserRepository)
			svc := services.NewAuthService(nil, nil, users, nil, nil, nil)
			users.On("FindByID", mock.Anything, tc.targetID).Return(&models.User{
				UserID: tc.targetID, RoleID: tc.targetRole,
			}, nil)
			ctx := context.WithValue(context.Background(), middlewares.RoleIDKey, "role_volunteer")
			ctx = context.WithValue(ctx, middlewares.UserIDKey, "vol-1")

			profile, err := svc.GetUserProfile(ctx, tc.targetID)

			require.NoError(t, err, tc.name)
			assert.NotNil(t, profile)
		}
	})

	t.Run("volunteer denied for non-participant other users", func(t *testing.T) {
		deniedRoles := []string{"role_admin", "role_teacher", "role_company", "role_volunteer"}
		for _, targetRole := range deniedRoles {
			users := new(MockUserRepository)
			svc := services.NewAuthService(nil, nil, users, nil, nil, nil)
			users.On("FindByID", mock.Anything, "other-1").Return(&models.User{
				UserID: "other-1", RoleID: targetRole,
			}, nil)
			ctx := context.WithValue(context.Background(), middlewares.RoleIDKey, "role_volunteer")
			ctx = context.WithValue(ctx, middlewares.UserIDKey, "vol-1")

			profile, err := svc.GetUserProfile(ctx, "other-1")

			assert.Nil(t, profile, targetRole)
			assert.ErrorIs(t, err, services.ErrForbiddenProfileAccess, targetRole)
		}
	})
}

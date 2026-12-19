package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"auth/internal/dto"
	"auth/internal/events/producers"
	"auth/internal/middlewares"
	"auth/internal/models"
	"auth/internal/repositories"
	"auth/internal/utils"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrEmailNotVerified       = errors.New("EMAIL_NOT_VERIFIED")
	ErrAccountPendingApproval = errors.New("ACCOUNT_PENDING_APPROVAL")
	ErrAccountRejected        = errors.New("ACCOUNT_REJECTED")
	ErrAccountBlocked         = errors.New("ACCOUNT_BLOCKED")
	ErrRefreshTokenReused     = errors.New("REFRESH_TOKEN_REUSED")
	ErrForbiddenProfileAccess = errors.New("forbidden: access denied to this user profile")
)

type AuthService interface {
	Register(ctx context.Context, req *dto.RegisterRequest) (*dto.LoginResponse, error)
	CheckCredentials(ctx context.Context, req *dto.CheckCredentialsRequest) (*dto.CheckCredentialsResponse, error)
	CheckGoogleCredentials(ctx context.Context, req *dto.GoogleLoginRequest) (*dto.CheckCredentialsResponse, error)
	Login(ctx context.Context, req *dto.LoginRequest) (*dto.LoginResponse, error)
	RefreshToken(ctx context.Context, refreshToken string) (*dto.LoginResponse, error)
	GetApprovalStatus(ctx context.Context, roleID, userID string) string
	UpdateMyProfile(ctx context.Context, roleID, userID string, data map[string]interface{}) error
	GetMyProfile(ctx context.Context, roleID, userID string) (map[string]interface{}, error)
	GetUserProfile(ctx context.Context, userID string) (map[string]interface{}, error)
	UpdateMyPassword(ctx context.Context, userID, oldPassword, newPassword string) error
	LinkGoogleAccount(ctx context.Context, userID string, req *dto.LinkGoogleRequest) error
	UnlinkGoogleAccount(ctx context.Context, userID string) error
}

type authService struct {
	transactor          repositories.Transactor
	querier             repositories.RoleProfileQuerier
	userRepo            repositories.UserRepository
	refreshTokenRepo    repositories.RefreshTokenRepository
	jwtService          JWTService
	firebaseService     FirebaseService
	verificationService VerificationService
	twofaService        TwofaService
	producer            producers.UsuariosProducer
	loginAttempts       repositories.LoginAttemptRepository
}

func NewAuthService(
	transactor repositories.Transactor,
	querier repositories.RoleProfileQuerier,
	userRepo repositories.UserRepository,
	rtRepo repositories.RefreshTokenRepository,
	jwtService JWTService,
	fbService FirebaseService,
	opts ...any,
) AuthService {
	svc := &authService{
		transactor:       transactor,
		querier:          querier,
		userRepo:         userRepo,
		refreshTokenRepo: rtRepo,
		jwtService:       jwtService,
		firebaseService:  fbService,
	}
	for _, opt := range opts {
		if vs, ok := opt.(VerificationService); ok {
			svc.verificationService = vs
		}
		if prod, ok := opt.(producers.UsuariosProducer); ok {
			svc.producer = prod
		}
		if tfa, ok := opt.(TwofaService); ok {
			svc.twofaService = tfa
		}
		if la, ok := opt.(repositories.LoginAttemptRepository); ok {
			svc.loginAttempts = la
		}
	}
	return svc
}

// rolesDeRegistro son los roles que se pueden elegir en el registro
// público. role_admin y role_dev se crean solo desde Usuarios, con una
// cuenta de administrador (HU-01).
var rolesDeRegistro = map[string]bool{
	"role_participant": true,
	"role_volunteer":   true,
	"role_teacher":     true,
	"role_company":     true,
}

func (s *authService) validateRegisterInput(ctx context.Context, req *dto.RegisterRequest) (string, string, error) {
	normalizedEmail := utils.SanitizeEmail(req.Email)
	if normalizedEmail == "" || req.Password == "" || req.Role == "" {
		return "", "", errors.New("el correo electrónico, la contraseña y el rol son obligatorios")
	}

	if err := utils.ValidatePasswordComplexity(req.Password); err != nil {
		return "", "", err
	}
	if len(req.Password) > 72 {
		return "", "", errors.New("la contraseña no puede superar los 72 caracteres")
	}

	user, err := s.userRepo.FindByEmail(ctx, normalizedEmail)
	if err == nil && user != nil {
		return "", "", errors.New("ya existe una cuenta registrada con este correo electrónico")
	}

	roleID := req.Role
	if !strings.HasPrefix(roleID, "role_") {
		roleID = "role_" + roleID
	}
	if roleID == "role_participant" && !IsGmail(normalizedEmail) {
		return "", "", ErrParticipantGmail
	}
	if !rolesDeRegistro[roleID] {
		slog.Warn("security: register with a non public role", slog.String("event", "register_role_denied"), slog.String("role_id", roleID))
		return "", "", errors.New("el rol elegido no se puede usar para registrarse")
	}
	if roleID == "role_company" {
		cuit, ok := utils.NormalizeCUIT(req.Cuit)
		if !ok {
			return "", "", ErrCompanyCUIT
		}
		req.Cuit = cuit
	}
	return normalizedEmail, roleID, nil
}

func (s *authService) Register(ctx context.Context, req *dto.RegisterRequest) (resp *dto.LoginResponse, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("error crítico inesperado: %v", r)
		}
	}()

	normalizedEmail, roleID, err := s.validateRegisterInput(ctx, req)
	if err != nil {
		return nil, err
	}

	hashedPassword, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, errors.New("error al procesar la contraseña")
	}

	user := &models.User{
		UserID:          "usr-" + utils.GenerateRandomString(10),
		FirstName:       utils.SanitizeText(req.FirstName),
		LastName:        utils.SanitizeText(req.LastName),
		Email:           normalizedEmail,
		Phone:           utils.SanitizePhone(req.Phone),
		PasswordHash:    hashedPassword,
		RoleID:          roleID,
		Status:          "active",
		IsEmailVerified: false,
	}

	err = s.transactor.RunInTx(ctx, func(tx repositories.Tx) error {
		if err := tx.Create(user); err != nil {
			return errors.New("error al guardar los datos del usuario")
		}
		if err := s.createRoleProfileTx(tx, user.UserID, roleID, req.IsExternal, req.Cuit); err != nil {
			return errors.New("error al crear el perfil asociado al rol seleccionado")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if s.verificationService != nil {
		_ = s.verificationService.GenerateAndSendVerification(ctx, user)
	}
	if s.producer != nil {
		_ = s.producer.UsuarioCreado(ctx, user.UserID, user.RoleID)
	}

	// Sincronizar contadores de impacto en Cloudflare Workers KV y preferencias de notificaciones
	NewKVSyncService(s.userRepo).SyncImpactStatsAsync()
	NewNotificationSyncService().InitUserPreferencesAsync(user.UserID)

	return &dto.LoginResponse{
		Token:          "",
		RefreshToken:   "",
		User:           user,
		ApprovalStatus: "pending",
		UserStatus:     user.Status,
	}, nil
}

// CheckCredentials validates email and password and returns all accounts associated with the email.
// No token is issued at this step.
func (s *authService) CheckCredentials(ctx context.Context, req *dto.CheckCredentialsRequest) (resp *dto.CheckCredentialsResponse, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("error crítico inesperado: %v", r)
		}
	}()

	normalizedEmail := utils.SanitizeEmail(req.Email)
	if normalizedEmail == "" || req.Password == "" {
		return nil, errors.New("el correo electrónico y la contraseña son obligatorios")
	}

	users, err := s.userRepo.FindAllByEmail(ctx, normalizedEmail)
	if err != nil {
		return nil, errors.New("no existe ninguna cuenta registrada con este correo electrónico")
	}

	attemptKey := loginAttemptKey(normalizedEmail)
	if err := s.checkLoginLock(ctx, attemptKey); err != nil {
		return nil, err
	}

	// Validate password against the first account (all accounts with the same email share the same password hash)
	if !utils.CheckPasswordHash(req.Password, users[0].PasswordHash) {
		slog.Warn("security: failed login attempt", slog.String("event", "invalid_password"), slog.String("email_hash", utils.HashToken(normalizedEmail)))
		return nil, s.registerLoginFailure(ctx, attemptKey)
	}
	s.resetLoginFailures(ctx, attemptKey)

	twofaResp, twofaErr := s.handleTwofaChallenge(ctx, normalizedEmail, users, req.TrustedDevice, req.UserAgent)
	if twofaErr != nil {
		return nil, twofaErr
	}
	if twofaResp != nil {
		return twofaResp, nil
	}

	return s.buildCheckCredentialsResponse(ctx, normalizedEmail, users)
}

// CheckGoogleCredentials validates a Firebase ID token and returns available accounts linked to the Google account.
// Google login requires that an account with the email exists AND has a matching google_auth_id linked.
func (s *authService) CheckGoogleCredentials(ctx context.Context, req *dto.GoogleLoginRequest) (resp *dto.CheckCredentialsResponse, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("error crítico inesperado: %v", r)
		}
	}()

	fbToken, err := s.firebaseService.VerifyIDToken(ctx, req.IDToken)
	if err != nil {
		return nil, errors.New("el token de autenticación de Google es inválido o expiró")
	}

	email, ok := fbToken.Claims["email"].(string)
	if !ok || email == "" {
		return nil, errors.New("no se pudo obtener la dirección de correo electrónico desde Google")
	}

	googleAuthID := strings.TrimSpace(req.GoogleID)
	if googleAuthID == "" {
		googleAuthID = fbToken.UID
	}

	matchingUsers, err := s.resolveGoogleUsers(ctx, email, googleAuthID, fbToken.UID)
	if err != nil {
		return nil, err
	}

	twofaResp, twofaErr := s.handleTwofaChallenge(ctx, email, matchingUsers, req.TrustedDevice, req.UserAgent)
	if twofaErr != nil {
		return nil, twofaErr
	}
	if twofaResp != nil {
		return twofaResp, nil
	}

	return s.buildCheckCredentialsResponse(ctx, email, matchingUsers)
}

func (s *authService) resolveGoogleUsers(ctx context.Context, email, googleAuthID, fallbackUID string) ([]models.User, error) {
	matchingUsers := s.findUsersForGoogleAuth(ctx, googleAuthID, fallbackUID)
	if len(matchingUsers) > 0 {
		return matchingUsers, nil
	}

	users, _ := s.userRepo.FindAllByEmail(ctx, email)
	if len(users) == 0 {
		return nil, errors.New("no existe ninguna cuenta registrada con este correo electrónico. Debe registrarse primero")
	}
	slog.Warn("security: google login denied — google_auth_id not linked", slog.String("event", "google_auth_not_linked"), slog.String("email_hash", utils.HashToken(email)))
	return nil, errors.New("la cuenta de Google no está vinculada a este usuario. Debe vincularla desde la configuración de su cuenta")
}

func (s *authService) handleTwofaChallenge(ctx context.Context, email string, users []models.User, trustedDevice, userAgent string) (*dto.CheckCredentialsResponse, error) {
	if len(users) == 0 || !users[0].TwofaEnabled || s.twofaService == nil {
		return nil, nil
	}

	if trustedDevice != "" && s.twofaService.ValidateTrustedDeviceToken(trustedDevice, &users[0], userAgent) {
		return nil, nil
	}

	userIDs := make([]string, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.UserID)
	}

	twofaMethod := users[0].TwofaSeed
	if twofaMethod == "" {
		twofaMethod = "email"
	}

	nonce, err := s.twofaService.InitiateLoginChallenge(ctx, email, userIDs, twofaMethod)
	if err != nil {
		return nil, errors.New("error al iniciar el segundo factor de autenticación")
	}

	return &dto.CheckCredentialsResponse{
		RequiresTwofa:   true,
		TwofaMethod:     twofaMethod,
		TwofaNonce:      nonce,
		Email:           email,
		IsEmailVerified: users[0].IsEmailVerified,
	}, nil
}

func (s *authService) buildCheckCredentialsResponse(ctx context.Context, email string, users []models.User) (*dto.CheckCredentialsResponse, error) {
	accounts := s.buildAvailableAccounts(ctx, users)

	userIDs := make([]string, 0, len(accounts))
	for _, a := range accounts {
		userIDs = append(userIDs, a.UserID)
	}
	loginNonce, err := utils.GetNonceStore().Generate(userIDs, 2*time.Minute)
	if err != nil {
		return nil, errors.New("error generando sesión temporal, intente nuevamente")
	}

	return &dto.CheckCredentialsResponse{
		Accounts:        accounts,
		LoginNonce:      loginNonce,
		IsEmailVerified: areAllEmailsVerified(accounts),
		Email:           email,
	}, nil
}

func areAllEmailsVerified(accounts []dto.AvailableAccount) bool {
	if len(accounts) == 0 {
		return false
	}
	for _, a := range accounts {
		if !a.IsEmailVerified {
			return false
		}
	}
	return true
}

func (s *authService) findUsersForGoogleAuth(ctx context.Context, googleAuthID, fallbackUID string) []models.User {
	matchingUsers, err := s.userRepo.FindAllByGoogleID(ctx, googleAuthID)
	if err != nil || len(matchingUsers) == 0 {
		matchingUsers, _ = s.userRepo.FindAllByGoogleID(ctx, fallbackUID)
	}
	return matchingUsers
}

func (s *authService) buildAvailableAccounts(ctx context.Context, users []models.User) []dto.AvailableAccount {
	roleNames := map[string]string{
		"role_admin":       "Responsable",
		"role_dev":         "Desarrollador",
		"role_participant": "Participante",
		"role_company":     "Empresa",
		"role_teacher":     "Docente",
		"role_volunteer":   "Voluntario",
	}

	accounts := make([]dto.AvailableAccount, 0, len(users))
	for _, u := range users {
		roleName := roleNames[u.RoleID]
		if roleName == "" {
			roleName = u.RoleID
		}
		accounts = append(accounts, dto.AvailableAccount{
			UserID:          u.UserID,
			RoleID:          u.RoleID,
			RoleName:        roleName,
			Status:          u.Status,
			ApprovalStatus:  s.GetApprovalStatus(ctx, u.RoleID, u.UserID),
			IsEmailVerified: u.IsEmailVerified,
		})
	}
	return accounts
}

func (s *authService) validateUserAccess(ctx context.Context, user *models.User) (string, error) {
	if !user.IsEmailVerified {
		slog.Warn("security: login attempt with unverified email", slog.String("event", "email_not_verified"), slog.String("user_id", user.UserID))
		return "", ErrEmailNotVerified
	}

	approvalStatus := s.GetApprovalStatus(ctx, user.RoleID, user.UserID)
	if user.RoleID != "role_admin" && user.RoleID != "role_dev" {
		// HU-12 / HU-38: una cuenta rechazada recibe un aviso distinto de una pendiente.
		if approvalStatus == approvalStatusRejected {
			slog.Warn("security: login attempt on rejected account", slog.String("event", "account_rejected"), slog.String("user_id", user.UserID))
			return "", ErrAccountRejected
		}
		if !isApprovedStatus(approvalStatus) {
			slog.Warn("security: login attempt on unapproved account", slog.String("event", "account_pending_approval"), slog.String("user_id", user.UserID), slog.String("status", approvalStatus))
			return "", ErrAccountPendingApproval
		}
	}
	return approvalStatus, nil
}

func (s *authService) esDocenteExterno(ctx context.Context, user *models.User) bool {
	if user.RoleID != "role_teacher" {
		return false
	}
	externo, err := s.querier.GetIsExternal(ctx, user.UserID)
	return err == nil && externo
}

// Login is step 2: given a user_id, role_id and a valid login nonce, issue the JWT token.
func (s *authService) Login(ctx context.Context, req *dto.LoginRequest) (*dto.LoginResponse, error) {
	if req.UserID == "" || req.RoleID == "" {
		return nil, errors.New("el identificador de usuario y el rol son obligatorios")
	}

	// Validate and consume the single-use login nonce (A04: prevents Step 2 bypass)
	if !utils.GetNonceStore().Consume(req.LoginNonce, req.UserID) {
		slog.Warn("security: login step 2 rejected — invalid or expired nonce",
			slog.String("event", "invalid_login_nonce"),
			slog.String("user_id", req.UserID),
		)
		return nil, errors.New("la sesión de verificación expiró o es inválida. Por favor, iniciá sesión nuevamente")
	}

	user, err := s.userRepo.FindByID(ctx, req.UserID)
	if err != nil {
		return nil, errors.New("el usuario especificado no fue encontrado")
	}

	if user.RoleID != req.RoleID {
		slog.Warn("security: role mismatch on login step 2", slog.String("event", "role_mismatch"), slog.String("user_id", req.UserID), slog.String("requested_role", req.RoleID))
		return nil, errors.New("el rol seleccionado no corresponde a este usuario")
	}

	statusLower := strings.ToLower(strings.TrimSpace(user.Status))
	if statusLower != "active" {
		slog.Warn("security: login attempt on blocked account", slog.String("event", "account_blocked"), slog.String("user_id", user.UserID), slog.String("role_id", user.RoleID))
		return &dto.LoginResponse{
			User:       user,
			UserStatus: "blocked",
		}, nil
	}

	approvalStatus, err := s.validateUserAccess(ctx, user)
	if err != nil {
		return nil, err
	}

	accessToken, refreshToken, err := s.jwtService.GenerateTokenPair(user.UserID, user.RoleID, s.esDocenteExterno(ctx, user))
	if err != nil {
		return nil, errors.New("error generando token")
	}

	if err := s.saveRefreshToken(ctx, user.UserID, refreshToken); err != nil {
		return nil, errors.New("error al guardar sesión")
	}

	return &dto.LoginResponse{
		Token:          accessToken,
		RefreshToken:   refreshToken,
		User:           user,
		ApprovalStatus: approvalStatus,
		UserStatus:     user.Status,
	}, nil
}

func (s *authService) saveRefreshToken(ctx context.Context, userID, token string) error {
	tokenHash := utils.HashToken(token)
	rt := &models.RefreshToken{
		RefreshTokenID: "rt-" + utils.GenerateRandomString(16),
		UserID:         userID,
		TokenHash:      tokenHash,
		ExpiresAt:      time.Now().Add(7 * 24 * time.Hour),
	}
	_ = s.refreshTokenRepo.RevokeAllForUser(ctx, userID)

	go func(c context.Context) {
		_ = s.refreshTokenRepo.DeleteExpired(c)
	}(context.WithoutCancel(ctx))

	return s.refreshTokenRepo.Create(ctx, rt)
}

// isExternal solo se usa con role_teacher (docente externo); cuit, con
// role_company (ya validado en validateRegisterInput).
func (s *authService) createRoleProfileTx(tx repositories.Tx, userID, roleID string, isExternal bool, cuit string) error {
	status := "pending"
	switch roleID {
	case "role_company":
		return tx.Create(&models.Company{
			CompanyID:      "comp-" + utils.GenerateRandomString(10),
			UserID:         userID,
			Cuit:           cuit,
			ApprovalStatus: status,
		})
	case "role_participant":
		return tx.Create(&models.Participant{
			ParticipantID:  "part-" + utils.GenerateRandomString(10),
			UserID:         userID,
			ApprovalStatus: status,
		})
	case "role_teacher":
		return tx.Create(&models.Teacher{
			TeacherID:      "tech-" + utils.GenerateRandomString(10),
			UserID:         userID,
			IsExternal:     isExternal,
			ApprovalStatus: status,
		})
	case "role_volunteer":
		return tx.Create(&models.Volunteer{
			VolunteerID:    "vol-" + utils.GenerateRandomString(10),
			UserID:         userID,
			ApprovalStatus: status,
		})
	default:
		return nil
	}
}

func (s *authService) GetApprovalStatus(ctx context.Context, roleID, userID string) string {
	if s.querier == nil {
		return "approved"
	}

	var status string
	var tableName string

	switch roleID {
	case "role_teacher":
		tableName = "teachers"
	case "role_volunteer":
		tableName = "volunteers"
	case "role_participant":
		tableName = "participants"
	case "role_company":
		tableName = "companies"
	default:
		return "approved"
	}

	status, err := s.querier.GetApprovalStatus(ctx, tableName, userID)
	if err != nil || status == "" {
		return "approved"
	}
	return status
}

func (s *authService) GetMyProfile(ctx context.Context, roleID, userID string) (map[string]interface{}, error) {
	return s.GetUserProfile(ctx, userID)
}

func (s *authService) GetUserProfile(ctx context.Context, userID string) (map[string]interface{}, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, errors.New("usuario no encontrado")
	}

	if reqRole, ok := ctx.Value(middlewares.RoleIDKey).(string); ok && reqRole != "" {
		if reqRole != "role_admin" && reqRole != "role_dev" {
			reqUserID, _ := ctx.Value(middlewares.UserIDKey).(string)
			isSelf := reqUserID != "" && user.UserID == reqUserID
			isVolunteerViewingParticipant := reqRole == "role_volunteer" && user.RoleID == "role_participant"
			if !isSelf && !isVolunteerViewingParticipant {
				return nil, ErrForbiddenProfileAccess
			}
		}
	}

	profile := map[string]interface{}{
		"user": map[string]interface{}{
			"user_id":           user.UserID,
			"first_name":        user.FirstName,
			"last_name":         user.LastName,
			"email":             user.Email,
			"phone":             user.Phone,
			"created_at":        user.CreatedAt,
			"role_id":           user.RoleID,
			"status":            user.Status,
			"google_auth_id":    user.GoogleAuthID,
			"image_url":         user.ImageURL,
			"is_email_verified": user.IsEmailVerified,
			"twofa_enabled":     user.TwofaEnabled,
			"twofa_method":      user.TwofaSeed,
		},
	}

	s.appendRoleDataToProfile(ctx, profile, user.RoleID, userID)

	return profile, nil
}

func (s *authService) appendRoleDataToProfile(ctx context.Context, profile map[string]interface{}, roleID, userID string) {
	if s.querier == nil {
		return
	}

	var tableName string
	switch roleID {
	case "role_teacher":
		tableName = "teachers"
	case "role_volunteer":
		tableName = "volunteers"
	case "role_participant":
		tableName = "participants"
	case "role_company":
		tableName = "companies"
	default:
		return
	}

	roleData, err := s.querier.GetRoleData(ctx, tableName, userID)
	if err != nil {
		return
	}

	s.resolveApproverName(ctx, roleData)
	profile["role_data"] = roleData

	if uMap, ok := profile["user"].(map[string]interface{}); ok {
		if img, ok := roleData["image_url"].(string); ok && img != "" {
			uMap["image_url"] = img
		}
	}
}

func (s *authService) resolveApproverName(ctx context.Context, roleData map[string]interface{}) {
	approverIDRaw, ok := roleData["approved_by"]
	if !ok || approverIDRaw == nil {
		return
	}

	approverID, ok := approverIDRaw.(string)
	if !ok || approverID == "" {
		return
	}

	approver, err := s.userRepo.FindByID(ctx, approverID)
	if err == nil {
		roleData["approved_by"] = fmt.Sprintf("%s %s", approver.FirstName, approver.LastName)
	}
}

func (s *authService) UpdateMyPassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return errors.New("usuario no encontrado")
	}

	if user.PasswordHash == "" {
		return errors.New("la cuenta no tiene contraseña configurada (quizás fue creada con Google)")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("la contraseña actual es incorrecta")
	}

	hashedPassword, err := utils.HashPassword(newPassword)
	if err != nil {
		return errors.New("error al encriptar la nueva contraseña")
	}

	user.PasswordHash = hashedPassword
	if err := s.userRepo.Update(ctx, user); err != nil {
		return errors.New("error al guardar la nueva contraseña")
	}

	return nil
}

func (s *authService) LinkGoogleAccount(ctx context.Context, userID string, req *dto.LinkGoogleRequest) error {
	fbToken, err := s.firebaseService.VerifyIDToken(ctx, req.IDToken)
	if err != nil {
		return errors.New("el token de autenticación de Google es inválido o expiró")
	}

	googleAuthID := strings.TrimSpace(req.GoogleID)
	if googleAuthID == "" {
		googleAuthID = fbToken.UID
	}

	currentUser, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return errors.New("usuario no encontrado")
	}

	allUsers, _ := s.userRepo.FindAll(ctx)
	for _, u := range allUsers {
		if u.GoogleAuthID == googleAuthID && u.Email != currentUser.Email {
			return errors.New("esta cuenta de Google ya está vinculada a otro usuario")
		}
	}

	users, err := s.userRepo.FindAllByEmail(ctx, currentUser.Email)
	if err != nil {
		return errors.New("error al obtener las cuentas del usuario")
	}

	for i := range users {
		users[i].GoogleAuthID = googleAuthID
		if err := s.userRepo.Update(ctx, &users[i]); err != nil {
			return errors.New("error al vincular la cuenta de Google")
		}
	}

	return nil
}

func (s *authService) UnlinkGoogleAccount(ctx context.Context, userID string) error {
	currentUser, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return errors.New("usuario no encontrado")
	}

	users, err := s.userRepo.FindAllByEmail(ctx, currentUser.Email)
	if err != nil {
		return errors.New("error al obtener las cuentas del usuario")
	}

	hasPassword := false
	for _, u := range users {
		if strings.TrimSpace(u.PasswordHash) != "" {
			hasPassword = true
			break
		}
	}

	if !hasPassword {
		return errors.New("no podés desvincular la cuenta de Google porque no tenés una contraseña configurada")
	}

	for i := range users {
		users[i].GoogleAuthID = ""
		if err := s.userRepo.Update(ctx, &users[i]); err != nil {
			return errors.New("error al desvincular la cuenta de Google")
		}
	}

	return nil
}

package controllers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"auth/api/proto/authpb"
	"auth/internal/middlewares"
	"auth/internal/repositories"
	"auth/internal/services"
	"auth/internal/utils"
)

// serviceCtx marca una llamada gRPC como interna: en gRPC no viaja el usuario original,
// así que se lee con permisos de sistema (quien llama ya validó al usuario).
func serviceCtx(ctx context.Context) context.Context {
	return context.WithValue(ctx, middlewares.RoleIDKey, "role_dev")
}

type GrpcAuthController struct {
	authpb.UnimplementedAuthServiceServer
	participantService  services.ParticipantService
	companyService      services.CompanyService
	userService         services.UserService
	directoryService    services.ParticipantDirectoryService
	deviceRepo          repositories.DeviceRepository
	verificationService services.VerificationService
	recoveryService     services.PasswordRecoveryService
	twofaService        services.TwofaService
}

func (c *GrpcAuthController) SetLinkIssuers(v services.VerificationService, r services.PasswordRecoveryService, t ...services.TwofaService) {
	c.verificationService = v
	c.recoveryService = r
	if len(t) > 0 {
		c.twofaService = t[0]
	}
}

func NewGrpcAuthController(
	participantService services.ParticipantService,
	companyService services.CompanyService,
	userService services.UserService,
	directoryService services.ParticipantDirectoryService,
	deviceRepo ...repositories.DeviceRepository,
) *GrpcAuthController {
	var repo repositories.DeviceRepository
	if len(deviceRepo) > 0 {
		repo = deviceRepo[0]
	}
	return &GrpcAuthController{
		participantService: participantService,
		companyService:     companyService,
		userService:        userService,
		directoryService:   directoryService,
		deviceRepo:         repo,
	}
}

func (c *GrpcAuthController) GetParticipant(ctx context.Context, req *authpb.GetParticipantRequest) (*authpb.GetParticipantResponse, error) {
	if req.ParticipantId == "" {
		return nil, status.Error(codes.InvalidArgument, "participant_id is required")
	}

	participant, err := c.participantService.GetParticipantByID(ctx, req.ParticipantId)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if participant == nil {
		return nil, status.Error(codes.NotFound, "participant not found")
	}

	return &authpb.GetParticipantResponse{
		Id:             participant.ParticipantID,
		UserId:         participant.UserID,
		ApprovalStatus: participant.ApprovalStatus,
		Dni:            participant.DNI,
	}, nil
}

func (c *GrpcAuthController) GetCompany(ctx context.Context, req *authpb.GetCompanyRequest) (*authpb.GetCompanyResponse, error) {
	if req.CompanyId == "" {
		return nil, status.Error(codes.InvalidArgument, "company_id is required")
	}

	company, err := c.companyService.GetCompanyByID(ctx, req.CompanyId)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if company == nil {
		return nil, status.Error(codes.NotFound, "company not found")
	}

	user, err := c.userService.GetUserByID(serviceCtx(ctx), company.UserID)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.GetCompanyResponse{
		CompanyId:      company.CompanyID,
		UserId:         company.UserID,
		BusinessName:   company.BusinessName,
		Cuit:           company.Cuit,
		ApprovalStatus: company.ApprovalStatus,
		UserEmail:      user.Email,
		UserPhone:      user.Phone,
		UserStatus:     user.Status,
	}, nil
}

func (c *GrpcAuthController) GetParticipantProfile(ctx context.Context, req *authpb.GetParticipantProfileRequest) (*authpb.ParticipantProfile, error) {
	var (
		row *repositories.ParticipantProfileRow
		err error
	)
	switch lookup := req.GetLookup().(type) {
	case *authpb.GetParticipantProfileRequest_ParticipantId:
		row, err = c.directoryService.GetProfileByParticipantID(ctx, lookup.ParticipantId)
	case *authpb.GetParticipantProfileRequest_UserId:
		row, err = c.directoryService.GetProfileByUserID(ctx, lookup.UserId)
	default:
		return nil, status.Error(codes.InvalidArgument, "participant_id or user_id is required")
	}
	if err != nil {
		return nil, directoryError(err)
	}
	return toParticipantProfile(row), nil
}

func (c *GrpcAuthController) SearchParticipants(ctx context.Context, req *authpb.SearchParticipantsRequest) (*authpb.SearchParticipantsResponse, error) {
	rows, err := c.directoryService.SearchParticipants(ctx, req.GetQuery(), int(req.GetLimit()))
	if err != nil {
		return nil, directoryError(err)
	}
	out := make([]*authpb.ParticipantProfile, 0, len(rows))
	for i := range rows {
		out = append(out, toParticipantProfile(&rows[i]))
	}
	return &authpb.SearchParticipantsResponse{Participants: out}, nil
}

func (c *GrpcAuthController) GetUsersByIDs(ctx context.Context, req *authpb.GetUsersByIDsRequest) (*authpb.GetUsersByIDsResponse, error) {
	rows, err := c.directoryService.GetUserSummaries(ctx, req.GetUserIds())
	if err != nil {
		return nil, directoryError(err)
	}
	out := make([]*authpb.UserSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, &authpb.UserSummary{
			UserId:    row.UserID,
			FirstName: row.FirstName,
			LastName:  row.LastName,
		})
	}
	return &authpb.GetUsersByIDsResponse{Users: out}, nil
}


func toParticipantProfile(row *repositories.ParticipantProfileRow) *authpb.ParticipantProfile {
	birthdate := ""
	if !row.Birthdate.IsZero() {
		birthdate = row.Birthdate.Format("2006-01-02")
	}
	return &authpb.ParticipantProfile{
		ParticipantId:  row.ParticipantID,
		UserId:         row.UserID,
		FirstName:      row.FirstName,
		LastName:       row.LastName,
		Birthdate:      birthdate,
		ApprovalStatus: row.ApprovalStatus,
	}
}

func directoryError(err error) error {
	switch {
	case errors.Is(err, services.ErrInvalidDirectoryRequest):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, repositories.ErrParticipantProfileNotFound):
		return status.Error(codes.NotFound, "participant not found")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

const errUserIDRequired = "user_id is required"

func (c *GrpcAuthController) GetUserDeviceTokens(ctx context.Context, req *authpb.GetUserDeviceTokensRequest) (*authpb.GetUserDeviceTokensResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, errUserIDRequired)
	}
	if c.deviceRepo == nil {
		return &authpb.GetUserDeviceTokensResponse{Tokens: []string{}}, nil
	}

	tokens, err := c.deviceRepo.GetUserTokens(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.GetUserDeviceTokensResponse{Tokens: tokens}, nil
}

func (c *GrpcAuthController) RevokeDeviceTokens(ctx context.Context, req *authpb.RevokeDeviceTokensRequest) (*authpb.RevokeDeviceTokensResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, errUserIDRequired)
	}
	if len(req.Tokens) == 0 || c.deviceRepo == nil {
		return &authpb.RevokeDeviceTokensResponse{RevokedCount: 0}, nil
	}

	if err := c.deviceRepo.DeleteDeviceTokens(ctx, req.UserId, req.Tokens); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.RevokeDeviceTokensResponse{RevokedCount: int32(len(req.Tokens))}, nil
}

func (c *GrpcAuthController) GetCampaignRecipients(ctx context.Context, _ *authpb.GetCampaignRecipientsRequest) (*authpb.GetCampaignRecipientsResponse, error) {
	users, err := c.userService.GetCampaignEligibleUsers(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*authpb.CampaignRecipient, 0, len(users))
	for _, u := range users {
		out = append(out, &authpb.CampaignRecipient{
			UserId:          u.UserID,
			Email:           u.Email,
			FirstName:       u.FirstName,
			LastName:        u.LastName,
			IsEmailVerified: u.IsEmailVerified,
		})
	}
	return &authpb.GetCampaignRecipientsResponse{Recipients: out}, nil
}

func (c *GrpcAuthController) CheckUserEmailVerified(ctx context.Context, req *authpb.CheckUserEmailVerifiedRequest) (*authpb.CheckUserEmailVerifiedResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, errUserIDRequired)
	}
	verified, err := c.userService.IsEmailVerified(ctx, req.UserId)
	if err != nil {
		return &authpb.CheckUserEmailVerifiedResponse{IsVerified: false}, nil
	}
	return &authpb.CheckUserEmailVerifiedResponse{IsVerified: verified}, nil
}

func (c *GrpcAuthController) GetUserContact(ctx context.Context, req *authpb.GetUserContactRequest) (*authpb.GetUserContactResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, errUserIDRequired)
	}
	user, err := c.userService.GetUserContactByID(serviceCtx(ctx), req.UserId)
	if err != nil {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	return &authpb.GetUserContactResponse{
		UserId:          user.UserID,
		Email:           user.Email,
		FirstName:       user.FirstName,
		LastName:        user.LastName,
		IsEmailVerified: user.IsEmailVerified,
	}, nil
}

func (c *GrpcAuthController) GetActiveUserIDsByRoles(ctx context.Context, req *authpb.GetActiveUserIDsByRolesRequest) (*authpb.GetActiveUserIDsByRolesResponse, error) {
	if req == nil || len(req.RoleIds) == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_ids cannot be empty")
	}
	ids, err := c.userService.GetActiveUserIDsByRoles(serviceCtx(ctx), req.RoleIds)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.GetActiveUserIDsByRolesResponse{UserIds: ids}, nil
}

func (c *GrpcAuthController) IssueActionLink(ctx context.Context, req *authpb.IssueActionLinkRequest) (*authpb.IssueActionLinkResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	var actionURL string
	var err error

	switch req.Type {
	case "cuenta_aprobada":
		actionURL = resolveAccountApprovedURL()
	case "verificacion":
		actionURL, err = c.issueVerificationLink(ctx, req)
	case "recuperacion_password":
		actionURL, err = c.issueRecoveryLink(ctx, req)
	case "two_factor_code":
		actionURL, err = c.issueTwoFactorCode(ctx, req.UserId)
	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported action link type: %s", req.Type)
	}

	if err != nil {
		return nil, err
	}
	return &authpb.IssueActionLinkResponse{ActionUrl: actionURL}, nil
}

func (c *GrpcAuthController) issueVerificationLink(ctx context.Context, req *authpb.IssueActionLinkRequest) (string, error) {
	if c.verificationService == nil {
		return "", status.Error(codes.Unimplemented, "verification service not configured")
	}
	link, err := c.verificationService.IssueActionLink(ctx, req.RequestId, req.UserId)
	if err != nil {
		return "", status.Errorf(codes.Internal, "failed to issue verification link: %v", err)
	}
	return link, nil
}

func (c *GrpcAuthController) issueRecoveryLink(ctx context.Context, req *authpb.IssueActionLinkRequest) (string, error) {
	if c.recoveryService == nil {
		return "", status.Error(codes.Unimplemented, "recovery service not configured")
	}
	link, err := c.recoveryService.IssueActionLink(ctx, req.RequestId, req.UserId)
	if err != nil {
		return "", status.Errorf(codes.Internal, "failed to issue recovery link: %v", err)
	}
	return link, nil
}

func (c *GrpcAuthController) issueTwoFactorCode(ctx context.Context, userID string) (string, error) {
	if c.twofaService == nil {
		return "", status.Error(codes.Unimplemented, "twofa service not configured")
	}
	user, err := c.userService.GetUserByID(serviceCtx(ctx), userID)
	if err != nil {
		return "", status.Errorf(codes.NotFound, "user not found: %v", err)
	}
	code := c.twofaService.GetActiveCodeForEmail(user.Email)
	if code == "" {
		return "", status.Error(codes.NotFound, "no active 2FA code found for user")
	}
	return code, nil
}

func resolveAccountApprovedURL() string {
	return fmt.Sprintf("%s/login", utils.ResolveFrontendURL())
}

func (c *GrpcAuthController) ListParticipants(ctx context.Context, _ *authpb.ListParticipantsRequest) (*authpb.ListParticipantsResponse, error) {
	participants, err := c.participantService.GetAllParticipants(serviceCtx(ctx))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*authpb.GetParticipantResponse, 0, len(participants))
	for _, p := range participants {
		out = append(out, &authpb.GetParticipantResponse{
			Id:             p.ParticipantID,
			UserId:         p.UserID,
			ApprovalStatus: p.ApprovalStatus,
			Dni:            p.DNI,
		})
	}
	return &authpb.ListParticipantsResponse{Participants: out}, nil
}

func (c *GrpcAuthController) ListUsers(ctx context.Context, _ *authpb.ListUsersRequest) (*authpb.GetUsersByIDsResponse, error) {
	users, err := c.userService.GetAllUsers(serviceCtx(ctx))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*authpb.UserSummary, 0, len(users))
	for _, u := range users {
		out = append(out, &authpb.UserSummary{
			UserId:    u.UserID,
			FirstName: u.FirstName,
			LastName:  u.LastName,
		})
	}
	return &authpb.GetUsersByIDsResponse{Users: out}, nil
}

func (c *GrpcAuthController) GetParticipantsHistory(ctx context.Context, _ *authpb.GetParticipantsHistoryRequest) (*authpb.GetParticipantsHistoryResponse, error) {
	rows, err := c.userService.GetParticipantsHistory(serviceCtx(ctx))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	items := make([]*authpb.ParticipantHistoryItem, 0, len(rows))
	for _, r := range rows {
		item := &authpb.ParticipantHistoryItem{
			UserId:         r.UserID,
			Status:         r.Status,
			ApprovalStatus: r.ApprovalStatus,
			CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
		}
		if r.ApprovalDate != nil && !r.ApprovalDate.IsZero() {
			item.ApprovalDate = r.ApprovalDate.UTC().Format(time.RFC3339)
		}
		if r.DeletedAt != nil && !r.DeletedAt.IsZero() {
			item.DeletedAt = r.DeletedAt.UTC().Format(time.RFC3339)
		}
		items = append(items, item)
	}
	return &authpb.GetParticipantsHistoryResponse{Items: items}, nil
}

func (c *GrpcAuthController) GetActiveStaffCounts(ctx context.Context, _ *authpb.GetActiveStaffCountsRequest) (*authpb.GetActiveStaffCountsResponse, error) {
	counts, err := c.userService.GetActiveStaffCounts(serviceCtx(ctx))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.GetActiveStaffCountsResponse{
		Empresas:    int32(counts.Empresas),    // #nosec G115 -- active counts fit comfortably in int32.
		Docentes:    int32(counts.Docentes),    // #nosec G115
		Voluntarios: int32(counts.Voluntarios), // #nosec G115
	}, nil
}


package services

import (
	"context"
	"time"

	"buenvivir/dashboard/api/proto/authpb"
	"buenvivir/dashboard/api/proto/educationpb"
	"buenvivir/dashboard/api/proto/humanpromotionpb"
	"buenvivir/dashboard/api/proto/laborpb"
	"buenvivir/dashboard/internal/clients"
	"buenvivir/dashboard/internal/models"
)

const (
	serviceNameAuth      = "autenticación"
	serviceNameEducation = "educación"
)

type grpcDashboardService struct {
	auth      authpb.AuthServiceClient
	education educationpb.EducationServiceClient
	labor     laborpb.LaborServiceClient
	promocion humanpromotionpb.HumanPromotionServiceClient
	timeout   time.Duration
}

// NewGRPCDashboardService aggregates dashboard indicators from upstream services exclusively over gRPC.
func NewGRPCDashboardService(
	auth authpb.AuthServiceClient,
	education educationpb.EducationServiceClient,
	labor laborpb.LaborServiceClient,
	promocion humanpromotionpb.HumanPromotionServiceClient,
	timeout time.Duration,
) DashboardService {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &grpcDashboardService{
		auth:      auth,
		education: education,
		labor:     labor,
		promocion: promocion,
		timeout:   timeout,
	}
}

func (s *grpcDashboardService) Participantes(ctx context.Context, _ clients.Credentials) ([]models.Participante, error) {
	if s.auth == nil {
		return nil, &clients.UpstreamError{Service: serviceNameAuth, Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.auth.GetParticipantsHistory(callCtx, &authpb.GetParticipantsHistoryRequest{})
	if err != nil {
		return nil, &clients.UpstreamError{Service: serviceNameAuth, Err: err}
	}
	out := make([]models.Participante, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		h := models.ParticipantHistory{
			UserID:         item.GetUserId(),
			Status:         item.GetStatus(),
			ApprovalStatus: item.GetApprovalStatus(),
			ApprovalDate:   parseOptionalRFC3339(item.GetApprovalDate()),
			CreatedAt:      parseRFC3339(item.GetCreatedAt()),
			UpdatedAt:      parseRFC3339(item.GetUpdatedAt()),
			DeletedAt:      parseOptionalRFC3339(item.GetDeletedAt()),
		}
		if p, ok := MapParticipante(h); ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *grpcDashboardService) Equipo(ctx context.Context, _ clients.Credentials) (models.Equipo, error) {
	if s.auth == nil {
		return models.Equipo{}, &clients.UpstreamError{Service: serviceNameAuth, Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.auth.GetActiveStaffCounts(callCtx, &authpb.GetActiveStaffCountsRequest{})
	if err != nil {
		return models.Equipo{}, &clients.UpstreamError{Service: serviceNameAuth, Err: err}
	}
	return models.Equipo{
		Empresas:    int(resp.GetEmpresas()),
		Docentes:    int(resp.GetDocentes()),
		Voluntarios: int(resp.GetVoluntarios()),
	}, nil
}

func (s *grpcDashboardService) Areas(ctx context.Context, _ clients.Credentials) ([]models.Area, error) {
	if s.education == nil {
		return nil, &clients.UpstreamError{Service: serviceNameEducation, Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.education.ListTrainingAreas(callCtx, &educationpb.ListTrainingAreasRequest{})
	if err != nil {
		return nil, &clients.UpstreamError{Service: serviceNameEducation, Err: err}
	}
	out := make([]models.Area, 0, len(resp.GetAreas()))
	for _, a := range resp.GetAreas() {
		out = append(out, models.Area{ID: a.GetId(), Nombre: a.GetName()})
	}
	return out, nil
}

func (s *grpcDashboardService) Cursos(ctx context.Context, _ clients.Credentials) ([]models.Curso, error) {
	if s.education == nil {
		return nil, &clients.UpstreamError{Service: serviceNameEducation, Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.education.ListCoursesWithActivities(callCtx, &educationpb.ListCoursesWithActivitiesRequest{})
	if err != nil {
		return nil, &clients.UpstreamError{Service: serviceNameEducation, Err: err}
	}
	out := make([]models.Curso, 0, len(resp.GetCourses()))
	for _, c := range resp.GetCourses() {
		acts := make([]models.Actividad, 0, len(c.GetActividades()))
		for _, a := range c.GetActividades() {
			acts = append(acts, models.Actividad{
				ID:    a.GetId(),
				Fecha: parseRFC3339(a.GetFecha()),
			})
		}
		out = append(out, models.Curso{
			ID:            c.GetId(),
			Titulo:        c.GetTitle(),
			AreaID:        c.GetAreaId(),
			Estado:        c.GetEstado(),
			FechaCreacion: parseRFC3339(c.GetCreatedAt()),
			Actividades:   acts,
		})
	}
	return out, nil
}

func (s *grpcDashboardService) Habilidades(ctx context.Context, _ clients.Credentials) ([]models.ParticipanteHabilidad, error) {
	if s.education == nil {
		return nil, &clients.UpstreamError{Service: serviceNameEducation, Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.education.ListGrantedSkillsDetailed(callCtx, &educationpb.ListGrantedSkillsDetailedRequest{})
	if err != nil {
		return nil, &clients.UpstreamError{Service: serviceNameEducation, Err: err}
	}
	out := make([]models.ParticipanteHabilidad, 0, len(resp.GetSkills()))
	for _, g := range resp.GetSkills() {
		out = append(out, models.ParticipanteHabilidad{
			ID:             g.GetParticipanteId() + "_" + g.GetHabilidadId(),
			ParticipanteID: g.GetParticipanteId(),
			CursoID:        g.GetCursoId(),
			AreaID:         g.GetAreaId(),
			Origen:         g.GetOrigen(),
			Estado:         "aceptada",
			Fecha:          parseRFC3339(g.GetFecha()),
		})
	}
	return out, nil
}

func (s *grpcDashboardService) Promocion(ctx context.Context, _ clients.Credentials) (models.Promocion, error) {
	if s.promocion == nil {
		return models.Promocion{}, &clients.UpstreamError{Service: "promoción humana", Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.promocion.GetIndicators(callCtx, &humanpromotionpb.GetIndicatorsRequest{})
	if err != nil {
		return models.Promocion{}, &clients.UpstreamError{Service: "promoción humana", Err: err}
	}
	out := models.Promocion{
		Fichas: make([]models.FichaPromocion, 0, len(resp.GetFichas())),
		Hitos:  make([]models.HitoPromocion, 0, len(resp.GetHitos())),
	}
	for _, f := range resp.GetFichas() {
		estado := "activa"
		if f.GetEstado() == "baja" {
			estado = "baja"
		}
		out.Fichas = append(out.Fichas, models.FichaPromocion{
			ID:             f.GetId(),
			ParticipanteID: f.GetParticipanteId(),
			Estado:         estado,
			FechaAlta:      parseRFC3339(f.GetCreadaEn()),
			FechaBaja:      parseOptionalRFC3339(f.GetFechaBaja()),
		})
	}
	for _, h := range resp.GetHitos() {
		out.Hitos = append(out.Hitos, models.HitoPromocion{
			ParticipanteID: h.GetParticipanteId(),
			Fecha:          h.GetFecha(),
		})
	}
	return out, nil
}

func (s *grpcDashboardService) Postulaciones(ctx context.Context, _ clients.Credentials) ([]models.Postulacion, error) {
	if s.labor == nil {
		return nil, &clients.UpstreamError{Service: "inserción laboral", Err: clients.ErrNoConfigurado}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	resp, err := s.labor.ListApplicationsSummary(callCtx, &laborpb.ListApplicationsSummaryRequest{})
	if err != nil {
		return nil, &clients.UpstreamError{Service: "inserción laboral", Err: err}
	}
	out := make([]models.Postulacion, 0, len(resp.GetApplications()))
	for _, a := range resp.GetApplications() {
		out = append(out, MapPostulacion(models.JobApplication{
			ID:              a.GetId(),
			ParticipantID:   a.GetParticipantId(),
			Status:          a.GetStatus(),
			ApplicationDate: parseRFC3339(a.GetApplicationDate()),
			UpdatedAt:       parseRFC3339(a.GetUpdatedAt()),
		}))
	}
	return out, nil
}

func parseRFC3339(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, raw)
	return t
}

func parseOptionalRFC3339(raw string) *time.Time {
	if raw == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil
	}
	return &t
}

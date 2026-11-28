package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc"

	"buenvivir/dashboard/api/proto/authpb"
	"buenvivir/dashboard/api/proto/educationpb"
	"buenvivir/dashboard/api/proto/humanpromotionpb"
	"buenvivir/dashboard/api/proto/laborpb"
	"buenvivir/dashboard/internal/clients"
	"buenvivir/dashboard/internal/services"
)

type fakeAuthGRPC struct {
	authpb.AuthServiceClient
	history *authpb.GetParticipantsHistoryResponse
	counts  *authpb.GetActiveStaffCountsResponse
}

func (f fakeAuthGRPC) GetParticipantsHistory(_ context.Context, _ *authpb.GetParticipantsHistoryRequest, _ ...grpc.CallOption) (*authpb.GetParticipantsHistoryResponse, error) {
	return f.history, nil
}
func (f fakeAuthGRPC) GetActiveStaffCounts(_ context.Context, _ *authpb.GetActiveStaffCountsRequest, _ ...grpc.CallOption) (*authpb.GetActiveStaffCountsResponse, error) {
	return f.counts, nil
}

type fakeEduGRPC struct {
	educationpb.EducationServiceClient
}

func (fakeEduGRPC) ListTrainingAreas(_ context.Context, _ *educationpb.ListTrainingAreasRequest, _ ...grpc.CallOption) (*educationpb.ListTrainingAreasResponse, error) {
	return &educationpb.ListTrainingAreasResponse{Areas: []*educationpb.TrainingAreaItem{{Id: "a1", Name: "Cocina"}}}, nil
}
func (fakeEduGRPC) ListCoursesWithActivities(_ context.Context, _ *educationpb.ListCoursesWithActivitiesRequest, _ ...grpc.CallOption) (*educationpb.ListCoursesWithActivitiesResponse, error) {
	return &educationpb.ListCoursesWithActivitiesResponse{Courses: []*educationpb.CourseSummaryItem{{
		Id: "c1", Title: "Panadería", AreaId: "a1", Estado: "activo", CreatedAt: "2026-01-01T00:00:00Z",
		Actividades: []*educationpb.ActivitySummaryItem{{Id: "act1", Fecha: "2026-02-01T00:00:00Z"}},
	}}}, nil
}
func (fakeEduGRPC) ListGrantedSkillsDetailed(_ context.Context, _ *educationpb.ListGrantedSkillsDetailedRequest, _ ...grpc.CallOption) (*educationpb.ListGrantedSkillsDetailedResponse, error) {
	return &educationpb.ListGrantedSkillsDetailedResponse{Skills: []*educationpb.GrantedSkillDetailedItem{{
		ParticipanteId: "p1", HabilidadId: "h1", CursoId: "c1", AreaId: "a1", Origen: "actividad", Fecha: "2026-02-02T00:00:00Z",
	}}}, nil
}

type fakeHPGRPC struct {
	humanpromotionpb.HumanPromotionServiceClient
}

func (fakeHPGRPC) GetIndicators(_ context.Context, _ *humanpromotionpb.GetIndicatorsRequest, _ ...grpc.CallOption) (*humanpromotionpb.GetIndicatorsResponse, error) {
	return &humanpromotionpb.GetIndicatorsResponse{
		Fichas: []*humanpromotionpb.FichaIndicatorItem{{Id: "f1", ParticipanteId: "p1", Estado: "activa", CreadaEn: "2026-01-10T00:00:00Z"}},
		Hitos:  []*humanpromotionpb.HitoIndicatorItem{{ParticipanteId: "p1", Fecha: "2026-02-05"}},
	}, nil
}

type fakeLaborGRPC struct {
	laborpb.LaborServiceClient
}

func (fakeLaborGRPC) ListApplicationsSummary(_ context.Context, _ *laborpb.ListApplicationsSummaryRequest, _ ...grpc.CallOption) (*laborpb.ListApplicationsSummaryResponse, error) {
	return &laborpb.ListApplicationsSummaryResponse{Applications: []*laborpb.ApplicationSummaryItem{{
		Id: "app1", ParticipantId: "p1", Status: "Aceptado", ApplicationDate: "2026-02-01T00:00:00Z", UpdatedAt: "2026-02-10T00:00:00Z",
	}}}, nil
}

func TestGRPCDashboardService_AggregatesAllUpstreams(t *testing.T) {
	// Arrange
	svc := services.NewGRPCDashboardService(
		fakeAuthGRPC{
			history: &authpb.GetParticipantsHistoryResponse{Items: []*authpb.ParticipantHistoryItem{{
				UserId: "u1", Status: "active", ApprovalStatus: "approved", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-02T00:00:00Z",
			}}},
			counts: &authpb.GetActiveStaffCountsResponse{Empresas: 3, Docentes: 5, Voluntarios: 7},
		},
		fakeEduGRPC{},
		fakeLaborGRPC{},
		fakeHPGRPC{},
		5*time.Second,
	)

	// Act & Assert
	ctx := context.Background()
	ps, err := svc.Participantes(ctx, clients.Credentials{})
	if err != nil || len(ps) != 1 || ps[0].ID != "u1" {
		t.Fatalf("Participantes: %+v err=%v", ps, err)
	}
	eq, err := svc.Equipo(ctx, clients.Credentials{})
	if err != nil || eq.Empresas != 3 || eq.Docentes != 5 || eq.Voluntarios != 7 {
		t.Fatalf("Equipo: %+v err=%v", eq, err)
	}
	areas, err := svc.Areas(ctx, clients.Credentials{})
	if err != nil || len(areas) != 1 || areas[0].Nombre != "Cocina" {
		t.Fatalf("Areas: %+v err=%v", areas, err)
	}
	cursos, err := svc.Cursos(ctx, clients.Credentials{})
	if err != nil || len(cursos) != 1 || len(cursos[0].Actividades) != 1 {
		t.Fatalf("Cursos: %+v err=%v", cursos, err)
	}
	habs, err := svc.Habilidades(ctx, clients.Credentials{})
	if err != nil || len(habs) != 1 || habs[0].AreaID != "a1" {
		t.Fatalf("Habilidades: %+v err=%v", habs, err)
	}
	prom, err := svc.Promocion(ctx, clients.Credentials{})
	if err != nil || len(prom.Fichas) != 1 || len(prom.Hitos) != 1 {
		t.Fatalf("Promocion: %+v err=%v", prom, err)
	}
	posts, err := svc.Postulaciones(ctx, clients.Credentials{})
	if err != nil || len(posts) != 1 || posts[0].Estado != "seleccionado" {
		t.Fatalf("Postulaciones: %+v err=%v", posts, err)
	}
}

func TestGRPCDashboardService_UnconfiguredUpstreamsReturnErrNoConfigurado(t *testing.T) {
	// Arrange
	svc := services.NewGRPCDashboardService(nil, nil, nil, nil, time.Second)
	ctx := context.Background()

	// Act & Assert
	if _, err := svc.Participantes(ctx, clients.Credentials{}); !errors.Is(err, clients.ErrNoConfigurado) {
		t.Fatalf("expected ErrNoConfigurado for auth, got %v", err)
	}
	if _, err := svc.Areas(ctx, clients.Credentials{}); !errors.Is(err, clients.ErrNoConfigurado) {
		t.Fatalf("expected ErrNoConfigurado for education, got %v", err)
	}
	if _, err := svc.Promocion(ctx, clients.Credentials{}); !errors.Is(err, clients.ErrNoConfigurado) {
		t.Fatalf("expected ErrNoConfigurado for human-promotion, got %v", err)
	}
	if _, err := svc.Postulaciones(ctx, clients.Credentials{}); !errors.Is(err, clients.ErrNoConfigurado) {
		t.Fatalf("expected ErrNoConfigurado for labor, got %v", err)
	}
}

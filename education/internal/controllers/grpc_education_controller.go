package controllers

import (
	"context"
	"strings"
	"time"

	"buenvivir/education/api/proto/educationpb"
	"buenvivir/education/internal/models"
	"buenvivir/education/internal/repositories"
	"buenvivir/education/internal/services"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const errSkillServiceNotConfigured = "skill service not configured"

type GrpcEducationController struct {
	educationpb.UnimplementedEducationServiceServer
	skillService        services.SkillService
	courseService       services.CourseService
	trainingAreaService services.TrainingAreaService
	activityService     services.ActivityService
	generalAttendance   repositories.GeneralAttendanceRepository
}

// WithGeneralAttendanceRepository attaches GeneralAttendanceRepository for confidential observation lookup.
func (c *GrpcEducationController) WithGeneralAttendanceRepository(repo repositories.GeneralAttendanceRepository) *GrpcEducationController {
	c.generalAttendance = repo
	return c
}

// GetGeneralAttendanceObservation returns the decrypted observation for a daily attendance record.
func (c *GrpcEducationController) GetGeneralAttendanceObservation(
	ctx context.Context,
	req *educationpb.GetGeneralAttendanceObservationRequest,
) (*educationpb.GetGeneralAttendanceObservationResponse, error) {
	if c.generalAttendance == nil {
		return nil, status.Error(codes.Unavailable, "general attendance repository not configured")
	}
	asistenciaID := strings.TrimSpace(req.GetAsistenciaId())
	if asistenciaID == "" {
		return nil, status.Error(codes.InvalidArgument, "asistencia_id is required")
	}
	rec, err := c.generalAttendance.GetByID(ctx, asistenciaID)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if rec == nil || strings.TrimSpace(rec.Observacion) == "" {
		return &educationpb.GetGeneralAttendanceObservationResponse{Found: false}, nil
	}
	return &educationpb.GetGeneralAttendanceObservationResponse{
		Observacion: rec.Observacion,
		Found:       true,
	}, nil
}

func NewGrpcEducationController(skillService services.SkillService) *GrpcEducationController {
	return &GrpcEducationController{skillService: skillService}
}

// WithDashboardServices attaches course, training area, and activity services for dashboard gRPC RPCs.
func (c *GrpcEducationController) WithDashboardServices(
	courseService services.CourseService,
	trainingAreaService services.TrainingAreaService,
	activityService services.ActivityService,
) *GrpcEducationController {
	c.courseService = courseService
	c.trainingAreaService = trainingAreaService
	c.activityService = activityService
	return c
}

func (c *GrpcEducationController) GetGrantedSkills(ctx context.Context, _ *educationpb.GetGrantedSkillsRequest) (*educationpb.GetGrantedSkillsResponse, error) {
	if c.skillService == nil {
		return nil, status.Error(codes.Unavailable, errSkillServiceNotConfigured)
	}
	granted, err := c.skillService.ListGrantedSkills(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	items := make([]*educationpb.GrantedSkillItem, 0, len(granted))
	for _, g := range granted {
		items = append(items, &educationpb.GrantedSkillItem{
			ParticipanteId: g.ParticipanteID,
			Nombre:         g.Nombre,
		})
	}
	return &educationpb.GetGrantedSkillsResponse{Skills: items}, nil
}

func (c *GrpcEducationController) GetParticipantSkills(ctx context.Context, req *educationpb.GetParticipantSkillsRequest) (*educationpb.GetParticipantSkillsResponse, error) {
	if c.skillService == nil {
		return nil, status.Error(codes.Unavailable, errSkillServiceNotConfigured)
	}
	participanteID := strings.TrimSpace(req.GetParticipanteId())
	if participanteID == "" {
		return nil, status.Error(codes.InvalidArgument, "participante_id is required")
	}
	skills, err := c.skillService.ListParticipantSkills(ctx, participanteID)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	nombres := make([]string, 0, len(skills))
	for _, s := range skills {
		if s.Nombre != "" {
			nombres = append(nombres, s.Nombre)
		}
	}
	return &educationpb.GetParticipantSkillsResponse{Nombres: nombres}, nil
}

func (c *GrpcEducationController) ListTrainingAreas(ctx context.Context, _ *educationpb.ListTrainingAreasRequest) (*educationpb.ListTrainingAreasResponse, error) {
	if c.trainingAreaService == nil {
		return nil, status.Error(codes.Unavailable, "training area service not configured")
	}
	areas, err := c.trainingAreaService.ListTrainingAreas(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*educationpb.TrainingAreaItem, 0, len(areas))
	for _, a := range areas {
		out = append(out, &educationpb.TrainingAreaItem{Id: a.ID, Name: a.Name})
	}
	return &educationpb.ListTrainingAreasResponse{Areas: out}, nil
}

func (c *GrpcEducationController) ListCoursesWithActivities(ctx context.Context, _ *educationpb.ListCoursesWithActivitiesRequest) (*educationpb.ListCoursesWithActivitiesResponse, error) {
	if c.courseService == nil || c.activityService == nil {
		return nil, status.Error(codes.Unavailable, "course or activity service not configured")
	}
	published, err := c.courseService.ListCourses(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	drafts, err := c.courseService.ListAllDraftCourses(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*educationpb.CourseSummaryItem, 0, len(published)+len(drafts))
	pubItems, err := c.toCourseSummaryItems(ctx, published, "activo")
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	draftItems, err := c.toCourseSummaryItems(ctx, drafts, "borrador")
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out = append(out, pubItems...)
	out = append(out, draftItems...)
	return &educationpb.ListCoursesWithActivitiesResponse{Courses: out}, nil
}

func (c *GrpcEducationController) toCourseSummaryItems(ctx context.Context, list []models.Course, estado string) ([]*educationpb.CourseSummaryItem, error) {
	items := make([]*educationpb.CourseSummaryItem, 0, len(list))
	for _, course := range list {
		acts, err := c.activityService.ListByCourse(ctx, course.ID)
		if err != nil {
			return nil, err
		}
		areaID := ""
		if course.TrainingArea != nil {
			areaID = course.TrainingArea.ID
		}
		pbActs := make([]*educationpb.ActivitySummaryItem, 0, len(acts))
		for _, a := range acts {
			pbActs = append(pbActs, &educationpb.ActivitySummaryItem{
				Id:    a.ID,
				Fecha: a.Fecha.UTC().Format(time.RFC3339),
			})
		}
		courseEstado := estado
		if estado == "activo" && course.Finalizado {
			courseEstado = models.CourseEstadoFinalizado
		}
		items = append(items, &educationpb.CourseSummaryItem{
			Id:          course.ID,
			Title:       course.Title,
			AreaId:      areaID,
			Estado:      courseEstado,
			CreatedAt:   course.CreatedAt,
			Actividades: pbActs,
		})
	}
	return items, nil
}

func (c *GrpcEducationController) ListGrantedSkillsDetailed(ctx context.Context, _ *educationpb.ListGrantedSkillsDetailedRequest) (*educationpb.ListGrantedSkillsDetailedResponse, error) {
	if c.skillService == nil {
		return nil, status.Error(codes.Unavailable, errSkillServiceNotConfigured)
	}
	granted, err := c.skillService.ListGrantedSkills(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	areaByCourse := c.courseAreaMap(ctx)
	out := make([]*educationpb.GrantedSkillDetailedItem, 0, len(granted))
	for _, g := range granted {
		out = append(out, &educationpb.GrantedSkillDetailedItem{
			ParticipanteId: g.ParticipanteID,
			HabilidadId:    g.HabilidadID,
			CursoId:        g.CursoID,
			AreaId:         areaByCourse[g.CursoID],
			Origen:         string(g.Origen),
			Fecha:          g.Fecha.UTC().Format(time.RFC3339),
		})
	}
	return &educationpb.ListGrantedSkillsDetailedResponse{Skills: out}, nil
}

func (c *GrpcEducationController) courseAreaMap(ctx context.Context) map[string]string {
	areaByCourse := map[string]string{}
	if c.courseService == nil {
		return areaByCourse
	}
	if published, err := c.courseService.ListCourses(ctx); err == nil {
		collectCourseAreas(published, areaByCourse)
	}
	if drafts, err := c.courseService.ListAllDraftCourses(ctx); err == nil {
		collectCourseAreas(drafts, areaByCourse)
	}
	return areaByCourse
}

func collectCourseAreas(courses []models.Course, out map[string]string) {
	for _, co := range courses {
		if co.TrainingArea != nil {
			out[co.ID] = co.TrainingArea.ID
		}
	}
}

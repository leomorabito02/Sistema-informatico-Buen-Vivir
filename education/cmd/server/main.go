package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/go-chi/chi/v5"
	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"sync"

	"buenvivir/education/api/proto/educationpb"
	"buenvivir/education/internal/audit"
	"buenvivir/education/internal/config"
	"buenvivir/education/internal/controllers"
	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/events"
	"buenvivir/education/internal/events/consumers"
	"buenvivir/education/internal/events/producers"
	"buenvivir/education/internal/middlewares"
	"buenvivir/education/internal/observability"
	"buenvivir/education/internal/outbox"
	"buenvivir/education/internal/repositories"
	"buenvivir/education/internal/routes"
	"buenvivir/education/internal/services"
	"buenvivir/education/internal/transport"
)

func main() {
	observability.InitLogger("education", os.Getenv("APP_ENV"))
	metrics := observability.NewRegistry("education")

	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("configuración inválida: %v", err)
	}
	if err := transport.ValidateProductionEnvironment(string(cfg.AppEnv)); err != nil {
		log.Fatalf("configuración de entorno insegura: %v", err)
	}

	ctx := context.Background()
	cipher, err := crypto.LoadKeyRingFromEnv(ctx)
	if err != nil {
		log.Fatalf("anillo de claves de cifrado inválido: %v", err)
	}
	audit.SetCipher(cipher)

	contentfulClient := repositories.NewContentfulClient(cfg)

	// Se resuelven antes de NewFirestoreClient, que limpia la variable
	// de entorno de credenciales inline (ver GoogleCredentialsJSON).
	googleCredentials, err := repositories.GoogleCredentialsJSON()
	if err != nil {
		log.Fatalf("credenciales de Google inválidas: %v", err)
	}

	firestoreClient, err := repositories.NewFirestoreClient(ctx)
	if err != nil {
		log.Fatalf("no se pudo inicializar Firestore: %v", err)
	}
	defer func() { _ = firestoreClient.Close() }()

	fileStorage, storageClient, err := repositories.NewGCSFileStorage(ctx, cfg.EntregasBucket, googleCredentials)
	if err != nil {
		log.Fatalf("no se pudo inicializar el bucket de entregas: %v", err)
	}
	if storageClient != nil {
		defer func() { _ = storageClient.Close() }()
		fileStorage = repositories.WithFileStorageCipher(fileStorage, cipher)
	} else {
		log.Printf("ENTREGAS_BUCKET vacío: las entregas se aceptan solo con texto, sin adjuntos")
	}

	// Mensajería asíncrona (docs/eventos/README.md): el productor escribe
	// en el outbox y el relay publica en Pub/Sub (inline en Cloud Run + drain en SIGTERM).
	relayCtx, cancelRelay := context.WithCancel(ctx)
	relay := startRelay(relayCtx, cfg, firestoreClient, googleCredentials)
	var writer *outbox.Writer
	if relay != nil {
		writer = outbox.NewWriter(firestoreClient, events.ProducerEducacion, relay.NotifyInline)
	}
	eventProducer := producers.NewEducacion(writer, cfg.Events.TopicEducacion, cfg.Events.TopicContenido)

	courseRepo := repositories.NewCourseRepository(contentfulClient)
	trainingAreaRepo := repositories.NewTrainingAreaRepository(contentfulClient)
	materialRepo := repositories.NewMaterialRepository(contentfulClient)
	activityRepo := repositories.NewActivityRepository(firestoreClient)
	enrollmentRepo := repositories.NewEnrollmentRepository(firestoreClient, eventProducer)
	attendanceRepo := repositories.NewAttendanceRepository(firestoreClient)
	submissionRepo := repositories.NewSubmissionRepository(firestoreClient, eventProducer)
	repositories.SetSubmissionCipher(submissionRepo, cipher)
	generalAttendanceRepo := repositories.NewGeneralAttendanceRepository(firestoreClient, eventProducer)
	repositories.SetGeneralAttendanceCipher(generalAttendanceRepo, cipher)
	skillRepo := repositories.NewSkillRepository(firestoreClient, eventProducer)
	commentRepo := repositories.NewCommentRepository(firestoreClient, cipher)
	teacherContentRepo := repositories.NewTeacherContentRepository(firestoreClient, eventProducer)
	repositories.SetTeacherContentCipher(teacherContentRepo, cipher)
	authServiceClient := initAuthServiceClient(ctx, cfg)
	defer func() { _ = authServiceClient.Close() }()
	cursoBajaRepo := repositories.NewCursoBajaRepository(firestoreClient)
	cursoFinalizadoRepo := repositories.NewCursoFinalizadoRepository(firestoreClient)
	auditRepo := repositories.NewAuditRepository(firestoreClient, cipher)

	jwtService := services.NewJWTService()
	kvSyncService := services.NewKVSyncService(courseRepo, cursoBajaRepo)
	kvSyncService.SyncCourseStatsAsync()

	courseService := services.NewCourseServiceConBaja(courseRepo, eventProducer, cursoBajaRepo, enrollmentRepo, kvSyncService)
	trainingAreaService := services.NewTrainingAreaService(trainingAreaRepo)
	materialService := services.NewMaterialService(materialRepo)
	activityService := services.NewActivityService(activityRepo, fileStorage)
	enrollmentService := services.NewEnrollmentService(enrollmentRepo, courseRepo, authServiceClient, cursoBajaRepo)
	attendanceService := services.NewAttendanceService(attendanceRepo)
	progressService := services.NewProgressService(activityRepo, enrollmentRepo, attendanceRepo)
	generalAttendanceService := services.NewGeneralAttendanceService(generalAttendanceRepo, authServiceClient)
	skillService := services.NewSkillService(skillRepo, submissionRepo)
	services.SetSkillEnrollmentRepo(skillService, enrollmentRepo)
	services.SetCourseLifecycleDeps(courseService, services.CourseLifecycleDeps{
		Finalizados: cursoFinalizadoRepo,
		Activities:  activityRepo,
		Submissions: submissionRepo,
		Skills:      skillService,
	})
	services.SetEnrollmentFinalizadosRepo(enrollmentService, cursoFinalizadoRepo)
	skillSuggestionService := services.NewSkillSuggestionService(skillRepo, skillProviders(cfg, googleCredentials), cfg.SkillsAI.Timeout, cfg.SkillsAI.MaxRetries)
	submissionService := services.NewSubmissionService(submissionRepo, activityRepo, enrollmentRepo, courseRepo, fileStorage, authServiceClient)
	services.SetSubmissionFinalizadosRepo(submissionService, cursoFinalizadoRepo)
	cvAchievementsService := services.NewCVAchievementsService(authServiceClient, skillService, enrollmentRepo, courseRepo, cursoFinalizadoRepo)

	teacherNames := services.NewTeacherNames(authServiceClient.GetUserNames)
	courseController := controllers.NewCourseController(courseService).WithTeacherNames(teacherNames).
		WithCovers(services.NewCourseCoverService(contentfulClient))
	trainingAreaController := controllers.NewTrainingAreaController(trainingAreaService)
	materialController := controllers.NewMaterialController(materialService).
		WithCourseListers(courseService.ListCourses, courseService.ListAllDraftCourses)
	healthController := controllers.NewHealthController(cfg)
	docenteController := controllers.NewDocenteController(
		courseService,
		activityService,
		enrollmentService,
		attendanceService,
		progressService,
		submissionService,
	)
	enrollmentController := controllers.NewEnrollmentController(enrollmentService)
	attendanceController := controllers.NewAttendanceController(activityService, attendanceService)
	generalAttendanceController := controllers.NewGeneralAttendanceController(generalAttendanceService)
	activityController := controllers.NewActivityController(courseService, activityService, submissionService)
	submissionCommentRepo := repositories.NewSubmissionCommentRepository(firestoreClient, cipher, eventProducer)
	submissionController := controllers.NewSubmissionController(courseService, activityService, submissionService).WithTeacherNames(teacherNames).
		WithComments(services.NewSubmissionCommentService(submissionCommentRepo, activityRepo))
	commentController := controllers.NewCommentController(services.NewCommentService(commentRepo))
	teacherContentController := controllers.NewTeacherContentController(services.NewTeacherContentService(teacherContentRepo, fileStorage))
	participanteService := services.NewParticipanteService(authServiceClient, enrollmentRepo, activityRepo, attendanceRepo, courseRepo)
	services.SetPersonalAttendanceRepos(participanteService, generalAttendanceRepo, submissionRepo)
	services.SetParticipanteFinalizadosRepo(participanteService, cursoFinalizadoRepo)
	participanteController := controllers.NewParticipanteController(participanteService)
	auditoriaController := controllers.NewAuditoriaController(services.NewAuditoriaService(auditRepo, authServiceClient))
	skillController := controllers.NewSkillController(courseService, activityService, skillService, skillSuggestionService, submissionService)
	cvAchievementsController := controllers.NewCVAchievementsController(cvAchievementsService, submissionService)
	grpcEducationController := controllers.NewGrpcEducationController(skillService).
		WithDashboardServices(courseService, trainingAreaService, activityService).
		WithGeneralAttendanceRepository(generalAttendanceRepo)

	r := chi.NewRouter()
	r.Use(observability.HTTPMiddleware(metrics, routePatternFromRequest))
	middlewares.SetupMiddlewares(r)
	r.Use(middlewares.RateLimiter())

	routes.RegisterRoutes(
		r, jwtService,
		routes.Controllers{
			Course:            courseController,
			TrainingArea:      trainingAreaController,
			Material:          materialController,
			Health:            healthController,
			Docente:           docenteController,
			Enrollment:        enrollmentController,
			Attendance:        attendanceController,
			GeneralAttendance: generalAttendanceController,
			Activity:          activityController,
			Submission:        submissionController,
			Skill:             skillController,
			Comment:           commentController,
			TeacherContent:    teacherContentController,
			Participante:      participanteController,
			DocenteAsistencia: controllers.NewDocenteAsistenciaController(courseService, enrollmentService, participanteService),
			Auditoria:         auditoriaController,
			Progress:          controllers.NewProgressController(courseService, progressService),
			CVAchievements:    cvAchievementsController,
		},
	)
	if observability.MetricsEnabled() {
		r.Handle("/metrics", metrics.Handler())
	}

	handler := mountEducationGRPC(
		cfg.GRPCPort,
		routes.WithAsync(r, asyncEndpoints(asyncDeps{
			cfg:         cfg,
			client:      firestoreClient,
			enrollments: enrollmentRepo,
			activities:  activityRepo,
			contentful:  contentfulClient,
			producer:    eventProducer,
			relay:       relay,
			kvSync:      kvSyncService,
		})),
		grpcEducationController,
	)

	log.Printf("Servicio Education escuchando en :%s (appEnv=%s, contentfulEnvironment=%s)", cfg.Port, cfg.AppEnv, cfg.ContentfulEnvironment)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := observability.ListenAndServeGraceful(ctx, srv, func(shutdownCtx context.Context) {
		cancelRelay()
		relay.Shutdown(shutdownCtx)
	}); err != nil {
		log.Fatalf("error al iniciar el servidor: %v", err)
	}
}

func initAuthServiceClient(ctx context.Context, cfg *config.Config) *repositories.AuthServiceClient {
	authTarget := cfg.AuthServiceGRPCTarget
	if authTarget == "" {
		authTarget = cfg.AuthServiceURL
	}
	var authIDToken func(context.Context) (string, error)
	if authTarget == "" {
		slog.Warn("AUTH_SERVICE_GRPC_TARGET / AUTH_SERVICE_URL no está configurado: endpoints de participantes/asistencia responderán 502")
	} else if cfg.UpstreamIDToken && strings.HasPrefix(authTarget, "https://") {
		authIDToken = idTokenPara(ctx, authTarget)
	}
	if cfg.AuthServiceGRPCTarget != "" {
		return repositories.NewAuthServiceClientGRPC(cfg.AuthServiceGRPCTarget, authIDToken)
	}
	return repositories.NewAuthServiceClient(authTarget, authIDToken)
}

func routePatternFromRequest(req *http.Request) string {
	if rc := chi.RouteContext(req.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

func mountEducationGRPC(grpcPort string, handler http.Handler, grpcCtrl educationpb.EducationServiceServer) http.Handler {
	grpcServer, grpcMode := buildEducationGRPCServer(grpcCtrl)
	if grpcMode == "mtls" || grpcMode == "tls" || grpcMode == "insecure" {
		startGRPCServer(grpcPort, grpcServer)
	}
	if grpcMode == "h2c" || grpcMode == "insecure" {
		return transport.NewH2CMuxHandler(handler, grpcServer)
	}
	return handler
}

func buildEducationGRPCServer(grpcCtrl educationpb.EducationServiceServer) (*grpc.Server, string) {
	grpcCfg := transport.GRPCServerConfigFromEnv("education")
	opts, err := transport.NewGRPCServerOptions(grpcCfg)
	if err != nil {
		log.Fatalf("configuración gRPC inválida: %v", err)
	}
	grpcServer := grpc.NewServer(opts...)
	educationpb.RegisterEducationServiceServer(grpcServer, grpcCtrl)
	return grpcServer, grpcCfg.TLSMode
}

func startGRPCServer(port string, grpcServer *grpc.Server) {
	if port == "" {
		return
	}
	go func() {
		lis, err := net.Listen("tcp", ":"+port)
		if err != nil {
			log.Printf("error al escuchar en puerto gRPC %s: %v", port, err)
			return
		}
		log.Printf("Servicio Education (gRPC) escuchando en :%s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("error en servidor gRPC Education: %v", err)
		}
	}()
}

// skillProviders arma los proveedores de IA para sugerir habilidades: Gemini
// (principal) y OpenAI (respaldo). Los que no están configurados se omiten.
func skillProviders(cfg *config.Config, googleCredentials []byte) []services.SugeridorHabilidades {
	var providers []services.SugeridorHabilidades
	ai := cfg.SkillsAI
	if ai.GeminiEnabled() {
		gemini, err := repositories.NewGeminiClient(ai.VertexProjectID, ai.VertexLocation, ai.GeminiModel, googleCredentials)
		if err != nil {
			log.Printf("Gemini deshabilitado: %v", err)
		} else {
			providers = append(providers, gemini)
		}
	}
	if ai.OpenAIEnabled() {
		providers = append(providers, repositories.NewOpenAIClient(ai.OpenAIAPIKey, ai.OpenAIModel))
	}
	names := make([]string, len(providers))
	for i, p := range providers {
		names[i] = p.Nombre()
	}
	log.Printf("sugerencia de habilidades con IA: proveedores %v", names)
	return providers
}

// startRelay arranca el publicador del outbox si hay proyecto de Pub/Sub
// configurado (PUBSUB_PROJECT_ID). Sin él, el servicio no publica
// eventos y devuelve nil.
func startRelay(ctx context.Context, cfg *config.Config, client *firestore.Client, googleCredentials []byte) *outbox.Relay {
	if !cfg.Events.PublishEnabled() {
		log.Printf("PUBSUB_PROJECT_ID vacío: education no publica eventos")
		return nil
	}
	var opts []option.ClientOption
	if googleCredentials != nil {
		opts = append(opts, option.WithCredentialsJSON(googleCredentials)) //nolint:staticcheck // mismo criterio que NewFirestoreClient (credenciales inline)
	}
	publisher, err := outbox.NewPubSubPublisher(ctx, cfg.Events.ProjectID, opts...)
	if err != nil {
		log.Fatalf("no se pudo inicializar Pub/Sub: %v", err)
	}
	relay := outbox.NewRelay(client, publisher, slog.Default())
	go relay.Run(ctx)
	return relay
}

type asyncDeps struct {
	cfg         *config.Config
	client      *firestore.Client
	enrollments repositories.EnrollmentRepository
	activities  repositories.ActivityRepository
	contentful  *repositories.ContentfulClient
	producer    *producers.Educacion
	relay       *outbox.Relay
	kvSync      services.KVSyncService
}

// asyncEndpoints arma los endpoints de eventos según la configuración:
// los push de Pub/Sub solo si se puede verificar quién los manda, y el
// webhook de Contentful solo si tiene secreto y hay dónde publicar.
func asyncEndpoints(deps asyncDeps) routes.AsyncEndpoints {
	cfg, client, enrollments, activities := deps.cfg, deps.client, deps.enrollments, deps.activities
	contentful, producer, relay := deps.contentful, deps.producer, deps.relay
	var statsSync consumers.CourseStatsSyncer
	if deps.kvSync != nil {
		statsSync = deps.kvSync
	}
	var a routes.AsyncEndpoints
	if cfg.Events.ContentfulWebhookSecret != "" && producer.Enabled() {
		a.ContentfulWebhook = http.HandlerFunc(controllers.NewContentfulWebhookController(cfg.Events.ContentfulWebhookSecret, producer).Receive)
	}
	if !cfg.Events.ConsumeEnabled() {
		return a
	}
	verifier, err := events.NewPushVerifier(cfg.Events.PushAuth, cfg.Events.PushAudience, cfg.Events.PushServiceAccounts, cfg.AppEnv == config.AppEnvProduction)
	if err != nil {
		log.Fatalf("configuración de Pub/Sub inválida: %v", err)
	}
	store := outbox.NewFirestoreProcessedStore(client)
	a.Usuarios = consumers.NewUsuarios(verifier, store, enrollments, slog.Default())
	a.Contenido = consumers.NewContenido(verifier, store, contentful, slog.Default(), statsSync)
	if relay != nil {
		a.OutboxFlush = relay.FlushHandler(verifier)
	}
	if activities != nil && enrollments != nil && producer.Enabled() {
		reminderService := services.NewReminderService(activities, enrollments, producer)
		a.RemindersTrigger = services.RemindersTriggerHandler(reminderService, verifier)
	}
	return a
}

// idTokenPara devuelve una función que da un token de identidad de
// Google para el servicio de esa URL (X-Serverless-Authorization).
func idTokenPara(ctx context.Context, audiencia string) func(context.Context) (string, error) {
	var (
		mu sync.Mutex
		ts oauth2.TokenSource
	)
	return func(context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if ts == nil {
			s, err := idtoken.NewTokenSource(ctx, audiencia)
			if err != nil {
				return "", err
			}
			ts = s
		}
		tok, err := ts.Token()
		if err != nil {
			return "", err
		}
		return tok.AccessToken, nil
	}
}

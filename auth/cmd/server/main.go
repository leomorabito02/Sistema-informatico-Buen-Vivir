package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"google.golang.org/api/option"
	"google.golang.org/grpc"

	"auth/api/proto/authpb"
	"auth/config"
	"auth/internal/controllers"
	"auth/internal/crypto"
	"auth/internal/events/producers"
	"auth/internal/middlewares"
	"auth/internal/observability"
	"auth/internal/repositories"
	"auth/internal/services"
	"auth/internal/storage"
	"auth/internal/transport"
	"auth/internal/utils"
)

func main() {
	// Load local .env if present (fallback for local development)
	config.LoadEnvFile()

	observability.InitLogger("auth", os.Getenv("APP_ENV"))
	metrics := observability.NewRegistry("auth")
	slog.Info("Starting Auth Service...")
	if err := transport.ValidateProductionEnvironment(os.Getenv("APP_ENV")); err != nil {
		slog.Error("Insecure environment configuration", "error", err)
		os.Exit(1)
	}

	cipher, err := crypto.LoadKeyRingFromEnv(context.Background())
	if err != nil {
		slog.Error("Encryption keyring initialization failed", "error", err)
		os.Exit(1)
	}

	db, err := config.InitDatabase()
	if err != nil {
		slog.Error("Database initialization failed", "error", err)
		os.Exit(1)
	}
	utils.GetTwofaStore().SetDB(db)
	utils.GetTwofaStore().SetCipher(cipher)

	userRepo := repositories.NewUserRepository(db, cipher)
	roleRepo := repositories.NewRoleRepository(db)
	companyRepo := repositories.NewCompanyRepository(db, cipher)
	teacherRepo := repositories.NewTeacherRepository(db)
	participantRepo := repositories.NewParticipantRepository(db, cipher)
	participantDocRepo := repositories.NewParticipantDocumentRepository(db, cipher)
	permissionRepo := repositories.NewPermissionRepository(db)
	volunteerRepo := repositories.NewVolunteerRepository(db)
	refreshTokenRepo := repositories.NewRefreshTokenRepository(db)
	participantDirectoryRepo := repositories.NewParticipantDirectoryRepository(db, cipher)
	invalidateDir := func() { repositories.InvalidateParticipantDirectoryCache(participantDirectoryRepo) }
	repositories.SetUserRepoInvalidator(userRepo, invalidateDir)
	repositories.SetParticipantRepoInvalidator(participantRepo, invalidateDir)
	storageCleanupRepo := repositories.NewStorageCleanupRepository(db)
	emailVerificationRepo := repositories.NewEmailVerificationRepository(db)
	passwordRecoveryRepo := repositories.NewPasswordRecoveryRepository(db)
	loginAttemptRepo := repositories.NewLoginAttemptRepository(db, cipher)
	auditRepo := repositories.NewAuditRepository(db, cipher)

	storageSvc := initStorageService(cipher)

	jwtService, err := services.NewJWTServiceFromEnv()
	if err != nil {
		slog.Error("JWT initialization failed", "error", err)
		os.Exit(1)
	}
	firebaseService, err := services.NewFirebaseService()
	if err != nil {
		slog.Error("Firebase initialization failed", "error", err)
		os.Exit(1)
	}

	transactor := repositories.NewGormTransactor(db, cipher)
	querier := repositories.NewGormRoleProfileQuerier(db, cipher)
	repositories.SetTransactorInvalidator(transactor, invalidateDir)
	repositories.SetRoleProfileQuerierInvalidator(querier, invalidateDir)

	workerCtx, cancelWorkers := context.WithCancel(context.Background())

	outboxRepo := repositories.NewOutboxRepository(db)
	usuariosProducer, outboxWorker := initOutbox(workerCtx, outboxRepo)

	notificationSyncSvc := services.NewNotificationSyncService()
	verificationService := services.NewVerificationService(emailVerificationRepo, userRepo, notificationSyncSvc, usuariosProducer)
	passwordRecoveryService := services.NewPasswordRecoveryService(passwordRecoveryRepo, userRepo, refreshTokenRepo, notificationSyncSvc, usuariosProducer)
	twofaService := services.NewTwofaService(userRepo, querier, transactor, usuariosProducer)

	authService := services.NewAuthService(
		transactor,
		querier,
		userRepo,
		refreshTokenRepo,
		jwtService,
		firebaseService,
		verificationService,
		usuariosProducer,
		twofaService,
		loginAttemptRepo,
	)

	userService := services.NewUserService(userRepo, querier, notificationSyncSvc, verificationService, usuariosProducer)
	roleService := services.NewRoleService(roleRepo)
	companyService := services.NewCompanyService(companyRepo)
	teacherService := services.NewTeacherService(teacherRepo)
	participantService := services.NewParticipantService(participantRepo, participantDocRepo, storageSvc, userRepo, storageCleanupRepo, usuariosProducer)
	services.SetUserDocumentPurger(
		userService,
		func(ctx context.Context, userID string) string {
			return services.ResolveParticipantIDByUser(participantService, ctx, userID)
		},
		func(ctx context.Context, participantID string) {
			services.PurgeParticipantDocuments(participantService, ctx, participantID)
		},
	)
	permissionService := services.NewPermissionService(permissionRepo)
	volunteerService := services.NewVolunteerService(volunteerRepo, userRepo)

	// Iniciar worker de reconciliación asíncrona de archivos huérfanos
	cleanupWorker := services.NewStorageCleanupWorker(storageCleanupRepo, storageSvc)
	cleanupWorker.Start(workerCtx, 5*time.Minute)

	// Sincronizar contadores de impacto en Cloudflare Worker KV al iniciar el servicio
	services.NewKVSyncService(userRepo).SyncImpactStatsAsync()

	firestoreClient, err := storage.NewFirestoreClient(context.Background(), "")
	if err != nil {
		slog.Warn("Firestore initialization failed, push notification tokens will not be persisted", "error", err)
	}
	deviceRepo := repositories.NewFirestoreDeviceRepository(firestoreClient, cipher)
	deviceController := controllers.NewDeviceController(deviceRepo)

	authController := controllers.NewAuthController(authService, verificationService, passwordRecoveryService, twofaService)
	userController := controllers.NewUserController(userService)
	roleController := controllers.NewRoleController(roleService)
	companyController := controllers.NewCompanyController(companyService)
	teacherController := controllers.NewTeacherController(teacherService)
	participantController := controllers.NewParticipantController(participantService)
	permissionController := controllers.NewPermissionController(permissionService)
	volunteerController := controllers.NewVolunteerController(volunteerService)
	tokenValidatorController := controllers.NewTokenValidatorController(jwtService)
	auditController := controllers.NewAuditController(auditRepo)
	participantDirectoryService := services.NewParticipantDirectoryService(participantDirectoryRepo)
	invitadoController := controllers.NewInvitadoController(repositories.NewInvitadoRepository(db, cipher))
	directoryController := controllers.NewDirectoryController(participantDirectoryService)
	grpcAuthController := controllers.NewGrpcAuthController(participantService, companyService, userService, participantDirectoryService, deviceRepo)
	grpcAuthController.SetLinkIssuers(verificationService, passwordRecoveryService, twofaService)
	grpcServer, grpcMode := buildAuthGRPCServer(grpcAuthController)
	if grpcMode == "mtls" || grpcMode == "tls" || grpcMode == "insecure" {
		go serveAuthGRPCDedicated(grpcServer)
	}

	r := chi.NewRouter()
	r.Use(observability.HTTPMiddleware(metrics, routePatternFromRequest))
	r.Use(outboxInlineFlushMiddleware(outboxWorker))

	// Middlewares (CORS and Security Headers must be handled here as API Gateway does not support allowCors)
	middlewares.SetupMiddlewares(r)

	// Contesta los OPTIONS que chi manda a MethodNotAllowed cuando el path existe para otro
	// método (preflight de CORS).
	r.MethodNotAllowed(http.HandlerFunc(handleMethodNotAllowed))

	// DDoS Protection fallback (Global Rate Limiter)
	r.Use(middlewares.RateLimiter())

	r.Get("/health", authController.HealthCheck)
	if observability.MetricsEnabled() {
		r.Handle("/metrics", metrics.Handler())
	}
	r.Get("/internal/validate-token", tokenValidatorController.ValidateToken)

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.With(middlewares.StrictRateLimiter()).Post("/register", authController.Register)
			// Step 1: validate credentials, returns list of available accounts/roles
			r.With(middlewares.StrictRateLimiter()).Post("/check-credentials", authController.CheckCredentials)
			r.With(middlewares.StrictRateLimiter()).Post("/google-check-credentials", authController.CheckGoogleCredentials)
			// Step 2: select account/role, receive JWT
			r.With(middlewares.StrictRateLimiter()).Post("/login", authController.Login)
			r.With(middlewares.StrictRateLimiter()).Post("/logout", authController.Logout)
			r.With(middlewares.StrictRateLimiter()).Post("/refresh", authController.Refresh)
			r.With(middlewares.StrictRateLimiter()).Post("/verify-email", authController.VerifyEmail)
			r.With(middlewares.StrictRateLimiter()).Patch("/verify-email", authController.VerifyEmail)
			r.With(middlewares.StrictRateLimiter()).Post("/resend-verification", authController.ResendVerification)
			r.With(middlewares.StrictRateLimiter()).Post("/forgot-password", authController.ForgotPassword)
			r.With(middlewares.StrictRateLimiter()).Post("/reset-password", authController.ResetPassword)
			r.With(middlewares.StrictRateLimiter()).Post("/verify-2fa", authController.VerifyTwofa)
			r.With(middlewares.StrictRateLimiter()).Post("/resend-2fa", authController.ResendTwofa)
		})

		r.Group(func(r chi.Router) {
			// Auditoría (HU-10, HU-03, HU-06): va por fuera de AuthMiddleware
			// para registrar también los tokens rechazados.
			r.Use(middlewares.AuditTrail(auditRepo))
			r.Use(middlewares.AuthMiddleware(jwtService))

			r.With(middlewares.RequireRole("role_admin")).Get("/auth/auditoria", auditController.List)

			r.Get("/auth/me", authController.GetMe)
			r.Get("/profile/me", authController.GetMyProfileDetails)
			r.Put("/profile/me", authController.UpdateMyProfile)
			r.Put("/profile/me/password", authController.UpdateMyPassword)
			r.Post("/profile/me/link-google", authController.LinkGoogleAccount)
			r.Post("/profile/me/unlink-google", authController.UnlinkGoogleAccount)
			r.Post("/profile/me/2fa/setup", authController.SetupTwofa)
			r.Post("/profile/me/2fa/enable", authController.EnableTwofa)
			r.Post("/profile/me/2fa/disable", authController.DisableTwofa)
			r.Post("/profile/me/2fa/revoke-device", authController.RevokeTrustedDevice)
			r.Route("/users", func(r chi.Router) {
				r.Post("/", userController.CreateUser)
				r.With(middlewares.RequireRole("role_admin", "role_dev", "role_volunteer")).
					Get("/", userController.GetAllUsers)
				// Dashboard: participantes con altas y bajas. Ruta estática:
				// chi la resuelve antes que /{id}.
				r.With(middlewares.RequireRole("role_admin", "role_dev")).
					Get("/participants/history", userController.GetParticipantsHistory)
				r.With(middlewares.RequireRole("role_admin", "role_dev")).
					Get("/active-counts", userController.GetActiveStaffCounts)
				// Calendario (HU-64): buscador de invitados.
				r.With(middlewares.RequireRole("role_admin", "role_dev", "role_volunteer", "role_teacher")).
					Get("/invitables", invitadoController.Buscar)
				r.Post("/me/devices", deviceController.RegisterDevice)
				r.Delete("/me/devices", deviceController.UnregisterDevice)
				r.With(middlewares.RequireRole("role_admin", "role_dev", "role_volunteer")).
					Post("/{id}/approve", userController.ApproveUser)
				r.With(middlewares.RequireRole("role_admin", "role_dev", "role_volunteer")).
					Patch("/{id}/approval", userController.ApproveUser)
				r.Get("/{id}", userController.GetUser)
				// Perfil completo: solo el propio usuario o la gestión del centro.
				r.With(middlewares.RequireRoleOrSelf("id", "role_admin", "role_dev", "role_volunteer")).
					Get("/{id}/profile", authController.GetUserProfile)
				r.Put("/{id}", userController.UpdateUser)
				r.Delete("/{id}", userController.DeleteUser)
			})

			r.With(middlewares.RequireRole("role_admin", "role_dev")).Route("/roles", func(r chi.Router) {
				r.Post("/", roleController.CreateRole)
				r.Get("/", roleController.GetAllRoles)
				r.Get("/{id}", roleController.GetRole)
				r.Put("/{id}", roleController.UpdateRole)
				r.Delete("/{id}", roleController.DeleteRole)
			})

			r.With(middlewares.RequireRole("role_admin", "role_company")).Route("/companies", func(r chi.Router) {
				r.Post("/", companyController.CreateCompany)
				r.Get("/", companyController.GetAllCompanies)
				r.Get("/{id}", companyController.GetCompany)
				r.Put("/{id}", companyController.UpdateCompany)
				r.Delete("/{id}", companyController.DeleteCompany)
			})

			r.With(middlewares.RequireRole("role_admin", "role_teacher")).Route("/teachers", func(r chi.Router) {
				r.Post("/", teacherController.CreateTeacher)
				r.Get("/", teacherController.GetAllTeachers)
				r.Get("/{id}", teacherController.GetTeacher)
				r.Put("/{id}", teacherController.UpdateTeacher)
				r.Delete("/{id}", teacherController.DeleteTeacher)
			})

			// role_volunteer también entra (HU-06 a HU-09): education lo usa para validar y listar
			// participantes.
			r.With(middlewares.RequireRole("role_admin", "role_participant", "role_volunteer")).Route("/participants", func(r chi.Router) {
				r.Post("/", participantController.CreateParticipant)
				r.Get("/", participantController.GetAllParticipants)
				r.Get("/{id}", participantController.GetParticipant)
				r.Put("/{id}", participantController.UpdateParticipant)
				r.Delete("/{id}", participantController.DeleteParticipant)

				r.Route("/{id}/documents", func(r chi.Router) {
					r.Post("/", participantController.UploadDocument)
					r.Get("/", participantController.GetDocuments)
					r.Get("/{docId}/download", participantController.DownloadDocument)
					r.Put("/{docId}", participantController.UpdateDocument)
					r.Delete("/{docId}", participantController.DeleteDocument)
				})
			})

			r.With(middlewares.RequireRole("role_admin", "role_dev")).Route("/permissions", func(r chi.Router) {
				r.Post("/", permissionController.CreatePermission)
				r.With(middlewares.RequirePermissionMiddleware(permissionService, "read", "permissions")).Get("/", permissionController.GetAllPermissions)
				r.Get("/{id}", permissionController.GetPermission)
				r.Put("/{id}", permissionController.UpdatePermission)
				r.Delete("/{id}", permissionController.DeletePermission)
			})

			r.With(middlewares.RequireRole("role_admin", "role_volunteer")).Route("/volunteers", func(r chi.Router) {
				r.Post("/", volunteerController.CreateVolunteer)
				r.Get("/", volunteerController.GetAllVolunteers)
				r.Get("/{id}", volunteerController.GetVolunteer)
				r.Put("/{id}", volunteerController.UpdateVolunteer)
				r.Delete("/{id}", volunteerController.DeleteVolunteer)
			})

			// Participant Directory (read-only for inter-service communication)
			r.Route("/directory", func(r chi.Router) {
				// El docente solo puede pedir un participante por id (nombre,
				// sin DNI ni contacto): Educación lo usa para mostrarle los
				// nombres de sus alumnos en las entregas.
				r.With(middlewares.RequireRole("role_admin", "role_dev", "role_volunteer", "role_teacher")).Get("/participants/{id}", directoryController.GetParticipantProfile)
				// by-user: además del staff, el propio usuario puede pedir su
				// perfil (Promoción Humana lo usa con el token del
				// participante para "Mi proceso").
				r.With(middlewares.RequireRoleOrSelf("userId", "role_admin", "role_dev", "role_volunteer")).Get("/participants/by-user/{userId}", directoryController.GetProfileByUserID)
				r.Group(func(r chi.Router) {
					r.Use(middlewares.RequireRole("role_admin", "role_dev", "role_volunteer"))
					r.Get("/participants/search", directoryController.SearchParticipants)
					r.Post("/users/summaries", directoryController.GetUserSummaries)
				})
				r.Route("/internal", func(r chi.Router) {
					r.Use(middlewares.RequireRole("role_admin", "role_dev"))
					grpcAuthController.RegisterInternalRoutes(r)
				})
			})
		})
	})

	port := os.Getenv("PORT")
	slog.Info("Servicio Auth escuchando en el puerto", "port", port)
	// Wrap chi with a net/http level OPTIONS interceptor that runs before chi's
	// routing tree, bypassing the sub-router method dispatch issue in chi v5.
	// When running in h2c (Cloud Run --use-http2) or dev insecure mode, multiplex gRPC
	// BEFORE OptionsInterceptor so HTTP/2 gRPC frames bypass HTTP CORS/OPTIONS middleware.
	handler := middlewares.OptionsInterceptor(r)
	if grpcMode == "h2c" || grpcMode == "insecure" {
		handler = transport.NewH2CMuxHandler(handler, grpcServer)
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	if err := observability.ListenAndServeGraceful(context.Background(), server, func(shutdownCtx context.Context) {
		drainAuthWorkers(shutdownCtx, cancelWorkers, outboxWorker, cleanupWorker)
	}); err != nil {
		slog.Error("Error al iniciar el servidor", "error", err)
		os.Exit(1)
	}
}

func initStorageService(cipher *crypto.KeyRing) storage.ObjectStorageService {
	// Clear any stale GOOGLE_APPLICATION_CREDENTIALS when base64 inline credentials are provided
	// so ADC/idtoken calls do not fail trying to open a nonexistent file path.
	if strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64")) != "" ||
		strings.TrimSpace(os.Getenv("FIREBASE_CREDENTIALS_BASE64")) != "" {
		_ = os.Unsetenv("GOOGLE_APPLICATION_CREDENTIALS")
	}

	storageSvc, err := storage.NewObjectStorageService(
		context.Background(),
		os.Getenv("GCP_PROJECT_ID"),
		os.Getenv("GCP_BUCKET_NAME"),
		os.Getenv("GCP_EMULATOR_HOST"),
		os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"),
	)
	if err != nil {
		slog.Warn("GCP Storage initialization failed, skipping file uploads", "error", err)
		return nil
	}
	return storage.WithCipher(storageSvc, cipher)
}

func routePatternFromRequest(req *http.Request) string {
	if rc := chi.RouteContext(req.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

func initOutbox(ctx context.Context, outboxRepo repositories.OutboxRepository) (producers.UsuariosProducer, services.OutboxWorker) {
	outboxWorker := startOutboxWorker(ctx, outboxRepo)
	var onEnqueue func()
	if outboxWorker != nil {
		onEnqueue = outboxWorker.MarkDirty
	}
	return producers.NewUsuariosProducer(outboxRepo, onEnqueue), outboxWorker
}

func startOutboxWorker(ctx context.Context, outboxRepo repositories.OutboxRepository) services.OutboxWorker {
	pubsubProject := strings.TrimSpace(os.Getenv("PUBSUB_PROJECT_ID"))
	if pubsubProject == "" {
		slog.Warn("PUBSUB_PROJECT_ID is empty: outbox worker disabled")
		return nil
	}
	var pubOpts []option.ClientOption
	if strings.TrimSpace(os.Getenv("PUBSUB_EMULATOR_HOST")) == "" {
		var err error
		pubOpts, err = storage.ResolveGoogleClientOptions(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"))
		if err != nil {
			slog.Warn("PubSub credentials resolution failed for outbox worker", "error", err)
			return nil
		}
	}
	pubPublisher, err := services.NewPubSubPublisher(ctx, pubsubProject, pubOpts...)
	if err != nil {
		slog.Warn("PubSub publisher initialization failed for outbox worker", "error", err)
		return nil
	}
	outboxWorker := services.NewOutboxWorker(outboxRepo, pubPublisher)
	outboxWorker.Start(ctx, 5*time.Second)
	return outboxWorker
}

func outboxInlineFlushMiddleware(worker services.OutboxWorker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req)
			if worker != nil && services.OutboxInlineFlushEnabled() {
				worker.FlushIfDirty(context.Background(), 10*time.Second)
			}
		})
	}
}

func drainAuthWorkers(ctx context.Context, cancel context.CancelFunc, outboxWorker services.OutboxWorker, cleanupWorker services.StorageCleanupWorker) {
	cancel()
	if outboxWorker != nil {
		outboxWorker.FlushBestEffort(ctx, 5*time.Second)
	}
	if cleanupWorker != nil {
		cleanCtx, cleanCancel := context.WithTimeout(ctx, 3*time.Second)
		defer cleanCancel()
		if _, err := cleanupWorker.ProcessDueTasks(cleanCtx); err != nil {
			slog.Warn("Storage cleanup shutdown drain failed", "error", err)
		}
	}
}

func buildAuthGRPCServer(grpcAuthController authpb.AuthServiceServer) (*grpc.Server, string) {
	cfg := transport.GRPCServerConfigFromEnv("auth")
	opts, err := transport.NewGRPCServerOptions(cfg)
	if err != nil {
		slog.Error("Invalid gRPC server security configuration", "error", err)
		os.Exit(1)
	}
	grpcServer := grpc.NewServer(opts...)
	authpb.RegisterAuthServiceServer(grpcServer, grpcAuthController)
	return grpcServer, cfg.TLSMode
}

func serveAuthGRPCDedicated(grpcServer *grpc.Server) {
	grpcPort := strings.TrimSpace(os.Getenv("GRPC_PORT"))
	if grpcPort == "" {
		grpcPort = "50051"
	}
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		slog.Error("failed to listen on gRPC port", "port", grpcPort, "error", err)
		return
	}
	slog.Info("Auth gRPC service listening", "port", grpcPort)
	if err := grpcServer.Serve(lis); err != nil {
		slog.Error("failed to serve gRPC", "error", err)
	}
}

func handleMethodNotAllowed(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodOptions {
		origin := req.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-CSRF-Token, X-Requested-With, X-Skip-Global-Error, X-Redirect-On-404, X-Skip-500-Redirect")
			w.Header().Set("Access-Control-Expose-Headers", "Link, Set-Cookie")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Max-Age", "300")
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
}

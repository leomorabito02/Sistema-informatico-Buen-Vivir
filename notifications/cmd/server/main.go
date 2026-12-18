package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"buenvivir/notifications/api/proto/notificationpb"
	"buenvivir/notifications/internal/audience"
	"buenvivir/notifications/internal/clients"
	"buenvivir/notifications/internal/config"
	"buenvivir/notifications/internal/consumers"
	"buenvivir/notifications/internal/controllers"
	"buenvivir/notifications/internal/crypto"
	"buenvivir/notifications/internal/database"
	"buenvivir/notifications/internal/delivery"
	"buenvivir/notifications/internal/events"
	"buenvivir/notifications/internal/middlewares"
	"buenvivir/notifications/internal/observability"
	"buenvivir/notifications/internal/repositories"
	"buenvivir/notifications/internal/routes"
	"buenvivir/notifications/internal/rules"
	"buenvivir/notifications/internal/services"
	"buenvivir/notifications/internal/store"
	"buenvivir/notifications/internal/templates"
	"buenvivir/notifications/internal/transport"

	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

func main() {
	cfg := config.LoadConfig()
	observability.InitLogger("notifications", cfg.Environment)
	if err := transport.ValidateProductionEnvironment(cfg.Environment); err != nil {
		log.Fatalf("insecure environment configuration: %v", err)
	}
	metrics := observability.NewRegistry("notifications")

	cipher, err := crypto.LoadKeyRingFromEnv(context.Background())
	if err != nil {
		log.Fatalf("encryption keyring initialization failed: %v", err)
	}

	db := setupDatabase(cfg.DatabaseURL)
	repo := repositories.NewNotificationRepository(db, cipher)

	var serviceOpts []services.NotificationServiceOption
	emailSvc := initEmailService(cfg, &serviceOpts)
	pushSvc := initPushService(&serviceOpts)
	authClient := initAuthClient(cfg, &serviceOpts)
	tmplEngine := initTemplateEngine(&serviceOpts)

	service := services.NewNotificationService(repo, serviceOpts...)
	controller := controllers.NewNotificationController(service)
	grpcController := controllers.NewGrpcNotificationController(service)
	grpcServer, grpcMode := buildNotificationGRPCServer(grpcController)
	if grpcMode == "mtls" || grpcMode == "tls" || grpcMode == "insecure" {
		startGRPCServer(cfg.GRPCPort, grpcServer)
	}

	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	deliveryWorker := delivery.NewWorker(repo, emailSvc, pushSvc, authClient, tmplEngine, nil)
	deliveryWorker.FrontendURL = cfg.FrontendURL
	deliveryWorker.Disabled = !delivery.WorkerEnabledFromEnv()
	if deliveryWorker.Disabled {
		slog.Warn("DELIVERY_WORKER_ENABLED=false: este servicio no envía emails ni push (los envía el ambiente que comparte la base)")
	}
	go deliveryWorker.Run(workerCtx)

	pushVerifier := buildPushVerifier(cfg)
	processedStore := store.NewProcessedStore(db)

	registry := rules.NewRegistry()
	registry.Register(&rules.InscripcionCreadaRule{})
	registry.Register(&rules.ContenidoDocenteSubidoRule{})
	registry.Register(&rules.ContenidoDocenteModeradoRule{})
	registry.Register(&rules.CursoCompletadoRule{})
	registry.Register(&rules.HabilidadOtorgadaRule{})
	registry.Register(&rules.CursoEliminadoRule{})
	registry.Register(&rules.CursoCreadoRule{})
	registry.Register(&rules.ActividadRecordatorioRule{})
	registry.Register(&rules.EntregaComentadaRule{})
	registry.Register(&rules.FichaCreadaRule{})
	registry.Register(&rules.FichaActualizadaRule{})
	registry.Register(&rules.HitoRegistradoRule{})
	registry.Register(&rules.HitoActualizadoRule{})
	registry.Register(&rules.ParticipanteEliminadoRule{})
	registry.Register(&rules.OfertaCreadaRule{})
	registry.Register(&rules.OfertaRevisadaRule{})
	registry.Register(&rules.PostulacionCreadaRule{})
	registry.Register(&rules.PostulacionDecididaRule{})
	registry.Register(&rules.OfertaEliminadaRule{})
	registry.Register(&rules.OfertaCompatibleRule{})
	registry.Register(&rules.CampanaCreadaRule{})
	registry.Register(&rules.UsuarioCreadoRule{})
	registry.Register(&rules.EmailSolicitadoRule{})

	audienceResolver := audience.NewResolver(authClient)

	eduConsumer := consumers.NewEducacionConsumer(pushVerifier, processedStore, registry, audienceResolver, repo, deliveryWorker, nil)
	phConsumer := consumers.NewPromocionHumanaConsumer(pushVerifier, processedStore, registry, audienceResolver, repo, deliveryWorker, nil)
	usuariosConsumer := consumers.NewUsuariosConsumer(pushVerifier, processedStore, registry, audienceResolver, repo, deliveryWorker, nil)
	laborConsumer := consumers.NewInsercionLaboralConsumer(pushVerifier, processedStore, registry, audienceResolver, repo, deliveryWorker, nil)
	campanasConsumer := consumers.NewCampanasConsumer(pushVerifier, processedStore, registry, audienceResolver, repo, deliveryWorker, nil)

	mux := http.NewServeMux()
	if observability.MetricsEnabled() {
		mux.Handle("GET /metrics", metrics.Handler())
	}
	routes.RegisterRoutes(mux, controller)
	routes.RegisterAsyncRoutes(mux, routes.AsyncEndpoints{
		Educacion:        eduConsumer,
		PromocionHumana:  phConsumer,
		Usuarios:         usuariosConsumer,
		InsercionLaboral: laborConsumer,
		Campanas:         campanasConsumer,
		DeliveryFlush:    deliveryWorker.FlushHandler(pushVerifier),
	})

	calendarController := controllers.NewCalendarController(services.NewCalendarService(
		repositories.NewCalendarRepository(db, cipher),
		initInvitadoDirectory(cfg),
		func(ctx context.Context, plans []rules.NotificationPlan) error {
			return consumers.PersistPlans(ctx, plans, audienceResolver, repo, deliveryWorker)
		},
	))
	routes.RegisterCalendarRoutes(mux, calendarController, calendarController.Reminders(pushVerifier))

	// Formulario público de contacto: la consulta va por email al centro.
	routes.RegisterContactRoute(mux, controllers.NewContactController(emailSvc, os.Getenv("CONTACT_EMAIL")))

	// CORS en el propio servicio: en GCP no hay nginx que lo agregue.
	handler := observability.HTTPMiddleware(metrics, nil)(middlewares.CORS(middlewares.ParseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")))(mux))
	if grpcMode == "h2c" || grpcMode == "insecure" {
		handler = transport.NewH2CMuxHandler(handler, grpcServer)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("Servicio Notifications escuchando", slog.String("port", cfg.Port))
	if err := observability.ListenAndServeGraceful(context.Background(), srv, func(shutdownCtx context.Context) {
		cancelWorkers()
		deliveryWorker.Shutdown(shutdownCtx)
	}); err != nil {
		log.Fatalf("Error al iniciar el servidor HTTP: %v", err)
	}
}

func initEmailService(cfg *config.Config, opts *[]services.NotificationServiceOption) services.EmailService {
	if cfg.ResendAPIKey == "" {
		log.Println("Notice: RESEND_API_KEY is not configured; email dispatching will be disabled.")
		return nil
	}
	svc, err := services.NewDualResendEmailService(cfg.ResendAPIKey, cfg.ResendFromNotifications, cfg.ResendFromAlerts)
	if err != nil {
		log.Printf("Warning: failed to initialize Resend email service: %v", err)
		return nil
	}
	log.Println("Resend email service initialized successfully (dual-from support enabled).")
	*opts = append(*opts, services.WithEmailService(svc))
	return svc
}

func initPushService(opts *[]services.NotificationServiceOption) services.PushService {
	fcmSvc, err := services.NewFirebasePushService(context.Background())
	if err != nil {
		log.Printf("Notice: Firebase Push Service not active (will skip push until ADC is available): %v", err)
		return nil
	}
	log.Println("Firebase Cloud Messaging (FCM) push service initialized via Google Cloud ADC.")
	*opts = append(*opts, services.WithPushService(fcmSvc))
	return fcmSvc
}

func initAuthClient(cfg *config.Config, opts *[]services.NotificationServiceOption) clients.AuthClient {
	authTarget := cfg.AuthGRPCURL
	if authTarget == "" {
		authTarget = cfg.AuthServiceURL
	}
	if authTarget == "" {
		return nil
	}
	var authIDToken func(context.Context) (string, error)
	if cfg.UpstreamIDToken && strings.HasPrefix(authTarget, "https://") {
		authIDToken = idTokenPara(context.Background(), authTarget)
	}
	authCl, err := clients.NewAuthClient(authTarget, clients.WithIDToken(authIDToken), clients.WithJWTSecret(cfg.JWTSecret))
	if err != nil {
		log.Printf("Warning: failed to initialize Auth client for %s: %v", authTarget, err)
		return nil
	}
	log.Printf("Auth client connected to %s", authTarget)
	*opts = append(*opts, services.WithAuthClient(authCl))
	return authCl
}

// initInvitadoDirectory arma la consulta de invitados a auth, que es siempre por HTTP.
// Devuelve nil sin AUTH_SERVICE_URL: el calendario se puede ver pero no editar.
func initInvitadoDirectory(cfg *config.Config) clients.InvitadoDirectory {
	if cfg.AuthServiceURL == "" {
		log.Println("Notice: AUTH_SERVICE_URL is not set; calendar events cannot be created.")
		return nil
	}
	opts := []clients.AuthClientOption{clients.WithJWTSecret(cfg.JWTSecret)}
	if cfg.UpstreamIDToken && strings.HasPrefix(cfg.AuthServiceURL, "https://") {
		opts = append(opts, clients.WithIDToken(idTokenPara(context.Background(), cfg.AuthServiceURL)))
	}
	return clients.NewInvitadoDirectory(cfg.AuthServiceURL, opts...)
}

func initTemplateEngine(opts *[]services.NotificationServiceOption) templates.TemplateEngine {
	tmplEng, err := templates.NewTemplateEngine()
	if err != nil {
		log.Printf("Warning: failed to initialize embedded template engine: %v", err)
		return nil
	}
	log.Println("Embedded HTML template engine initialized successfully.")
	*opts = append(*opts, services.WithTemplateEngine(tmplEng))
	return tmplEng
}

func buildPushVerifier(cfg *config.Config) events.Verifier {
	isProd := cfg.Environment == "production"
	pushVerifier, err := events.NewPushVerifier(cfg.PubSubPushAuth, cfg.PubSubPushAudience, cfg.PubSubPushServiceAccounts, isProd)
	if err != nil {
		// En producción no se acepta ningún push sin verificar (PUBSUB_PUSH_AUTH=disabled
		// solo en local).
		if isProd {
			log.Fatalf("push verifier: %v", err)
		}
		log.Printf("Warning: push verifier initialization: %v (se aceptan push sin verificar: solo válido fuera de producción)", err)
		return events.NoVerifier{}
	}
	return pushVerifier
}

func buildNotificationGRPCServer(grpcController *controllers.GrpcNotificationController) (*grpc.Server, string) {
	grpcCfg := transport.GRPCServerConfigFromEnv("notifications")
	opts, err := transport.NewGRPCServerOptions(grpcCfg)
	if err != nil {
		log.Fatalf("invalid gRPC server security configuration: %v", err)
	}
	grpcServer := grpc.NewServer(opts...)
	notificationpb.RegisterNotificationIngestionServiceServer(grpcServer, grpcController)
	return grpcServer, grpcCfg.TLSMode
}

func startGRPCServer(port string, grpcServer *grpc.Server) {
	if port == "" {
		return
	}
	go func() {
		lis, err := net.Listen("tcp", ":"+port)
		if err != nil {
			log.Printf("Error: failed to listen on gRPC port %s: %v", port, err)
			return
		}
		log.Printf("Servicio Notifications (gRPC) escuchando en :%s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("Error serving gRPC: %v", err)
		}
	}()
}

func setupDatabase(dbURL string) *gorm.DB {
	if dbURL == "" {
		log.Println("Notice: DATABASE_URL_NOTIFICATIONS is not set. Running in-memory repository mode.")
		return nil
	}

	db, err := database.InitDatabase(dbURL)
	if err != nil {
		log.Printf("Warning: failed to connect to database: %v. Running in-memory repository mode.", err)
		return nil
	}

	log.Println("Database connection pool initialized successfully.")
	return db
}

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

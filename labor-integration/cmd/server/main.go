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

	"cloud.google.com/go/firestore"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
	"google.golang.org/grpc"

	"buenvivir/labor-integration/api/proto/laborpb"
	"buenvivir/labor-integration/internal/config"
	"buenvivir/labor-integration/internal/controllers"
	"buenvivir/labor-integration/internal/crypto"
	"buenvivir/labor-integration/internal/events"
	"buenvivir/labor-integration/internal/events/producers"
	"buenvivir/labor-integration/internal/observability"
	"buenvivir/labor-integration/internal/outbox"
	"buenvivir/labor-integration/internal/repositories"
	"buenvivir/labor-integration/internal/routes"
	"buenvivir/labor-integration/internal/services"
	"buenvivir/labor-integration/internal/transport"
)

const serviceName = "labor-integration"

func main() {
	ctx := context.Background()
	cfg := config.LoadConfig()
	observability.InitLogger(serviceName, cfg.AppEnv)
	metrics := observability.NewRegistry(serviceName)
	if err := transport.ValidateProductionEnvironment(cfg.AppEnv); err != nil {
		log.Fatalf("insecure environment configuration: %v", err)
	}
	validateJWTConfig(cfg)

	googleCredentials, err := config.GoogleCredentialsJSON()
	if err != nil {
		log.Fatalf("invalid Google credentials: %v", err)
	}

	firestoreClient, err := config.NewFirestoreClient(ctx)
	if err != nil {
		log.Fatalf("failed to initialize Firestore: %v", err)
	}
	defer func() { _ = firestoreClient.Close() }()

	// Auth Client (HTTP in Cloud Run via AUTH_SERVICE_URL, gRPC in local Docker)
	authTarget, authIDToken := resolveServiceEndpoint(ctx, cfg.AuthServiceURL, cfg.AuthServiceGRPCTarget, cfg.UpstreamIDToken)
	if authTarget == "" {
		log.Fatalf("invalid configuration: missing AUTH_SERVICE_URL or AUTH_SERVICE_GRPC_TARGET")
	}
	authServiceClient, err := repositories.NewAuthServiceClient(
		authTarget,
		repositories.WithAuthIDToken(authIDToken),
		repositories.WithAuthJWTSecret(cfg.JWTSecret),
	)
	if err != nil {
		log.Fatalf("failed to initialize auth service client: %v", err)
	}
	defer func() { _ = authServiceClient.Close() }()

	jobOfferRepo := repositories.NewJobOfferRepository(firestoreClient)
	jobApplicationRepo := repositories.NewJobApplicationRepository(firestoreClient)

	// Mensajería asíncrona (docs/eventos/README.md).
	relayCtx, cancelRelay := context.WithCancel(ctx)
	relay := startRelay(relayCtx, cfg, firestoreClient, googleCredentials)
	var writer *outbox.Writer
	if relay != nil {
		writer = outbox.NewWriter(firestoreClient, events.ProducerInsercionLaboral, relay.NotifyInline)
	}
	insercionLaboralProducer := producers.NewInsercionLaboral(writer, cfg.Events.TopicInsercionLaboral)

	// Education Client (HTTP in Cloud Run via EDUCATION_SERVICE_URL, gRPC in local Docker)
	eduTarget, eduIDToken := resolveServiceEndpoint(ctx, cfg.EducationServiceURL, cfg.EducationServiceGRPCTarget, cfg.UpstreamIDToken)

	jobOfferService := services.NewJobOfferService(
		jobOfferRepo,
		jobApplicationRepo,
		authServiceClient,
		services.WithOfferProducer(insercionLaboralProducer),
		services.WithSkillsClient(repositories.NewSkillsClient(eduTarget, eduIDToken)),
	)
	jobApplicationService := services.NewJobApplicationService(
		jobApplicationRepo,
		jobOfferRepo,
		authServiceClient,
		services.WithApplicationProducer(insercionLaboralProducer),
	)

	cipher, err := crypto.LoadKeyRingFromEnv(ctx)
	if err != nil {
		log.Fatalf("encryption keyring initialization failed: %v", err)
	}

	jobOfferController := controllers.NewJobOfferController(jobOfferService).
		WithAudit(repositories.NewAuditRepository(firestoreClient, cipher))
	jobApplicationController := controllers.NewJobApplicationController(jobApplicationService)

	r := chi.NewRouter()
	r.Use(observability.HTTPMiddleware(metrics, chiRoutePattern))
	r.Use(middleware.Recoverer)

	routes.RegisterRoutes(r, routes.Controllers{
		JobOffer:       jobOfferController,
		JobApplication: jobApplicationController,
	})
	if observability.MetricsEnabled() {
		r.Handle("/metrics", metrics.Handler())
	}

	handler := mountLaborGRPC(r, jobApplicationRepo)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("Labor Integration Service listening", slog.String("port", cfg.Port))
	if err := observability.ListenAndServeGraceful(ctx, server, func(shutdownCtx context.Context) {
		cancelRelay()
		relay.Shutdown(shutdownCtx)
	}); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func validateJWTConfig(cfg *config.Config) {
	// Sin JWT_SECRET el servicio confía en los headers X-User-* (los pone nginx en local).
	// En producción no es seguro: el API Gateway de GCP no los pisa.
	if cfg.JWTSecret == "" && strings.EqualFold(cfg.AppEnv, "production") {
		log.Fatalf("invalid configuration: JWT_SECRET es obligatorio en producción")
	}
	if cfg.JWTSecret == "" {
		log.Printf("Warning: JWT_SECRET vacío: la identidad sale de los headers X-User-* del gateway (solo válido en local)")
	}
}

func mountLaborGRPC(handler http.Handler, repo repositories.JobApplicationRepository) http.Handler {
	appLister, ok := repo.(repositories.ApplicationSummaryLister)
	if !ok {
		return handler
	}
	grpcLaborCtrl := controllers.NewGrpcLaborController(appLister)
	grpcServer, grpcMode := buildLaborGRPCServer(grpcLaborCtrl)
	if grpcMode == "mtls" || grpcMode == "tls" || grpcMode == "insecure" {
		startLaborGRPCServer(grpcServer)
	}
	if grpcMode == "h2c" || grpcMode == "insecure" {
		return transport.NewH2CMuxHandler(handler, grpcServer)
	}
	return handler
}

func buildLaborGRPCServer(ctrl laborpb.LaborServiceServer) (*grpc.Server, string) {
	grpcCfg := transport.GRPCServerConfigFromEnv(serviceName)
	opts, err := transport.NewGRPCServerOptions(grpcCfg)
	if err != nil {
		log.Fatalf("invalid gRPC server security configuration: %v", err)
	}
	grpcServer := grpc.NewServer(opts...)
	laborpb.RegisterLaborServiceServer(grpcServer, ctrl)
	return grpcServer, grpcCfg.TLSMode
}

func startLaborGRPCServer(grpcServer *grpc.Server) {
	port := strings.TrimSpace(os.Getenv("GRPC_PORT"))
	if port == "" {
		port = "50055"
	}
	go func() {
		lis, err := net.Listen("tcp", ":"+port)
		if err != nil {
			log.Printf("failed to listen on gRPC port %s: %v", port, err)
			return
		}
		log.Printf("Labor Integration gRPC service listening on :%s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("failed to serve gRPC: %v", err)
		}
	}()
}

func resolveServiceEndpoint(ctx context.Context, httpURL, grpcTarget string, useIDToken bool) (string, func(context.Context) (string, error)) {
	target := grpcTarget
	if target == "" {
		target = httpURL
	}
	if useIDToken && strings.HasPrefix(target, "https://") {
		return target, idTokenPara(ctx, target)
	}
	return target, nil
}

func chiRoutePattern(req *http.Request) string {
	if rc := chi.RouteContext(req.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

func startRelay(ctx context.Context, cfg *config.Config, client *firestore.Client, googleCredentials []byte) *outbox.Relay {
	if !cfg.Events.PublishEnabled() {
		log.Println("PUBSUB_PROJECT_ID vacío: labor-integration no publica eventos")
		return nil
	}
	var opts []option.ClientOption
	if googleCredentials != nil {
		opts = append(opts, option.WithCredentialsJSON(googleCredentials)) //nolint:staticcheck // inline credentials injected in Cloud Run CD
	}
	publisher, err := outbox.NewPubSubPublisher(ctx, cfg.Events.ProjectID, opts...)
	if err != nil {
		log.Fatalf("no se pudo inicializar Pub/Sub: %v", err)
	}
	relay := outbox.NewRelay(client, publisher, slog.Default())
	go relay.Run(ctx)
	return relay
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

package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/go-chi/chi/v5"
	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
	"google.golang.org/grpc"

	"buenvivir/human-promotion/api/proto/humanpromotionpb"
	"buenvivir/human-promotion/internal/audit"
	"buenvivir/human-promotion/internal/config"
	"buenvivir/human-promotion/internal/controllers"
	"buenvivir/human-promotion/internal/crypto"
	"buenvivir/human-promotion/internal/events"
	"buenvivir/human-promotion/internal/events/consumers"
	"buenvivir/human-promotion/internal/events/producers"
	"buenvivir/human-promotion/internal/middlewares"
	"buenvivir/human-promotion/internal/observability"
	"buenvivir/human-promotion/internal/outbox"
	"buenvivir/human-promotion/internal/repositories"
	"buenvivir/human-promotion/internal/routes"
	"buenvivir/human-promotion/internal/services"
	"buenvivir/human-promotion/internal/transport"
)

const serviceName = "human-promotion"

func main() {
	observability.InitLogger(serviceName, os.Getenv("APP_ENV"))
	metrics := observability.NewRegistry(serviceName)

	cfg := config.LoadConfig()
	ctx := context.Background()
	if err := transport.ValidateProductionEnvironment(os.Getenv("APP_ENV")); err != nil {
		fatal("configuración de entorno insegura", err)
	}

	fieldCipher, err := crypto.LoadKeyRingFromEnv(ctx)
	if err != nil {
		fatal("no se pudo inicializar el anillo de claves de cifrado", err)
	}
	audit.SetCipher(fieldCipher)

	// Antes de NewFirestoreClient, que limpia la variable de credenciales.
	googleCredentials, err := repositories.GoogleCredentialsJSON()
	if err != nil {
		fatal("credenciales de Google inválidas", err)
	}

	firestoreClient, err := repositories.NewFirestoreClient(ctx)
	if err != nil {
		fatal("no se pudo inicializar Firestore", err)
	}
	defer func() { _ = firestoreClient.Close() }()

	authTarget, authIDToken := resolveServiceEndpoint(ctx, cfg.AuthServiceURL, cfg.AuthServiceGRPCTarget, cfg.UpstreamIDToken)
	if authTarget == "" {
		fatal("configuración inválida", errors.New("falta AUTH_SERVICE_URL o AUTH_SERVICE_GRPC_TARGET"))
	}
	authDirectory, err := repositories.NewAuthDirectory(authTarget, authIDToken)
	if err != nil {
		fatal("no se pudo crear el cliente de auth-service", err)
	}
	defer func() { _ = authDirectory.Close() }()

	// Mensajería asíncrona (docs/eventos/README.md).
	relayCtx, cancelRelay := context.WithCancel(ctx)
	relay := startRelay(relayCtx, cfg, firestoreClient, googleCredentials)
	var writer *outbox.Writer
	if relay != nil {
		writer = outbox.NewWriter(firestoreClient, events.ProducerPromocionHumana, relay.NotifyInline)
	}
	eventProducer := producers.NewPromocionHumana(writer, cfg.Events.TopicPromocion)

	fichaRepo := repositories.NewFichaRepository(firestoreClient, eventProducer)
	hitoRepo := repositories.NewHitoRepository(firestoreClient, eventProducer)

	jwtService := services.NewJWTService()
	eduTarget, eduIDToken := resolveServiceEndpoint(ctx, cfg.EducationServiceURL, cfg.EducationServiceGRPCTarget, cfg.UpstreamIDToken)
	fichaService := services.NewFichaService(fichaRepo, fieldCipher, authDirectory, repositories.NewEducationClient(eduTarget, eduIDToken))
	hitoService := services.NewHitoService(hitoRepo, fichaRepo, fieldCipher, authDirectory)
	// Interfaz en nil si no hay bucket: el servicio arranca igual, sin fotos.
	fotoStorage := initFotoStorage(ctx, cfg.FotosBucket, googleCredentials, fieldCipher)
	fotoService := services.NewFotoService(repositories.NewFotoRepository(firestoreClient), hitoRepo, fichaRepo, authDirectory, fotoStorage)
	actividadService := services.NewActividadService(repositories.NewLineaTiempoRepository(firestoreClient, fieldCipher), fichaRepo)
	services.SetActividadAuthDirectory(actividadService, authDirectory)
	participanteService := services.NewParticipanteService(authDirectory, fichaRepo, hitoRepo, fieldCipher, actividadService)
	pdfService := services.NewPDFService(fichaService, hitoService, actividadService)
	services.SetPDFServiceFotos(pdfService, fotoService)

	r := chi.NewRouter()
	r.Use(observability.HTTPMiddleware(metrics, chiRoutePattern))
	middlewares.SetupMiddlewares(r, cfg.CORSAllowedOrigins)
	if observability.MetricsEnabled() {
		r.Handle("/metrics", metrics.Handler())
	}
	indicadoresRepo := repositories.NewIndicadoresRepository(firestoreClient)
	routes.RegisterRoutes(r, jwtService, routes.Controllers{
		Ficha:        controllers.NewFichaController(fichaService, pdfService),
		Hito:         controllers.NewHitoController(hitoService),
		Foto:         controllers.NewFotoController(fotoService),
		Participante: controllers.NewParticipanteController(participanteService),
		Indicadores:  controllers.NewIndicadoresController(indicadoresRepo),
		Actividad:    controllers.NewActividadController(actividadService),
		Auditoria:    controllers.NewAuditoriaController(services.NewAuditoriaService(repositories.NewAuditoriaRepository(firestoreClient, fieldCipher), authDirectory)),
	})

	grpcHPController := controllers.NewGrpcHumanPromotionController(indicadoresRepo)
	grpcServer, grpcMode := buildHumanPromotionGRPCServer(grpcHPController)
	if grpcMode == "mtls" || grpcMode == "tls" || grpcMode == "insecure" {
		startHumanPromotionGRPCServer(grpcServer)
	}

	handler := routes.WithAsync(r, asyncEndpoints(cfg, firestoreClient, fichaRepo, relay, fieldCipher))
	if grpcMode == "h2c" || grpcMode == "insecure" {
		handler = transport.NewH2CMuxHandler(handler, grpcServer)
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	slog.Info("Servicio Human Promotion escuchando", slog.String("port", cfg.Port))
	if err := observability.ListenAndServeGraceful(ctx, server, func(shutdownCtx context.Context) {
		cancelRelay()
		relay.Shutdown(shutdownCtx)
	}); err != nil {
		fatal("error al iniciar el servidor", err)
	}
}

func fatal(msg string, err error) {
	slog.Error(msg, slog.String("error", err.Error()))
	os.Exit(1)
}

func buildHumanPromotionGRPCServer(ctrl humanpromotionpb.HumanPromotionServiceServer) (*grpc.Server, string) {
	grpcCfg := transport.GRPCServerConfigFromEnv(serviceName)
	opts, err := transport.NewGRPCServerOptions(grpcCfg)
	if err != nil {
		fatal("configuración gRPC inválida", err)
	}
	grpcServer := grpc.NewServer(opts...)
	humanpromotionpb.RegisterHumanPromotionServiceServer(grpcServer, ctrl)
	return grpcServer, grpcCfg.TLSMode
}

func startHumanPromotionGRPCServer(grpcServer *grpc.Server) {
	port := strings.TrimSpace(os.Getenv("GRPC_PORT"))
	if port == "" {
		port = "50054"
	}
	go func() {
		lis, err := net.Listen("tcp", ":"+port)
		if err != nil {
			slog.Error("failed to listen on gRPC port", "port", port, "error", err)
			return
		}
		slog.Info("Human Promotion gRPC service listening", "port", port)
		if err := grpcServer.Serve(lis); err != nil {
			slog.Error("failed to serve gRPC", "error", err)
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

func initFotoStorage(ctx context.Context, bucket string, googleCredentials []byte, fieldCipher crypto.Cipher) repositories.FotoStorage {
	if bucket == "" {
		return nil
	}
	store, err := repositories.NewGCSFotoStorage(ctx, bucket, googleCredentials, fieldCipher)
	if err != nil {
		fatal("no se pudo inicializar el almacenamiento de fotos", err)
	}
	return store
}

func chiRoutePattern(req *http.Request) string {
	if rc := chi.RouteContext(req.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

// startRelay arranca el publicador del outbox si hay proyecto de Pub/Sub
// configurado; si no, el servicio no publica eventos (devuelve nil).
func startRelay(ctx context.Context, cfg *config.Config, client *firestore.Client, googleCredentials []byte) *outbox.Relay {
	if !cfg.Events.PublishEnabled() {
		slog.Info("PUBSUB_PROJECT_ID vacío: human-promotion no publica eventos")
		return nil
	}
	var opts []option.ClientOption
	if googleCredentials != nil {
		opts = append(opts, option.WithCredentialsJSON(googleCredentials)) //nolint:staticcheck // mismo criterio que NewFirestoreClient (credenciales inline)
	}
	publisher, err := outbox.NewPubSubPublisher(ctx, cfg.Events.ProjectID, opts...)
	if err != nil {
		fatal("no se pudo inicializar Pub/Sub", err)
	}
	relay := outbox.NewRelay(client, publisher, slog.Default())
	go relay.Run(ctx)
	return relay
}

// asyncEndpoints expone los push de Pub/Sub solo si se puede verificar
// quién los manda.
func asyncEndpoints(cfg *config.Config, client *firestore.Client, fichas repositories.FichaRepository, relay *outbox.Relay, cipher crypto.Cipher) routes.AsyncEndpoints {
	var a routes.AsyncEndpoints
	if !cfg.Events.ConsumeEnabled() {
		return a
	}
	verifier, err := events.NewPushVerifier(cfg.Events.PushAuth, cfg.Events.PushAudience, cfg.Events.PushServiceAccounts, cfg.Events.Production)
	if err != nil {
		fatal("configuración de Pub/Sub inválida", err)
	}
	store := outbox.NewFirestoreProcessedStore(client)
	obsTarget := cfg.EducationServiceGRPCTarget
	if obsTarget == "" {
		obsTarget = cfg.EducationServiceURL
	}
	a.Educacion = consumers.NewEducacion(verifier, store, repositories.NewLineaTiempoRepository(client, cipher), slog.Default(), repositories.NewEducationObservationReader(obsTarget))
	a.Usuarios = consumers.NewUsuarios(verifier, store, fichas, slog.Default())
	if relay != nil {
		a.OutboxFlush = relay.FlushHandler(verifier)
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

package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// MetadataServiceAuth carries the internal service-to-service JWT without colliding with Cloud Run OIDC Authorization.
	MetadataServiceAuth = "x-service-authorization"
	metadataAuth        = "authorization"
	bearerPrefix        = "Bearer "
	httpsSchemePrefix   = "https://"
)

// NewH2CMuxHandler multiplexes HTTP/1.1+HTTP/2 REST requests and gRPC requests on a single port.
func NewH2CMuxHandler(httpHandler http.Handler, grpcServer *grpc.Server) http.Handler {
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if grpcServer != nil && r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			grpcServer.ServeHTTP(w, r)
			return
		}
		httpHandler.ServeHTTP(w, r)
	})
	return h2c.NewHandler(mux, &http2.Server{})
}

// GRPCServerConfig defines transport security and authentication policy for a gRPC server.
type GRPCServerConfig struct {
	TLSMode          string
	CertFile         string
	KeyFile          string
	CAFile           string
	ServiceJWTSecret string
	ExpectedAudience string
	AllowedIssuers   []string
	Environment      string
	SkipAuthMethods  []string
}

// GRPCServerConfigFromEnv builds a GRPCServerConfig using standard environment variables.
func GRPCServerConfigFromEnv(serviceName string) GRPCServerConfig {
	env := currentEnv()
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("GRPC_TLS_MODE")))
	if mode == "" {
		if IsStrictEnvironment(env) {
			mode = "h2c"
		} else if os.Getenv("GRPC_TLS_CERT_FILE") != "" && os.Getenv("GRPC_TLS_KEY_FILE") != "" {
			mode = "mtls"
		} else {
			mode = "insecure"
		}
	}
	secret := strings.TrimSpace(os.Getenv("INTERNAL_GRPC_JWT_SECRET"))
	if secret == "" {
		secret = strings.TrimSpace(os.Getenv("JWT_SECRET"))
	}
	return GRPCServerConfig{
		TLSMode:          mode,
		CertFile:         strings.TrimSpace(os.Getenv("GRPC_TLS_CERT_FILE")),
		KeyFile:          strings.TrimSpace(os.Getenv("GRPC_TLS_KEY_FILE")),
		CAFile:           strings.TrimSpace(os.Getenv("GRPC_TLS_CA_FILE")),
		ServiceJWTSecret: secret,
		ExpectedAudience: serviceName,
		Environment:      env,
		SkipAuthMethods:  []string{"/grpc.health.v1.Health/Check", "/grpc.health.v1.Health/Watch"},
	}
}

// NewGRPCServerOptions produces grpc.ServerOption values enforcing TLS/mTLS and Service JWT verification.
func NewGRPCServerOptions(cfg GRPCServerConfig) ([]grpc.ServerOption, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.TLSMode))
	if mode == "" {
		if IsStrictEnvironment(cfg.Environment) {
			mode = "h2c"
		} else {
			mode = "insecure"
		}
	}

	if IsStrictEnvironment(cfg.Environment) {
		if mode == "insecure" {
			return nil, fmt.Errorf("insecure gRPC server mode is forbidden in %s environment", cfg.Environment)
		}
		if strings.TrimSpace(cfg.ServiceJWTSecret) == "" {
			return nil, fmt.Errorf("INTERNAL_GRPC_JWT_SECRET is required in %s environment", cfg.Environment)
		}
	}

	var opts []grpc.ServerOption
	switch mode {
	case "mtls":
		tlsCfg, err := LoadServerTLSConfig(cfg.CertFile, cfg.KeyFile, cfg.CAFile, true)
		if err != nil {
			return nil, err
		}
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsCfg)))
	case "tls":
		tlsCfg, err := LoadServerTLSConfig(cfg.CertFile, cfg.KeyFile, cfg.CAFile, false)
		if err != nil {
			return nil, err
		}
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsCfg)))
	case "h2c", "insecure":
		// h2c terminates TLS at Cloud Run GFE; insecure is restricted to local/dev.
	default:
		return nil, fmt.Errorf("unsupported GRPC_TLS_MODE %q", cfg.TLSMode)
	}

	if strings.TrimSpace(cfg.ServiceJWTSecret) != "" {
		opts = append(opts,
			grpc.ChainUnaryInterceptor(serviceJWTUnaryInterceptor(cfg)),
			grpc.ChainStreamInterceptor(serviceJWTStreamInterceptor(cfg)),
		)
	}
	return opts, nil
}

func serviceJWTUnaryInterceptor(cfg GRPCServerConfig) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if slices.Contains(cfg.SkipAuthMethods, info.FullMethod) {
			return handler(ctx, req)
		}
		if err := authenticateIncomingGRPC(ctx, cfg); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

func serviceJWTStreamInterceptor(cfg GRPCServerConfig) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if slices.Contains(cfg.SkipAuthMethods, info.FullMethod) {
			return handler(srv, ss)
		}
		if err := authenticateIncomingGRPC(ss.Context(), cfg); err != nil {
			return err
		}
		return handler(srv, ss)
	}
}

func authenticateIncomingGRPC(ctx context.Context, cfg GRPCServerConfig) error {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "missing gRPC metadata")
	}
	raw := firstMetadataValue(md, MetadataServiceAuth)
	if raw == "" {
		raw = firstMetadataValue(md, metadataAuth)
	}
	if raw == "" {
		return status.Error(codes.Unauthenticated, "missing service authorization token")
	}
	token := strings.TrimSpace(strings.TrimPrefix(raw, bearerPrefix))
	if token == "" {
		return status.Error(codes.Unauthenticated, "empty service authorization token")
	}
	if _, err := VerifyServiceJWT(token, cfg.ServiceJWTSecret, cfg.ExpectedAudience, cfg.AllowedIssuers); err != nil {
		return status.Errorf(codes.Unauthenticated, "invalid service token: %v", err)
	}
	return nil
}

func firstMetadataValue(md metadata.MD, key string) string {
	vals := md.Get(key)
	if len(vals) == 0 {
		return ""
	}
	return strings.TrimSpace(vals[0])
}

// GRPCClientConfig defines transport and authentication settings for an internal gRPC client.
type GRPCClientConfig struct {
	Target           string
	TLSMode          string
	CertFile         string
	KeyFile          string
	CAFile           string
	ServerName       string
	OIDCAudience     string
	UseOIDC          bool
	ServiceJWTSecret string
	Issuer           string
	Audience         string
	Environment      string
	TokenSource      oauth2.TokenSource
}

// NormalizeGRPCTarget converts URLs or host:port addresses into a canonical gRPC dial target and OIDC audience.
func NormalizeGRPCTarget(raw string) (target, oidcAudience, inferredMode string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", ""
	}
	if strings.HasPrefix(trimmed, httpsSchemePrefix) || strings.HasPrefix(trimmed, "http://") {
		u, err := url.Parse(trimmed)
		if err == nil && u.Host != "" {
			host := u.Host
			if _, _, splitErr := net.SplitHostPort(host); splitErr != nil {
				if u.Scheme == "https" {
					host += ":443"
				} else {
					host += ":80"
				}
			}
			if u.Scheme == "https" {
				return host, httpsSchemePrefix + u.Hostname(), "tls"
			}
			return host, "", "insecure"
		}
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err == nil && port == "443" {
		return trimmed, httpsSchemePrefix + host, "tls"
	}
	return trimmed, "", ""
}

// GRPCClientConfigFromEnv constructs a GRPCClientConfig from target and standard environment variables.
func GRPCClientConfigFromEnv(rawTarget, targetService, callerService string) GRPCClientConfig {
	env := currentEnv()
	target, audience, inferred := NormalizeGRPCTarget(rawTarget)
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("GRPC_TLS_MODE")))
	if mode == "" || mode == "h2c" {
		// Server-side GRPC_TLS_MODE=h2c on Cloud Run corresponds to client-side TLS 1.3 to port 443.
		if inferred != "" {
			mode = inferred
		} else if IsStrictEnvironment(env) {
			mode = "tls"
		} else if os.Getenv("GRPC_TLS_CERT_FILE") != "" && os.Getenv("GRPC_TLS_CA_FILE") != "" {
			mode = "mtls"
		} else {
			mode = "insecure"
		}
	}

	useOIDC := false
	if oidcRaw := strings.ToLower(strings.TrimSpace(os.Getenv("GRPC_USE_OIDC"))); oidcRaw != "" {
		useOIDC = oidcRaw == "true" || oidcRaw == "1"
	} else if mode == "tls" && audience != "" {
		if upstreamRaw := strings.ToLower(strings.TrimSpace(os.Getenv("UPSTREAM_ID_TOKEN"))); upstreamRaw != "" {
			useOIDC = upstreamRaw == "true" || upstreamRaw == "1"
		} else if IsStrictEnvironment(env) {
			useOIDC = true
		}
	}

	secret := strings.TrimSpace(os.Getenv("INTERNAL_GRPC_JWT_SECRET"))
	if secret == "" {
		secret = strings.TrimSpace(os.Getenv("JWT_SECRET"))
	}

	return GRPCClientConfig{
		Target:           target,
		TLSMode:          mode,
		CertFile:         strings.TrimSpace(os.Getenv("GRPC_TLS_CERT_FILE")),
		KeyFile:          strings.TrimSpace(os.Getenv("GRPC_TLS_KEY_FILE")),
		CAFile:           strings.TrimSpace(os.Getenv("GRPC_TLS_CA_FILE")),
		OIDCAudience:     audience,
		UseOIDC:          useOIDC,
		ServiceJWTSecret: secret,
		Issuer:           callerService,
		Audience:         targetService,
		Environment:      env,
	}
}

// NewGRPCClientConn creates a secured gRPC ClientConn enforcing TLS 1.3/mTLS, OIDC, and Service JWT credentials.
func NewGRPCClientConn(ctx context.Context, cfg GRPCClientConfig) (*grpc.ClientConn, error) {
	if strings.TrimSpace(cfg.Target) == "" {
		return nil, errors.New("gRPC target address is empty")
	}
	mode, err := resolveClientTLSMode(cfg)
	if err != nil {
		return nil, err
	}

	transportOpt, requireTLS, err := buildClientTransportDialOption(cfg, mode)
	if err != nil {
		return nil, err
	}
	dialOpts := []grpc.DialOption{transportOpt}

	ts, err := buildClientOIDCTokenSource(ctx, cfg)
	if err != nil {
		return nil, err
	}

	if ts != nil || strings.TrimSpace(cfg.ServiceJWTSecret) != "" {
		dialOpts = append(dialOpts, grpc.WithPerRPCCredentials(&servicePerRPCCreds{
			tokenSource:      ts,
			serviceJWTSecret: cfg.ServiceJWTSecret,
			issuer:           cfg.Issuer,
			audience:         cfg.Audience,
			requireTLS:       requireTLS,
		}))
	}

	return grpc.NewClient(cfg.Target, dialOpts...)
}

func resolveClientTLSMode(cfg GRPCClientConfig) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.TLSMode))
	if mode == "" {
		if IsStrictEnvironment(cfg.Environment) {
			mode = "tls"
		} else {
			mode = "insecure"
		}
	}
	if IsStrictEnvironment(cfg.Environment) && mode == "insecure" {
		return "", fmt.Errorf("insecure gRPC client mode is forbidden in %s environment", cfg.Environment)
	}
	return mode, nil
}

func buildClientTransportDialOption(cfg GRPCClientConfig, mode string) (grpc.DialOption, bool, error) {
	switch mode {
	case "tls":
		tlsCfg := &tls.Config{
			MinVersion: tls.VersionTLS13,
			ServerName: cfg.ServerName,
		}
		if cfg.CAFile != "" {
			pool, err := loadCertPool(cfg.CAFile)
			if err != nil {
				return nil, false, err
			}
			tlsCfg.RootCAs = pool
		}
		return grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)), true, nil
	case "mtls":
		serverName := cfg.ServerName
		if serverName == "" {
			if host, _, err := net.SplitHostPort(cfg.Target); err == nil {
				serverName = host
			}
		}
		tlsCfg, err := LoadClientTLSConfig(cfg.CertFile, cfg.KeyFile, cfg.CAFile, serverName)
		if err != nil {
			return nil, false, err
		}
		return grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)), true, nil
	case "insecure":
		return grpc.WithTransportCredentials(insecure.NewCredentials()), false, nil
	default:
		return nil, false, fmt.Errorf("unsupported client GRPC_TLS_MODE %q", cfg.TLSMode)
	}
}

func buildClientOIDCTokenSource(ctx context.Context, cfg GRPCClientConfig) (oauth2.TokenSource, error) {
	if !cfg.UseOIDC {
		return nil, nil
	}
	if cfg.TokenSource != nil {
		return cfg.TokenSource, nil
	}
	if strings.TrimSpace(cfg.OIDCAudience) == "" {
		return nil, errors.New("OIDCAudience is required when UseOIDC is enabled")
	}
	ts, err := idtoken.NewTokenSource(ctx, cfg.OIDCAudience)
	if err != nil {
		return nil, fmt.Errorf("failed creating OIDC token source for %s: %w", cfg.OIDCAudience, err)
	}
	return ts, nil
}

type servicePerRPCCreds struct {
	tokenSource      oauth2.TokenSource
	serviceJWTSecret string
	issuer           string
	audience         string
	requireTLS       bool
}

func (c *servicePerRPCCreds) GetRequestMetadata(_ context.Context, _ ...string) (map[string]string, error) {
	md := make(map[string]string, 2)
	if c.tokenSource != nil {
		tok, err := c.tokenSource.Token()
		if err != nil {
			return nil, fmt.Errorf("failed obtaining OIDC token: %w", err)
		}
		md[metadataAuth] = bearerPrefix + tok.AccessToken
	}
	if strings.TrimSpace(c.serviceJWTSecret) != "" {
		jwtToken, err := SignServiceJWT(c.serviceJWTSecret, c.issuer, c.audience, 60*time.Second)
		if err != nil {
			return nil, fmt.Errorf("failed signing service JWT: %w", err)
		}
		md[MetadataServiceAuth] = bearerPrefix + jwtToken
	}
	return md, nil
}

func (c *servicePerRPCCreds) RequireTransportSecurity() bool {
	return c.requireTLS
}

func currentEnv() string {
	for _, key := range []string{"APP_ENV", "ENVIRONMENT", "ENV"} {
		if env := strings.TrimSpace(os.Getenv(key)); env != "" {
			return env
		}
	}
	return ""
}

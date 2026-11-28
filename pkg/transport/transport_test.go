package transport_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"buenvivir/pkg/transport"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

func TestValidatePostgresDSN(t *testing.T) {
	tests := []struct {
		name    string
		dsn     string
		env     string
		wantErr bool
	}{
		{"prod verify-full url", "postgres://u:p@db.neon.tech/app?sslmode=verify-full&channel_binding=require", "production", false},
		{"prod require url rejected", "postgres://u:p@db.neon.tech/app?sslmode=require", "production", true},
		{"testing disable libpq rejected", "host=db.neon.tech dbname=app sslmode=disable", "testing", true},
		{"testing verify-full libpq ok", "host=db.neon.tech dbname=app sslmode=verify-full", "testing", false},
		{"dev localhost disable ok", "host=localhost dbname=app sslmode=disable", "development", false},
		{"dev neon disable rejected", "postgres://u:p@ep-1.neon.tech/app?sslmode=disable", "development", true},
		{"empty dsn rejected", "", "development", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := transport.ValidatePostgresDSN(tc.dsn, tc.env)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidatePostgresDSN(%q, %q) err=%v wantErr=%v", tc.dsn, tc.env, err, tc.wantErr)
			}
		})
	}
}

func TestValidateProductionEnvironment(t *testing.T) {
	// Arrange
	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8080")

	// Act & Assert
	if err := transport.ValidateProductionEnvironment("production"); err == nil {
		t.Fatal("expected error when emulator host is set in production")
	}
	if err := transport.ValidateProductionEnvironment("development"); err != nil {
		t.Fatalf("expected development to allow emulator host, got %v", err)
	}
}

func TestServiceJWT_SignAndVerify(t *testing.T) {
	// Arrange
	const secret = "test-internal-service-jwt-secret-32b"

	// Act
	tok, err := transport.SignServiceJWT(secret, "dashboard", "auth", time.Minute)
	if err != nil {
		t.Fatalf("SignServiceJWT: %v", err)
	}
	claims, err := transport.VerifyServiceJWT(tok, secret, "auth", []string{"dashboard", "education"})
	if err != nil {
		t.Fatalf("VerifyServiceJWT: %v", err)
	}

	// Assert
	if claims.Issuer != "dashboard" || claims.Audience != "auth" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if _, err := transport.VerifyServiceJWT(tok, "wrong-secret", "auth", nil); err == nil {
		t.Fatal("expected error for wrong secret")
	}
	if _, err := transport.VerifyServiceJWT(tok, secret, "education", nil); err == nil {
		t.Fatal("expected error for wrong audience")
	}
	if _, err := transport.VerifyServiceJWT(tok, secret, "auth", []string{"education"}); err == nil {
		t.Fatal("expected error for unauthorized issuer")
	}

	// Reject alg=none forgery
	parts := strings.Split(tok, ".")
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	forged := noneHeader + "." + parts[1] + "."
	if _, err := transport.VerifyServiceJWT(forged, secret, "auth", nil); err == nil {
		t.Fatal("expected alg=none token to be rejected")
	}
}

func TestNormalizeGRPCTarget(t *testing.T) {
	target, aud, mode := transport.NormalizeGRPCTarget("https://auth-svc-xyz.a.run.app")
	if target != "auth-svc-xyz.a.run.app:443" || aud != "https://auth-svc-xyz.a.run.app" || mode != "tls" {
		t.Fatalf("unexpected normalization: target=%q aud=%q mode=%q", target, aud, mode)
	}
}

func TestGRPC_MTLSAndServiceJWTEndToEnd(t *testing.T) {
	// Arrange: generate ephemeral CA, server cert, and client cert in t.TempDir()
	dir := t.TempDir()
	caFile, srvCert, srvKey, cliCert, cliKey := generateTestMTLSFiles(t, dir)
	const secret = "internal-mtls-test-secret-32-bytes"

	srvOpts, err := transport.NewGRPCServerOptions(transport.GRPCServerConfig{
		TLSMode:          "mtls",
		CertFile:         srvCert,
		KeyFile:          srvKey,
		CAFile:           caFile,
		ServiceJWTSecret: secret,
		ExpectedAudience: "auth",
		AllowedIssuers:   []string{"dashboard"},
		Environment:      "production",
	})
	if err != nil {
		t.Fatalf("NewGRPCServerOptions: %v", err)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer func() { _ = lis.Close() }()

	srv := grpc.NewServer(srvOpts...)
	hs := health.NewServer()
	hs.SetServingStatus("auth", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	// Act: authorized client
	conn, err := transport.NewGRPCClientConn(context.Background(), transport.GRPCClientConfig{
		Target:           lis.Addr().String(),
		TLSMode:          "mtls",
		CertFile:         cliCert,
		KeyFile:          cliKey,
		CAFile:           caFile,
		ServerName:       "localhost",
		ServiceJWTSecret: secret,
		Issuer:           "dashboard",
		Audience:         "auth",
		Environment:      "production",
	})
	if err != nil {
		t.Fatalf("NewGRPCClientConn: %v", err)
	}
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: "auth"})

	// Assert: authorized succeeds
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("authorized mTLS call failed: resp=%v err=%v", resp, err)
	}

	// Act: unauthorized issuer rejected by Service JWT interceptor
	badConn, err := transport.NewGRPCClientConn(context.Background(), transport.GRPCClientConfig{
		Target:           lis.Addr().String(),
		TLSMode:          "mtls",
		CertFile:         cliCert,
		KeyFile:          cliKey,
		CAFile:           caFile,
		ServerName:       "localhost",
		ServiceJWTSecret: secret,
		Issuer:           "rogue-service",
		Audience:         "auth",
		Environment:      "production",
	})
	if err != nil {
		t.Fatalf("badConn: %v", err)
	}
	defer func() { _ = badConn.Close() }()

	_, err = healthpb.NewHealthClient(badConn).Check(ctx, &healthpb.HealthCheckRequest{Service: "auth"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated for rogue issuer, got %v", err)
	}
}

func TestTransport_ConfigsH2CMuxAndHardenedHTTPClient(t *testing.T) {
	// Arrange & Act: hardened HTTP client
	hc := transport.NewHardenedHTTPClient(0)
	if hc.Timeout <= 0 {
		t.Fatal("expected default timeout on hardened HTTP client")
	}

	// Production rejections
	if _, err := transport.NewGRPCServerOptions(transport.GRPCServerConfig{
		TLSMode:     "insecure",
		Environment: "production",
	}); err == nil {
		t.Fatal("expected insecure gRPC server to fail in production")
	}
	if _, err := transport.NewGRPCServerOptions(transport.GRPCServerConfig{
		TLSMode:     "h2c",
		Environment: "production",
	}); err == nil {
		t.Fatal("expected missing JWT secret to fail in production")
	}
	if _, err := transport.NewGRPCClientConn(context.Background(), transport.GRPCClientConfig{
		Target:      "auth:50051",
		TLSMode:     "insecure",
		Environment: "production",
	}); err == nil {
		t.Fatal("expected insecure gRPC client to fail in production")
	}
	if _, err := transport.NewGRPCClientConn(context.Background(), transport.GRPCClientConfig{}); err == nil {
		t.Fatal("expected empty target error")
	}

	// Env config resolution (APP_ENV + UPSTREAM_ID_TOKEN + defaults)
	t.Setenv("ENVIRONMENT", "")
	t.Setenv("ENV", "")
	t.Setenv("APP_ENV", "testing")
	t.Setenv("GRPC_TLS_MODE", "h2c")
	t.Setenv("INTERNAL_GRPC_JWT_SECRET", "prod-secret")
	t.Setenv("GRPC_USE_OIDC", "")
	t.Setenv("UPSTREAM_ID_TOKEN", "")

	srvCfg := transport.GRPCServerConfigFromEnv("auth")
	if srvCfg.TLSMode != "h2c" || srvCfg.ExpectedAudience != "auth" || srvCfg.ServiceJWTSecret != "prod-secret" || srvCfg.Environment != "testing" {
		t.Fatalf("unexpected server cfg: %+v", srvCfg)
	}
	cliCfg := transport.GRPCClientConfigFromEnv("https://auth-xyz.a.run.app", "auth", "dashboard")
	if cliCfg.Target != "auth-xyz.a.run.app:443" || cliCfg.TLSMode != "tls" || !cliCfg.UseOIDC || cliCfg.OIDCAudience != "https://auth-xyz.a.run.app" || cliCfg.Audience != "auth" || cliCfg.Issuer != "dashboard" {
		t.Fatalf("unexpected client cfg for Cloud Run testing APP_ENV: %+v", cliCfg)
	}

	t.Setenv("UPSTREAM_ID_TOKEN", "false")
	cliDisabledOIDC := transport.GRPCClientConfigFromEnv("https://auth-xyz.a.run.app", "auth", "dashboard")
	if cliDisabledOIDC.UseOIDC {
		t.Fatalf("expected UPSTREAM_ID_TOKEN=false to disable OIDC when GRPC_USE_OIDC is unset, got %+v", cliDisabledOIDC)
	}

	t.Setenv("GRPC_USE_OIDC", "true")
	cliForcedOIDC := transport.GRPCClientConfigFromEnv("https://auth-xyz.a.run.app", "auth", "dashboard")
	if !cliForcedOIDC.UseOIDC {
		t.Fatalf("expected explicit GRPC_USE_OIDC=true to override UPSTREAM_ID_TOKEN, got %+v", cliForcedOIDC)
	}

	// H2C mux dispatches REST requests cleanly
	restCalled := false
	h := transport.NewH2CMuxHandler(httpHandlerFunc(func() { restCalled = true }), grpc.NewServer())
	rec := newResponseRecorder()
	req := newHTTPRequest("GET", "/health")
	h.ServeHTTP(rec, req)
	if !restCalled {
		t.Fatal("expected H2C mux to dispatch HTTP/1.1 request to REST handler")
	}
}

func TestTransport_ExtendedCoverageBranches(t *testing.T) {
	testNormalizeGRPCTargetVariants(t)
	testValidateProductionEnvErrors(t)
	testServiceJWTEdgeCases(t)
	testGRPCTLSErrors(t)
	testGRPCInsecureWatch(t)
}

func testNormalizeGRPCTargetVariants(t *testing.T) {
	t.Helper()
	cases := []struct {
		input   string
		wantTgt string
		wantAud string
		wantMod string
	}{
		{"http://auth-service:8080/", "auth-service:8080", "", "insecure"},
		{"auth-service:50051", "auth-service:50051", "", ""},
		{"auth-svc.a.run.app:443", "auth-svc.a.run.app:443", "https://auth-svc.a.run.app", "tls"},
		{"", "", "", ""},
	}
	for _, tc := range cases {
		if tgt, aud, mode := transport.NormalizeGRPCTarget(tc.input); tgt != tc.wantTgt || aud != tc.wantAud || mode != tc.wantMod {
			t.Fatalf("NormalizeGRPCTarget(%q) = (%q, %q, %q), want (%q, %q, %q)", tc.input, tgt, aud, mode, tc.wantTgt, tc.wantAud, tc.wantMod)
		}
	}
}

func testValidateProductionEnvErrors(t *testing.T) {
	t.Helper()
	cases := []struct {
		name   string
		envKey string
		envVal string
		appEnv string
	}{
		{"rejects insecure grpc mode in testing", "GRPC_TLS_MODE", "insecure", "testing"},
		{"rejects pubsub emulator in production", "PUBSUB_EMULATOR_HOST", "localhost:8086", "production"},
		{"rejects disabled pubsub push auth in production", "PUBSUB_PUSH_AUTH", "disabled", "production"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.envKey, tc.envVal)
			if err := transport.ValidateProductionEnvironment(tc.appEnv); err == nil {
				t.Fatalf("expected error for %s=%s in %s", tc.envKey, tc.envVal, tc.appEnv)
			}
		})
	}
}

func testServiceJWTEdgeCases(t *testing.T) {
	t.Helper()
	if _, err := transport.SignServiceJWT("", "a", "b", time.Minute); err == nil {
		t.Fatal("expected empty secret error")
	}
	if _, err := transport.SignServiceJWT("sec", "a", "b", 0); err != nil {
		t.Fatalf("expected default TTL to succeed, got %v", err)
	}
	if _, err := transport.VerifyServiceJWT("bad.token", "sec", "b", nil); err == nil {
		t.Fatal("expected malformed jwt error")
	}
	if _, err := transport.VerifyServiceJWT("a.b.c", "", "b", nil); err == nil {
		t.Fatal("expected empty secret error in verify")
	}
}

func testGRPCTLSErrors(t *testing.T) {
	t.Helper()
	if _, err := transport.NewGRPCServerOptions(transport.GRPCServerConfig{TLSMode: "bogus", Environment: "development"}); err == nil {
		t.Fatal("expected unsupported server mode error")
	}
	if _, err := transport.NewGRPCClientConn(context.Background(), transport.GRPCClientConfig{Target: "127.0.0.1:1", TLSMode: "bogus", Environment: "development"}); err == nil {
		t.Fatal("expected unsupported client mode error")
	}
	if _, err := transport.LoadServerTLSConfig("/nonexistent/cert", "/nonexistent/key", "", false); err == nil {
		t.Fatal("expected missing server cert error")
	}
	if _, err := transport.LoadClientTLSConfig("/nonexistent/ca", "", "", "localhost"); err == nil {
		t.Fatal("expected missing client ca error")
	}
}

func testGRPCInsecureWatch(t *testing.T) {
	t.Helper()
	srvOpts, err := transport.NewGRPCServerOptions(transport.GRPCServerConfig{
		TLSMode:          "insecure",
		ServiceJWTSecret: "local-stream-secret",
		ExpectedAudience: "auth",
		Environment:      "development",
	})
	if err != nil {
		t.Fatalf("insecure server opts: %v", err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = lis.Close() }()
	srv := grpc.NewServer(srvOpts...)
	hs := health.NewServer()
	hs.SetServingStatus("auth", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := transport.NewGRPCClientConn(context.Background(), transport.GRPCClientConfig{
		Target:           lis.Addr().String(),
		TLSMode:          "insecure",
		ServiceJWTSecret: "local-stream-secret",
		Issuer:           "education",
		Audience:         "auth",
		Environment:      "development",
	})
	if err != nil {
		t.Fatalf("insecure client conn: %v", err)
	}
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream, err := healthpb.NewHealthClient(conn).Watch(ctx, &healthpb.HealthCheckRequest{Service: "auth"})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	msg, err := stream.Recv()
	if err != nil || msg.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("Watch Recv: msg=%v err=%v", msg, err)
	}
}

func httpHandlerFunc(fn func()) interface{ ServeHTTP(http.ResponseWriter, *http.Request) } {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fn()
		w.WriteHeader(http.StatusOK)
	})
}

func newResponseRecorder() *httptest.ResponseRecorder {
	return httptest.NewRecorder()
}

func newHTTPRequest(method, target string) *http.Request {
	return httptest.NewRequest(method, target, nil)
}

func generateTestMTLSFiles(t *testing.T, dir string) (caFile, srvCert, srvKey, cliCert, cliKey string) {
	t.Helper()

	caPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ca key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caPriv.PublicKey, caPriv)
	if err != nil {
		t.Fatalf("ca cert: %v", err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse ca: %v", err)
	}
	caFile = filepath.Join(dir, "ca.crt")
	writePEM(t, caFile, "CERTIFICATE", caDER)

	issue := func(name string, serial int64, isServer bool) (string, string) {
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("key %s: %v", name, err)
		}
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(serial),
			Subject:      pkix.Name{CommonName: name},
			NotBefore:    time.Now().Add(-time.Hour),
			NotAfter:     time.Now().Add(time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			DNSNames:     []string{"localhost"},
			IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		}
		if isServer {
			tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		} else {
			tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &priv.PublicKey, caPriv)
		if err != nil {
			t.Fatalf("cert %s: %v", name, err)
		}
		keyDER, err := x509.MarshalECPrivateKey(priv)
		if err != nil {
			t.Fatalf("marshal key %s: %v", name, err)
		}
		cf := filepath.Join(dir, name+".crt")
		kf := filepath.Join(dir, name+".key")
		writePEM(t, cf, "CERTIFICATE", der)
		writePEM(t, kf, "EC PRIVATE KEY", keyDER)
		return cf, kf
	}

	srvCert, srvKey = issue("server", 2, true)
	cliCert, cliKey = issue("client", 3, false)
	return
}

func writePEM(t *testing.T, path, blockType string, der []byte) {
	t.Helper()
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

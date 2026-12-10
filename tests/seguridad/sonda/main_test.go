package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func findCaseByName(cases []caso, name string) (caso, bool) {
	for _, c := range cases {
		if c.Nombre == name {
			return c, true
		}
	}
	return caso{}, false
}

func TestBuildDirectServiceCases_CVRendererModes(t *testing.T) {
	// Arrange
	cfgRemote := probeConfig{
		isLocal: false,
		rend:    target{name: "cv-renderer", baseURL: "https://cv-renderer.example.com", healthPath: pathHealth},
	}
	cfgLocal := probeConfig{
		isLocal: true,
		rend:    target{name: "cv-renderer", baseURL: "http://localhost:5005", healthPath: pathHealth},
	}

	// Act
	remoteCases := buildDirectServiceCases(cfgRemote, "fake-none", "fake-wrong-key")
	localCases := buildDirectServiceCases(cfgLocal, "fake-none", "fake-wrong-key")

	// Assert
	renderCase, foundRender := findCaseByName(remoteCases, "cv-renderer POST /render rechazado")
	grpcCase, foundGrpc := findCaseByName(remoteCases, "cv-renderer gRPC RenderPDF sin Service JWT")
	if !foundRender || !foundGrpc {
		t.Fatalf("missing remote cv-renderer cases: render=%v grpc=%v", foundRender, foundGrpc)
	}
	if !slices.Equal(renderCase.Espera, []int{404}) {
		t.Fatalf("expected remote /render to expect [404], got %v", renderCase.Espera)
	}
	if grpcCase.expectHeader["grpc-status"] != "16" {
		t.Fatalf("expected grpc-status=16 expectation, got %v", grpcCase.expectHeader)
	}

	localRender, foundLocal := findCaseByName(localCases, "cv-renderer POST /render rechazado")
	if !foundLocal || !slices.Equal(localRender.Espera, []int{400, 404}) {
		t.Fatalf("expected local /render to allow [400 404], got %v", localRender.Espera)
	}
}

func TestRunCase_ExpectHeaderHTTP2GrpcStatus(t *testing.T) {
	// Arrange
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cvrenderer.CVRendererService/RenderPDF" {
			w.Header().Set("Content-Type", "application/grpc+proto")
			w.Header().Set("grpc-status", "16")
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	cli := srv.Client()

	// Act
	okCase := caso{
		Nombre:       "grpc unauthenticated",
		Metodo:       http.MethodPost,
		URL:          srv.URL + "/cvrenderer.CVRendererService/RenderPDF",
		Espera:       []int{http.StatusOK},
		headers:      map[string]string{"Content-Type": "application/grpc"},
		expectHeader: map[string]string{"grpc-status": "16"},
	}
	failCase := caso{
		Nombre:       "grpc status mismatch",
		Metodo:       http.MethodPost,
		URL:          srv.URL + "/cvrenderer.CVRendererService/RenderPDF",
		Espera:       []int{http.StatusOK},
		headers:      map[string]string{"Content-Type": "application/grpc"},
		expectHeader: map[string]string{"grpc-status": "0"},
	}
	runCase(cli, &okCase)
	runCase(cli, &failCase)

	// Assert
	if okCase.Resultado != "OK" {
		t.Fatalf("expected OK result, got %s (%s)", okCase.Resultado, okCase.Nota)
	}
	if failCase.Resultado != "FALLA" {
		t.Fatalf("expected FALLA on mismatched grpc-status header, got %s", failCase.Resultado)
	}
}

func TestBuildRoleCases_AuthApprovalFailClosed(t *testing.T) {
	// Arrange
	cfg := probeConfig{
		secret: "test-secret",
		auth:   target{name: "auth", baseURL: "http://localhost:8081", healthPath: pathHealth},
	}

	// Act
	cases := buildRoleCases(cfg)

	// Assert
	var foundFailClosed, foundRBAC bool
	for _, c := range cases {
		if c.Nombre == "admin -> PATCH /approval sin approval_status (fail-closed)" && slices.Equal(c.Espera, []int{400}) {
			foundFailClosed = true
		}
		if c.Nombre == "participante -> aprobar cuenta auth (solo admin/voluntario)" && slices.Equal(c.Espera, []int{403}) {
			foundRBAC = true
		}
	}
	if !foundFailClosed || !foundRBAC {
		t.Fatalf("missing auth approval probe cases: failClosed=%v rbac=%v", foundFailClosed, foundRBAC)
	}
}

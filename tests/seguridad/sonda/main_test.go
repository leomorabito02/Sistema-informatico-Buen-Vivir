package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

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
	var foundRender, foundGrpc bool
	for _, c := range remoteCases {
		if c.Nombre == "cv-renderer POST /render rechazado" {
			foundRender = true
			if !slices.Equal(c.Espera, []int{404}) {
				t.Fatalf("expected remote /render to expect [404], got %v", c.Espera)
			}
		}
		if c.Nombre == "cv-renderer gRPC RenderPDF sin Service JWT" {
			foundGrpc = true
			if c.expectHeader["grpc-status"] != "16" {
				t.Fatalf("expected grpc-status=16 expectation, got %v", c.expectHeader)
			}
		}
	}
	if !foundRender || !foundGrpc {
		t.Fatalf("missing remote cv-renderer cases: render=%v grpc=%v", foundRender, foundGrpc)
	}

	for _, c := range localCases {
		if c.Nombre == "cv-renderer POST /render rechazado" && !slices.Equal(c.Espera, []int{400, 404}) {
			t.Fatalf("expected local /render to allow [400 404], got %v", c.Espera)
		}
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

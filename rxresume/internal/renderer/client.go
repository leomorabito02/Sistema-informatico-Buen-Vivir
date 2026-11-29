package renderer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"google.golang.org/api/idtoken"
	"google.golang.org/grpc"

	"buenvivir/rxresume/api/proto/cvrendererpb"
	"buenvivir/rxresume/internal/models"
	"buenvivir/rxresume/internal/transport"
)

const renderCallTimeout = 60 * time.Second

type Client interface {
	RenderPDF(ctx context.Context, resume *models.Resume) ([]byte, error)
}

type grpcClient struct {
	conn   *grpc.ClientConn
	client cvrendererpb.CVRendererServiceClient
}

type httpClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient constructs a gRPC (default) or HTTP (explicit http:// test URL) client for cv-renderer.
func NewClient(target string) Client {
	trimmed := strings.TrimRight(strings.TrimSpace(target), "/")
	if strings.HasPrefix(trimmed, "http://") {
		return &httpClient{
			baseURL:    trimmed,
			httpClient: transport.NewHardenedHTTPClient(renderCallTimeout),
		}
	}

	// Both Cloud Run HTTPS URLs (normalized to host:443 + TLS 1.3 + OIDC + Service JWT)
	// and Docker local targets (cv-renderer:50056 with mTLS + Service JWT) use gRPC.
	cfg := transport.GRPCClientConfigFromEnv(trimmed, "cv-renderer", "rxresume")
	conn, err := transport.NewGRPCClientConn(context.Background(), cfg)
	if err != nil {
		if strings.HasPrefix(trimmed, "https://") {
			slog.Warn("renderer: failed creating gRPC connection, falling back to hardened HTTPS client", "error", err)
			hc := transport.NewHardenedHTTPClient(renderCallTimeout)
			if idClient, idErr := idtoken.NewClient(context.Background(), trimmed); idErr == nil {
				idClient.Timeout = renderCallTimeout
				hc = idClient
			}
			return &httpClient{baseURL: trimmed, httpClient: hc}
		}
		slog.Error("renderer: failed creating gRPC connection", "target", trimmed, "error", err)
		return &grpcClient{}
	}
	return &grpcClient{
		conn:   conn,
		client: cvrendererpb.NewCVRendererServiceClient(conn),
	}
}

// NewGRPCClientWithService constructs a Client backed by an injected CVRendererServiceClient (testing).
func NewGRPCClientWithService(svc cvrendererpb.CVRendererServiceClient) Client {
	return &grpcClient{client: svc}
}

func (c *grpcClient) RenderPDF(ctx context.Context, resume *models.Resume) ([]byte, error) {
	if c.client == nil {
		return nil, fmt.Errorf("cv-renderer gRPC client not initialized")
	}
	cvJSON, err := json.Marshal(resume)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal resume for gRPC render: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, renderCallTimeout)
	defer cancel()

	resp, err := c.client.RenderPDF(callCtx, &cvrendererpb.RenderPDFRequest{
		CvJson: cvJSON,
	})
	if err != nil {
		return nil, fmt.Errorf("failed calling cv-renderer gRPC: %w", err)
	}
	return resp.GetPdfBytes(), nil
}

// Close closes the underlying gRPC connection if owned by the client.
func (c *grpcClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

type renderRequest struct {
	CV models.Resume `json:"cv"`
}

func (c *httpClient) RenderPDF(ctx context.Context, resume *models.Resume) ([]byte, error) {
	payload := renderRequest{CV: *resume}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal render request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/render", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create render request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to call cv-renderer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("cv-renderer returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return io.ReadAll(resp.Body)
}

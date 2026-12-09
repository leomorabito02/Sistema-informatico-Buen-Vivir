package clients

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"buenvivir/notifications/internal/transport"
)

// InvitadoDirectory consulta en auth qué usuarios pueden ser invitados a un evento.
type InvitadoDirectory interface {
	// Invitables devuelve el nombre de los usuarios pedidos que están registrados y
	// habilitados. Los que no, quedan afuera del resultado.
	Invitables(ctx context.Context, userIDs []string) (map[string]string, error)
}

// NewInvitadoDirectory crea el cliente HTTP hacia auth.
func NewInvitadoDirectory(baseURL string, opts ...AuthClientOption) InvitadoDirectory {
	var o authClientOptions
	for _, opt := range opts {
		opt(&o)
	}
	return &httpAuthClient{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient: transport.NewHardenedHTTPClient(defaultAuthTimeout),
		idToken:    o.idToken,
		jwtSecret:  o.jwtSecret,
	}
}

func (h *httpAuthClient) Invitables(ctx context.Context, userIDs []string) (map[string]string, error) {
	var res struct {
		Data []struct {
			UserID string `json:"user_id"`
			Nombre string `json:"nombre"`
		} `json:"data"`
	}
	path := "/api/v1/users/invitables?ids=" + url.QueryEscape(strings.Join(userIDs, ","))
	if err := h.doRequest(ctx, http.MethodGet, path, nil, &res); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(res.Data))
	for _, u := range res.Data {
		out[u.UserID] = u.Nombre
	}
	return out, nil
}

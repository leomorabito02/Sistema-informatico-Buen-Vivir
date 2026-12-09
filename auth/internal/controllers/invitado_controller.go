package controllers

import (
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"auth/internal/middlewares"
	"auth/internal/repositories"
	"auth/internal/services"
	"auth/internal/utils"
)

const maxInvitadosBusqueda = 20

// InvitadoController es el buscador de invitados del calendario (HU-64).
type InvitadoController struct {
	repo repositories.InvitadoRepository
}

func NewInvitadoController(repo repositories.InvitadoRepository) *InvitadoController {
	return &InvitadoController{repo: repo}
}

// InvitadoDTO lleva solo nombre y rol: el docente también usa este buscador y no ve
// emails ni teléfonos.
type InvitadoDTO struct {
	UserID string `json:"user_id"`
	Nombre string `json:"nombre"`
	RoleID string `json:"role_id"`
}

// Buscar responde GET /api/v1/users/invitables. Con ?q= busca por nombre, sin quien
// consulta; con ?ids=a,b devuelve cuáles de esos usuarios pueden ser invitados.
func (c *InvitadoController) Buscar(w http.ResponseWriter, r *http.Request) {
	if externo, _ := r.Context().Value(middlewares.IsExternalKey).(bool); externo {
		utils.JSONResponse(w, http.StatusForbidden, false, nil, "No tenés acceso al calendario")
		return
	}
	q := r.URL.Query().Get("q")
	if len([]rune(q)) > services.MaxBusquedaUsuarios {
		utils.JSONResponse(w, http.StatusBadRequest, false, nil, "La búsqueda es demasiado larga")
		return
	}
	ids := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids[id] = true
		}
	}

	usuarios, err := c.repo.FindInvitables(r.Context())
	if err != nil {
		slog.Error("invitables: error al consultar", slog.String("error", err.Error()))
		utils.JSONResponse(w, http.StatusInternalServerError, false, nil, "Error al buscar usuarios")
		return
	}

	propio, _ := r.Context().Value(middlewares.UserIDKey).(string)
	out := []InvitadoDTO{}
	for _, u := range usuarios {
		nombre := strings.TrimSpace(u.FirstName + " " + u.LastName)
		if len(ids) > 0 {
			if !ids[u.UserID] {
				continue
			}
		} else if u.UserID == propio || !services.CoincideNombre(nombre, q) {
			continue
		}
		out = append(out, InvitadoDTO{UserID: u.UserID, Nombre: nombre, RoleID: u.RoleID})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Nombre) < strings.ToLower(out[j].Nombre) })
	if len(ids) == 0 && len(out) > maxInvitadosBusqueda {
		out = out[:maxInvitadosBusqueda]
	}
	utils.JSONResponse(w, http.StatusOK, true, out, nil)
}

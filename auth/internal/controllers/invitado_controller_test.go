package controllers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"auth/internal/controllers"
	"auth/internal/middlewares"
	"auth/internal/repositories"

	"github.com/stretchr/testify/assert"
)

type fakeInvitados struct{ err error }

func (f fakeInvitados) FindInvitables(context.Context) ([]repositories.Invitado, error) {
	return []repositories.Invitado{
		{UserID: "u-1", FirstName: "Paula", LastName: "Pérez", RoleID: "role_participant"},
		{UserID: "u-2", FirstName: "Ana", LastName: "Gómez", RoleID: "role_company"},
		{UserID: "u-yo", FirstName: "Diana", LastName: "Pérez", RoleID: "role_teacher"},
	}, f.err
}

func buscarInvitados(f fakeInvitados, query string, externo bool) (int, []string) {
	ctx := context.WithValue(context.Background(), middlewares.UserIDKey, "u-yo")
	ctx = context.WithValue(ctx, middlewares.IsExternalKey, externo)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/users/invitables"+query, nil).WithContext(ctx)
	controllers.NewInvitadoController(f).Buscar(rec, req)
	var body struct {
		Data []controllers.InvitadoDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	ids := []string{}
	for _, u := range body.Data {
		ids = append(ids, u.UserID)
	}
	return rec.Code, ids
}

func TestInvitadoController_Buscar(t *testing.T) {
	code, ids := buscarInvitados(fakeInvitados{}, "", false)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, []string{"u-2", "u-1"}, ids, "ordenados por nombre y sin quien consulta")

	_, ids = buscarInvitados(fakeInvitados{}, "?q=PEREZ", false)
	assert.Equal(t, []string{"u-1"}, ids, "sin distinguir tildes ni mayúsculas")

	_, ids = buscarInvitados(fakeInvitados{}, "?ids=u-yo,u-2,u-otro", false)
	assert.Equal(t, []string{"u-2", "u-yo"}, ids)

	code, _ = buscarInvitados(fakeInvitados{}, "", true)
	assert.Equal(t, http.StatusForbidden, code, "el docente externo no usa el calendario")

	code, _ = buscarInvitados(fakeInvitados{err: errors.New("db")}, "", false)
	assert.Equal(t, http.StatusInternalServerError, code)
}

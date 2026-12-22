package routes_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"buenvivir/notifications/internal/controllers"
	"buenvivir/notifications/internal/repositories"
	"buenvivir/notifications/internal/routes"
	"buenvivir/notifications/internal/rules"
	"buenvivir/notifications/internal/services"
)

type directorioFalso struct{ caido bool }

func (d *directorioFalso) Invitables(_ context.Context, ids []string) (map[string]string, error) {
	if d.caido {
		return nil, errors.New("auth caído")
	}
	out := map[string]string{}
	for _, id := range ids {
		if id != "u-baja" {
			out[id] = "Nombre " + id
		}
	}
	return out, nil
}

type calendarioPrueba struct {
	t          *testing.T
	mux        *http.ServeMux
	directorio *directorioFalso
	avisos     []rules.NotificationPlan
	avisoErr   error
}

func nuevoCalendario(t *testing.T) *calendarioPrueba {
	t.Setenv("JWT_SECRET", "")
	p := &calendarioPrueba{t: t, mux: http.NewServeMux(), directorio: &directorioFalso{}}
	svc := services.NewCalendarService(repositories.NewMemoryCalendarRepository(), p.directorio,
		func(_ context.Context, plans []rules.NotificationPlan) error {
			if p.avisoErr == nil {
				p.avisos = append(p.avisos, plans...)
			}
			return p.avisoErr
		})
	ctrl := controllers.NewCalendarController(svc)
	routes.RegisterCalendarRoutes(p.mux, ctrl, ctrl.Reminders(nil))
	return p
}

func (p *calendarioPrueba) pedir(userID, rol, metodo, ruta string, body any) (int, string) {
	p.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(string(raw)))
	req.Header.Set("X-User-ID", userID)
	req.Header.Set("X-User-Role", rol)
	rec := httptest.NewRecorder()
	p.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

const rutaEventos = "/api/v1/calendar/events"

func evento(inicio time.Time, invitados ...string) map[string]any {
	return map[string]any{
		"title": "Taller", "description": "Traer mate", "location": "Salón",
		"starts_at": inicio, "ends_at": inicio.Add(time.Hour), "recipient_ids": invitados,
	}
}

func (p *calendarioPrueba) crear(inicio time.Time, invitados ...string) string {
	p.t.Helper()
	code, body := p.pedir("u-doc", "role_teacher", http.MethodPost, rutaEventos, evento(inicio, invitados...))
	if code != http.StatusCreated {
		p.t.Fatalf("alta: %d %s", code, body)
	}
	var out struct{ ID string }
	_ = json.Unmarshal([]byte(body), &out)
	return out.ID
}

func (p *calendarioPrueba) lista(userID, rol string) string {
	p.t.Helper()
	desde := time.Now().Add(-240 * time.Hour).UTC().Format(time.RFC3339)
	hasta := time.Now().Add(240 * time.Hour).UTC().Format(time.RFC3339)
	code, body := p.pedir(userID, rol, http.MethodGet, rutaEventos+"?from="+desde+"&to="+hasta, nil)
	if code != http.StatusOK {
		p.t.Fatalf("lista: %d %s", code, body)
	}
	return body
}

func TestCalendario_CadaUnoVeLoSuyo(t *testing.T) {
	p := nuevoCalendario(t)
	p.crear(time.Now().Add(48*time.Hour), "u-par")

	if body := p.lista("u-doc", "role_teacher"); !strings.Contains(body, `"can_edit":true`) || !strings.Contains(body, "Nombre u-par") {
		t.Errorf("quien lo creó lo edita y ve los invitados: %s", body)
	}
	body := p.lista("u-par", "role_participant")
	if !strings.Contains(body, "Nombre u-doc") || !strings.Contains(body, `"can_edit":false`) || strings.Contains(body, "recipients") {
		t.Errorf("el invitado ve quién lo creó, pero no edita ni ve a los demás: %s", body)
	}
	if body := p.lista("u-admin", "role_admin"); strings.TrimSpace(body) != "[]" {
		t.Errorf("un tercero, aunque sea admin, no lo ve: %s", body)
	}
}

func TestCalendario_Permisos(t *testing.T) {
	p := nuevoCalendario(t)
	id := p.crear(time.Now().Add(48*time.Hour), "u-par", "u-admin")
	ev := evento(time.Now().Add(48*time.Hour), "u-x")

	for _, rol := range []string{"role_participant", "role_company"} {
		if code, _ := p.pedir("u-par", rol, http.MethodPost, rutaEventos, ev); code != http.StatusForbidden {
			t.Errorf("%s no crea: %d", rol, code)
		}
	}
	for userID, esperado := range map[string]int{"u-admin": http.StatusForbidden, "u-otro": http.StatusNotFound} {
		if code, _ := p.pedir(userID, "role_admin", http.MethodPut, rutaEventos+"/"+id, ev); code != esperado {
			t.Errorf("editar ajeno %s: %d", userID, code)
		}
		if code, _ := p.pedir(userID, "role_admin", http.MethodDelete, rutaEventos+"/"+id, nil); code != esperado {
			t.Errorf("eliminar ajeno %s: %d", userID, code)
		}
	}

	token := "x." + base64.RawURLEncoding.EncodeToString([]byte(`{"is_external":true}`)) + ".x"
	req := httptest.NewRequest(http.MethodGet, rutaEventos, nil)
	req.Header.Set("X-User-ID", "u-ext")
	req.Header.Set("X-User-Role", "role_teacher")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	p.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("el docente externo no entra: %d", rec.Code)
	}
}

func TestCalendario_Validaciones(t *testing.T) {
	inicio := time.Now().Add(48 * time.Hour)
	casos := map[string]func(map[string]any){
		"título":               func(e map[string]any) { e["title"] = "  " },
		"hasta 120":            func(e map[string]any) { e["title"] = strings.Repeat("ñ", 121) },
		"posterior":            func(e map[string]any) { e["ends_at"] = inicio },
		"inicio y de fin":      func(e map[string]any) { delete(e, "ends_at") },
		"al menos un":          func(e map[string]any) { e["recipient_ids"] = []string{"u-doc"} },
		"no está habilitado":   func(e map[string]any) { e["recipient_ids"] = []string{"u-baja"} },
		"datos del evento son": func(e map[string]any) { e["starts_at"] = "mañana" },
	}
	for texto, romper := range casos {
		p := nuevoCalendario(t)
		ev := evento(inicio, "u-par")
		romper(ev)
		code, body := p.pedir("u-doc", "role_teacher", http.MethodPost, rutaEventos, ev)
		if code != http.StatusBadRequest || !strings.Contains(body, texto) {
			t.Errorf("%q: %d %s", texto, code, body)
		}
		if strings.TrimSpace(p.lista("u-doc", "role_teacher")) != "[]" || len(p.avisos) > 0 {
			t.Errorf("%q: se guardó o avisó igual", texto)
		}
	}

	p := nuevoCalendario(t)
	p.directorio.caido = true
	if code, _ := p.pedir("u-doc", "role_teacher", http.MethodPost, rutaEventos, evento(inicio, "u-par")); code != http.StatusServiceUnavailable {
		t.Errorf("sin auth no se puede crear: %d", code)
	}
	if code, _ := p.pedir("u-doc", "role_teacher", http.MethodGet, rutaEventos+"?from=x&to=y", nil); code != http.StatusBadRequest {
		t.Errorf("período inválido: %d", code)
	}
}

func TestCalendario_Avisos(t *testing.T) {
	p := nuevoCalendario(t)
	inicio := time.Date(2030, 1, 10, 18, 0, 0, 0, time.UTC)
	id := p.crear(inicio, "u-queda", "u-sale")
	if len(p.avisos) != 1 || p.avisos[0].Title != "Nuevo evento: Taller" ||
		!strings.Contains(p.avisos[0].Message, "10/01/2030 a las 15:00") || !p.avisos[0].SendPush || p.avisos[0].Category != "calendar" {
		t.Fatalf("invitación: %+v", p.avisos)
	}

	p.avisos = nil
	ev := evento(inicio, "u-queda", "u-entra")
	ev["title"] = "Taller nuevo"
	if code, body := p.pedir("u-doc", "role_teacher", http.MethodPut, rutaEventos+"/"+id, ev); code != http.StatusOK {
		t.Fatalf("editar: %d %s", code, body)
	}
	recibidos := map[string][]string{}
	for _, a := range p.avisos {
		recibidos[a.Title] = a.RecipientUserIDs
	}
	for titulo, quien := range map[string]string{
		"Nuevo evento: Taller nuevo":      "u-entra",
		"Evento modificado: Taller nuevo": "u-queda",
		"Evento cancelado: Taller":        "u-sale",
	} {
		if !slices.Equal(recibidos[titulo], []string{quien}) {
			t.Errorf("%s: %v", titulo, recibidos[titulo])
		}
	}

	p.avisos = nil
	p.pedir("u-doc", "role_teacher", http.MethodPut, rutaEventos+"/"+id, ev)
	if len(p.avisos) != 0 {
		t.Errorf("guardar sin cambios no avisa: %+v", p.avisos)
	}

	if code, _ := p.pedir("u-doc", "role_teacher", http.MethodDelete, rutaEventos+"/"+id, nil); code != http.StatusNoContent {
		t.Fatalf("eliminar: %d", code)
	}
	if len(p.avisos) != 1 || p.avisos[0].Title != "Evento cancelado: Taller nuevo" || len(p.avisos[0].RecipientUserIDs) != 2 {
		t.Errorf("cancelación: %+v", p.avisos)
	}
}

func TestCalendario_RecordatorioUnaSolaVez(t *testing.T) {
	p := nuevoCalendario(t)
	cerca := p.crear(time.Now().Add(23*time.Hour), "u-par")
	p.crear(time.Now().Add(25*time.Hour), "u-par")
	p.crear(time.Now().Add(-time.Hour), "u-par")
	recordar := func() (int, string) {
		return p.pedir("", "", http.MethodPost, "/internal/calendar/reminders", nil)
	}

	p.avisoErr = errors.New("base caída")
	if code, _ := recordar(); code != http.StatusInternalServerError {
		t.Errorf("con error: %d", code)
	}
	p.avisoErr, p.avisos = nil, nil
	if _, body := recordar(); body != `{"reminded":1}` {
		t.Errorf("reintenta lo que falló: %s", body)
	}
	if _, body := recordar(); body != `{"reminded":0}` {
		t.Errorf("no se repite: %s", body)
	}
	if len(p.avisos) != 1 || p.avisos[0].Title != "Recordatorio: Taller" {
		t.Errorf("avisos: %+v", p.avisos)
	}

	p.pedir("u-doc", "role_teacher", http.MethodPut, rutaEventos+"/"+cerca, evento(time.Now().Add(20*time.Hour), "u-par"))
	if _, body := recordar(); body != `{"reminded":1}` {
		t.Errorf("si cambia la fecha se recuerda de nuevo: %s", body)
	}
}

func (p *calendarioPrueba) responder(userID, rol, id, respuesta string) (int, string) {
	p.t.Helper()
	return p.pedir(userID, rol, http.MethodPut, rutaEventos+"/"+id+"/response", map[string]string{"response": respuesta})
}

func TestCalendario_InvitadoAceptaORechaza(t *testing.T) {
	p := nuevoCalendario(t)
	id := p.crear(time.Now().Add(48*time.Hour), "u-par", "u-vol")

	if body := p.lista("u-par", "role_participant"); !strings.Contains(body, `"my_response":"pendiente"`) {
		t.Errorf("la invitación arranca pendiente: %s", body)
	}

	p.avisos = nil
	if code, body := p.responder("u-par", "role_participant", id, "aceptado"); code != http.StatusOK || !strings.Contains(body, `"my_response":"aceptado"`) {
		t.Fatalf("aceptar: %d %s", code, body)
	}
	if code, _ := p.responder("u-vol", "role_volunteer", id, "rechazado"); code != http.StatusOK {
		t.Fatalf("rechazar: %d", code)
	}
	if len(p.avisos) != 2 || !slices.Equal(p.avisos[0].RecipientUserIDs, []string{"u-doc"}) ||
		p.avisos[0].Title != "Nombre u-par aceptó la invitación: Taller" ||
		p.avisos[1].Title != "Nombre u-vol rechazó la invitación: Taller" {
		t.Errorf("se le avisa a quien creó el evento: %+v", p.avisos)
	}

	p.avisos = nil
	p.responder("u-par", "role_participant", id, "aceptado")
	if len(p.avisos) != 0 {
		t.Errorf("repetir la misma respuesta no vuelve a avisar: %+v", p.avisos)
	}

	body := p.lista("u-doc", "role_teacher")
	if !strings.Contains(body, `"user_id":"u-par","name":"Nombre u-par","response":"aceptado"`) ||
		!strings.Contains(body, `"user_id":"u-vol","name":"Nombre u-vol","response":"rechazado"`) {
		t.Errorf("quien creó el evento ve quién acepta y quién rechaza: %s", body)
	}
}

func TestCalendario_RespuestaPermisosYValidaciones(t *testing.T) {
	p := nuevoCalendario(t)
	id := p.crear(time.Now().Add(48*time.Hour), "u-par")
	pasado := p.crear(time.Now().Add(-3*time.Hour), "u-par")

	casos := []struct {
		nombre, user, rol, ev, resp string
		code                        int
	}{
		{"respuesta inválida", "u-par", "role_participant", id, "quizás", http.StatusBadRequest},
		{"quien lo creó no responde", "u-doc", "role_teacher", id, "aceptado", http.StatusBadRequest},
		{"un tercero no lo ve", "u-otro", "role_admin", id, "aceptado", http.StatusNotFound},
		{"evento que no existe", "u-par", "role_participant", "evt-x", "aceptado", http.StatusNotFound},
		{"evento terminado", "u-par", "role_participant", pasado, "aceptado", http.StatusBadRequest},
	}
	for _, c := range casos {
		if code, body := p.responder(c.user, c.rol, c.ev, c.resp); code != c.code {
			t.Errorf("%s: %d %s", c.nombre, code, body)
		}
	}
}

func TestCalendario_RespuestasAlEditar(t *testing.T) {
	p := nuevoCalendario(t)
	inicio := time.Now().Add(48 * time.Hour)
	id := p.crear(inicio, "u-par")
	p.responder("u-par", "role_participant", id, "aceptado")

	ev := evento(inicio, "u-par", "u-vol")
	ev["title"] = "Taller de huerta"
	p.pedir("u-doc", "role_teacher", http.MethodPut, rutaEventos+"/"+id, ev)
	if body := p.lista("u-par", "role_participant"); !strings.Contains(body, `"my_response":"aceptado"`) {
		t.Errorf("cambiar el título no borra la respuesta: %s", body)
	}

	p.avisos = nil
	p.pedir("u-doc", "role_teacher", http.MethodPut, rutaEventos+"/"+id, evento(inicio.Add(2*time.Hour), "u-par", "u-vol"))
	if body := p.lista("u-par", "role_participant"); !strings.Contains(body, `"my_response":"pendiente"`) {
		t.Errorf("si cambia el horario hay que volver a confirmar: %s", body)
	}
	for _, a := range p.avisos {
		if strings.HasPrefix(a.Title, "Evento modificado") && !strings.Contains(a.Message, "Confirmá de nuevo") {
			t.Errorf("el aviso pide confirmar de nuevo: %+v", a)
		}
	}
}

func TestCalendario_NoSeLeRecuerdaAQuienRechazo(t *testing.T) {
	p := nuevoCalendario(t)
	id := p.crear(time.Now().Add(23*time.Hour), "u-par", "u-vol")
	p.responder("u-vol", "role_volunteer", id, "rechazado")

	p.avisos = nil
	p.pedir("", "", http.MethodPost, "/internal/calendar/reminders", nil)
	if len(p.avisos) != 1 || !slices.Equal(p.avisos[0].RecipientUserIDs, []string{"u-par"}) {
		t.Errorf("solo se le recuerda a quien no rechazó: %+v", p.avisos)
	}
}

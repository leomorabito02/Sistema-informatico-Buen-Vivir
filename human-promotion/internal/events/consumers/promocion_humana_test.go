package consumers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"buenvivir/human-promotion/internal/events"
	"buenvivir/human-promotion/internal/repositories"
)

type fakeLinea struct {
	entries         map[string]repositories.EntradaLineaTiempo
	deleted         []string
	reopenedCourses []string
	err             error
}

func (f *fakeLinea) Add(_ context.Context, eventID string, e repositories.EntradaLineaTiempo) error {
	if f.err != nil {
		return f.err
	}
	if f.entries == nil {
		f.entries = map[string]repositories.EntradaLineaTiempo{}
	}
	f.entries[eventID] = e
	return nil
}

func (f *fakeLinea) Delete(_ context.Context, docID string) error {
	f.deleted = append(f.deleted, docID)
	delete(f.entries, docID)
	return nil
}

func (f *fakeLinea) DeleteCursoCompletado(_ context.Context, cursoID string) error {
	f.reopenedCourses = append(f.reopenedCourses, cursoID)
	return nil
}

type fakeObsReader struct {
	obs   string
	found bool
	err   error
}

func (f fakeObsReader) GetObservacionAsistencia(context.Context, string) (string, bool, error) {
	return f.obs, f.found, f.err
}

type fakeFichas struct {
	calls []string
	err   error
}

func (f *fakeFichas) DeactivateByParticipante(_ context.Context, participanteID string) (bool, error) {
	f.calls = append(f.calls, participanteID)
	return true, f.err
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func push(t *testing.T, h http.Handler, eventType string, payload any) int {
	t.Helper()
	env, err := events.New(context.Background(), events.ProducerEducacion, eventType, payload)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := env.Marshal()
	body, _ := events.BuildPushBody(data, env.Attributes(), "m", "s", 1)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/eventos", bytes.NewReader(body)))
	return rec.Code
}

func TestEducacionAgregaEntradasSinNumeros(t *testing.T) {
	linea := &fakeLinea{}
	c := NewEducacion(events.NoVerifier{}, events.NewMemoryStore(10), linea, quiet())
	at := time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC)

	cases := []struct {
		eventType string
		payload   any
		tipo      string
		fecha     string
	}{
		{events.InscripcionCreada, events.InscripcionCreadaPayload{InscripcionID: "i1", CursoID: "c1", ParticipanteID: "p1", FechaInscripcion: at}, repositories.LineaTiempoInscripcion, "2026-10-16"},
		{events.CursoCompletadoParticipante, events.CursoCompletadoPayload{CursoID: "c1", ParticipanteID: "p1", CompletadoEn: at}, repositories.LineaTiempoCursoCompletado, "2026-10-16"},
		{events.AsistenciaGeneralRegistrada, events.AsistenciaGeneralPayload{AsistenciaID: "a", ParticipanteID: "p1", Fecha: "2026-10-15", Presente: true}, repositories.LineaTiempoAsistenciaGeneral, "2026-10-15"},
	}
	for _, tc := range cases {
		if code := push(t, c, tc.eventType, tc.payload); code != http.StatusNoContent {
			t.Fatalf("%s: status %d", tc.eventType, code)
		}
	}
	if len(linea.entries) != 3 {
		t.Fatalf("entradas: %d", len(linea.entries))
	}
	byType := map[string]repositories.EntradaLineaTiempo{}
	for _, e := range linea.entries {
		byType[e.Tipo] = e
	}
	for _, tc := range cases {
		e := byType[tc.tipo]
		if e.ParticipanteID != "p1" || e.Fecha != tc.fecha || e.EventType != tc.eventType {
			t.Errorf("%s: entrada %+v", tc.tipo, e)
		}
		if strings.ContainsAny(e.Descripcion, "0123456789%") {
			t.Errorf("la línea de tiempo no lleva números ni porcentajes: %q", e.Descripcion)
		}
	}
}

func TestEducacionAusenciaNoSeAnota(t *testing.T) {
	linea := &fakeLinea{}
	c := NewEducacion(events.NoVerifier{}, events.NewMemoryStore(10), linea, quiet())
	code := push(t, c, events.AsistenciaGeneralRegistrada, events.AsistenciaGeneralPayload{AsistenciaID: "a", ParticipanteID: "p1", Fecha: "2026-10-15"})
	if code != http.StatusNoContent || len(linea.entries) != 0 {
		t.Fatalf("una ausencia no va a la línea de tiempo: %d %v", code, linea.entries)
	}
}

func TestEducacionErrores(t *testing.T) {
	c := NewEducacion(events.NoVerifier{}, events.NewMemoryStore(10), &fakeLinea{}, quiet())
	if code := push(t, c, events.InscripcionCreada, events.InscripcionCreadaPayload{CursoID: "c1"}); code != http.StatusInternalServerError {
		t.Errorf("sin participante: %d", code)
	}
	for _, et := range []string{events.InscripcionCreada, events.CursoCompletadoParticipante, events.AsistenciaGeneralRegistrada} {
		if code := push(t, c, et, "texto"); code != http.StatusInternalServerError {
			t.Errorf("%s payload inválido: %d", et, code)
		}
	}
	broken := NewEducacion(events.NoVerifier{}, events.NewMemoryStore(10), &fakeLinea{err: errors.New("caído")}, quiet())
	if code := push(t, broken, events.InscripcionCreada, events.InscripcionCreadaPayload{ParticipanteID: "p"}); code != http.StatusInternalServerError {
		t.Errorf("error al guardar: %d", code)
	}
}

func TestUsuariosBajaDeFicha(t *testing.T) {
	fichas := &fakeFichas{}
	c := NewUsuarios(events.NoVerifier{}, events.NewMemoryStore(10), fichas, quiet())
	if code := push(t, c, events.ParticipanteEliminado, events.ParticipantePayload{ParticipanteID: "p1"}); code != http.StatusNoContent {
		t.Fatalf("status %d", code)
	}
	if len(fichas.calls) != 1 || fichas.calls[0] != "p1" {
		t.Fatalf("baja: %v", fichas.calls)
	}
	if code := push(t, c, events.ParticipanteEliminado, events.ParticipantePayload{}); code != http.StatusInternalServerError {
		t.Errorf("sin participante: %d", code)
	}
	if code := push(t, c, events.ParticipanteEliminado, "x"); code != http.StatusInternalServerError {
		t.Errorf("payload inválido: %d", code)
	}
	fichas.err = errors.New("caído")
	if code := push(t, c, events.ParticipanteEliminado, events.ParticipantePayload{ParticipanteID: "p2"}); code != http.StatusInternalServerError {
		t.Errorf("error del repo: %d", code)
	}
}

// El filtro de cada suscripción en infra/pubsub/setup.sh tiene que
// coincidir con los tipos que el consumidor procesa.
func TestFiltrosDeInfraCoincidenConLosConsumidores(t *testing.T) {
	filters, err := events.InfraFilters("../../../../infra/pubsub/setup.sh")
	if err != nil {
		t.Fatal(err)
	}
	if got := NewEducacion(events.NoVerifier{}, nil, nil, nil).EventTypes(); !events.SameTypes(got, filters["promocion-humana-educacion"]) {
		t.Errorf("promocion-humana-educacion: consumidor %v, filtro %v", got, filters["promocion-humana-educacion"])
	}
	if got := NewUsuarios(events.NoVerifier{}, nil, nil, nil).EventTypes(); !events.SameTypes(got, filters["promocion-humana-usuarios"]) {
		t.Errorf("promocion-humana-usuarios: consumidor %v, filtro %v", got, filters["promocion-humana-usuarios"])
	}
}

func pushWithActor(t *testing.T, ctx context.Context, h http.Handler, eventType string, payload any, msgID string) int {
	t.Helper()
	env, err := events.New(ctx, events.ProducerEducacion, eventType, payload)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := env.Marshal()
	body, _ := events.BuildPushBody(data, env.Attributes(), msgID, "s", 1)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/eventos", bytes.NewReader(body)))
	return rec.Code
}

func findEntryByTipo(entries map[string]repositories.EntradaLineaTiempo, tipo string) repositories.EntradaLineaTiempo {
	for _, e := range entries {
		if e.Tipo == tipo {
			return e
		}
	}
	return repositories.EntradaLineaTiempo{}
}

func TestEducacionActividadCursoReabiertoYObservacionConfidencial(t *testing.T) {
	// Arrange
	linea := &fakeLinea{}
	obsReader := fakeObsReader{obs: "Situación familiar delicada", found: true}
	c := NewEducacion(events.NoVerifier{}, events.NewMemoryStore(20), linea, quiet(), obsReader)
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Act
	if code := push(t, c, events.AsistenciaRegistrada, events.AsistenciaRegistradaPayload{
		AsistenciaID:    "a1_p1",
		ActividadID:     "a1",
		CursoID:         "c1",
		ParticipanteID:  "p1",
		Fecha:           at,
		Presente:        true,
		ActividadTitulo: "Armado de compostera",
		CursoTitulo:     "Huerta Orgánica",
	}); code != http.StatusNoContent {
		t.Fatalf("asistencia.registrada status %d", code)
	}

	ctx := events.WithActor(context.Background(), "vol-42")
	if code := pushWithActor(t, ctx, c, events.AsistenciaGeneralRegistrada, events.AsistenciaGeneralPayload{
		AsistenciaID:     "2026-12-01_p1",
		ParticipanteID:   "p1",
		Fecha:            "2026-12-01",
		Presente:         false,
		TieneObservacion: true,
	}, "m2"); code != http.StatusNoContent {
		t.Fatalf("asistencia_general.registrada status %d", code)
	}

	if code := push(t, c, events.CursoReabierto, events.CursoReabiertoPayload{CursoID: "c1"}); code != http.StatusNoContent {
		t.Fatalf("curso.reabierto status %d", code)
	}

	if code := push(t, c, events.AsistenciaGeneralActualizada, events.AsistenciaGeneralPayload{
		AsistenciaID:     "2026-12-01_p2",
		ParticipanteID:   "p2",
		Fecha:            "2026-12-01",
		Presente:         true,
		TieneObservacion: false,
	}); code != http.StatusNoContent {
		t.Fatalf("asistencia_general.actualizada status %d", code)
	}

	// Assert
	actEntry := findEntryByTipo(linea.entries, repositories.LineaTiempoActividadCompletada)
	obsEntry := findEntryByTipo(linea.entries, repositories.LineaTiempoObservacionAsistencia)
	if actEntry.Descripcion != "Completó la actividad «Armado de compostera»" || actEntry.CursoTitulo != "Huerta Orgánica" {
		t.Fatalf("actividad inesperada: %+v", actEntry)
	}
	if !obsEntry.Confidencial || obsEntry.Descripcion != "Situación familiar delicada" || obsEntry.ResponsableID != "vol-42" {
		t.Fatalf("observación confidencial inesperada: %+v", obsEntry)
	}
	if len(linea.reopenedCourses) != 1 || linea.reopenedCourses[0] != "c1" {
		t.Fatalf("esperaba borrar curso_completado de c1, obtuve %v", linea.reopenedCourses)
	}
	if len(linea.deleted) != 1 || linea.deleted[0] != "obs_asistencia_2026-12-01_p2" {
		t.Fatalf("esperaba borrar observación vacía, obtuve %v", linea.deleted)
	}
}

package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"buenvivir/human-promotion/internal/models"
	"buenvivir/human-promotion/internal/repositories"
)

var fotoPNG = []byte("\x89PNG\r\n\x1a\n0000")

type memStorage struct{ archivos map[string][]byte }

func (m *memStorage) Upload(_ context.Context, path string, data []byte) error {
	m.archivos[path] = data
	return nil
}

func (m *memStorage) Download(_ context.Context, path string) ([]byte, error) {
	d, ok := m.archivos[path]
	if !ok {
		return nil, repositories.ErrNotFound
	}
	return d, nil
}

func (m *memStorage) Delete(_ context.Context, path string) error {
	delete(m.archivos, path)
	return nil
}

type memFotos struct {
	hitos *memHitos
	err   error
}

func (m *memFotos) Add(_ context.Context, hitoID, fotoID string) error {
	if m.err != nil {
		return m.err
	}
	d := m.hitos.docs[hitoID]
	d.Fotos = append(d.Fotos, fotoID)
	m.hitos.docs[hitoID] = d
	return nil
}

func (m *memFotos) Remove(_ context.Context, hitoID, fotoID string) error {
	d := m.hitos.docs[hitoID]
	d.Fotos = slices.DeleteFunc(slices.Clone(d.Fotos), func(f string) bool { return f == fotoID })
	m.hitos.docs[hitoID] = d
	return nil
}

type escenarioFotos struct {
	svc     FotoService
	hitos   *memHitos
	fotos   *memFotos
	storage *memStorage
	ficha   string
	visible string
	oculto  string
}

// nuevoEscenarioFotos: u1 es el dueño de la ficha; u2, un participante con otra ficha.
func nuevoEscenarioFotos() *escenarioFotos {
	ctx := context.Background()
	fichas, hitos := newMemFichas(), newMemHitos()
	ficha, _ := fichas.Create(ctx, models.FichaDocument{ParticipanteID: "p1"})
	_, _ = fichas.Create(ctx, models.FichaDocument{ParticipanteID: "p2"})
	visible, _ := hitos.Create(ctx, models.HitoDocument{FichaID: ficha, Descripcion: "enc:x", VisibleParticipante: true})
	oculto, _ := hitos.Create(ctx, models.HitoDocument{FichaID: ficha, Descripcion: "enc:x"})
	fotos, storage := &memFotos{hitos: hitos}, &memStorage{archivos: map[string][]byte{}}
	auth := authPorUsuario{participantes: map[string]string{"u1": "p1", "u2": "p2"}}
	return &escenarioFotos{NewFotoService(fotos, hitos, fichas, auth, storage), hitos, fotos, storage, ficha, visible, oculto}
}

func TestFotos_SubirVerYQuitar(t *testing.T) {
	e, ctx := nuevoEscenarioFotos(), context.Background()
	id, err := e.svc.Subir(ctx, e.ficha, e.oculto, fotoPNG)
	if err != nil {
		t.Fatal(err)
	}
	foto, err := e.svc.Ver(ctx, e.ficha, e.oculto, id)
	if err != nil || foto.ContentType != "image/png" || string(foto.Data) != string(fotoPNG) {
		t.Fatalf("foto inesperada: %+v, %v", foto, err)
	}
	if err := e.svc.Quitar(ctx, e.ficha, e.oculto, id); err != nil {
		t.Fatal(err)
	}
	if len(e.storage.archivos) != 0 || len(e.hitos.docs[e.oculto].Fotos) != 0 {
		t.Error("al quitarla no tiene que quedar ni el archivo ni la referencia")
	}
	if _, err := e.svc.Ver(ctx, e.ficha, e.oculto, id); !errors.Is(err, repositories.ErrNotFound) {
		t.Errorf("foto quitada: esperaba ErrNotFound, obtuve %v", err)
	}
	if err := e.svc.Quitar(ctx, e.ficha, e.oculto, id); !errors.Is(err, repositories.ErrNotFound) {
		t.Errorf("quitar dos veces: esperaba ErrNotFound, obtuve %v", err)
	}
}

func TestFotos_Validaciones(t *testing.T) {
	e, ctx := nuevoEscenarioFotos(), context.Background()
	grande := append(slices.Clone(fotoPNG), make([]byte, MaxFotoBytes)...)
	for _, c := range []struct {
		msg  string
		data []byte
	}{
		{"vacía", nil},
		{"5 MB", grande},
		{"JPG, PNG", []byte("%PDF-1.7 renombrado a jpg")},
		{"JPG, PNG", []byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>")},
	} {
		_, err := e.svc.Subir(ctx, e.ficha, e.visible, c.data)
		if !IsValidationError(err) || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("esperaba validación con %q, obtuve %v", c.msg, err)
		}
	}
	if _, err := e.svc.Subir(ctx, "f2", e.visible, fotoPNG); !errors.Is(err, repositories.ErrNotFound) {
		t.Errorf("avance de otra ficha: esperaba ErrNotFound, obtuve %v", err)
	}
	if len(e.storage.archivos) != 0 {
		t.Error("una foto rechazada no se guarda")
	}
}

func TestFotos_Limite(t *testing.T) {
	e, ctx := nuevoEscenarioFotos(), context.Background()
	for range models.MaxFotosHito {
		if _, err := e.svc.Subir(ctx, e.ficha, e.visible, fotoPNG); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.Subir(ctx, e.ficha, e.visible, fotoPNG); !IsValidationError(err) {
		t.Errorf("sexta foto: esperaba error de validación, obtuve %v", err)
	}
}

// Dos subidas a la vez: la transacción rechaza la que sobra y su archivo se borra.
func TestFotos_LimiteEnTransaccionBorraElArchivo(t *testing.T) {
	e := nuevoEscenarioFotos()
	e.fotos.err = repositories.ErrLimiteFotos
	if _, err := e.svc.Subir(context.Background(), e.ficha, e.visible, fotoPNG); !IsValidationError(err) {
		t.Errorf("esperaba error de validación, obtuve %v", err)
	}
	if len(e.storage.archivos) != 0 {
		t.Error("el archivo no tiene que quedar huérfano")
	}
}

func TestFotos_VistaDelParticipante(t *testing.T) {
	e, ctx := nuevoEscenarioFotos(), context.Background()
	enVisible, _ := e.svc.Subir(ctx, e.ficha, e.visible, fotoPNG)
	enOculto, _ := e.svc.Subir(ctx, e.ficha, e.oculto, fotoPNG)

	if _, err := e.svc.VerPropia(ctx, "u1", e.visible, enVisible); err != nil {
		t.Errorf("avance visible propio: %v", err)
	}
	for nombre, c := range map[string][3]string{
		"avance confidencial":   {"u1", e.oculto, enOculto},
		"ficha de otra persona": {"u2", e.visible, enVisible},
		"sin perfil":            {"u9", e.visible, enVisible},
		"foto de otro avance":   {"u1", e.visible, enOculto},
	} {
		if _, err := e.svc.VerPropia(ctx, c[0], c[1], c[2]); !errors.Is(err, repositories.ErrNotFound) {
			t.Errorf("%s: esperaba ErrNotFound, obtuve %v", nombre, err)
		}
	}
}

func TestFotos_SinBucket(t *testing.T) {
	svc := NewFotoService(nil, nil, nil, nil, nil)
	if _, err := svc.Subir(context.Background(), "f1", "h1", fotoPNG); !errors.Is(err, ErrFotosNoDisponibles) {
		t.Errorf("esperaba ErrFotosNoDisponibles, obtuve %v", err)
	}
}

func TestEditarHito_ConservaLasFotos(t *testing.T) {
	svc, repo, fichaID := nuevoHitoService(t, equipo)
	ctx := context.Background()
	creado, _ := svc.Create(ctx, "u1", fichaID, models.HitoInput{Fecha: "2026-09-10", Descripcion: "x"})
	doc := repo.docs[creado.ID]
	doc.Fotos = []string{"a1"}
	repo.docs[creado.ID] = doc

	editado, err := svc.Update(ctx, "u1", fichaID, creado.ID, models.HitoInput{Fecha: "2026-09-10", Descripcion: "y"})
	if err != nil || !slices.Equal(editado.Fotos, []string{"a1"}) {
		t.Fatalf("editar el texto no tiene que borrar las fotos: %+v, %v", editado, err)
	}
	lista, _ := svc.ListByFicha(ctx, fichaID)
	if len(lista) != 1 || !slices.Equal(lista[0].Fotos, []string{"a1"}) {
		t.Errorf("la línea de tiempo tiene que traer las fotos: %+v", lista)
	}
}

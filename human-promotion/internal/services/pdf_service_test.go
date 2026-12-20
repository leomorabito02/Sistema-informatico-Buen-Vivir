package services

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"

	"buenvivir/human-promotion/internal/models"
)

type fakeFichasPDF struct {
	FichaService
	ficha *models.FichaDetalle
}

func (f fakeFichasPDF) GetDetalle(_ context.Context, id string) (*models.FichaDetalle, error) {
	if f.ficha != nil {
		return f.ficha, nil
	}
	return &models.FichaDetalle{
		FichaProcesoPersonal: models.FichaProcesoPersonal{
			ID:              id,
			SituacionActual: "Situación",
			Avances:         "Avances",
			UpdatedAt:       time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC),
		},
		Participante: &models.DatosParticipante{Nombre: "Ana", Apellido: "Gómez"},
	}, nil
}

type fakeHitosPDF struct {
	HitoService
	hitos []models.HitoDetalle
}

func (f fakeHitosPDF) ListDetalle(context.Context, string) ([]models.HitoDetalle, error) {
	if f.hitos != nil {
		return f.hitos, nil
	}
	return []models.HitoDetalle{{Hito: models.Hito{Fecha: "2026-10-01", Descripcion: "Primer hito"}}}, nil
}

type fakeActividadPDF struct {
	fichaPedida string
	entradas    []models.EntradaActividad
	err         error
}

func (f *fakeActividadPDF) DeParticipante(context.Context, string) ([]models.EntradaActividad, error) {
	return nil, nil
}

func (f *fakeActividadPDF) DeFicha(_ context.Context, fichaID string) ([]models.EntradaActividad, error) {
	f.fichaPedida = fichaID
	return f.entradas, f.err
}

type fakeFotosPDF struct {
	FotoService
	respuestas map[string]*models.Foto
	errores    map[string]error
}

func (f *fakeFotosPDF) Ver(_ context.Context, _, _, fotoID string) (*models.Foto, error) {
	if err, ok := f.errores[fotoID]; ok {
		return nil, err
	}
	if foto, ok := f.respuestas[fotoID]; ok {
		return foto, nil
	}
	return nil, errors.New("foto no encontrada")
}

func nuevoPDF(act ...ActividadService) *pdfService {
	s := NewPDFService(fakeFichasPDF{}, fakeHitosPDF{}, act...).(*pdfService)
	s.now = func() time.Time { return time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC) }
	return s
}

func extractPDFText(t *testing.T, pdfBytes []byte) string {
	t.Helper()
	var out strings.Builder
	data := pdfBytes
	for {
		start := bytes.Index(data, []byte("stream\n"))
		if start < 0 {
			break
		}
		streamStart := start + len("stream\n")
		end := bytes.Index(data[streamStart:], []byte("\nendstream"))
		if end < 0 {
			break
		}
		chunk := data[streamStart : streamStart+end]
		data = data[streamStart+end+len("\nendstream"):]

		zr, err := zlib.NewReader(bytes.NewReader(chunk))
		if err != nil {
			continue
		}
		decompressed, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil {
			continue
		}
		appendPDFLiteralStrings(&out, decompressed)
	}
	return out.String()
}

func appendPDFLiteralStrings(out *strings.Builder, stream []byte) {
	inStr := false
	escaped := false
	for _, b := range stream {
		if !inStr {
			if b == '(' {
				inStr = true
			}
			continue
		}
		if escaped {
			out.WriteRune(rune(b))
			escaped = false
			continue
		}
		if b == '\\' {
			escaped = true
			continue
		}
		if b == ')' {
			inStr = false
			out.WriteByte('\n')
			continue
		}
		out.WriteRune(rune(b))
	}
}

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 72, G: 88, B: 57, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFichaPDF_IncluyeLaActividadEnElCentro(t *testing.T) {
	act := &fakeActividadPDF{entradas: []models.EntradaActividad{
		{ID: "e1", Tipo: "inscripcion", Fecha: "2026-09-10", Descripcion: "Se inscribió en un curso"},
		{ID: "asistencia-2026-10", Tipo: "asistencia_general", Fecha: "2026-10-03", Descripcion: "Asistió al centro en octubre de 2026"},
	}}
	conActividad, err := nuevoPDF(act).FichaPDF(context.Background(), "ficha-1")
	if err != nil {
		t.Fatal(err)
	}
	if act.fichaPedida != "ficha-1" {
		t.Errorf("pidió la actividad de %q, quiero ficha-1", act.fichaPedida)
	}
	sinActividad, err := nuevoPDF().FichaPDF(context.Background(), "ficha-1")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(conActividad, []byte("%PDF")) {
		t.Fatal("no es un PDF")
	}
	if len(conActividad) <= len(sinActividad) {
		t.Errorf("el PDF con actividad (%d bytes) tendría que ser más largo que sin ella (%d)", len(conActividad), len(sinActividad))
	}
}

func TestFichaPDF_SaleIgualSiLaActividadFalla(t *testing.T) {
	act := &fakeActividadPDF{err: errors.New("firestore caído")}
	out, err := nuevoPDF(act).FichaPDF(context.Background(), "ficha-1")
	if err != nil {
		t.Fatalf("el PDF no tiene que fallar por la actividad: %v", err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF")) {
		t.Fatal("no es un PDF")
	}
	text := extractPDFText(t, out)
	if !strings.Contains(text, "La actividad en el centro no está disponible en este momento.") {
		t.Errorf("expected unavailable activity notice in PDF text")
	}
}

func TestFichaPDF_MuestraMismaInformacionQueLaFichaEnPantalla(t *testing.T) {
	// Arrange
	ficha := &models.FichaDetalle{
		FichaProcesoPersonal: models.FichaProcesoPersonal{
			ID:              "ficha-1",
			SituacionActual: "Situación actual de prueba",
			Avances:         "Registro anterior",
			UpdatedAt:       time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC),
		},
		Participante:    &models.DatosParticipante{Nombre: "Ana", Apellido: "Gómez"},
		CreadoPorNombre: "Lucía Pérez",
		Habilidades:     []string{"Carpintería", "Trabajo en equipo"},
	}
	hitos := []models.HitoDetalle{
		{
			Hito: models.Hito{
				ID:                  "h1",
				Fecha:               "2026-10-15",
				Descripcion:         "Hito visible más nuevo",
				VisibleParticipante: true,
			},
			ResponsableNombre: "",
		},
		{
			Hito: models.Hito{
				ID:                  "h2",
				Fecha:               "2026-10-10",
				Descripcion:         "Hito confidencial misma fecha",
				VisibleParticipante: false,
			},
			ResponsableNombre: "Carlos Díaz",
		},
	}
	act := &fakeActividadPDF{entradas: []models.EntradaActividad{
		{
			ID:                "a1",
			Tipo:              "observacion_asistencia",
			Fecha:             "2026-10-10",
			Descripcion:       "Llegó con dificultad de movilidad",
			Confidencial:      true,
			ResponsableNombre: "Sofía Ruiz",
		},
		{
			ID:          "a2",
			Tipo:        "inscripcion",
			Fecha:       "2026-09-01",
			Descripcion: "Se inscribió en un curso",
			CursoTitulo: "Panadería básica",
		},
	}}
	svc := NewPDFService(fakeFichasPDF{ficha: ficha}, fakeHitosPDF{hitos: hitos}, act).(*pdfService)
	svc.now = func() time.Time { return time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC) }

	// Act
	out, err := svc.FichaPDF(context.Background(), "ficha-1")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractPDFText(t, out)
	expectedSnippets := []string{
		"Ana Gómez",
		"Ficha de proceso personal · Confidencial",
		"Datos personales",
		"Sin dato",
		"Carpintería, Trabajo en equipo",
		"Situación base",
		"Creada por Lucía Pérez",
		"Última actualización: 20/10/2026",
		"Visible para el participante",
		"Responsable: Sin dato",
		"Observación de asistencia",
		"Responsable: Sofía Ruiz",
		"Curso: Panadería básica",
		"Actividad en el centro",
	}
	for _, s := range expectedSnippets {
		if !strings.Contains(text, s) {
			t.Errorf("expected PDF text to contain %q", s)
		}
	}

	idxNewest := strings.Index(text, "Hito visible más nuevo")
	idxSameDateHito := strings.Index(text, "Hito confidencial misma fecha")
	idxSameDateAct := strings.Index(text, "Llegó con dificultad de movilidad")
	idxOldest := strings.Index(text, "Panadería básica")
	if !(idxNewest < idxSameDateHito && idxSameDateHito < idxSameDateAct && idxSameDateAct < idxOldest) {
		t.Errorf("expected descending timeline order with hito before activity on same date, got indices: %d, %d, %d, %d",
			idxNewest, idxSameDateHito, idxSameDateAct, idxOldest)
	}
}

func makeTestWEBP(t *testing.T) []byte {
	t.Helper()
	// Valid 1x1 lossless (VP8L) WEBP image.
	raw, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPrepareFotoForPDF_TranscodificaWEBPAPNG(t *testing.T) {
	// Arrange
	foto := &models.Foto{ContentType: "image/webp", Data: makeTestWEBP(t)}

	// Act
	out, imgType, err := prepareFotoForPDF(foto)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error transcoding WEBP: %v", err)
	}
	if imgType != "PNG" {
		t.Errorf("expected imgType PNG, got %q", imgType)
	}
	if !bytes.HasPrefix(out, []byte{0x89, 'P', 'N', 'G'}) {
		t.Errorf("expected PNG signature in transcoded output")
	}
}

func TestFichaPDF_EmbebeFotoPNGYWEBPYSoportaFallbackError(t *testing.T) {
	// Arrange
	hitos := []models.HitoDetalle{
		{
			Hito: models.Hito{
				ID:          "h1",
				Fecha:       "2026-10-15",
				Descripcion: "Avance con fotos",
				Fotos:       []string{"f-png", "f-webp", "f-unsupported", "f-err"},
			},
			ResponsableNombre: "Carlos Díaz",
		},
	}
	fotos := &fakeFotosPDF{
		respuestas: map[string]*models.Foto{
			"f-png":         {ContentType: "image/png", Data: makeTestPNG(t)},
			"f-webp":        {ContentType: "image/webp", Data: makeTestWEBP(t)},
			"f-unsupported": {ContentType: "image/gif", Data: []byte("GIF89a")},
		},
		errores: map[string]error{
			"f-err": errors.New("storage timeout"),
		},
	}
	svc := NewPDFService(fakeFichasPDF{}, fakeHitosPDF{hitos: hitos})
	SetPDFServiceFotos(svc, fotos)

	// Act
	out, err := svc.FichaPDF(context.Background(), "ficha-1")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count := bytes.Count(out, []byte("/Subtype /Image")); count < 2 {
		t.Errorf("expected at least 2 embedded image XObjects (PNG + transcoded WEBP), got %d", count)
	}
	text := extractPDFText(t, out)
	if strings.Contains(text, "[No se pudo procesar una imagen adjunta]") {
		t.Errorf("unexpected processing error for valid PNG/WEBP images")
	}
	if !strings.Contains(text, "[Imagen adjunta en formato no compatible con PDF]") {
		t.Errorf("expected unsupported format fallback note in PDF text")
	}
	if !strings.Contains(text, "[No se pudo cargar una imagen adjunta]") {
		t.Errorf("expected error fallback note in PDF text")
	}
}

func TestFichaPDF_LineaDeTiempoVacia(t *testing.T) {
	// Arrange
	act := &fakeActividadPDF{entradas: []models.EntradaActividad{}}
	svc := NewPDFService(fakeFichasPDF{}, fakeHitosPDF{hitos: []models.HitoDetalle{}}, act)

	// Act
	out, err := svc.FichaPDF(context.Background(), "ficha-1")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	text := extractPDFText(t, out)
	if !strings.Contains(text, "Todavía no hay avances ni actividad registrados.") {
		t.Errorf("expected empty timeline message in PDF text")
	}
}

package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"golang.org/x/image/webp"

	"buenvivir/human-promotion/internal/models"
)

// Paleta del manual de identidad (mocks): verde #485839 y texto #1D1D1B.
var (
	colorPrimario = [3]int{72, 88, 57}
	colorTexto    = [3]int{29, 29, 27}
	colorSuave    = [3]int{110, 110, 105}
)

const (
	pdfFechaLayout         = "02/01/2006"
	pdfFontFamily          = "Helvetica"
	pdfLabelSinDato        = "Sin dato"
	pdfLabelConfidencial   = "Confidencial"
	pdfLabelVisible        = "Visible para el participante"
	pdfLabelActividad      = "Actividad en el centro"
	pdfLabelObservacion    = "Observación de asistencia"
	pdfLabelResponsable    = "Responsable: "
	pdfMaxFotoWidthMM      = 80.0
	pdfMaxFotoHeightMM     = 60.0
	pdfFotoScaleFallbackPx = 1.0
)

// PDFService genera en el backend el PDF de la ficha, su línea de hitos
// y la actividad en el centro (HU-37). Los permisos son los mismos que los de la ficha: los
// aplica la ruta, que es la misma que protege a la ficha.
type PDFService interface {
	FichaPDF(ctx context.Context, fichaID string) ([]byte, error)
}

type pdfService struct {
	fichas    FichaService
	hitos     HitoService
	actividad ActividadService
	fotos     FotoService
	now       func() time.Time
}

type timelineEntry struct {
	fecha     string
	esHito    bool
	hito      models.HitoDetalle
	actividad models.EntradaActividad
}

// NewPDFService recibe opcionalmente la actividad en el centro (la misma
// que muestra la ficha en pantalla); sin ella el PDF lleva solo los hitos.
func NewPDFService(fichas FichaService, hitos HitoService, actividad ...ActividadService) PDFService {
	s := &pdfService{fichas: fichas, hitos: hitos, now: time.Now}
	if len(actividad) > 0 {
		s.actividad = actividad[0]
	}
	return s
}

// SetPDFServiceFotos attaches FotoService so exported PDFs embed compatible
// attached images on timeline milestones.
func SetPDFServiceFotos(svc PDFService, fotos FotoService) {
	if s, ok := svc.(*pdfService); ok {
		s.fotos = fotos
	}
}

func (s *pdfService) FichaPDF(ctx context.Context, fichaID string) ([]byte, error) {
	ficha, err := s.fichas.GetDetalle(ctx, fichaID)
	if err != nil {
		return nil, err
	}
	hitos, err := s.hitos.ListDetalle(ctx, fichaID)
	if err != nil {
		return nil, err
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	// Las fuentes base de PDF son cp1252: el traductor convierte tildes y eñes.
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetTitle(tr("Ficha de proceso personal"), false)
	pdf.SetCreator("Buen Vivir", false)

	generado := s.now().Format(pdfFechaLayout)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetFont(pdfFontFamily, "I", 8)
		setColor(pdf, colorSuave)
		pdf.CellFormat(0, 10, tr(fmt.Sprintf("Documento confidencial (Ley 25.326) - Generado el %s - Página %d", generado, pdf.PageNo())), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	encabezadoFicha(pdf, tr, ficha)
	seccionParticipante(pdf, tr, ficha)
	seccionSituacionBase(pdf, tr, ficha)
	s.seccionLineaDeTiempo(ctx, pdf, tr, fichaID, hitos)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("error generando el PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func encabezadoFicha(pdf *fpdf.Fpdf, tr func(string) string, ficha *models.FichaDetalle) {
	pdf.SetFont(pdfFontFamily, "B", 18)
	setColor(pdf, colorPrimario)
	pdf.CellFormat(0, 10, tr(nombreCompleto(ficha.Participante)), "", 1, "L", false, 0, "")
	pdf.SetFont(pdfFontFamily, "", 10)
	setColor(pdf, colorSuave)
	pdf.CellFormat(0, 6, tr("Ficha de proceso personal · "+pdfLabelConfidencial), "", 1, "L", false, 0, "")
	pdf.SetDrawColor(colorPrimario[0], colorPrimario[1], colorPrimario[2])
	pdf.Line(20, pdf.GetY()+1, 190, pdf.GetY()+1)
	pdf.Ln(6)
}

func seccionSituacionBase(pdf *fpdf.Fpdf, tr func(string) string, ficha *models.FichaDetalle) {
	seccion(pdf, tr, "Situación base")
	subtitulo(pdf, tr, "Situación actual")
	parrafo(pdf, tr, ficha.SituacionActual)
	pdf.Ln(2)

	if strings.TrimSpace(ficha.Avances) != "" {
		subtitulo(pdf, tr, "Avances (registro anterior)")
		parrafo(pdf, tr, ficha.Avances)
		pdf.Ln(2)
	}

	meta := "Última actualización: " + ficha.UpdatedAt.Local().Format(pdfFechaLayout)
	if creadoPor := strings.TrimSpace(ficha.CreadoPorNombre); creadoPor != "" {
		meta += " · Creada por " + creadoPor
	}
	notaSuave(pdf, tr, meta)
	pdf.Ln(4)
}

func (s *pdfService) seccionLineaDeTiempo(ctx context.Context, pdf *fpdf.Fpdf, tr func(string) string, fichaID string, hitos []models.HitoDetalle) {
	seccion(pdf, tr, "Línea de tiempo")

	var entradas []models.EntradaActividad
	actividadError := false
	if s.actividad != nil {
		var err error
		entradas, err = s.actividad.DeFicha(ctx, fichaID)
		if err != nil {
			actividadError = true
			notaSuave(pdf, tr, "La actividad en el centro no está disponible en este momento.")
			pdf.Ln(2)
		}
	}

	items := mezclarLineaDeTiempo(hitos, entradas)
	if len(items) == 0 {
		if !actividadError {
			parrafo(pdf, tr, "Todavía no hay avances ni actividad registrados.")
		}
		return
	}

	for _, item := range items {
		if item.esHito {
			s.renderHito(ctx, pdf, tr, fichaID, item.hito)
		} else {
			renderActividad(pdf, tr, item.actividad)
		}
	}
}

func mezclarLineaDeTiempo(hitos []models.HitoDetalle, entradas []models.EntradaActividad) []timelineEntry {
	items := make([]timelineEntry, 0, len(hitos)+len(entradas))
	for _, h := range hitos {
		items = append(items, timelineEntry{fecha: h.Fecha, esHito: true, hito: h})
	}
	for _, e := range entradas {
		items = append(items, timelineEntry{fecha: e.Fecha, esHito: false, actividad: e})
	}
	// Match UI ordering: newest first; on equal dates, milestone before activity.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].fecha != items[j].fecha {
			return items[i].fecha > items[j].fecha
		}
		return items[i].esHito && !items[j].esHito
	})
	return items
}

func (s *pdfService) renderHito(ctx context.Context, pdf *fpdf.Fpdf, tr func(string) string, fichaID string, h models.HitoDetalle) {
	etiqueta := pdfLabelConfidencial
	if h.VisibleParticipante {
		etiqueta = pdfLabelVisible
	}
	encabezadoEntrada(pdf, tr, formatoFecha(h.Fecha)+" · "+etiqueta)
	parrafo(pdf, tr, h.Descripcion)
	if len(h.Fotos) > 0 {
		s.renderHitoFotos(ctx, pdf, tr, fichaID, h)
	}
	notaSuave(pdf, tr, pdfLabelResponsable+valorODefault(h.ResponsableNombre))
	pdf.Ln(3)
}

func (s *pdfService) renderHitoFotos(ctx context.Context, pdf *fpdf.Fpdf, tr func(string) string, fichaID string, h models.HitoDetalle) {
	if s.fotos == nil {
		notaSuave(pdf, tr, "[Imágenes adjuntas no disponibles en esta exportación]")
		return
	}
	pdf.Ln(1)
	for _, fotoID := range h.Fotos {
		s.renderFoto(ctx, pdf, tr, fichaID, h.ID, fotoID)
	}
}

var errUnsupportedFotoFormat = errors.New("unsupported photo format for PDF")

func (s *pdfService) renderFoto(ctx context.Context, pdf *fpdf.Fpdf, tr func(string) string, fichaID, hitoID, fotoID string) {
	foto, err := s.fotos.Ver(ctx, fichaID, hitoID, fotoID)
	if err != nil {
		slog.Warn("no se pudo cargar una foto para el PDF", slog.String("hito_id", hitoID), slog.String("foto_id", fotoID), slog.String("error", err.Error()))
		notaSuave(pdf, tr, "[No se pudo cargar una imagen adjunta]")
		return
	}
	imgData, imgType, err := prepareFotoForPDF(foto)
	if errors.Is(err, errUnsupportedFotoFormat) {
		slog.Warn("formato de foto no compatible con PDF", slog.String("hito_id", hitoID), slog.String("foto_id", fotoID), slog.String("content_type", foto.ContentType))
		notaSuave(pdf, tr, "[Imagen adjunta en formato no compatible con PDF]")
		return
	}
	if err != nil {
		slog.Warn("error convirtiendo foto para el PDF", slog.String("hito_id", hitoID), slog.String("foto_id", fotoID), slog.String("error", err.Error()))
		notaSuave(pdf, tr, "[No se pudo procesar una imagen adjunta]")
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(imgData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		slog.Warn("imagen adjunta inválida para el PDF", slog.String("hito_id", hitoID), slog.String("foto_id", fotoID))
		notaSuave(pdf, tr, "[No se pudo procesar una imagen adjunta]")
		return
	}
	wMM, hMM := scaleFotoMM(cfg.Width, cfg.Height)
	ensureVerticalSpace(pdf, hMM+2)
	key := "hito-" + hitoID + "-" + fotoID
	opts := fpdf.ImageOptions{ImageType: imgType}
	pdf.RegisterImageOptionsReader(key, opts, bytes.NewReader(imgData))
	x, y := pdf.GetX(), pdf.GetY()
	pdf.ImageOptions(key, x, y, wMM, hMM, false, opts, 0, "")
	pdf.SetY(y + hMM + 2)
}

// prepareFotoForPDF returns fpdf-compatible image bytes (JPG or PNG), transcoding
// WEBP images to PNG in memory so all uploaded milestone photos embed cleanly.
func prepareFotoForPDF(foto *models.Foto) ([]byte, string, error) {
	switch foto.ContentType {
	case "image/jpeg":
		return foto.Data, "JPG", nil
	case "image/png":
		return foto.Data, "PNG", nil
	case "image/webp":
		img, err := webp.Decode(bytes.NewReader(foto.Data))
		if err != nil {
			return nil, "", fmt.Errorf("decoding webp: %w", err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", fmt.Errorf("encoding png: %w", err)
		}
		return buf.Bytes(), "PNG", nil
	default:
		return nil, "", errUnsupportedFotoFormat
	}
}

func scaleFotoMM(widthPx, heightPx int) (float64, float64) {
	w := float64(widthPx)
	h := float64(heightPx)
	if w <= 0 || h <= 0 {
		return pdfMaxFotoWidthMM, pdfFotoScaleFallbackPx
	}
	ratio := pdfMaxFotoWidthMM / w
	if h*ratio > pdfMaxFotoHeightMM {
		ratio = pdfMaxFotoHeightMM / h
	}
	return w * ratio, h * ratio
}

func ensureVerticalSpace(pdf *fpdf.Fpdf, neededMM float64) {
	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()
	if pdf.GetY()+neededMM > pageH-bottom {
		pdf.AddPage()
	}
}

func renderActividad(pdf *fpdf.Fpdf, tr func(string) string, e models.EntradaActividad) {
	etiqueta := pdfLabelActividad
	if e.Confidencial {
		etiqueta = pdfLabelConfidencial + " · " + pdfLabelObservacion
	}
	encabezadoEntrada(pdf, tr, formatoFecha(e.Fecha)+" · "+etiqueta)
	parrafo(pdf, tr, e.Descripcion)
	if curso := strings.TrimSpace(e.CursoTitulo); curso != "" {
		notaSuave(pdf, tr, "Curso: "+curso)
	}
	if e.Confidencial {
		notaSuave(pdf, tr, pdfLabelResponsable+valorODefault(e.ResponsableNombre))
	}
	pdf.Ln(3)
}

func seccion(pdf *fpdf.Fpdf, tr func(string) string, titulo string) {
	pdf.SetFont(pdfFontFamily, "B", 12)
	setColor(pdf, colorPrimario)
	pdf.CellFormat(0, 8, tr(titulo), "", 1, "L", false, 0, "")
}

func subtitulo(pdf *fpdf.Fpdf, tr func(string) string, titulo string) {
	pdf.SetFont(pdfFontFamily, "B", 10)
	setColor(pdf, colorTexto)
	pdf.CellFormat(0, 6, tr(titulo), "", 1, "L", false, 0, "")
}

func encabezadoEntrada(pdf *fpdf.Fpdf, tr func(string) string, texto string) {
	pdf.SetFont(pdfFontFamily, "B", 10)
	setColor(pdf, colorPrimario)
	pdf.MultiCell(0, 5, tr(texto), "", "L", false)
}

func campo(pdf *fpdf.Fpdf, tr func(string) string, etiqueta, valor string) {
	pdf.SetFont(pdfFontFamily, "B", 10)
	setColor(pdf, colorTexto)
	pdf.CellFormat(45, 6, tr(etiqueta+":"), "", 0, "L", false, 0, "")
	pdf.SetFont(pdfFontFamily, "", 10)
	pdf.MultiCell(0, 6, tr(valor), "", "L", false)
}

func parrafo(pdf *fpdf.Fpdf, tr func(string) string, texto string) {
	pdf.SetFont(pdfFontFamily, "", 10)
	setColor(pdf, colorTexto)
	pdf.MultiCell(0, 5, tr(texto), "", "L", false)
}

func notaSuave(pdf *fpdf.Fpdf, tr func(string) string, texto string) {
	pdf.SetFont(pdfFontFamily, "I", 9)
	setColor(pdf, colorSuave)
	pdf.MultiCell(0, 5, tr(texto), "", "L", false)
}

func setColor(pdf *fpdf.Fpdf, c [3]int) {
	pdf.SetTextColor(c[0], c[1], c[2])
}

func seccionParticipante(pdf *fpdf.Fpdf, tr func(string) string, ficha *models.FichaDetalle) {
	seccion(pdf, tr, "Datos personales")
	if p := ficha.Participante; p != nil {
		campo(pdf, tr, "Nombre", valorODefault(p.Nombre))
		campo(pdf, tr, "Apellido", valorODefault(p.Apellido))
		campo(pdf, tr, "Fecha de nacimiento", valorODefault(formatoFecha(p.FechaNacimiento)))
		edad := pdfLabelSinDato
		if p.Edad != nil {
			edad = fmt.Sprintf("%d años", *p.Edad)
		}
		campo(pdf, tr, "Edad", edad)
	} else {
		parrafo(pdf, tr, "Los datos personales no están disponibles en este momento.")
	}
	habilidades := "Sin habilidades registradas"
	if len(ficha.Habilidades) > 0 {
		habilidades = strings.Join(ficha.Habilidades, ", ")
	}
	campo(pdf, tr, "Habilidades", habilidades)
	pdf.Ln(4)
}

func nombreCompleto(p *models.DatosParticipante) string {
	if p == nil {
		return "Participante"
	}
	full := strings.TrimSpace(p.Nombre + " " + p.Apellido)
	if full == "" {
		return "Participante"
	}
	return full
}

func valorODefault(v string) string {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return pdfLabelSinDato
	}
	return trimmed
}

// formatoFecha pasa AAAA-MM-DD a DD/MM/AAAA (HU-31).
func formatoFecha(fecha string) string {
	t, err := time.Parse(models.FechaLayout, fecha)
	if err != nil {
		return fecha
	}
	return t.Format(pdfFechaLayout)
}

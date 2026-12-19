package services

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"buenvivir/human-promotion/internal/models"
)

// Paleta del manual de identidad (mocks): verde #485839 y texto #1D1D1B.
var (
	colorPrimario = [3]int{72, 88, 57}
	colorTexto    = [3]int{29, 29, 27}
	colorSuave    = [3]int{110, 110, 105}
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
	now       func() time.Time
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

const pdfFechaLayout = "02/01/2006"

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
		pdf.SetFont("Helvetica", "I", 8)
		setColor(pdf, colorSuave)
		pdf.CellFormat(0, 10, tr(fmt.Sprintf("Documento confidencial (Ley 25.326) - Generado el %s - Página %d", generado, pdf.PageNo())), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 18)
	setColor(pdf, colorPrimario)
	pdf.CellFormat(0, 10, tr("Ficha de proceso personal"), "", 1, "L", false, 0, "")
	pdf.SetDrawColor(colorPrimario[0], colorPrimario[1], colorPrimario[2])
	pdf.Line(20, pdf.GetY()+1, 190, pdf.GetY()+1)
	pdf.Ln(6)

	seccionParticipante(pdf, tr, ficha)

	seccion(pdf, tr, "Situación actual")
	parrafo(pdf, tr, ficha.SituacionActual)
	pdf.Ln(2)

	if strings.TrimSpace(ficha.Avances) != "" {
		seccion(pdf, tr, "Avances (registro anterior)")
		parrafo(pdf, tr, ficha.Avances)
		pdf.Ln(2)
	}

	seccion(pdf, tr, "Línea de tiempo")
	if len(hitos) == 0 {
		parrafo(pdf, tr, "Todavía no hay avances registrados.")
	}
	for _, h := range hitos {
		pdf.SetFont("Helvetica", "B", 10)
		setColor(pdf, colorPrimario)
		encabezado := formatoFecha(h.Fecha)
		if h.ResponsableNombre != "" {
			encabezado += " - Responsable: " + h.ResponsableNombre
		}
		pdf.MultiCell(0, 5, tr(encabezado), "", "L", false)
		parrafo(pdf, tr, h.Descripcion)
		pdf.Ln(2)
	}

	if s.actividad != nil {
		s.seccionActividad(ctx, pdf, tr, fichaID)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("error generando el PDF: %w", err)
	}
	return buf.Bytes(), nil
}

// seccionActividad agrega la actividad en el centro (inscripciones,
// cursos completados y asistencia por mes). Si no se puede leer, el PDF
// sale igual con un aviso: es un dato complementario de la ficha.
func (s *pdfService) seccionActividad(ctx context.Context, pdf *fpdf.Fpdf, tr func(string) string, fichaID string) {
	pdf.Ln(2)
	seccion(pdf, tr, "Actividad en el centro")
	entradas, err := s.actividad.DeFicha(ctx, fichaID)
	if err != nil {
		parrafo(pdf, tr, "La actividad en el centro no está disponible en este momento.")
		return
	}
	if len(entradas) == 0 {
		parrafo(pdf, tr, "Todavía no hay actividad registrada en el centro.")
		return
	}
	for _, e := range entradas {
		pdf.SetFont("Helvetica", "B", 10)
		setColor(pdf, colorPrimario)
		encabezado := formatoFecha(e.Fecha)
		if e.Confidencial {
			encabezado += "  ·  Confidencial"
		}
		pdf.MultiCell(0, 5, tr(encabezado), "", "L", false)
		parrafo(pdf, tr, e.Descripcion)
		if e.CursoTitulo != "" {
			parrafo(pdf, tr, "Curso: "+e.CursoTitulo)
		}
		if e.Confidencial && e.ResponsableNombre != "" {
			parrafo(pdf, tr, "Responsable: "+e.ResponsableNombre)
		}
		pdf.Ln(1)
	}
}

func seccion(pdf *fpdf.Fpdf, tr func(string) string, titulo string) {
	pdf.SetFont("Helvetica", "B", 12)
	setColor(pdf, colorPrimario)
	pdf.CellFormat(0, 8, tr(titulo), "", 1, "L", false, 0, "")
}

func campo(pdf *fpdf.Fpdf, tr func(string) string, etiqueta, valor string) {
	pdf.SetFont("Helvetica", "B", 10)
	setColor(pdf, colorTexto)
	pdf.CellFormat(45, 6, tr(etiqueta+":"), "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.MultiCell(0, 6, tr(valor), "", "L", false)
}

func parrafo(pdf *fpdf.Fpdf, tr func(string) string, texto string) {
	pdf.SetFont("Helvetica", "", 10)
	setColor(pdf, colorTexto)
	pdf.MultiCell(0, 5, tr(texto), "", "L", false)
}

func setColor(pdf *fpdf.Fpdf, c [3]int) {
	pdf.SetTextColor(c[0], c[1], c[2])
}

func seccionParticipante(pdf *fpdf.Fpdf, tr func(string) string, ficha *models.FichaDetalle) {
	seccion(pdf, tr, "Datos del participante")
	if p := ficha.Participante; p != nil {
		campo(pdf, tr, "Nombre", p.Nombre)
		campo(pdf, tr, "Apellido", p.Apellido)
		if p.FechaNacimiento != "" {
			campo(pdf, tr, "Fecha de nacimiento", formatoFecha(p.FechaNacimiento))
		}
		if p.Edad != nil {
			campo(pdf, tr, "Edad", fmt.Sprintf("%d años", *p.Edad))
		}
	} else {
		parrafo(pdf, tr, "Los datos personales no están disponibles en este momento.")
	}
	habilidades := "Sin habilidades registradas"
	if len(ficha.Habilidades) > 0 {
		habilidades = strings.Join(ficha.Habilidades, ", ")
	}
	campo(pdf, tr, "Habilidades", habilidades)
	campo(pdf, tr, "Última actualización", ficha.UpdatedAt.Local().Format(pdfFechaLayout))
	pdf.Ln(4)
}

// formatoFecha pasa AAAA-MM-DD a DD/MM/AAAA (HU-31).
func formatoFecha(fecha string) string {
	t, err := time.Parse(models.FechaLayout, fecha)
	if err != nil {
		return fecha
	}
	return t.Format(pdfFechaLayout)
}

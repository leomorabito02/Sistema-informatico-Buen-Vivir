package services

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"buenvivir/human-promotion/internal/models"
	"buenvivir/human-promotion/internal/repositories"
)

var meses = [...]string{
	"enero", "febrero", "marzo", "abril", "mayo", "junio",
	"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
}

// ActividadService arma la actividad en el centro de un participante a
// partir de la colección linea_tiempo, que llenan los eventos de
// Educación (docs/eventos/README.md, punto 8).
type ActividadService interface {
	// DeParticipante devuelve la actividad visible en orden cronológico.
	// Nunca incluye entradas confidenciales.
	DeParticipante(ctx context.Context, participanteID string) ([]models.EntradaActividad, error)
	// DeFicha es la vista profesional: incluye entradas confidenciales con el
	// nombre de su responsable.
	DeFicha(ctx context.Context, fichaID string) ([]models.EntradaActividad, error)
}

type actividadService struct {
	linea  repositories.LineaTiempoRepository
	fichas repositories.FichaRepository
	auth   repositories.AuthDirectory
}

func NewActividadService(linea repositories.LineaTiempoRepository, fichas repositories.FichaRepository) ActividadService {
	return &actividadService{linea: linea, fichas: fichas}
}

// SetActividadAuthDirectory attaches AuthDirectory so professional timeline views
// resolve responsable_nombre on confidential attendance observations.
func SetActividadAuthDirectory(svc ActividadService, auth repositories.AuthDirectory) {
	if s, ok := svc.(*actividadService); ok {
		s.auth = auth
	}
}

func (s *actividadService) DeFicha(ctx context.Context, fichaID string) ([]models.EntradaActividad, error) {
	if !validID(fichaID) {
		return nil, NewValidationError("id de ficha inválido")
	}
	ficha, err := s.fichas.GetByID(ctx, fichaID)
	if err != nil {
		return nil, err
	}
	entradas, err := s.linea.ListByParticipante(ctx, ficha.ParticipanteID)
	if err != nil {
		return nil, err
	}
	out := agruparActividadConOpciones(entradas, true)
	s.fillResponsableNombres(ctx, out)
	return out, nil
}

func (s *actividadService) DeParticipante(ctx context.Context, participanteID string) ([]models.EntradaActividad, error) {
	entradas, err := s.linea.ListByParticipante(ctx, participanteID)
	if err != nil {
		return nil, err
	}
	return agruparActividadConOpciones(entradas, false), nil
}

func (s *actividadService) fillResponsableNombres(ctx context.Context, out []models.EntradaActividad) {
	if s.auth == nil || len(out) == 0 {
		return
	}
	seen := make(map[string]bool)
	ids := make([]string, 0)
	for _, e := range out {
		if e.ResponsableID != "" && !seen[e.ResponsableID] {
			seen[e.ResponsableID] = true
			ids = append(ids, e.ResponsableID)
		}
	}
	if len(ids) == 0 {
		return
	}
	nombres, err := s.auth.GetNombresUsuarios(ctx, ids)
	if err != nil {
		slog.Warn("no se pudieron resolver los responsables de observaciones de asistencia", slog.String("error", err.Error()))
		return
	}
	for i := range out {
		if out[i].ResponsableID != "" {
			out[i].ResponsableNombre = nombres[out[i].ResponsableID]
		}
	}
}

func agruparActividad(entradas []repositories.EntradaLineaTiempo) []models.EntradaActividad {
	return agruparActividadConOpciones(entradas, false)
}

func agruparActividadConOpciones(entradas []repositories.EntradaLineaTiempo, incluirConfidenciales bool) []models.EntradaActividad {
	out := []models.EntradaActividad{}
	asistenciaPorMes := map[string]int{} // "AAAA-MM" -> índice en out
	for _, e := range entradas {
		if e.Confidencial && !incluirConfidenciales {
			continue
		}
		fecha, err := time.Parse(models.FechaLayout, e.Fecha)
		if err != nil {
			continue
		}
		if e.Tipo != repositories.LineaTiempoAsistenciaGeneral {
			out = append(out, models.EntradaActividad{
				ID:            e.ID,
				Tipo:          e.Tipo,
				Fecha:         e.Fecha,
				Descripcion:   e.Descripcion,
				CursoID:       e.CursoID,
				CursoTitulo:   e.CursoTitulo,
				Confidencial:  e.Confidencial,
				ResponsableID: e.ResponsableID,
			})
			continue
		}
		mes := e.Fecha[:7]
		if i, ok := asistenciaPorMes[mes]; ok {
			if e.Fecha < out[i].Fecha {
				out[i].Fecha = e.Fecha
			}
			continue
		}
		asistenciaPorMes[mes] = len(out)
		out = append(out, models.EntradaActividad{
			ID:          "asistencia-" + mes,
			Tipo:        e.Tipo,
			Fecha:       e.Fecha,
			Descripcion: fmt.Sprintf("Asistió al centro en %s de %d", meses[fecha.Month()-1], fecha.Year()),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fecha != out[j].Fecha {
			return out[i].Fecha < out[j].Fecha
		}
		return out[i].ID < out[j].ID
	})
	return out
}

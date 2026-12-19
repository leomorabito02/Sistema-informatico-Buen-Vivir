// Package consumers tiene los consumidores de eventos de Promoción
// Humana (suscripciones push de Pub/Sub). Cada handler es idempotente.
package consumers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"buenvivir/human-promotion/internal/events"
	"buenvivir/human-promotion/internal/models"
	"buenvivir/human-promotion/internal/repositories"
)

const (
	ConsumerEducacion = "promocion-humana-educacion"
	ConsumerUsuarios  = "promocion-humana-usuarios"
	obsDocPrefix      = "obs_asistencia_"
)

// LineaTiempo agrega o actualiza entradas en la línea de tiempo del participante.
type LineaTiempo interface {
	Add(ctx context.Context, eventID string, e repositories.EntradaLineaTiempo) error
	Delete(ctx context.Context, docID string) error
	DeleteCursoCompletado(ctx context.Context, cursoID string) error
}

// FichaDeactivator da de baja la ficha de un participante.
type FichaDeactivator interface {
	DeactivateByParticipante(ctx context.Context, participanteID string) (bool, error)
}

func fecha(t time.Time) string { return t.UTC().Format(models.FechaLayout) }

// NewEducacion consumes educacion-eventos: enrollments, completed activities,
// completed courses, course reopenings, daily center attendance, and confidential
// attendance observations (fetched via gRPC per ADR-0007).
func NewEducacion(
	verifier events.Verifier,
	store events.ProcessedStore,
	linea LineaTiempo,
	logger *slog.Logger,
	obsReader ...repositories.AttendanceObservationReader,
) *events.Consumer {
	var reader repositories.AttendanceObservationReader
	if len(obsReader) > 0 {
		reader = obsReader[0]
	}
	c := events.NewConsumer(ConsumerEducacion, verifier, store, logger)
	registerEducacionCourseHandlers(c, linea)
	registerEducacionAttendanceHandlers(c, linea, reader, logger)
	return c
}

func registerEducacionCourseHandlers(c *events.Consumer, linea LineaTiempo) {
	c.Handle(events.InscripcionCreada, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.InscripcionCreadaPayload](env)
		if err != nil {
			return err
		}
		return add(ctx, linea, env, p.ParticipanteID, repositories.EntradaLineaTiempo{
			Tipo: repositories.LineaTiempoInscripcion, Descripcion: "Se inscribió en un curso",
			Fecha: fecha(p.FechaInscripcion), CursoID: p.CursoID, CursoTitulo: p.Titulo,
		})
	})

	c.Handle(events.AsistenciaRegistrada, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.AsistenciaRegistradaPayload](env)
		if err != nil || !p.Presente {
			return err
		}
		return add(ctx, linea, env, p.ParticipanteID, repositories.EntradaLineaTiempo{
			Tipo:        repositories.LineaTiempoActividadCompletada,
			Descripcion: titledDescription("Completó una actividad", "Completó la actividad", p.ActividadTitulo),
			Fecha:       fecha(p.Fecha), CursoID: p.CursoID, CursoTitulo: strings.TrimSpace(p.CursoTitulo),
		})
	})

	c.Handle(events.CursoCompletadoParticipante, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.CursoCompletadoPayload](env)
		if err != nil {
			return err
		}
		return add(ctx, linea, env, p.ParticipanteID, repositories.EntradaLineaTiempo{
			Tipo:        repositories.LineaTiempoCursoCompletado,
			Descripcion: titledDescription("Completó un curso", "Completó el curso", p.Titulo),
			Fecha:       fecha(p.CompletadoEn), CursoID: p.CursoID, CursoTitulo: strings.TrimSpace(p.Titulo),
		})
	})

	c.Handle(events.CursoReabierto, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.CursoReabiertoPayload](env)
		if err != nil {
			return err
		}
		if strings.TrimSpace(p.CursoID) == "" {
			return fmt.Errorf("%s sin curso_id", env.EventType)
		}
		return linea.DeleteCursoCompletado(ctx, p.CursoID)
	})
}

func titledDescription(fallback, prefix, title string) string {
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		return fmt.Sprintf("%s «%s»", prefix, trimmed)
	}
	return fallback
}

func registerEducacionAttendanceHandlers(
	c *events.Consumer,
	linea LineaTiempo,
	reader repositories.AttendanceObservationReader,
	logger *slog.Logger,
) {
	// Solo la presencia suma a la trayectoria visible; las observaciones
	// se guardan siempre como confidenciales (presente o ausente).
	c.Handle(events.AsistenciaGeneralRegistrada, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.AsistenciaGeneralPayload](env)
		if err != nil {
			return err
		}
		if p.Presente {
			if err := add(ctx, linea, env, p.ParticipanteID, repositories.EntradaLineaTiempo{
				Tipo: repositories.LineaTiempoAsistenciaGeneral, Descripcion: "Asistió al centro", Fecha: p.Fecha,
			}); err != nil {
				return err
			}
		}
		return syncAttendanceObservation(ctx, linea, reader, logger, env, p)
	})

	c.Handle(events.AsistenciaGeneralActualizada, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.AsistenciaGeneralPayload](env)
		if err != nil {
			return err
		}
		return syncAttendanceObservation(ctx, linea, reader, logger, env, p)
	})
}

func syncAttendanceObservation(
	ctx context.Context,
	linea LineaTiempo,
	reader repositories.AttendanceObservationReader,
	logger *slog.Logger,
	env events.Envelope,
	p events.AsistenciaGeneralPayload,
) error {
	if p.AsistenciaID == "" || p.ParticipanteID == "" {
		return nil
	}
	docID := obsDocPrefix + p.AsistenciaID
	if !p.TieneObservacion {
		return linea.Delete(ctx, docID)
	}
	if reader == nil {
		if logger != nil {
			logger.WarnContext(ctx, "sin cliente gRPC de educación para leer observación confidencial",
				slog.String("asistencia_id", p.AsistenciaID))
		}
		return nil
	}
	obs, found, err := reader.GetObservacionAsistencia(ctx, p.AsistenciaID)
	if err != nil {
		return err
	}
	if !found || strings.TrimSpace(obs) == "" {
		return linea.Delete(ctx, docID)
	}
	return linea.Add(ctx, docID, repositories.EntradaLineaTiempo{
		ParticipanteID: p.ParticipanteID,
		Tipo:           repositories.LineaTiempoObservacionAsistencia,
		Descripcion:    strings.TrimSpace(obs),
		Fecha:          p.Fecha,
		Confidencial:   true,
		ResponsableID:  env.ActorID,
		EventType:      env.EventType,
		CreadoEn:       time.Now().UTC(),
	})
}

func add(ctx context.Context, linea LineaTiempo, env events.Envelope, participanteID string, e repositories.EntradaLineaTiempo) error {
	if participanteID == "" {
		return fmt.Errorf("%s sin participante_id", env.EventType)
	}
	e.ParticipanteID = participanteID
	e.EventType = env.EventType
	e.CreadoEn = time.Now().UTC()
	return linea.Add(ctx, env.EventID, e)
}

// NewUsuarios consume usuarios-eventos (Autenticación): la baja de un
// participante da de baja (lógica) su ficha, sin borrar nada.
func NewUsuarios(verifier events.Verifier, store events.ProcessedStore, fichas FichaDeactivator, logger *slog.Logger) *events.Consumer {
	c := events.NewConsumer(ConsumerUsuarios, verifier, store, logger)
	c.Handle(events.ParticipanteEliminado, 1, func(ctx context.Context, env events.Envelope) error {
		p, err := events.DecodePayload[events.ParticipantePayload](env)
		if err != nil {
			return err
		}
		if p.ParticipanteID == "" {
			return fmt.Errorf("%s sin participante_id", env.EventType)
		}
		changed, err := fichas.DeactivateByParticipante(ctx, p.ParticipanteID)
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, "ficha dada de baja", slog.String("event_id", env.EventID),
			slog.String("participante_id", p.ParticipanteID), slog.Bool("cambio", changed))
		return nil
	})
	return c
}

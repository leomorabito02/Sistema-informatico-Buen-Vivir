package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"buenvivir/human-promotion/internal/models"
	"buenvivir/human-promotion/internal/repositories"
)

// MaxFotoBytes es el tamaño máximo de cada foto.
const MaxFotoBytes = 5 << 20

// ErrFotosNoDisponibles indica que el servicio no tiene bucket configurado.
var ErrFotosNoDisponibles = errors.New("las fotos no están disponibles en este momento")

var tiposFoto = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// FotoService administra las fotos de los avances de una ficha.
type FotoService interface {
	// Subir guarda la foto y devuelve su id.
	Subir(ctx context.Context, fichaID, hitoID string, data []byte) (string, error)
	Ver(ctx context.Context, fichaID, hitoID, fotoID string) (*models.Foto, error)
	// VerPropia es la vista del participante: solo fotos de avances visibles de su
	// propia ficha (HU-34). Cualquier otra responde como inexistente.
	VerPropia(ctx context.Context, userID, hitoID, fotoID string) (*models.Foto, error)
	Quitar(ctx context.Context, fichaID, hitoID, fotoID string) error
}

type fotoService struct {
	fotos   repositories.FotoRepository
	hitos   repositories.HitoRepository
	fichas  repositories.FichaRepository
	auth    repositories.AuthDirectory
	storage repositories.FotoStorage
}

// NewFotoService acepta storage en nil: las fotos responden ErrFotosNoDisponibles.
func NewFotoService(fotos repositories.FotoRepository, hitos repositories.HitoRepository, fichas repositories.FichaRepository, auth repositories.AuthDirectory, storage repositories.FotoStorage) FotoService {
	return &fotoService{fotos: fotos, hitos: hitos, fichas: fichas, auth: auth, storage: storage}
}

func fotoPath(hitoID, fotoID string) string {
	return "promocion-humana/hitos/" + hitoID + "/" + fotoID
}

func errLimiteFotos() error {
	return NewValidationError(fmt.Sprintf("cada avance admite hasta %d fotos", models.MaxFotosHito))
}

func (s *fotoService) Subir(ctx context.Context, fichaID, hitoID string, data []byte) (string, error) {
	if s.storage == nil {
		return "", ErrFotosNoDisponibles
	}
	if len(data) == 0 {
		return "", NewValidationError("la foto está vacía")
	}
	if len(data) > MaxFotoBytes {
		return "", NewValidationError("la foto no debe superar los 5 MB")
	}
	// El tipo sale del contenido: el que declara el navegador se puede falsear.
	if !tiposFoto[http.DetectContentType(data)] {
		return "", NewValidationError("la foto tiene que ser JPG, PNG o WEBP")
	}
	hito, err := s.hitoDeFicha(ctx, fichaID, hitoID)
	if err != nil {
		return "", err
	}
	if len(hito.Fotos) >= models.MaxFotosHito {
		return "", errLimiteFotos()
	}

	fotoID := nuevoFotoID()
	path := fotoPath(hitoID, fotoID)
	if err := s.storage.Upload(ctx, path, data); err != nil {
		return "", err
	}
	if err := s.fotos.Add(ctx, hitoID, fotoID); err != nil {
		s.borrarArchivo(ctx, path)
		if errors.Is(err, repositories.ErrLimiteFotos) {
			return "", errLimiteFotos()
		}
		return "", err
	}
	return fotoID, nil
}

func (s *fotoService) Ver(ctx context.Context, fichaID, hitoID, fotoID string) (*models.Foto, error) {
	hito, err := s.hitoDeFicha(ctx, fichaID, hitoID)
	if err != nil {
		return nil, err
	}
	return s.leer(ctx, hito, hitoID, fotoID)
}

func (s *fotoService) VerPropia(ctx context.Context, userID, hitoID, fotoID string) (*models.Foto, error) {
	participante, err := s.auth.GetParticipanteByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	fichaID, _, err := s.fichas.GetByParticipante(ctx, participante.ParticipanteID)
	if err != nil {
		return nil, err
	}
	hito, err := s.hitoDeFicha(ctx, fichaID, hitoID)
	if err != nil {
		return nil, err
	}
	if !hito.VisibleParticipante {
		return nil, repositories.ErrNotFound
	}
	return s.leer(ctx, hito, hitoID, fotoID)
}

func (s *fotoService) Quitar(ctx context.Context, fichaID, hitoID, fotoID string) error {
	if s.storage == nil {
		return ErrFotosNoDisponibles
	}
	hito, err := s.hitoDeFicha(ctx, fichaID, hitoID)
	if err != nil {
		return err
	}
	if !slices.Contains(hito.Fotos, fotoID) {
		return repositories.ErrNotFound
	}
	if err := s.fotos.Remove(ctx, hitoID, fotoID); err != nil {
		return err
	}
	s.borrarArchivo(ctx, fotoPath(hitoID, fotoID))
	return nil
}

func (s *fotoService) hitoDeFicha(ctx context.Context, fichaID, hitoID string) (*models.HitoDocument, error) {
	if !validID(fichaID) || !validID(hitoID) {
		return nil, repositories.ErrNotFound
	}
	if _, err := s.fichas.GetByID(ctx, fichaID); err != nil {
		return nil, err
	}
	hito, err := s.hitos.GetByID(ctx, hitoID)
	if err != nil {
		return nil, err
	}
	if hito.FichaID != fichaID {
		return nil, repositories.ErrNotFound
	}
	return hito, nil
}

func (s *fotoService) leer(ctx context.Context, hito *models.HitoDocument, hitoID, fotoID string) (*models.Foto, error) {
	if !slices.Contains(hito.Fotos, fotoID) {
		return nil, repositories.ErrNotFound
	}
	if s.storage == nil {
		return nil, ErrFotosNoDisponibles
	}
	data, err := s.storage.Download(ctx, fotoPath(hitoID, fotoID))
	if err != nil {
		return nil, err
	}
	return &models.Foto{ContentType: http.DetectContentType(data), Data: data}, nil
}

// borrarArchivo no falla la operación: sin referencia en el avance, el archivo ya no
// es accesible. Sigue aunque el cliente haya cortado la conexión.
func (s *fotoService) borrarArchivo(ctx context.Context, path string) {
	if err := s.storage.Delete(context.WithoutCancel(ctx), path); err != nil {
		slog.Warn("no se pudo borrar el archivo de una foto", slog.String("path", path), slog.String("error", err.Error()))
	}
}

func nuevoFotoID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read nunca devuelve error
	return hex.EncodeToString(b)
}

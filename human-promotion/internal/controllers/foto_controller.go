package controllers

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"buenvivir/human-promotion/internal/middlewares"
	"buenvivir/human-promotion/internal/models"
	"buenvivir/human-promotion/internal/services"
)

// maxFotoUploadBytes es el límite duro del multipart; el fino (5 MB) lo aplica el service.
const maxFotoUploadBytes = 6 << 20

type FotoController struct {
	service services.FotoService
}

func NewFotoController(service services.FotoService) *FotoController {
	return &FotoController{service: service}
}

// Subir - POST /api/v1/human-promotion/fichas/{id}/hitos/{hitoId}/fotos
// (multipart/form-data, campo "file")
func (c *FotoController) Subir(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFotoUploadBytes)
	// #nosec G120 -- request body is bounded by http.MaxBytesReader above
	if err := r.ParseMultipartForm(maxFotoUploadBytes); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "la foto supera los 5 MB o el formulario es inválido")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "falta la foto (campo 'file')")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "no se pudo leer la foto")
		return
	}

	id, err := c.service.Subir(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "hitoId"), data)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// Ver - GET /api/v1/human-promotion/fichas/{id}/hitos/{hitoId}/fotos/{fotoId}
func (c *FotoController) Ver(w http.ResponseWriter, r *http.Request) {
	foto, err := c.service.Ver(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "hitoId"), chi.URLParam(r, "fotoId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeFoto(w, foto)
}

// VerPropia - GET /api/v1/human-promotion/mi-linea-de-tiempo/hitos/{hitoId}/fotos/{fotoId} (HU-34)
func (c *FotoController) VerPropia(w http.ResponseWriter, r *http.Request) {
	foto, err := c.service.VerPropia(r.Context(), middlewares.UserIDFromContext(r.Context()), chi.URLParam(r, "hitoId"), chi.URLParam(r, "fotoId"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeFoto(w, foto)
}

// Quitar - DELETE /api/v1/human-promotion/fichas/{id}/hitos/{hitoId}/fotos/{fotoId}
func (c *FotoController) Quitar(w http.ResponseWriter, r *http.Request) {
	if err := c.service.Quitar(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "hitoId"), chi.URLParam(r, "fotoId")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeFoto(w http.ResponseWriter, foto *models.Foto) {
	w.Header().Set("Content-Type", foto.ContentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(foto.Data)
}

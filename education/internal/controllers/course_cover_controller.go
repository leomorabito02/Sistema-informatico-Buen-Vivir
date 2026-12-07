package controllers

import (
	"io"
	"net/http"

	"buenvivir/education/internal/services"
)

// maxCoverUploadBytes es el límite duro del multipart; el fino (5 MB) lo aplica el service.
const maxCoverUploadBytes = 6 << 20

// WithCovers habilita la subida de portadas.
func (c *CourseController) WithCovers(s services.CourseCoverService) *CourseController {
	c.covers = s
	return c
}

// UploadCover responde POST /api/cursos/portada (multipart/form-data, campo "file").
func (c *CourseController) UploadCover(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCoverUploadBytes)
	// #nosec G120 -- request body is bounded by http.MaxBytesReader above
	if err := r.ParseMultipartForm(maxCoverUploadBytes); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "la imagen supera los 5 MB o el formulario es inválido")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "falta la imagen (campo 'file')")
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "no se pudo leer la imagen")
		return
	}
	id, err := c.covers.UploadCover(r.Context(), header.Filename, data)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

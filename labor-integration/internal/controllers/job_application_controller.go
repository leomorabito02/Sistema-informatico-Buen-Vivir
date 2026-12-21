package controllers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"buenvivir/labor-integration/internal/dto"
	"buenvivir/labor-integration/internal/models"
	"buenvivir/labor-integration/internal/repositories"
	"buenvivir/labor-integration/internal/services"

	"github.com/go-chi/chi/v5"
)

const (
	headerUserRole    = "X-User-Role"
	headerContentType = "Content-Type"
	contentTypeJSON   = "application/json"
)

type JobApplicationController struct {
	service *services.JobApplicationService
}

func NewJobApplicationController(service *services.JobApplicationService) *JobApplicationController {
	return &JobApplicationController{service: service}
}

func (c *JobApplicationController) Apply(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateJobApplicationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	application := models.JobApplication{
		OfferID:       req.OfferID,
		ParticipantID: req.ParticipantID,
	}

	role := r.Header.Get(headerUserRole)
	if role != "role_admin" && role != "role_volunteer" {
		// Seguridad: Sobrescribir el ParticipantID con el ID autenticado desde el Gateway si no es admin/voluntario
		application.ParticipantID = r.Header.Get(headerUserID)
	}

	if err := c.service.ApplyToJob(r.Context(), &application); err != nil {
		if err.Error() == "already applied" {
			http.Error(w, "already applied", http.StatusConflict)
			return
		}
		if errors.Is(err, repositories.ErrOfferNotFound) {
			http.Error(w, "offer not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(application)
}

func (c *JobApplicationController) ListByOffer(w http.ResponseWriter, r *http.Request) {
	offerID := chi.URLParam(r, "id")
	role := r.Header.Get(headerUserRole)
	userID := r.Header.Get(headerUserID)

	applications, err := c.service.ListByOffer(r.Context(), offerID, role, userID)
	if err != nil {
		if err.Error() == "unauthorized: you do not own this offer" {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		writeApplicationError(w, r, "list applications by offer", err)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(applications)
}

func (c *JobApplicationController) ListMine(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get(headerUserID)
	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	applications, err := c.service.ListByParticipant(r.Context(), userID)
	if err != nil {
		writeApplicationError(w, r, "list my applications", err)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(applications)
}

// ListByParticipant handles GET /api/v1/labor-integration/participants/{id}/applications
// for staff roles (role_admin, role_dev, role_volunteer).
func (c *JobApplicationController) ListByParticipant(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(r.Header.Get(headerUserID)) == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	role := r.Header.Get(headerUserRole)
	if role != "role_admin" && role != "role_dev" && role != "role_volunteer" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	targetID := strings.TrimSpace(chi.URLParam(r, "id"))
	if targetID == "" {
		http.Error(w, "participant id is required", http.StatusBadRequest)
		return
	}

	applications, err := c.service.ListByParticipant(r.Context(), targetID)
	if err != nil {
		writeApplicationError(w, r, "list applications by participant", err)
		return
	}
	if applications == nil {
		applications = []*models.JobApplication{}
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(applications)
}

func (c *JobApplicationController) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	appID := chi.URLParam(r, "id")
	role := r.Header.Get(headerUserRole)
	userID := r.Header.Get(headerUserID)

	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var payload dto.UpdateJobApplicationStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if err := c.service.UpdateStatus(r.Context(), appID, role, userID, payload.Status); err != nil {
		if err.Error() == "unauthorized: you do not own the offer for this application" {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		writeApplicationError(w, r, "update application status", err)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"message":"status updated"}`))
}

func (c *JobApplicationController) Delete(w http.ResponseWriter, r *http.Request) {
	appID := chi.URLParam(r, "id")
	role := r.Header.Get(headerUserRole)
	userID := r.Header.Get(headerUserID)

	if err := c.service.DeleteApplication(r.Context(), appID, role, userID); err != nil {
		if err.Error() == "unauthorized: you do not have permission to delete this application" {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		writeApplicationError(w, r, "delete application", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// writeApplicationError responde 404 si la postulación (o su oferta) no
// existe y, ante cualquier otro error, 500 con un mensaje genérico: el
// detalle queda solo en el log para no exponer información interna
// (alerta 90022 de ZAP, "Application Error Disclosure").
func writeApplicationError(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, repositories.ErrApplicationNotFound):
		http.Error(w, "application not found", http.StatusNotFound)
	case errors.Is(err, repositories.ErrOfferNotFound):
		http.Error(w, "offer not found", http.StatusNotFound)
	default:
		slog.ErrorContext(r.Context(), "job application request failed",
			slog.String("operation", op), slog.String("error", err.Error()))
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

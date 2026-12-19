package controllers

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"buenvivir/education/internal/middlewares"
	"buenvivir/education/internal/services"
)

// CVAchievementsController exposes acquired skills and finalized courses for CV views.
type CVAchievementsController struct {
	service      services.CVAchievementsService
	participants participantResolver
}

func NewCVAchievementsController(service services.CVAchievementsService, participants participantResolver) *CVAchievementsController {
	return &CVAchievementsController{service: service, participants: participants}
}

// PublicCV handles GET /api/public/cv/{userId} without authentication and returns zero PII.
func (c *CVAchievementsController) PublicCV(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(chi.URLParam(r, "userId"))
	if userID == "" || len(userID) > 128 {
		writeErrorJSON(w, http.StatusBadRequest, "userId inválido")
		return
	}
	data, err := c.service.GetPublicCVByUserID(r.Context(), userID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// MyCompletedCourses handles GET /api/participante/cursos-finalizados.
func (c *CVAchievementsController) MyCompletedCourses(w http.ResponseWriter, r *http.Request) {
	token, _ := r.Context().Value(middlewares.TokenKey).(string)
	participanteID, err := c.participants.ResolveParticipantID(r.Context(), token)
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := c.service.ListCompletedCoursesByParticipant(r.Context(), participanteID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// ParticipantCompletedCourses handles GET /api/participants/{id}/cursos-finalizados.
func (c *CVAchievementsController) ParticipantCompletedCourses(w http.ResponseWriter, r *http.Request) {
	participanteID := strings.TrimSpace(chi.URLParam(r, "id"))
	if participanteID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "id inválido")
		return
	}
	items, err := c.service.ListCompletedCoursesByParticipant(r.Context(), participanteID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

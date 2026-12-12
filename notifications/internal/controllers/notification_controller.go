package controllers

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"buenvivir/notifications/internal/dto"
	"buenvivir/notifications/internal/middlewares"
	"buenvivir/notifications/internal/services"
)

type NotificationController struct {
	service services.NotificationService
}

const (
	errMissingNotificationID = "falta el identificador de la notificación"
	errInvalidRequestBody    = "el cuerpo de la solicitud no es válido"
	errUnauthorized          = "sesión no autorizada"
	errInternalServer        = "ocurrió un error interno al procesar la solicitud"
	errCategoryRequired      = "la categoría de notificación es obligatoria"
)

func NewNotificationController(service services.NotificationService) *NotificationController {
	return &NotificationController{service: service}
}

// GetNotifications returns the paginated list of notifications for the authenticated user.
func (c *NotificationController) GetNotifications(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	items, err := c.service.GetNotifications(r.Context(), userID, limit, offset)
	if err != nil {
		slog.Error("failed to list notifications", slog.String("error", err.Error()))
		c.respondError(w, http.StatusInternalServerError, errInternalServer)
		return
	}

	c.respondJSON(w, http.StatusOK, items)
}

// GetNotificationDetail returns the complete details of a specific notification for the user.
func (c *NotificationController) GetNotificationDetail(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	recipientID := extractPathID(r)
	if recipientID == "" {
		c.respondError(w, http.StatusBadRequest, errMissingNotificationID)
		return
	}

	detail, err := c.service.GetNotificationDetail(r.Context(), recipientID, userID)
	if err != nil {
		c.respondError(w, http.StatusNotFound, "notificación no encontrada")
		return
	}

	c.respondJSON(w, http.StatusOK, detail)
}

// MarkAsRead marks an individual notification as read.
func (c *NotificationController) MarkAsRead(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	recipientID := extractPathID(r)
	if recipientID == "" {
		c.respondError(w, http.StatusBadRequest, errMissingNotificationID)
		return
	}

	if err := c.service.MarkAsRead(r.Context(), recipientID, userID); err != nil {
		c.respondError(w, http.StatusNotFound, "notificación no encontrada o no se pudo actualizar")
		return
	}

	c.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// MarkAllAsRead marks all notifications for the user as read.
func (c *NotificationController) MarkAllAsRead(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	if err := c.service.MarkAllAsRead(r.Context(), userID); err != nil {
		slog.Error("failed to mark all notifications as read", slog.String("error", err.Error()))
		c.respondError(w, http.StatusInternalServerError, errInternalServer)
		return
	}

	c.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// DeleteNotification permanently hard-deletes a notification recipient record.
func (c *NotificationController) DeleteNotification(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	recipientID := extractPathID(r)
	if recipientID == "" {
		c.respondError(w, http.StatusBadRequest, errMissingNotificationID)
		return
	}

	if err := c.service.DeleteNotification(r.Context(), recipientID, userID); err != nil {
		c.respondError(w, http.StatusNotFound, "notificación no encontrada o no se pudo eliminar")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GetUnreadCount returns the count of unread notifications for the user.
func (c *NotificationController) GetUnreadCount(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	count, err := c.service.GetUnreadCount(r.Context(), userID)
	if err != nil {
		slog.Error("failed to get unread notification count", slog.String("error", err.Error()))
		c.respondError(w, http.StatusInternalServerError, errInternalServer)
		return
	}

	c.respondJSON(w, http.StatusOK, dto.UnreadCountResponseDTO{UnreadCount: count})
}

// HealthCheck returns service health status.
func (c *NotificationController) HealthCheck(w http.ResponseWriter, _ *http.Request) {
	c.respondJSON(w, http.StatusOK, map[string]string{
		"status":  "UP",
		"service": "notifications-service",
	})
}

// GetPreferences returns all notification category preferences for the user.
func (c *NotificationController) GetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	prefs, err := c.service.GetPreferences(r.Context(), userID)
	if err != nil {
		slog.Error("failed to get notification preferences", slog.String("error", err.Error()))
		c.respondError(w, http.StatusInternalServerError, errInternalServer)
		return
	}

	c.respondJSON(w, http.StatusOK, prefs)
}

// GetPreferenceByCategory returns preferences for a single category.
func (c *NotificationController) GetPreferenceByCategory(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	category := extractPathCategory(r)
	if category == "" {
		c.respondError(w, http.StatusBadRequest, errCategoryRequired)
		return
	}

	pref, err := c.service.GetPreferenceByCategory(r.Context(), userID, category)
	if err != nil {
		c.respondError(w, http.StatusBadRequest, "la categoría de notificación indicada no es válida")
		return
	}

	c.respondJSON(w, http.StatusOK, pref)
}

// SavePreferences creates or updates category notification preferences (supports single or array).
func (c *NotificationController) SavePreferences(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		c.respondError(w, http.StatusBadRequest, "no se pudo leer el cuerpo de la solicitud")
		return
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		c.handleSavePreferencesBatch(w, r, userID, trimmed)
		return
	}

	var req dto.UpdatePreferenceRequestDTO
	if err := json.Unmarshal(trimmed, &req); err != nil {
		c.respondError(w, http.StatusBadRequest, errInvalidRequestBody)
		return
	}

	res, err := c.service.SavePreference(r.Context(), userID, req)
	if err != nil {
		c.respondError(w, http.StatusBadRequest, "no se pudo guardar la preferencia de notificación")
		return
	}

	c.respondJSON(w, http.StatusOK, res)
}

func (c *NotificationController) handleSavePreferencesBatch(w http.ResponseWriter, r *http.Request, userID string, raw []byte) {
	var reqs []dto.UpdatePreferenceRequestDTO
	if err := json.Unmarshal(raw, &reqs); err != nil {
		c.respondError(w, http.StatusBadRequest, "la lista de preferencias no es válida")
		return
	}
	results := make([]dto.NotificationPreferenceDTO, 0, len(reqs))
	for _, req := range reqs {
		res, err := c.service.SavePreference(r.Context(), userID, req)
		if err != nil {
			c.respondError(w, http.StatusBadRequest, "no se pudieron guardar las preferencias de notificación")
			return
		}
		results = append(results, *res)
	}
	c.respondJSON(w, http.StatusOK, results)
}

// PatchPreference partially updates channel settings for a category.
func (c *NotificationController) PatchPreference(w http.ResponseWriter, r *http.Request) {
	userID, err := middlewares.GetUserID(r.Context())
	if err != nil {
		c.respondError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}

	var req dto.PatchPreferenceRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		c.respondError(w, http.StatusBadRequest, errInvalidRequestBody)
		return
	}

	category := extractPathCategory(r)
	if category == "" {
		category = req.Category
	}
	if category == "" {
		c.respondError(w, http.StatusBadRequest, errCategoryRequired)
		return
	}

	res, err := c.service.PatchPreference(r.Context(), userID, category, req)
	if err != nil {
		c.respondError(w, http.StatusBadRequest, "no se pudo actualizar la preferencia de notificación")
		return
	}

	c.respondJSON(w, http.StatusOK, res)
}

// InitDefaultPreferences initializes or resets default preferences in DB for a user.
func (c *NotificationController) InitDefaultPreferences(w http.ResponseWriter, r *http.Request) {
	userID, _ := middlewares.GetUserID(r.Context())
	shouldReset := r.URL.Query().Get("reset") == "true"

	if r.Body != nil {
		var body struct {
			UserID string `json:"user_id"`
			Reset  bool   `json:"reset"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			// Solo un servicio interno (auth, con token role_dev) puede inicializar las
			// preferencias de otro usuario.
			if body.UserID != "" && body.UserID != userID {
				if middlewares.GetUserRole(r.Context()) != "role_dev" {
					c.respondError(w, http.StatusForbidden, "no podés modificar las preferencias de otro usuario")
					return
				}
				userID = body.UserID
			}
			if body.Reset {
				shouldReset = true
			}
		}
	}

	if strings.TrimSpace(userID) == "" {
		c.respondError(w, http.StatusBadRequest, "el identificador de usuario es obligatorio")
		return
	}

	var err error
	if shouldReset {
		err = c.service.ResetPreferences(r.Context(), userID)
	} else {
		err = c.service.InitDefaultPreferences(r.Context(), userID)
	}
	if err != nil {
		slog.Error("failed to initialize preferences", slog.String("error", err.Error()))
		c.respondError(w, http.StatusInternalServerError, errInternalServer)
		return
	}

	prefs, err := c.service.GetPreferences(r.Context(), userID)
	if err != nil {
		slog.Error("failed to load initialized preferences", slog.String("error", err.Error()))
		c.respondError(w, http.StatusInternalServerError, errInternalServer)
		return
	}

	c.respondJSON(w, http.StatusCreated, prefs)
}

func extractPathID(r *http.Request) string {
	id := r.PathValue("id")
	if id != "" {
		return id
	}
	// Fallback path trimming if standard mux pattern is used with trailing path
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) >= 4 { // e.g., api/v1/notifications/{id}
		return parts[3]
	}
	return ""
}

func extractPathCategory(r *http.Request) string {
	cat := r.PathValue("category")
	if cat != "" {
		return cat
	}
	if q := r.URL.Query().Get("category"); q != "" {
		return q
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) >= 5 && parts[3] == "preferences" {
		return parts[4]
	}
	return ""
}

func (c *NotificationController) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (c *NotificationController) respondError(w http.ResponseWriter, status int, message string) {
	c.respondJSON(w, status, map[string]string{"error": message})
}

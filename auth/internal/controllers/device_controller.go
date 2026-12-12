package controllers

import (
	"encoding/json"
	"net/http"
	"strings"

	"auth/internal/middlewares"
	"auth/internal/repositories"
)

type DeviceController struct {
	repo repositories.DeviceRepository
}

func NewDeviceController(repo repositories.DeviceRepository) *DeviceController {
	return &DeviceController{repo: repo}
}

func (c *DeviceController) RegisterDevice(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		respondDeviceError(w, http.StatusUnauthorized, "sesión no autorizada")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB limit
	var req struct {
		Token     string `json:"token"`
		UserAgent string `json:"userAgent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		respondDeviceError(w, http.StatusBadRequest, "token de dispositivo requerido")
		return
	}

	if err := c.repo.RegisterDevice(r.Context(), userID, strings.TrimSpace(req.Token), req.UserAgent); err != nil {
		respondDeviceError(w, http.StatusInternalServerError, "no se pudo registrar el dispositivo")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "dispositivo registrado"})
}

// UnregisterDevice removes a browser FCM token for the authenticated user (e.g., on logout).
func (c *DeviceController) UnregisterDevice(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		respondDeviceError(w, http.StatusUnauthorized, "sesión no autorizada")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB limit
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		respondDeviceError(w, http.StatusBadRequest, "token de dispositivo requerido")
		return
	}

	if err := c.repo.DeleteDeviceTokens(r.Context(), userID, []string{strings.TrimSpace(req.Token)}); err != nil {
		respondDeviceError(w, http.StatusInternalServerError, "no se pudo desvincular el dispositivo")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func respondDeviceError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/middleware"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		json.NewEncoder(w).Encode(data)
	}
}

func respondError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"timestamp": time.Now().Format("2006-01-02T15:04:05.999999999"),
		"status":    status,
		"error":     message,
	})
}

func respondMessage(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{"message": message})
}

func getUsername(r *http.Request) string {
	return middleware.GetUsername(r.Context())
}

func handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	path := r.URL.Path
	method := r.Method
	user := getUsername(r)

	switch {
	case errors.Is(err, service.ErrNotFound):
		respondError(w, http.StatusNotFound, "User not found")
	case errors.Is(err, service.ErrBadCredentials):
		slog.Warn("bad credentials", "method", method, "path", path, "user", user)
		respondError(w, http.StatusUnauthorized, "Invalid email or password")
	case errors.Is(err, service.ErrEmailNotVerified):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "Email not verified",
			"code":  "EMAIL_NOT_VERIFIED",
		})
	case errors.Is(err, service.ErrInsufficientFunds):
		respondError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrInsufficientShares):
		respondError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrDuplicate):
		respondError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrInvalidArgument):
		respondError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrMarketClosed):
		respondError(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrForbidden):
		slog.Warn("forbidden", "method", method, "path", path, "user", user, "error", err.Error())
		respondError(w, http.StatusForbidden, err.Error())
	default:
		slog.Error("unexpected error", "method", method, "path", path, "user", user, "error", err.Error())
		respondError(w, http.StatusInternalServerError, "An unexpected error occurred")
	}
}

func decodeJSON(r *http.Request, v interface{}) error {
	return json.NewDecoder(r.Body).Decode(v)
}

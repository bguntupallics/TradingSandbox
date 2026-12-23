package handler

import (
	"errors"
	"net/http"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type AuthHandler struct {
	authSvc   *service.AuthService
	userSvc   *service.UserService
	cookieMgr *auth.CookieManager
	frontendURL string
}

func NewAuthHandler(authSvc *service.AuthService, userSvc *service.UserService, cookieMgr *auth.CookieManager, frontendURL string) *AuthHandler {
	return &AuthHandler{authSvc: authSvc, userSvc: userSvc, cookieMgr: cookieMgr, frontendURL: frontendURL}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validation
	var validationErrors []string
	if req.Email == "" {
		validationErrors = append(validationErrors, "email: must not be blank")
	}
	if req.Password == "" || len(req.Password) < 8 {
		validationErrors = append(validationErrors, "password: must be at least 8 characters")
	}
	if req.FirstName == "" {
		validationErrors = append(validationErrors, "firstName: must not be blank")
	}
	if req.LastName == "" {
		validationErrors = append(validationErrors, "lastName: must not be blank")
	}
	if len(validationErrors) > 0 {
		respondJSON(w, http.StatusBadRequest, map[string]interface{}{
			"errors": validationErrors,
		})
		return
	}

	codes, err := h.userSvc.RegisterNewUser(r.Context(), req)
	if err != nil {
		if errors.Is(err, service.ErrDuplicate) || errors.Is(err, service.ErrInvalidArgument) {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			respondError(w, http.StatusInternalServerError, "Registration failed")
		}
		return
	}

	respondJSON(w, http.StatusOK, dto.RecoveryCodesDTO{Codes: codes})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	token, err := h.authSvc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}

	h.cookieMgr.SetJWTCookie(w, token)
	respondMessage(w, http.StatusOK, "Login successful")
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.cookieMgr.ClearJWTCookie(w)
	respondMessage(w, http.StatusOK, "Logged out")
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	username := getUsername(r)
	if username == "" {
		respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, err := h.userSvc.GetUserDTOByUsername(r.Context(), username)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user)
}

// RecoverAccount sets a new password using a recovery code.
func (h *AuthHandler) RecoverAccount(w http.ResponseWriter, r *http.Request) {
	var req dto.RecoverAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.userSvc.RecoverAccount(r.Context(), req.Email, req.Code, req.NewPassword); err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondMessage(w, http.StatusOK, "Password changed. You can now log in.")
}

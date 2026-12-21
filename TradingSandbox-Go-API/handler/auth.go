package handler

import (
	"errors"
	"net/http"
	"net/url"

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

	if err := h.userSvc.RegisterNewUser(r.Context(), req); err != nil {
		if errors.Is(err, service.ErrDuplicate) || errors.Is(err, service.ErrInvalidArgument) {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			respondError(w, http.StatusInternalServerError, "Registration failed")
		}
		return
	}

	respondMessage(w, http.StatusOK, "Registration successful. Please check your email to verify your account.")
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

func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Redirect(w, r, h.frontendURL+"/login?error="+url.QueryEscape("Missing verification token"), http.StatusFound)
		return
	}

	if err := h.userSvc.VerifyEmail(r.Context(), token); err != nil {
		http.Redirect(w, r, h.frontendURL+"/login?error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}

	http.Redirect(w, r, h.frontendURL+"/login?verified=true", http.StatusFound)
}

func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Email == "" {
		respondError(w, http.StatusBadRequest, "Email is required")
		return
	}

	if err := h.userSvc.ResendVerification(r.Context(), req.Email); err != nil {
		if errors.Is(err, service.ErrNotFound) || errors.Is(err, service.ErrInvalidArgument) {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			respondError(w, http.StatusInternalServerError, "Failed to resend verification")
		}
		return
	}

	respondMessage(w, http.StatusOK, "Verification email sent")
}

func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Email == "" {
		respondError(w, http.StatusBadRequest, "Email is required")
		return
	}

	_ = h.userSvc.RequestPasswordReset(r.Context(), req.Email)
	respondMessage(w, http.StatusOK, "If an account with that email exists, a reset token has been created. Check your notifications after logging in, or contact support.")
}

func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req dto.ResetPasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Token == "" || req.NewPassword == "" {
		respondError(w, http.StatusBadRequest, "Token and new password are required")
		return
	}
	if len(req.NewPassword) < 8 {
		respondError(w, http.StatusBadRequest, "Password must be at least 8 characters")
		return
	}

	if err := h.userSvc.ResetPassword(r.Context(), req.Token, req.NewPassword); err != nil {
		if errors.Is(err, service.ErrInvalidArgument) {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			respondError(w, http.StatusInternalServerError, "Password reset failed")
		}
		return
	}

	respondMessage(w, http.StatusOK, "Password reset successful. You can now log in.")
}

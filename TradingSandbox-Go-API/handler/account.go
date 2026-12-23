package handler

import (
	"errors"
	"net/http"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type AccountHandler struct {
	userSvc   *service.UserService
	authSvc   *service.AuthService
	cookieMgr *auth.CookieManager
}

func NewAccountHandler(userSvc *service.UserService, authSvc *service.AuthService, cookieMgr *auth.CookieManager) *AccountHandler {
	return &AccountHandler{userSvc: userSvc, authSvc: authSvc, cookieMgr: cookieMgr}
}

func (h *AccountHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	user, err := h.userSvc.GetUserDTOByUsername(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user)
}

func (h *AccountHandler) GetBalance(w http.ResponseWriter, r *http.Request) {
	user, err := h.userSvc.GetUserDTOByUsername(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user.CashBalance)
}

func (h *AccountHandler) GetTheme(w http.ResponseWriter, r *http.Request) {
	user, err := h.userSvc.GetUserDTOByUsername(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user.ThemePreference)
}

func (h *AccountHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdateProfileRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	user, err := h.userSvc.UpdateProfile(r.Context(), getUsername(r), req)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user)
}

func (h *AccountHandler) CreditBalance(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangeBalanceRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	user, err := h.userSvc.CreditBalance(r.Context(), getUsername(r), req.Amount)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user)
}

func (h *AccountHandler) DebitBalance(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangeBalanceRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	user, err := h.userSvc.DebitBalance(r.Context(), getUsername(r), req.Amount)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user)
}

func (h *AccountHandler) ChangeTheme(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Theme string `json:"theme"`
	}
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	user, err := h.userSvc.SetTheme(r.Context(), getUsername(r), req.Theme)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, user)
}

func (h *AccountHandler) CompleteProfile(w http.ResponseWriter, r *http.Request) {
	var req dto.CompleteProfileRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	user, err := h.userSvc.CompleteProfile(r.Context(), getUsername(r), req.Username)
	if err != nil {
		if errors.Is(err, service.ErrInvalidArgument) || errors.Is(err, service.ErrDuplicate) {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		} else {
			handleServiceError(w, r, err)
		}
		return
	}

	// Sessions identify the user by username, so a new one needs a new session
	token, err := h.authSvc.GenerateTokenForUsername(r.Context(), user.Username)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	h.cookieMgr.SetJWTCookie(w, token)
	respondJSON(w, http.StatusOK, user)
}

func (h *AccountHandler) ResetAccount(w http.ResponseWriter, r *http.Request) {
	if err := h.userSvc.ResetAccount(r.Context(), getUsername(r)); err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondMessage(w, http.StatusOK, "Account reset successfully. Your balance is now $100,000.00")
}

// ChangePassword changes the password and signs out every other session.
func (h *AccountHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangePasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	username := getUsername(r)
	if err := h.userSvc.ChangePassword(r.Context(), username, req.CurrentPassword, req.NewPassword); err != nil {
		handleServiceError(w, r, err)
		return
	}

	// That ended this session too, so start a new one
	token, err := h.authSvc.GenerateTokenForUsername(r.Context(), username)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	h.cookieMgr.SetJWTCookie(w, token)
	respondMessage(w, http.StatusOK, "Password changed")
}

func (h *AccountHandler) CountRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	count, err := h.userSvc.CountRecoveryCodes(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, map[string]int{"remaining": count})
}

func (h *AccountHandler) RegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var req dto.RegenerateCodesRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	codes, err := h.userSvc.RegenerateRecoveryCodes(r.Context(), getUsername(r), req.CurrentPassword)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, dto.RecoveryCodesDTO{Codes: codes})
}

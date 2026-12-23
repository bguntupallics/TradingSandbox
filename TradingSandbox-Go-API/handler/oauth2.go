package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
	"github.com/shopspring/decimal"
)

type OAuth2Handler struct {
	google      *auth.GoogleOAuth2
	authSvc     *service.AuthService
	userRepo    *repo.UserRepo
	roleRepo    *repo.RoleRepo
	notifRepo   *repo.NotificationRepo
	cookieMgr   *auth.CookieManager
	frontendURL string
}

func NewOAuth2Handler(
	google *auth.GoogleOAuth2,
	authSvc *service.AuthService,
	userRepo *repo.UserRepo,
	roleRepo *repo.RoleRepo,
	notifRepo *repo.NotificationRepo,
	cookieMgr *auth.CookieManager,
	frontendURL string,
) *OAuth2Handler {
	return &OAuth2Handler{
		google:      google,
		authSvc:     authSvc,
		userRepo:    userRepo,
		roleRepo:    roleRepo,
		notifRepo:   notifRepo,
		cookieMgr:   cookieMgr,
		frontendURL: frontendURL,
	}
}

func (h *OAuth2Handler) Authorize(w http.ResponseWriter, r *http.Request) {
	if h.google == nil {
		respondError(w, http.StatusServiceUnavailable, "Google OAuth2 not configured")
		return
	}

	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = "login"
	}

	state, err := auth.GenerateState()
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to generate state")
		return
	}

	// Set state cookie (3-min expiry)
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth2_state",
		Value:    state,
		Path:     "/",
		MaxAge:   180,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	// Set mode cookie (3-min expiry)
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth2_mode",
		Value:    mode,
		Path:     "/",
		MaxAge:   180,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	authURL := h.google.Config.AuthCodeURL(state)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *OAuth2Handler) Callback(w http.ResponseWriter, r *http.Request) {
	if h.google == nil {
		respondError(w, http.StatusServiceUnavailable, "Google OAuth2 not configured")
		return
	}

	// Verify state
	stateCookie, err := r.Cookie("oauth2_state")
	if err != nil || stateCookie.Value != r.URL.Query().Get("state") {
		h.redirectError(w, r, "/login", "Invalid OAuth2 state")
		return
	}

	// Get mode
	mode := "login"
	if modeCookie, err := r.Cookie("oauth2_mode"); err == nil {
		mode = modeCookie.Value
	}

	// Clean up cookies
	clearCookie(w, "oauth2_state")
	clearCookie(w, "oauth2_mode")

	// Check for error from Google
	if errMsg := r.URL.Query().Get("error"); errMsg != "" {
		page := "/login"
		if mode == "register" {
			page = "/register"
		}
		h.redirectError(w, r, page, errMsg)
		return
	}

	// Exchange code for token
	code := r.URL.Query().Get("code")
	oauthToken, err := h.google.ExchangeCode(r.Context(), code)
	if err != nil {
		slog.Error("OAuth2 token exchange failed", "err", err)
		h.redirectError(w, r, "/login", "Authentication failed")
		return
	}

	// Verify ID token and get claims
	claims, err := h.google.VerifyIDToken(r.Context(), oauthToken)
	if err != nil {
		slog.Error("OAuth2 ID token verification failed", "err", err)
		h.redirectError(w, r, "/login", "Authentication failed")
		return
	}

	isLoginMode := mode == "login"

	// Process OAuth2 user
	user, err := h.processOAuth2User(r, claims, isLoginMode)
	if err != nil {
		h.redirectError(w, r, "/login", err.Error())
		return
	}

	if user == nil {
		// Login mode, no account found
		h.redirectError(w, r, "/register", "No account found with this Google email. Please sign up first.")
		return
	}

	// Generate JWT
	token, err := h.authSvc.GenerateTokenForUser(r.Context(), user)
	if err != nil {
		slog.Error("Failed to generate JWT for OAuth2 user", "err", err)
		h.redirectError(w, r, "/login", "Authentication failed")
		return
	}

	h.cookieMgr.SetJWTCookie(w, token)

	redirectPath := "/dashboard"
	if !user.ProfileComplete {
		redirectPath = "/complete-profile"
	}
	http.Redirect(w, r, h.frontendURL+redirectPath, http.StatusFound)
}

func (h *OAuth2Handler) processOAuth2User(r *http.Request, claims *auth.GoogleClaims, loginOnly bool) (*model.User, error) {
	ctx := r.Context()

	// 1. Find by Google ID
	user, err := h.userRepo.FindByGoogleID(ctx, claims.Sub)
	if err == nil && user != nil {
		return user, nil
	}

	// Everything below trusts that the person owns this address
	if !claims.EmailVerified {
		return nil, errors.New("Please verify your email with Google first")
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))

	// 2. Find by email - link Google ID
	user, err = h.userRepo.FindByEmail(ctx, email)
	if err != nil {
		slog.Error("OAuth2 user lookup failed", "err", err)
		return nil, errors.New("Authentication failed")
	}
	if user != nil {
		if err := h.userRepo.LinkGoogle(ctx, user.ID, claims.Sub); err != nil {
			slog.Error("failed to link Google account", "userID", user.ID, "err", err)
			return nil, errors.New("Authentication failed")
		}
		return h.userRepo.FindByID(ctx, user.ID)
	}

	// 3. No existing account
	if loginOnly {
		return nil, nil
	}

	// 4. Register mode - create new user
	role, err := h.roleRepo.FindByName(ctx, model.RoleUser)
	if err != nil || role == nil {
		return nil, err
	}

	base := email[:strings.Index(email, "@")]
	username := ensureUniqueUsernameOAuth(ctx, h.userRepo, base)
	googleID := claims.Sub
	firstName := claims.GivenName
	lastName := claims.FamilyName

	newUser := &model.User{
		Username:        username,
		Email:           email,
		FirstName:       firstName,
		LastName:        lastName,
		GoogleID:        &googleID,
		AuthProvider:    "GOOGLE",
		EmailVerified:   true,
		ProfileComplete: false,
		ThemePreference: "SYSTEM",
		CashBalance:     decimal.NewFromFloat(100000.00),
		RoleID:          role.ID,
	}

	if err := h.userRepo.Create(ctx, newUser); err != nil {
		return nil, err
	}

	// Welcome notification
	notif := &model.Notification{
		UserID:    newUser.ID,
		Type:      model.NotifWelcome,
		Title:     "Welcome to TradingSandbox!",
		Message:   "You've been given $100,000 in virtual cash to start trading. Search for stocks and start building your portfolio!",
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = h.notifRepo.Create(ctx, notif)

	return newUser, nil
}

func (h *OAuth2Handler) redirectError(w http.ResponseWriter, r *http.Request, page, msg string) {
	http.Redirect(w, r, h.frontendURL+page+"?error="+url.QueryEscape(msg), http.StatusFound)
}

func clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})
}

func ensureUniqueUsernameOAuth(ctx context.Context, userRepo *repo.UserRepo, base string) string {
	candidate := base
	suffix := 1
	for {
		existing, _ := userRepo.FindByUsername(ctx, candidate)
		if existing == nil {
			return candidate
		}
		candidate = fmt.Sprintf("%s%d", base, suffix)
		suffix++
	}
}

package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
)

type contextKey string

const (
	UsernameKey contextKey = "username"
	RolesKey    contextKey = "roles"
)

// SessionChecker reports whether a session issued to a user at a time is still good.
type SessionChecker func(ctx context.Context, username string, issuedAt time.Time) (bool, error)

func JWTAuth(jwtMgr *auth.JWTManager, sessionActive SessionChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := resolveToken(r)
			if token == "" {
				slog.Warn("missing auth token", "method", r.Method, "path", r.URL.Path)
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			claims, err := jwtMgr.ValidateToken(token)
			if err != nil {
				slog.Warn("invalid auth token", "method", r.Method, "path", r.URL.Path, "error", err.Error())
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			active, err := sessionActive(r.Context(), claims.Username, claims.IssuedTime())
			if err != nil {
				slog.Error("session check failed", "method", r.Method, "path", r.URL.Path, "error", err.Error())
				http.Error(w, `{"error":"Service temporarily unavailable"}`, http.StatusServiceUnavailable)
				return
			}
			if !active {
				slog.Warn("session no longer valid", "method", r.Method, "path", r.URL.Path, "user", claims.Username)
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), UsernameKey, claims.Username)
			ctx = context.WithValue(ctx, RolesKey, claims.Roles)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func resolveToken(r *http.Request) string {
	// 1. Try cookie first
	if cookie, err := r.Cookie(auth.JWTCookieName); err == nil {
		return cookie.Value
	}
	// 2. Fallback: Authorization header
	header := r.Header.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return header[7:]
	}
	return ""
}

func GetUsername(ctx context.Context) string {
	if v, ok := ctx.Value(UsernameKey).(string); ok {
		return v
	}
	return ""
}

func GetRoles(ctx context.Context) []string {
	if v, ok := ctx.Value(RolesKey).([]string); ok {
		return v
	}
	return nil
}

func HasRole(ctx context.Context, role string) bool {
	for _, r := range GetRoles(ctx) {
		if r == role {
			return true
		}
	}
	return false
}

func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !HasRole(r.Context(), role) {
				slog.Warn("forbidden: missing role", "method", r.Method, "path", r.URL.Path, "user", GetUsername(r.Context()), "required_role", role)
				http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// UserRateLimiter limits requests per authenticated user (by username from JWT context).
type UserRateLimiter struct {
	maxRequests int
	windowMs    int64
	users       sync.Map
}

func NewUserRateLimiter(maxRequests int, windowMs int64) *UserRateLimiter {
	rl := &UserRateLimiter{
		maxRequests: maxRequests,
		windowMs:    windowMs,
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now().UnixMilli()
			rl.users.Range(func(key, value interface{}) bool {
				entry := value.(*rateLimitEntry)
				if now-entry.windowStart > rl.windowMs {
					rl.users.Delete(key)
				}
				return true
			})
		}
	}()
	return rl
}

func (rl *UserRateLimiter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username := GetUsername(r.Context())
		if username == "" {
			// No user in context — let the request through (JWTAuth will reject if needed)
			next.ServeHTTP(w, r)
			return
		}

		now := time.Now().UnixMilli()

		val, loaded := rl.users.Load(username)
		var entry *rateLimitEntry

		if !loaded || now-val.(*rateLimitEntry).windowStart > rl.windowMs {
			entry = &rateLimitEntry{windowStart: now}
			entry.count.Store(1)
			rl.users.Store(username, entry)
		} else {
			entry = val.(*rateLimitEntry)
			entry.count.Add(1)
		}

		if int(entry.count.Load()) > rl.maxRequests {
			slog.Warn("user rate limit exceeded", "user", username, "method", r.Method, "path", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "Too many requests. Try again later.",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// Allow returns the remaining request count for a user (for testing/debugging).
func (rl *UserRateLimiter) Allow(username string) int {
	val, ok := rl.users.Load(username)
	if !ok {
		return rl.maxRequests
	}
	entry := val.(*rateLimitEntry)
	now := time.Now().UnixMilli()
	if now-entry.windowStart > rl.windowMs {
		return rl.maxRequests
	}
	remaining := rl.maxRequests - int(entry.count.Load())
	if remaining < 0 {
		return 0
	}
	return remaining
}


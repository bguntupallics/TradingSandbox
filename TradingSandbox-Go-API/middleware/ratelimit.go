package middleware

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type rateLimitEntry struct {
	windowStart int64
	count       atomic.Int32
}

type RateLimiter struct {
	maxRequests int
	windowMs    int64
	trustProxy  bool
	clients     sync.Map
}

func NewRateLimiter(maxRequests int, windowMs int64, trustProxy bool) *RateLimiter {
	rl := &RateLimiter{
		maxRequests: maxRequests,
		windowMs:    windowMs,
		trustProxy:  trustProxy,
	}
	// Cleanup goroutine
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now().UnixMilli()
			rl.clients.Range(func(key, value interface{}) bool {
				entry := value.(*rateLimitEntry)
				if now-entry.windowStart > rl.windowMs {
					rl.clients.Delete(key)
				}
				return true
			})
		}
	}()
	return rl
}

func (rl *RateLimiter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientIP := rl.getClientIP(r)
		now := time.Now().UnixMilli()

		val, loaded := rl.clients.Load(clientIP)
		var entry *rateLimitEntry

		if !loaded || now-val.(*rateLimitEntry).windowStart > rl.windowMs {
			entry = &rateLimitEntry{windowStart: now}
			entry.count.Store(1)
			rl.clients.Store(clientIP, entry)
		} else {
			entry = val.(*rateLimitEntry)
			entry.count.Add(1)
		}

		if int(entry.count.Load()) > rl.maxRequests {
			slog.Warn("rate limit exceeded", "ip", clientIP, "method", r.Method, "path", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "Too many requests. Try again later.",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) getClientIP(r *http.Request) string {
	if rl.trustProxy {
		// Our proxy appends the address it saw to whatever the caller sent, so only
		// the last entry can be trusted. Earlier ones can be faked to dodge the limit.
		xff := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if ip := strings.TrimSpace(xff[len(xff)-1]); ip != "" {
			return ip
		}
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

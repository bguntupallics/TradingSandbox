package middleware

import (
	"net/http/httptest"
	"testing"
)

func TestGetClientIP(t *testing.T) {
	tests := []struct {
		name       string
		trustProxy bool
		forwarded  []string
		want       string
	}{
		{"address added by proxy", true, []string{"1.2.3.4"}, "1.2.3.4"},
		{"faked address before it", true, []string{"9.9.9.9, 1.2.3.4"}, "1.2.3.4"},
		{"faked separate header", true, []string{"9.9.9.9", "1.2.3.4"}, "1.2.3.4"},
		{"no header", true, nil, "192.0.2.1"},
		{"no proxy", false, []string{"9.9.9.9"}, "192.0.2.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil) // RemoteAddr is 192.0.2.1:1234
			for _, v := range tt.forwarded {
				r.Header.Add("X-Forwarded-For", v)
			}
			rl := &RateLimiter{trustProxy: tt.trustProxy}
			if got := rl.getClientIP(r); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAttemptLimiter(t *testing.T) {
	now := time.Now()
	l := NewAttemptLimiter()
	l.now = func() time.Time { return now }

	for i := range maxFailedAttempts {
		if err := l.Begin("a@x.com"); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if err := l.Begin("a@x.com"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("got %v, want ErrTooManyAttempts", err)
	}
	if err := l.Begin("b@x.com"); err != nil {
		t.Errorf("another account was limited: %v", err)
	}

	now = now.Add(failedAttemptWindow + time.Second)
	if err := l.Begin("a@x.com"); err != nil {
		t.Errorf("still limited after the window: %v", err)
	}
	if len(l.attempts) != 1 {
		t.Errorf("expired entries weren't removed: %d left", len(l.attempts))
	}
}

func TestRecoveryCodesHashTheSameHoweverTyped(t *testing.T) {
	codes, hashes := newRecoveryCodes()
	if len(codes) != recoveryCodeCount || len(codes[0]) != 19 {
		t.Fatalf("got %d codes like %q", len(codes), codes[0])
	}
	typed := " " + strings.ToLower(strings.ReplaceAll(codes[0], "-", " "))
	if hashRecoveryCode(typed) != hashes[0] {
		t.Error("lower case with spaces should match")
	}
	if codes[0] == codes[1] {
		t.Error("codes should differ")
	}
}

func TestPasswordChecker(t *testing.T) {
	// SHA-1 of "password" is 5BAA6 1E4C9B93F3F0682250B6CF8331B7EE68FD8
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		if len(r.URL.Path) != len("/range/")+5 {
			t.Errorf("sent more than a hash prefix: %s", r.URL.Path)
		}
		fmt.Fprint(w, "0018A45C4D1DEF81644B54AB7F969B88D65:0\r\n1E4C9B93F3F0682250B6CF8331B7EE68FD8:9999\r\n")
	}))
	defer server.Close()
	c := NewPasswordChecker(server.URL)

	for password, ok := range map[string]bool{
		"password":              false, // breached
		"short":                 false,
		strings.Repeat("a", 73): false,
		"unlisted-passphrase":   true,
	} {
		if err := c.Check(context.Background(), password); (err == nil) != ok {
			t.Errorf("%q: err = %v", password, err)
		}
	}

	status = http.StatusServiceUnavailable
	if err := c.Check(context.Background(), "password"); err != nil {
		t.Errorf("an outage should not block passwords: %v", err)
	}
}

package service

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
)

const (
	recoveryCodeCount = 10
	maxPasswordBytes  = 72 // bcrypt's limit

	maxFailedAttempts   = 10
	failedAttemptWindow = 15 * time.Minute
)

// --- Attempt limiting ---

// AttemptLimiter limits wrong passwords and recovery codes per account, however
// many addresses they come from. It counts emails with no account too, so being
// limited doesn't reveal whether one exists.
type AttemptLimiter struct {
	mu       sync.Mutex
	attempts map[string]*attemptCount
	now      func() time.Time
}

type attemptCount struct {
	count   int
	resetAt time.Time
}

func NewAttemptLimiter() *AttemptLimiter {
	return &AttemptLimiter{attempts: map[string]*attemptCount{}, now: time.Now}
}

// Begin counts an attempt, returning ErrTooManyAttempts if none are left. It is
// called before checking the secret so parallel guesses can't slip through.
func (l *AttemptLimiter) Begin(email string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	a := l.attempts[email]
	if a == nil || now.After(a.resetAt) {
		// Starting a new window is rare enough to also clear out expired ones
		for key, old := range l.attempts {
			if now.After(old.resetAt) {
				delete(l.attempts, key)
			}
		}
		a = &attemptCount{resetAt: now.Add(failedAttemptWindow)}
		l.attempts[email] = a
	}
	if a.count >= maxFailedAttempts {
		return ErrTooManyAttempts
	}
	a.count++
	return nil
}

// Succeed clears an account's count after a correct password or code.
func (l *AttemptLimiter) Succeed(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, email)
}

// --- Password rules ---

// PasswordChecker rejects passwords that are too short, too long, or known from
// data breaches.
type PasswordChecker struct {
	baseURL string
	client  *http.Client
}

func NewPasswordChecker(baseURL string) *PasswordChecker {
	return &PasswordChecker{baseURL: baseURL, client: &http.Client{Timeout: 3 * time.Second}}
}

func (c *PasswordChecker) Check(ctx context.Context, password string) error {
	if len(password) < 8 {
		return inputError("Password must be at least 8 characters")
	}
	if len(password) > maxPasswordBytes {
		return inputError("Password must be at most 72 characters")
	}
	breached, err := c.breached(ctx, password)
	if err != nil {
		// An outage at a third party shouldn't stop people signing up
		slog.Warn("breached password check unavailable", "err", err)
		return nil
	}
	if breached {
		return inputError("This password has appeared in a data breach. Please choose a different one.")
	}
	return nil
}

// breached looks a password up in Have I Been Pwned. Only the first 5 characters
// of its SHA-1 hash are sent, which match hundreds of different passwords.
func (c *PasswordChecker) breached(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/range/"+hash[:5], nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Add-Padding", "true")
	req.Header.Set("User-Agent", "password-check")
	resp, err := c.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(body), "\n") {
		suffix, count, _ := strings.Cut(strings.TrimSpace(line), ":")
		if suffix == hash[5:] {
			return count != "0", nil // padding entries have a count of 0
		}
	}
	return false, nil
}

// --- Recovery codes ---

// newRecoveryCodes returns codes to show the user once, and the hashes to store.
func newRecoveryCodes() (codes, hashes []string) {
	for range recoveryCodeCount {
		b := make([]byte, 10) // 80 bits, 16 characters
		_, _ = rand.Read(b)   // never fails
		c := base32.StdEncoding.EncodeToString(b)
		code := strings.Join([]string{c[0:4], c[4:8], c[8:12], c[12:16]}, "-")
		codes = append(codes, code)
		hashes = append(hashes, hashRecoveryCode(code))
	}
	return codes, hashes
}

// hashRecoveryCode ignores case, spaces and dashes, since codes are typed by hand.
// Codes are random enough that a fast hash is safe.
func hashRecoveryCode(code string) string {
	normalized := strings.NewReplacer("-", "", " ", "").Replace(strings.ToUpper(strings.TrimSpace(code)))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// issueRecoveryCodes gives a user a new set of codes, cancelling any they had.
func (s *UserService) issueRecoveryCodes(ctx context.Context, userID int64) ([]string, error) {
	codes, hashes := newRecoveryCodes()
	if err := s.recoveryCodeRepo.Replace(ctx, userID, hashes); err != nil {
		return nil, fmt.Errorf("storing recovery codes: %w", err)
	}
	return codes, nil
}

func (s *UserService) CountRecoveryCodes(ctx context.Context, username string) (int, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil {
		return 0, err
	}
	if user == nil {
		return 0, ErrNotFound
	}
	return s.recoveryCodeRepo.Count(ctx, user.ID)
}

// RegenerateRecoveryCodes replaces a user's codes after confirming their password.
func (s *UserService) RegenerateRecoveryCodes(ctx context.Context, username, password string) ([]string, error) {
	userID, err := s.confirmPassword(ctx, username, password)
	if err != nil {
		return nil, err
	}
	return s.issueRecoveryCodes(ctx, userID)
}

// RecoverAccount sets a new password using a recovery code.
func (s *UserService) RecoverAccount(ctx context.Context, email, code, newPassword string) error {
	email = normalizeEmail(email)
	if err := s.limiter.Begin(email); err != nil {
		return err
	}
	if err := s.passwords.Check(ctx, newPassword); err != nil {
		return err
	}
	hashed, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("finding user: %w", err)
	}
	redeemed := false
	if user != nil {
		if redeemed, err = s.recoveryCodeRepo.Redeem(ctx, user.ID, hashRecoveryCode(code), hashed); err != nil {
			return fmt.Errorf("redeeming recovery code: %w", err)
		}
	}
	if !redeemed {
		return inputError("Invalid email or recovery code")
	}
	s.limiter.Succeed(email)
	return nil
}

// ChangePassword changes a password after confirming the current one.
func (s *UserService) ChangePassword(ctx context.Context, username, current, newPassword string) error {
	userID, err := s.confirmPassword(ctx, username, current)
	if err != nil {
		return err
	}
	if err := s.passwords.Check(ctx, newPassword); err != nil {
		return err
	}
	hashed, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}
	return s.userRepo.ChangePassword(ctx, userID, hashed)
}

// confirmPassword checks a signed-in user's password, returning their ID.
func (s *UserService) confirmPassword(ctx context.Context, username, password string) (int64, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil {
		return 0, err
	}
	if user == nil {
		return 0, ErrNotFound
	}
	if user.Password == nil {
		return 0, inputError("This account signs in with Google and has no password")
	}
	if err := s.limiter.Begin(user.Email); err != nil {
		return 0, err
	}
	if !auth.CheckPassword(*user.Password, password) {
		return 0, inputError("Current password is incorrect")
	}
	s.limiter.Succeed(user.Email)
	return user.ID, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

package service

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,30}$`)

var initialBalance = decimal.NewFromFloat(100000.00)

type UserService struct {
	userRepo         *repo.UserRepo
	roleRepo         *repo.RoleRepo
	recoveryCodeRepo *repo.RecoveryCodeRepo
	snapshotRepo     *repo.PortfolioSnapshotRepo
	notifRepo        *repo.NotificationRepo
	limiter          *AttemptLimiter
	passwords        *PasswordChecker
}

func NewUserService(
	userRepo *repo.UserRepo,
	roleRepo *repo.RoleRepo,
	recoveryCodeRepo *repo.RecoveryCodeRepo,
	snapshotRepo *repo.PortfolioSnapshotRepo,
	notifRepo *repo.NotificationRepo,
	limiter *AttemptLimiter,
	passwords *PasswordChecker,
) *UserService {
	return &UserService{
		userRepo:         userRepo,
		roleRepo:         roleRepo,
		recoveryCodeRepo: recoveryCodeRepo,
		snapshotRepo:     snapshotRepo,
		notifRepo:        notifRepo,
		limiter:          limiter,
		passwords:        passwords,
	}
}

// RegisterNewUser creates an account and returns its recovery codes.
func (s *UserService) RegisterNewUser(ctx context.Context, req dto.RegisterRequest) ([]string, error) {
	email := normalizeEmail(req.Email)
	base, _, hasDomain := strings.Cut(email, "@")
	if base == "" || !hasDomain {
		return nil, inputError("Please enter a valid email address")
	}
	if req.FirstName == "" || req.LastName == "" {
		return nil, fmt.Errorf("%w: first name and last name are required", ErrInvalidArgument)
	}

	if err := s.passwords.Check(ctx, req.Password); err != nil {
		return nil, err
	}

	existing, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("checking email: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("%w: an account with this email already exists", ErrDuplicate)
	}

	// Generate unique username from email prefix
	username := s.ensureUniqueUsername(ctx, base)

	hashed, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hashing password: %w", err)
	}

	role, err := s.roleRepo.FindByName(ctx, model.RoleUser)
	if err != nil || role == nil {
		return nil, fmt.Errorf("ROLE_USER not found")
	}

	user := &model.User{
		Username:        username,
		Password:        &hashed,
		Email:           email,
		FirstName:       strings.TrimSpace(req.FirstName),
		LastName:        strings.TrimSpace(req.LastName),
		EmailVerified:   true,
		ThemePreference: "SYSTEM",
		CashBalance:     initialBalance,
		RoleID:          role.ID,
		AuthProvider:    "LOCAL",
		ProfileComplete: true,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("creating user: %w", err)
	}

	// Seed $100k snapshots for every day going back 5 years so the
	// portfolio chart shows a clean flat line for all time periods.
	s.seedFlatHistory(ctx, user.ID)

	codes, err := s.issueRecoveryCodes(ctx, user.ID)
	if err != nil {
		// The account works; they can create codes from the Account page
		slog.Error("failed to issue recovery codes", "userID", user.ID, "err", err)
	}
	return codes, nil
}

func (s *UserService) GetUserDTOByUsername(ctx context.Context, username string) (*dto.UserDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("finding user: %w", err)
	}
	if user == nil {
		return nil, ErrNotFound
	}
	return userToDTO(user), nil
}

func (s *UserService) UpdateProfile(ctx context.Context, username string, req dto.UpdateProfileRequest) (*dto.UserDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email != "" && email != user.Email {
		existing, err := s.userRepo.FindByEmail(ctx, email)
		if err != nil {
			return nil, fmt.Errorf("checking email: %w", err)
		}
		if existing != nil && existing.ID != user.ID {
			return nil, fmt.Errorf("%w: email already in use", ErrDuplicate)
		}
		user.Email = email
	}

	if req.FirstName != "" {
		user.FirstName = strings.TrimSpace(req.FirstName)
	}
	if req.LastName != "" {
		user.LastName = strings.TrimSpace(req.LastName)
	}
	if req.ThemePreference != "" {
		user.ThemePreference = req.ThemePreference
	}

	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, fmt.Errorf("updating user: %w", err)
	}
	return userToDTO(user), nil
}

func (s *UserService) CreditBalance(ctx context.Context, username string, amount decimal.Decimal) (*dto.UserDTO, error) {
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount must be positive", ErrInvalidArgument)
	}
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}
	if _, err := s.userRepo.AdjustBalance(ctx, user.ID, amount); err != nil {
		return nil, err
	}
	return s.GetUserDTOByUsername(ctx, username)
}

func (s *UserService) DebitBalance(ctx context.Context, username string, amount decimal.Decimal) (*dto.UserDTO, error) {
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount must be positive", ErrInvalidArgument)
	}
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}
	ok, err := s.userRepo.AdjustBalance(ctx, user.ID, amount.Neg())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrInsufficientFunds
	}
	return s.GetUserDTOByUsername(ctx, username)
}

func (s *UserService) SetTheme(ctx context.Context, username, theme string) (*dto.UserDTO, error) {
	if theme != "LIGHT" && theme != "DARK" && theme != "SYSTEM" {
		return nil, fmt.Errorf("%w: theme must be LIGHT, DARK, or SYSTEM", ErrInvalidArgument)
	}
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}
	user.ThemePreference = theme
	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, err
	}
	return userToDTO(user), nil
}

func (s *UserService) CompleteProfile(ctx context.Context, currentUsername, newUsername string) (*dto.UserDTO, error) {
	if !usernameRegex.MatchString(newUsername) {
		return nil, fmt.Errorf("%w: username must be 3-30 characters, alphanumeric, underscores, hyphens, or dots", ErrInvalidArgument)
	}

	user, err := s.userRepo.FindByUsername(ctx, currentUsername)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	existing, err := s.userRepo.FindByUsername(ctx, newUsername)
	if err != nil {
		return nil, fmt.Errorf("checking username: %w", err)
	}
	if existing != nil && existing.ID != user.ID {
		return nil, fmt.Errorf("%w: username already taken", ErrDuplicate)
	}

	user.Username = newUsername
	user.ProfileComplete = true
	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, fmt.Errorf("updating user: %w", err)
	}
	return userToDTO(user), nil
}

func (s *UserService) ResetAccount(ctx context.Context, username string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}

	if err := s.userRepo.ResetTrading(ctx, user.ID, initialBalance); err != nil {
		return fmt.Errorf("resetting account: %w", err)
	}

	// Seed $100k snapshots so the portfolio chart shows a clean flat line.
	s.seedFlatHistory(ctx, user.ID)

	// Notification
	notif := &model.Notification{
		UserID:    user.ID,
		Type:      model.NotifAccountReset,
		Title:     "Account Reset",
		Message:   "Your account has been reset. Your balance is now $100,000.00",
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)

	return nil
}

// seedFlatHistory inserts a $100k snapshot for every day going back 5 years.
// Uses a single SQL query via generate_series for efficiency.
func (s *UserService) seedFlatHistory(ctx context.Context, userID int64) {
	today := marketDate(time.Now())
	start := today.AddDate(-5, 0, 0)
	if err := s.snapshotRepo.BulkInsertFlat(ctx, userID, start, today, initialBalance, initialBalance, decimal.Zero); err != nil {
		slog.Warn("failed to seed portfolio history", "userID", userID, "err", err)
	}
}

func (s *UserService) ensureUniqueUsername(ctx context.Context, base string) string {
	candidate := base
	suffix := 1
	for {
		existing, _ := s.userRepo.FindByUsername(ctx, candidate)
		if existing == nil {
			return candidate
		}
		candidate = fmt.Sprintf("%s%d", base, suffix)
		suffix++
	}
}

func userToDTO(u *model.User) *dto.UserDTO {
	return &dto.UserDTO{
		ID:              u.ID,
		Username:        u.Username,
		Email:           u.Email,
		FirstName:       u.FirstName,
		LastName:        u.LastName,
		CashBalance:     u.CashBalance,
		EmailVerified:   u.EmailVerified,
		ThemePreference: u.ThemePreference,
		AuthProvider:    u.AuthProvider,
		ProfileComplete: u.ProfileComplete,
		HasPassword:     u.Password != nil,
	}
}

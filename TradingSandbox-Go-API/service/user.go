package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
	userRepo          *repo.UserRepo
	roleRepo          *repo.RoleRepo
	emailTokenRepo    *repo.EmailVerificationTokenRepo
	passwordTokenRepo *repo.PasswordResetTokenRepo
	tradeRepo         *repo.TradeRepo
	holdingRepo       *repo.HoldingRepo
	pendingOrderRepo  *repo.PendingOrderRepo
	snapshotRepo      *repo.PortfolioSnapshotRepo
	notifRepo         *repo.NotificationRepo
	searchHistoryRepo *repo.SearchHistoryRepo
	emailSvc          EmailService
}

func NewUserService(
	userRepo *repo.UserRepo,
	roleRepo *repo.RoleRepo,
	emailTokenRepo *repo.EmailVerificationTokenRepo,
	passwordTokenRepo *repo.PasswordResetTokenRepo,
	tradeRepo *repo.TradeRepo,
	holdingRepo *repo.HoldingRepo,
	pendingOrderRepo *repo.PendingOrderRepo,
	snapshotRepo *repo.PortfolioSnapshotRepo,
	notifRepo *repo.NotificationRepo,
	searchHistoryRepo *repo.SearchHistoryRepo,
	emailSvc EmailService,
) *UserService {
	return &UserService{
		userRepo:          userRepo,
		roleRepo:          roleRepo,
		emailTokenRepo:    emailTokenRepo,
		passwordTokenRepo: passwordTokenRepo,
		tradeRepo:         tradeRepo,
		holdingRepo:       holdingRepo,
		pendingOrderRepo:  pendingOrderRepo,
		snapshotRepo:      snapshotRepo,
		notifRepo:         notifRepo,
		searchHistoryRepo: searchHistoryRepo,
		emailSvc:          emailSvc,
	}
}

func (s *UserService) RegisterNewUser(ctx context.Context, req dto.RegisterRequest) error {
	if req.Password == "" || len(req.Password) < 8 {
		return fmt.Errorf("%w: password must be at least 8 characters", ErrInvalidArgument)
	}
	if req.Email == "" {
		return fmt.Errorf("%w: email is required", ErrInvalidArgument)
	}
	if req.FirstName == "" || req.LastName == "" {
		return fmt.Errorf("%w: first name and last name are required", ErrInvalidArgument)
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))

	// Delete any unverified accounts with this email
	if err := s.userRepo.DeleteUnverifiedByEmail(ctx, email); err != nil {
		slog.Warn("failed to clean up unverified accounts", "err", err)
	}

	// Check if email is taken by a verified user
	existing, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("checking email: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("%w: an account with this email already exists", ErrDuplicate)
	}

	// Generate unique username from email prefix
	base := email[:strings.Index(email, "@")]
	username := s.ensureUniqueUsername(ctx, base)

	hashed, err := auth.HashPassword(req.Password)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}

	role, err := s.roleRepo.FindByName(ctx, model.RoleUser)
	if err != nil || role == nil {
		return fmt.Errorf("ROLE_USER not found")
	}

	user := &model.User{
		Username:        username,
		Password:        &hashed,
		Email:           email,
		FirstName:       strings.TrimSpace(req.FirstName),
		LastName:        strings.TrimSpace(req.LastName),
		EmailVerified:   false,
		ThemePreference: "SYSTEM",
		CashBalance:     initialBalance,
		RoleID:          role.ID,
		AuthProvider:    "LOCAL",
		ProfileComplete: true,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return fmt.Errorf("creating user: %w", err)
	}

	// Seed $100k snapshots for every day going back 5 years so the
	// portfolio chart shows a clean flat line for all time periods.
	s.seedFlatHistory(ctx, user.ID)

	// Create verification token
	token := generateToken()
	evToken := &model.EmailVerificationToken{
		Token:     token,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
		Used:      false,
	}
	if err := s.emailTokenRepo.Create(ctx, evToken); err != nil {
		slog.Error("failed to create verification token", "err", err)
	}

	_ = s.emailSvc.SendVerificationEmail(user.Email, token)

	return nil
}

func (s *UserService) VerifyEmail(ctx context.Context, tokenStr string) error {
	token, err := s.emailTokenRepo.FindByToken(ctx, tokenStr)
	if err != nil {
		return fmt.Errorf("finding token: %w", err)
	}
	if token == nil {
		return fmt.Errorf("%w: invalid verification token", ErrInvalidArgument)
	}
	if token.Used {
		return fmt.Errorf("%w: token already used", ErrInvalidArgument)
	}
	if time.Now().After(token.ExpiresAt) {
		return fmt.Errorf("%w: verification token has expired", ErrInvalidArgument)
	}

	if err := s.emailTokenRepo.MarkUsed(ctx, token.ID); err != nil {
		return fmt.Errorf("marking token used: %w", err)
	}

	var userByID model.User
	err = s.userRepo.FindByIDRaw(ctx, token.UserID, &userByID)
	if err != nil {
		return fmt.Errorf("finding user: %w", err)
	}

	userByID.EmailVerified = true
	if err := s.userRepo.Update(ctx, &userByID); err != nil {
		return fmt.Errorf("updating user: %w", err)
	}

	// Send welcome notification
	notif := &model.Notification{
		UserID:    userByID.ID,
		Type:      model.NotifAccountVerified,
		Title:     "Account Verified",
		Message:   "Your email has been verified. Welcome to TradingSandbox!",
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)

	// Send welcome notification
	welcome := &model.Notification{
		UserID:    userByID.ID,
		Type:      model.NotifWelcome,
		Title:     "Welcome to TradingSandbox!",
		Message:   "You've been given $100,000 in virtual cash to start trading. Search for stocks and start building your portfolio!",
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, welcome)

	return nil
}

func (s *UserService) ResendVerification(ctx context.Context, email string) error {
	user, err := s.userRepo.FindByEmail(ctx, strings.TrimSpace(strings.ToLower(email)))
	if err != nil {
		return fmt.Errorf("finding user: %w", err)
	}
	if user == nil {
		return fmt.Errorf("%w: no account found with this email", ErrNotFound)
	}
	if user.EmailVerified {
		return fmt.Errorf("%w: email is already verified", ErrInvalidArgument)
	}

	token := generateToken()
	evToken := &model.EmailVerificationToken{
		Token:     token,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
		Used:      false,
	}
	if err := s.emailTokenRepo.Create(ctx, evToken); err != nil {
		return fmt.Errorf("creating token: %w", err)
	}

	return s.emailSvc.SendVerificationEmail(user.Email, token)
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
	user.CashBalance = user.CashBalance.Add(amount)
	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, err
	}
	return userToDTO(user), nil
}

func (s *UserService) DebitBalance(ctx context.Context, username string, amount decimal.Decimal) (*dto.UserDTO, error) {
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount must be positive", ErrInvalidArgument)
	}
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}
	if user.CashBalance.LessThan(amount) {
		return nil, ErrInsufficientFunds
	}
	user.CashBalance = user.CashBalance.Sub(amount)
	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, err
	}
	return userToDTO(user), nil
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

func (s *UserService) RequestPasswordReset(ctx context.Context, email string) error {
	user, err := s.userRepo.FindByEmail(ctx, strings.TrimSpace(strings.ToLower(email)))
	if err != nil || user == nil {
		return nil // Don't reveal if email exists
	}

	token := generateToken()
	resetToken := &model.PasswordResetToken{
		Token:     token,
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(1 * time.Hour),
		Used:      false,
	}
	if err := s.passwordTokenRepo.Create(ctx, resetToken); err != nil {
		return fmt.Errorf("creating reset token: %w", err)
	}

	// Create notification about the password reset
	notif := &model.Notification{
		UserID:    user.ID,
		Type:      model.NotifPasswordReset,
		Title:     "Password Reset Requested",
		Message:   fmt.Sprintf("Your password reset token: %s (expires in 1 hour)", token),
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)

	_ = s.emailSvc.SendPasswordResetEmail(user.Email, token)
	return nil
}

func (s *UserService) ResetPassword(ctx context.Context, tokenStr, newPassword string) error {
	if len(newPassword) < 8 {
		return fmt.Errorf("%w: password must be at least 8 characters", ErrInvalidArgument)
	}

	token, err := s.passwordTokenRepo.FindByToken(ctx, tokenStr)
	if err != nil || token == nil {
		return fmt.Errorf("%w: invalid reset token", ErrInvalidArgument)
	}
	if token.Used {
		return fmt.Errorf("%w: token already used", ErrInvalidArgument)
	}
	if time.Now().After(token.ExpiresAt) {
		return fmt.Errorf("%w: reset token has expired", ErrInvalidArgument)
	}

	if err := s.passwordTokenRepo.MarkUsed(ctx, token.ID); err != nil {
		return fmt.Errorf("marking token used: %w", err)
	}

	hashed, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}

	var user model.User
	if err := s.userRepo.FindByIDRaw(ctx, token.UserID, &user); err != nil {
		return fmt.Errorf("finding user: %w", err)
	}

	user.Password = &hashed
	return s.userRepo.Update(ctx, &user)
}

func (s *UserService) ResetAccount(ctx context.Context, username string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}

	// Delete all user data
	_ = s.holdingRepo.DeleteAllByUser(ctx, user.ID)
	_ = s.tradeRepo.DeleteAllByUser(ctx, user.ID)
	_ = s.pendingOrderRepo.DeleteAllByUser(ctx, user.ID)
	_ = s.snapshotRepo.DeleteAllByUser(ctx, user.ID)
	_ = s.searchHistoryRepo.DeleteAllByUser(ctx, user.ID)

	// Reset cash balance
	user.CashBalance = initialBalance
	if err := s.userRepo.Update(ctx, user); err != nil {
		return fmt.Errorf("resetting balance: %w", err)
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
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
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
	}
}

func generateToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

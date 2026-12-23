package service

import (
	"context"
	"fmt"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/auth"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type AuthService struct {
	userRepo *repo.UserRepo
	roleRepo *repo.RoleRepo
	jwt      *auth.JWTManager
	limiter  *AttemptLimiter
}

func NewAuthService(userRepo *repo.UserRepo, roleRepo *repo.RoleRepo, jwt *auth.JWTManager, limiter *AttemptLimiter) *AuthService {
	return &AuthService{userRepo: userRepo, roleRepo: roleRepo, jwt: jwt, limiter: limiter}
}

// Login authenticates by email + password and returns a JWT token string.
func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
	email = normalizeEmail(email)
	if err := s.limiter.Begin(email); err != nil {
		return "", err
	}
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return "", fmt.Errorf("finding user: %w", err)
	}
	if user == nil {
		return "", ErrBadCredentials
	}

	if user.Password == nil || !auth.CheckPassword(*user.Password, password) {
		return "", ErrBadCredentials
	}

	s.limiter.Succeed(email)

	roleName := s.getRoleName(ctx, user.RoleID)
	token, err := s.jwt.GenerateToken(user.Username, []string{roleName})
	if err != nil {
		return "", fmt.Errorf("generating token: %w", err)
	}

	return token, nil
}

func (s *AuthService) GenerateTokenForUser(ctx context.Context, user *model.User) (string, error) {
	roleName := s.getRoleName(ctx, user.RoleID)
	return s.jwt.GenerateToken(user.Username, []string{roleName})
}

// GenerateTokenForUsername issues a session for an existing user.
func (s *AuthService) GenerateTokenForUsername(ctx context.Context, username string) (string, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil {
		return "", fmt.Errorf("finding user: %w", err)
	}
	if user == nil {
		return "", ErrNotFound
	}
	return s.GenerateTokenForUser(ctx, user)
}

func (s *AuthService) getRoleName(ctx context.Context, roleID int64) string {
	// Try ROLE_ADMIN first, then ROLE_USER
	for _, name := range []string{model.RoleAdmin, model.RoleUser} {
		role, err := s.roleRepo.FindByName(ctx, name)
		if err == nil && role != nil && role.ID == roleID {
			return name
		}
	}
	return model.RoleUser
}

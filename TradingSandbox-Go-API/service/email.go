package service

import "log/slog"

type EmailService interface {
	SendVerificationEmail(to, token string) error
	SendPasswordResetEmail(to, token string) error
}

// ConsoleEmailService logs emails to stdout (matches Spring Boot behavior where
// no actual email provider is configured).
type ConsoleEmailService struct{}

func NewConsoleEmailService() *ConsoleEmailService {
	return &ConsoleEmailService{}
}

func (s *ConsoleEmailService) SendVerificationEmail(to, token string) error {
	slog.Info("verification email", "to", to, "token", token)
	return nil
}

func (s *ConsoleEmailService) SendPasswordResetEmail(to, token string) error {
	slog.Info("password reset email", "to", to, "token", token)
	return nil
}

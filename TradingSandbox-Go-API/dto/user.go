package dto

import "github.com/shopspring/decimal"

type UserDTO struct {
	ID              int64           `json:"id"`
	Username        string          `json:"username"`
	Email           string          `json:"email"`
	FirstName       string          `json:"firstName"`
	LastName        string          `json:"lastName"`
	CashBalance     decimal.Decimal `json:"cashBalance"`
	EmailVerified   bool            `json:"emailVerified"`
	ThemePreference string          `json:"themePreference"`
	AuthProvider    string          `json:"authProvider"`
	ProfileComplete bool            `json:"profileComplete"`
	HasPassword     bool            `json:"hasPassword"`
}

type UpdateProfileRequest struct {
	Email           string `json:"email"`
	FirstName       string `json:"firstName"`
	LastName        string `json:"lastName"`
	ThemePreference string `json:"themePreference,omitempty"`
}

type ChangeBalanceRequest struct {
	Amount decimal.Decimal `json:"amount"`
}

type CompleteProfileRequest struct {
	Username string `json:"username"`
}

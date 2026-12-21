package model

import "github.com/shopspring/decimal"

type User struct {
	ID              int64           `db:"id"`
	Username        string          `db:"username"`
	Password        *string         `db:"password"` // nullable for Google OAuth users
	Email           string          `db:"email"`
	FirstName       string          `db:"first_name"`
	LastName        string          `db:"last_name"`
	EmailVerified   bool            `db:"email_verified"`
	ThemePreference string          `db:"theme_preference"`
	CashBalance     decimal.Decimal `db:"cash_balance"`
	RoleID          int64           `db:"role_id"`
	GoogleID        *string         `db:"google_id"`
	AuthProvider    string          `db:"auth_provider"`
	ProfileComplete bool            `db:"profile_complete"`
}

package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type UserRepo struct {
	db *sqlx.DB
}

func NewUserRepo(db *sqlx.DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	err := r.db.GetContext(ctx, &u, `SELECT * FROM users WHERE username = $1`, username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := r.db.GetContext(ctx, &u, `SELECT * FROM users WHERE email = $1`, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (r *UserRepo) FindByGoogleID(ctx context.Context, googleID string) (*model.User, error) {
	var u model.User
	err := r.db.GetContext(ctx, &u, `SELECT * FROM users WHERE google_id = $1`, googleID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (r *UserRepo) FindByUsernameForUpdate(ctx context.Context, tx *sqlx.Tx, username string) (*model.User, error) {
	var u model.User
	err := tx.GetContext(ctx, &u, `SELECT * FROM users WHERE username = $1 FOR UPDATE`, username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (r *UserRepo) FindByIDForUpdate(ctx context.Context, tx *sqlx.Tx, id int64) (*model.User, error) {
	var u model.User
	err := tx.GetContext(ctx, &u, `SELECT * FROM users WHERE id = $1 FOR UPDATE`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (r *UserRepo) Create(ctx context.Context, u *model.User) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO users (username, password, email, first_name, last_name, email_verified, theme_preference, cash_balance, role_id, google_id, auth_provider, profile_complete)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id`,
		u.Username, u.Password, u.Email, u.FirstName, u.LastName,
		u.EmailVerified, u.ThemePreference, u.CashBalance, u.RoleID,
		u.GoogleID, u.AuthProvider, u.ProfileComplete,
	).Scan(&u.ID)
}

// Update saves profile fields. It deliberately leaves cash_balance alone: callers
// hold a copy read earlier, and writing it back could undo a trade made since.
func (r *UserRepo) Update(ctx context.Context, u *model.User) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET username=$1, password=$2, email=$3, first_name=$4, last_name=$5,
		 email_verified=$6, theme_preference=$7, role_id=$8,
		 google_id=$9, auth_provider=$10, profile_complete=$11
		 WHERE id=$12`,
		u.Username, u.Password, u.Email, u.FirstName, u.LastName,
		u.EmailVerified, u.ThemePreference, u.RoleID,
		u.GoogleID, u.AuthProvider, u.ProfileComplete, u.ID,
	)
	return err
}

// AdjustBalance adds amount (which may be negative) to a user's cash. It returns
// false without changing anything if the balance would go below zero.
func (r *UserRepo) AdjustBalance(ctx context.Context, id int64, amount decimal.Decimal) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET cash_balance = cash_balance + $1 WHERE id = $2 AND cash_balance + $1 >= 0`, amount, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// EnsureSessionTable creates the table recording when a user's sessions were ended.
func (r *UserRepo) EnsureSessionTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS session_revocations (
			user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			revoked_at TIMESTAMPTZ NOT NULL
		)`)
	return err
}

// SessionActive reports whether a session issued at a given time is still good:
// the user exists and hasn't had their sessions ended since.
func (r *UserRepo) SessionActive(ctx context.Context, username string, issuedAt time.Time) (bool, error) {
	var active bool
	err := r.db.GetContext(ctx, &active,
		`SELECT EXISTS (
			SELECT 1 FROM users u LEFT JOIN session_revocations s ON s.user_id = u.id
			WHERE u.username = $1 AND (s.revoked_at IS NULL OR s.revoked_at <= $2))`,
		username, issuedAt)
	return active, err
}

// revokeSessions ends a user's sessions. Session issue times are whole seconds, so the cutoff is too.
func revokeSessions(ctx context.Context, tx *sqlx.Tx, userID int64) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO session_revocations (user_id, revoked_at) VALUES ($1, date_trunc('second', now()))
		 ON CONFLICT (user_id) DO UPDATE SET revoked_at = EXCLUDED.revoked_at`, userID)
	return err
}

// LinkGoogle attaches a Google account to a user, removing every other way into
// the account. We never verified the email it was registered with, so whoever set
// the password may not be the person Google just confirmed owns the address.
func (r *UserRepo) LinkGoogle(ctx context.Context, userID int64, googleID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET google_id = $1, password = NULL, auth_provider = 'GOOGLE', email_verified = true WHERE id = $2`,
		googleID, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if err := revokeSessions(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// ChangePassword sets a new password hash and ends existing sessions.
func (r *UserRepo) ChangePassword(ctx context.Context, userID int64, hash string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := changePassword(ctx, tx, userID, hash); err != nil {
		return err
	}
	return tx.Commit()
}

func changePassword(ctx context.Context, tx *sqlx.Tx, userID int64, hash string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password = $1 WHERE id = $2`, hash, userID); err != nil {
		return err
	}
	return revokeSessions(ctx, tx, userID)
}

// ResetTrading deletes a user's trading data and restores their starting cash.
func (r *UserRepo) ResetTrading(ctx context.Context, id int64, balance decimal.Decimal) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Updating the user first locks the row, so trades wait until the reset is done.
	if _, err := tx.ExecContext(ctx, `UPDATE users SET cash_balance = $1 WHERE id = $2`, balance, id); err != nil {
		return err
	}
	for _, table := range []string{"holdings", "trades", "pending_orders", "portfolio_value_points", "portfolio_snapshots", "search_history"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id = $1`, id); err != nil {
			return fmt.Errorf("clearing %s: %w", table, err)
		}
	}
	return tx.Commit()
}

func (r *UserRepo) UpdateTx(ctx context.Context, tx *sqlx.Tx, u *model.User) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE users SET username=$1, password=$2, email=$3, first_name=$4, last_name=$5,
		 email_verified=$6, theme_preference=$7, cash_balance=$8, role_id=$9,
		 google_id=$10, auth_provider=$11, profile_complete=$12
		 WHERE id=$13`,
		u.Username, u.Password, u.Email, u.FirstName, u.LastName,
		u.EmailVerified, u.ThemePreference, u.CashBalance, u.RoleID,
		u.GoogleID, u.AuthProvider, u.ProfileComplete, u.ID,
	)
	return err
}

func (r *UserRepo) FindByID(ctx context.Context, id int64) (*model.User, error) {
	var u model.User
	err := r.db.GetContext(ctx, &u, `SELECT * FROM users WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (r *UserRepo) BeginTx(ctx context.Context) (*sqlx.Tx, error) {
	return r.db.BeginTxx(ctx, nil)
}

package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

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

func (r *UserRepo) FindUsersWithHoldings(ctx context.Context) ([]model.User, error) {
	var users []model.User
	err := r.db.SelectContext(ctx, &users,
		`SELECT DISTINCT u.* FROM users u INNER JOIN holdings h ON u.id = h.user_id`)
	return users, err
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

func (r *UserRepo) Update(ctx context.Context, u *model.User) error {
	_, err := r.db.ExecContext(ctx,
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

func (r *UserRepo) DeleteUnverifiedByEmail(ctx context.Context, email string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM users WHERE email = $1 AND email_verified = false`, email)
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

func (r *UserRepo) FindByIDRaw(ctx context.Context, id int64, u *model.User) error {
	return r.db.GetContext(ctx, u, `SELECT * FROM users WHERE id = $1`, id)
}

func (r *UserRepo) BeginTx(ctx context.Context) (*sqlx.Tx, error) {
	return r.db.BeginTxx(ctx, nil)
}

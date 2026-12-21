package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type EmailVerificationTokenRepo struct {
	db *sqlx.DB
}

func NewEmailVerificationTokenRepo(db *sqlx.DB) *EmailVerificationTokenRepo {
	return &EmailVerificationTokenRepo{db: db}
}

func (r *EmailVerificationTokenRepo) Create(ctx context.Context, t *model.EmailVerificationToken) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO email_verification_tokens (token, user_id, expires_at, used)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		t.Token, t.UserID, t.ExpiresAt, t.Used,
	).Scan(&t.ID)
}

func (r *EmailVerificationTokenRepo) FindByToken(ctx context.Context, token string) (*model.EmailVerificationToken, error) {
	var t model.EmailVerificationToken
	err := r.db.GetContext(ctx, &t, `SELECT * FROM email_verification_tokens WHERE token = $1`, token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

func (r *EmailVerificationTokenRepo) MarkUsed(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE email_verification_tokens SET used = true WHERE id = $1`, id)
	return err
}

type PasswordResetTokenRepo struct {
	db *sqlx.DB
}

func NewPasswordResetTokenRepo(db *sqlx.DB) *PasswordResetTokenRepo {
	return &PasswordResetTokenRepo{db: db}
}

func (r *PasswordResetTokenRepo) Create(ctx context.Context, t *model.PasswordResetToken) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO password_reset_tokens (token, user_id, expires_at, used)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		t.Token, t.UserID, t.ExpiresAt, t.Used,
	).Scan(&t.ID)
}

func (r *PasswordResetTokenRepo) FindByToken(ctx context.Context, token string) (*model.PasswordResetToken, error) {
	var t model.PasswordResetToken
	err := r.db.GetContext(ctx, &t, `SELECT * FROM password_reset_tokens WHERE token = $1`, token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

func (r *PasswordResetTokenRepo) MarkUsed(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE password_reset_tokens SET used = true WHERE id = $1`, id)
	return err
}

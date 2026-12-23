package repo

import (
	"context"

	"github.com/jmoiron/sqlx"
)

type RecoveryCodeRepo struct {
	db *sqlx.DB
}

func NewRecoveryCodeRepo(db *sqlx.DB) *RecoveryCodeRepo {
	return &RecoveryCodeRepo{db: db}
}

func (r *RecoveryCodeRepo) EnsureTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS recovery_codes (
			user_id   BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			code_hash CHAR(64) NOT NULL,
			PRIMARY KEY (user_id, code_hash)
		)`)
	return err
}

// Replace discards a user's codes and stores new ones.
func (r *RecoveryCodeRepo) Replace(ctx context.Context, userID int64, hashes []string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Lock the user so two requests at once can't leave both sets behind
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for _, hash := range hashes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recovery_codes (user_id, code_hash) VALUES ($1, $2)`, userID, hash); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *RecoveryCodeRepo) Count(ctx context.Context, userID int64) (int, error) {
	var count int
	err := r.db.GetContext(ctx, &count, `SELECT COUNT(*) FROM recovery_codes WHERE user_id = $1`, userID)
	return count, err
}

// Redeem uses up a code and sets a new password, ending all sessions. It returns
// false, changing nothing, if the code isn't one of the user's.
func (r *RecoveryCodeRepo) Redeem(ctx context.Context, userID int64, codeHash, passwordHash string) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = $1 AND code_hash = $2`, userID, codeHash)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if err := changePassword(ctx, tx, userID, passwordHash); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

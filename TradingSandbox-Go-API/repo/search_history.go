package repo

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type SearchHistoryRepo struct {
	db *sqlx.DB
}

func NewSearchHistoryRepo(db *sqlx.DB) *SearchHistoryRepo {
	return &SearchHistoryRepo{db: db}
}

func (r *SearchHistoryRepo) EnsureTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS search_history (
			id          BIGSERIAL PRIMARY KEY,
			user_id     BIGINT NOT NULL REFERENCES users(id),
			symbol      VARCHAR(10) NOT NULL,
			searched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE(user_id, symbol)
		)`)
	return err
}

func (r *SearchHistoryRepo) Upsert(ctx context.Context, userID int64, symbol string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO search_history (user_id, symbol, searched_at)
		 VALUES ($1, $2, NOW())
		 ON CONFLICT (user_id, symbol) DO UPDATE SET searched_at = NOW()`,
		userID, symbol)
	return err
}

func (r *SearchHistoryRepo) Delete(ctx context.Context, userID int64, symbol string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM search_history WHERE user_id = $1 AND symbol = $2`, userID, symbol)
	return err
}

func (r *SearchHistoryRepo) DeleteAll(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM search_history WHERE user_id = $1`, userID)
	return err
}

func (r *SearchHistoryRepo) FindRecentByUser(ctx context.Context, userID int64, limit int) ([]model.SearchHistoryItem, error) {
	var items []model.SearchHistoryItem
	err := r.db.SelectContext(ctx, &items,
		`SELECT id, user_id, symbol, searched_at FROM search_history
		 WHERE user_id = $1 ORDER BY searched_at DESC LIMIT $2`,
		userID, limit)
	return items, err
}

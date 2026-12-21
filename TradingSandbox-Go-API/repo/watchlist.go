package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type WatchlistRepo struct {
	db *sqlx.DB
}

func NewWatchlistRepo(db *sqlx.DB) *WatchlistRepo {
	return &WatchlistRepo{db: db}
}

func (r *WatchlistRepo) Create(ctx context.Context, w *model.WatchlistItem) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO watchlist_items (user_id, symbol, added_at) VALUES ($1, $2, $3) RETURNING id`,
		w.UserID, w.Symbol, w.AddedAt,
	).Scan(&w.ID)
}

func (r *WatchlistRepo) FindByUser(ctx context.Context, userID int64) ([]model.WatchlistItem, error) {
	var items []model.WatchlistItem
	err := r.db.SelectContext(ctx, &items,
		`SELECT * FROM watchlist_items WHERE user_id = $1 ORDER BY added_at DESC`, userID)
	return items, err
}

func (r *WatchlistRepo) Exists(ctx context.Context, userID int64, symbol string) (bool, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists,
		`SELECT EXISTS(SELECT 1 FROM watchlist_items WHERE user_id = $1 AND symbol = $2)`,
		userID, symbol)
	return exists, err
}

func (r *WatchlistRepo) DeleteByUserAndSymbol(ctx context.Context, userID int64, symbol string) error {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM watchlist_items WHERE user_id = $1 AND symbol = $2`, userID, symbol)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return errors.New("watchlist item not found")
	}
	return nil
}

func (r *WatchlistRepo) FindAllDistinctSymbols(ctx context.Context) ([]string, error) {
	var symbols []string
	err := r.db.SelectContext(ctx, &symbols, `SELECT DISTINCT symbol FROM watchlist_items ORDER BY symbol`)
	return symbols, err
}

func (r *WatchlistRepo) FindOne(ctx context.Context, userID int64, symbol string) (*model.WatchlistItem, error) {
	var w model.WatchlistItem
	err := r.db.GetContext(ctx, &w,
		`SELECT * FROM watchlist_items WHERE user_id = $1 AND symbol = $2`, userID, symbol)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &w, err
}

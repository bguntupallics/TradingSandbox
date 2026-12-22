package repo

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type StockSplitRepo struct {
	db *sqlx.DB
}

func NewStockSplitRepo(db *sqlx.DB) *StockSplitRepo {
	return &StockSplitRepo{db: db}
}

func (r *StockSplitRepo) EnsureTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS stock_splits (
			id             BIGSERIAL PRIMARY KEY,
			symbol         VARCHAR(10) NOT NULL,
			split_ratio    NUMERIC(12,6) NOT NULL,
			split_date     DATE NOT NULL,
			processed_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			affected_users INT NOT NULL DEFAULT 0,
			UNIQUE(symbol, split_date)
		)`)
	return err
}

func (r *StockSplitRepo) IsProcessed(ctx context.Context, symbol string, splitDate time.Time) (bool, error) {
	var count int
	err := r.db.GetContext(ctx, &count,
		`SELECT COUNT(*) FROM stock_splits WHERE symbol = $1 AND split_date = $2`,
		symbol, splitDate)
	return count > 0, err
}

func (r *StockSplitRepo) Create(ctx context.Context, s *model.StockSplit) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO stock_splits (symbol, split_ratio, split_date, processed_at, affected_users)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (symbol, split_date) DO NOTHING
		 RETURNING id`,
		s.Symbol, s.SplitRatio, s.SplitDate, s.ProcessedAt, s.AffectedUsers,
	).Scan(&s.ID)
}

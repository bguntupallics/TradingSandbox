package repo

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type PortfolioSnapshotRepo struct {
	db *sqlx.DB
}

func NewPortfolioSnapshotRepo(db *sqlx.DB) *PortfolioSnapshotRepo {
	return &PortfolioSnapshotRepo{db: db}
}

func (r *PortfolioSnapshotRepo) Upsert(ctx context.Context, s *model.PortfolioSnapshot) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO portfolio_snapshots (user_id, snapshot_date, total_value, cash_balance, holdings_value)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, snapshot_date) DO UPDATE
		 SET total_value = EXCLUDED.total_value, cash_balance = EXCLUDED.cash_balance, holdings_value = EXCLUDED.holdings_value
		 RETURNING id`,
		s.UserID, s.SnapshotDate, s.TotalValue, s.CashBalance, s.HoldingsValue,
	).Scan(&s.ID)
}

func (r *PortfolioSnapshotRepo) FindByUserAfterDate(ctx context.Context, userID int64, after time.Time) ([]model.PortfolioSnapshot, error) {
	var snaps []model.PortfolioSnapshot
	err := r.db.SelectContext(ctx, &snaps,
		`SELECT * FROM portfolio_snapshots WHERE user_id = $1 AND snapshot_date >= $2 ORDER BY snapshot_date ASC`,
		userID, after)
	return snaps, err
}

func (r *PortfolioSnapshotRepo) FindByUserAll(ctx context.Context, userID int64) ([]model.PortfolioSnapshot, error) {
	var snaps []model.PortfolioSnapshot
	err := r.db.SelectContext(ctx, &snaps,
		`SELECT * FROM portfolio_snapshots WHERE user_id = $1 ORDER BY snapshot_date ASC`, userID)
	return snaps, err
}

func (r *PortfolioSnapshotRepo) DeleteAllByUser(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE user_id = $1`, userID)
	return err
}

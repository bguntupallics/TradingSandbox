package repo

import (
	"context"
	"database/sql"
	"errors"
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

// FindLatestBefore returns the most recent snapshot strictly before a date, or nil.
func (r *PortfolioSnapshotRepo) FindLatestBefore(ctx context.Context, userID int64, before time.Time) (*model.PortfolioSnapshot, error) {
	var snap model.PortfolioSnapshot
	err := r.db.GetContext(ctx, &snap,
		`SELECT * FROM portfolio_snapshots WHERE user_id = $1 AND snapshot_date < $2 ORDER BY snapshot_date DESC LIMIT 1`,
		userID, before)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

// EnsurePointsTable creates the intraday value table if it doesn't exist.
func (r *PortfolioSnapshotRepo) EnsurePointsTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS portfolio_value_points (
			user_id        BIGINT NOT NULL REFERENCES users(id),
			recorded_at    TIMESTAMPTZ NOT NULL,
			total_value    NUMERIC(19,4) NOT NULL,
			cash_balance   NUMERIC(19,4) NOT NULL,
			holdings_value NUMERIC(19,4) NOT NULL,
			PRIMARY KEY (user_id, recorded_at)
		)`)
	return err
}

func (r *PortfolioSnapshotRepo) InsertPoint(ctx context.Context, p *model.PortfolioValuePoint) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO portfolio_value_points (user_id, recorded_at, total_value, cash_balance, holdings_value)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, recorded_at) DO NOTHING`,
		p.UserID, p.RecordedAt, p.TotalValue, p.CashBalance, p.HoldingsValue)
	return err
}

// FindPointsSince returns the points at or after a time, preceded by the latest
// earlier point (if any) so callers know the value going into the window.
func (r *PortfolioSnapshotRepo) FindPointsSince(ctx context.Context, userID int64, since time.Time) ([]model.PortfolioValuePoint, error) {
	var points []model.PortfolioValuePoint
	err := r.db.SelectContext(ctx, &points,
		`SELECT * FROM portfolio_value_points
		 WHERE user_id = $1 AND recorded_at >= COALESCE(
			(SELECT MAX(recorded_at) FROM portfolio_value_points WHERE user_id = $1 AND recorded_at < $2), $2)
		 ORDER BY recorded_at ASC`, userID, since)
	return points, err
}

func (r *PortfolioSnapshotRepo) DeletePointsBefore(ctx context.Context, before time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM portfolio_value_points WHERE recorded_at < $1`, before)
	return err
}

// reservedCash is the cash a user has set aside for queued buys.
const reservedCash = `(SELECT COALESCE(SUM(p.reserved_amount), 0) FROM pending_orders p
	WHERE p.user_id = u.id AND p.status = 'PENDING') AS reserved_cash`

// InsertMissing stores a daily snapshot unless that day already has one.
func (r *PortfolioSnapshotRepo) InsertMissing(ctx context.Context, s *model.PortfolioSnapshot) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO portfolio_snapshots (user_id, snapshot_date, total_value, cash_balance, holdings_value)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, snapshot_date) DO NOTHING`,
		s.UserID, s.SnapshotDate, s.TotalValue, s.CashBalance, s.HoldingsValue)
	return err
}

// DeletePointsForHolders removes intraday values since a time for everyone
// holding a symbol. Used when a split shows those values used the wrong share count.
func (r *PortfolioSnapshotRepo) DeletePointsForHolders(ctx context.Context, symbol string, since time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM portfolio_value_points
		 WHERE recorded_at >= $2 AND user_id IN (SELECT user_id FROM holdings WHERE symbol = $1)`, symbol, since)
	return err
}

// FindPositions reads a user's cash and holdings in one statement, so a trade
// committing at the same time can't produce new cash with old holdings.
func (r *PortfolioSnapshotRepo) FindPositions(ctx context.Context, userID int64) ([]model.Position, error) {
	var rows []model.Position
	err := r.db.SelectContext(ctx, &rows,
		`SELECT u.id AS user_id, u.cash_balance, `+reservedCash+`, h.symbol, h.quantity, h.average_cost
		 FROM users u LEFT JOIN holdings h ON h.user_id = u.id
		 WHERE u.id = $1`, userID)
	return rows, err
}

// FindAllPositions is FindPositions for every user with holdings, ordered by user.
func (r *PortfolioSnapshotRepo) FindAllPositions(ctx context.Context) ([]model.Position, error) {
	var rows []model.Position
	err := r.db.SelectContext(ctx, &rows,
		`SELECT u.id AS user_id, u.cash_balance, `+reservedCash+`, h.symbol, h.quantity, h.average_cost
		 FROM users u JOIN holdings h ON h.user_id = u.id
		 ORDER BY u.id`)
	return rows, err
}

// BulkInsert inserts multiple snapshots in a single query using generate_series.
// All rows share the same value/cash/holdings — used for seeding flat-line history.
func (r *PortfolioSnapshotRepo) BulkInsertFlat(ctx context.Context, userID int64, startDate, endDate time.Time, totalValue, cashBalance, holdingsValue interface{}) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO portfolio_snapshots (user_id, snapshot_date, total_value, cash_balance, holdings_value)
		 SELECT $1, d::date, $4, $5, $6
		 FROM generate_series($2::date, $3::date, '1 day'::interval) AS d
		 ON CONFLICT (user_id, snapshot_date) DO NOTHING`,
		userID, startDate, endDate, totalValue, cashBalance, holdingsValue,
	)
	return err
}

package repo

import (
	"context"

	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type TradeRepo struct {
	db *sqlx.DB
}

func NewTradeRepo(db *sqlx.DB) *TradeRepo {
	return &TradeRepo{db: db}
}

func (r *TradeRepo) CreateTx(ctx context.Context, tx *sqlx.Tx, t *model.Trade) error {
	return tx.QueryRowContext(ctx,
		`INSERT INTO trades (user_id, symbol, type, quantity, price_per_share, total_cost, executed_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		t.UserID, t.Symbol, t.Type, t.Quantity, t.PricePerShare, t.TotalCost, t.ExecutedAt,
	).Scan(&t.ID)
}

func (r *TradeRepo) FindByUserPaginated(ctx context.Context, userID int64, offset, limit int) ([]model.Trade, error) {
	var trades []model.Trade
	err := r.db.SelectContext(ctx, &trades,
		`SELECT * FROM trades WHERE user_id = $1 ORDER BY executed_at DESC LIMIT $2 OFFSET $3`,
		userID, limit, offset)
	return trades, err
}

func (r *TradeRepo) CountByUser(ctx context.Context, userID int64) (int, error) {
	var count int
	err := r.db.GetContext(ctx, &count, `SELECT COUNT(*) FROM trades WHERE user_id = $1`, userID)
	return count, err
}

func (r *TradeRepo) FindByUserAll(ctx context.Context, userID int64) ([]model.Trade, error) {
	var trades []model.Trade
	err := r.db.SelectContext(ctx, &trades,
		`SELECT * FROM trades WHERE user_id = $1 ORDER BY executed_at DESC`, userID)
	return trades, err
}

func (r *TradeRepo) CreateDirect(ctx context.Context, t *model.Trade) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO trades (user_id, symbol, type, quantity, price_per_share, total_cost, executed_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		t.UserID, t.Symbol, t.Type, t.Quantity, t.PricePerShare, t.TotalCost, t.ExecutedAt,
	).Scan(&t.ID)
}

func (r *TradeRepo) DeleteAllByUser(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM trades WHERE user_id = $1`, userID)
	return err
}

func (r *TradeRepo) FindAllBySymbol(ctx context.Context, symbol string) ([]model.Trade, error) {
	var trades []model.Trade
	err := r.db.SelectContext(ctx, &trades,
		`SELECT * FROM trades WHERE symbol = $1`, symbol)
	return trades, err
}

func (r *TradeRepo) FindDistinctSymbols(ctx context.Context) ([]string, error) {
	var symbols []string
	err := r.db.SelectContext(ctx, &symbols,
		`SELECT DISTINCT symbol FROM trades ORDER BY symbol`)
	return symbols, err
}

func (r *TradeRepo) UpdateSplitAdjustment(ctx context.Context, id int64, quantity, pricePerShare decimal.Decimal) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE trades SET quantity = $1, price_per_share = $2 WHERE id = $3`,
		quantity, pricePerShare, id)
	return err
}

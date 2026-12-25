package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type HoldingRepo struct {
	db *sqlx.DB
}

func NewHoldingRepo(db *sqlx.DB) *HoldingRepo {
	return &HoldingRepo{db: db}
}

func (r *HoldingRepo) FindByUserAndSymbolTx(ctx context.Context, tx *sqlx.Tx, userID int64, symbol string) (*model.Holding, error) {
	var h model.Holding
	err := tx.GetContext(ctx, &h,
		`SELECT * FROM holdings WHERE user_id = $1 AND symbol = $2`, userID, symbol)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &h, err
}

// FindQuantity returns how many shares a user holds, or zero.
func (r *HoldingRepo) FindQuantity(ctx context.Context, userID int64, symbol string) (decimal.Decimal, error) {
	var quantity decimal.Decimal
	err := r.db.GetContext(ctx, &quantity,
		`SELECT COALESCE(SUM(quantity), 0) FROM holdings WHERE user_id = $1 AND symbol = $2`, userID, symbol)
	return quantity, err
}

func (r *HoldingRepo) CreateTx(ctx context.Context, tx *sqlx.Tx, h *model.Holding) error {
	return tx.QueryRowContext(ctx,
		`INSERT INTO holdings (user_id, symbol, quantity, average_cost)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		h.UserID, h.Symbol, h.Quantity, h.AverageCost,
	).Scan(&h.ID)
}

func (r *HoldingRepo) UpdateTx(ctx context.Context, tx *sqlx.Tx, h *model.Holding) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE holdings SET quantity = $1, average_cost = $2 WHERE id = $3`,
		h.Quantity, h.AverageCost, h.ID)
	return err
}

func (r *HoldingRepo) DeleteTx(ctx context.Context, tx *sqlx.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM holdings WHERE id = $1`, id)
	return err
}

func (r *HoldingRepo) UpdateDirect(ctx context.Context, h *model.Holding) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE holdings SET quantity = $1, average_cost = $2 WHERE id = $3`,
		h.Quantity, h.AverageCost, h.ID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *HoldingRepo) FindAllDistinctSymbols(ctx context.Context) ([]string, error) {
	var symbols []string
	err := r.db.SelectContext(ctx, &symbols, `SELECT DISTINCT symbol FROM holdings ORDER BY symbol`)
	return symbols, err
}

func (r *HoldingRepo) FindAllBySymbol(ctx context.Context, symbol string) ([]model.Holding, error) {
	var holdings []model.Holding
	err := r.db.SelectContext(ctx, &holdings,
		`SELECT * FROM holdings WHERE symbol = $1`, symbol)
	return holdings, err
}

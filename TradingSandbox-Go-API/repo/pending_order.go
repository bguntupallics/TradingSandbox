package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

type PendingOrderRepo struct {
	db *sqlx.DB
}

func NewPendingOrderRepo(db *sqlx.DB) *PendingOrderRepo {
	return &PendingOrderRepo{db: db}
}

func (r *PendingOrderRepo) Create(ctx context.Context, o *model.PendingOrder) error {
	return r.db.QueryRowContext(ctx,
		`INSERT INTO pending_orders (user_id, symbol, type, quantity, status, reserved_amount, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		o.UserID, o.Symbol, o.Type, o.Quantity, o.Status, o.ReservedAmount, o.CreatedAt,
	).Scan(&o.ID)
}

func (r *PendingOrderRepo) FindByStatus(ctx context.Context, status string) ([]model.PendingOrder, error) {
	var orders []model.PendingOrder
	err := r.db.SelectContext(ctx, &orders,
		`SELECT * FROM pending_orders WHERE status = $1 ORDER BY created_at ASC`, status)
	return orders, err
}

func (r *PendingOrderRepo) FindByUser(ctx context.Context, userID int64) ([]model.PendingOrder, error) {
	var orders []model.PendingOrder
	err := r.db.SelectContext(ctx, &orders,
		`SELECT * FROM pending_orders WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	return orders, err
}

func (r *PendingOrderRepo) FindByID(ctx context.Context, id int64) (*model.PendingOrder, error) {
	var o model.PendingOrder
	err := r.db.GetContext(ctx, &o, `SELECT * FROM pending_orders WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &o, err
}

func (r *PendingOrderRepo) Update(ctx context.Context, o *model.PendingOrder) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE pending_orders SET status=$1, reserved_amount=$2, executed_at=$3, executed_price=$4, cancel_reason=$5
		 WHERE id=$6`,
		o.Status, o.ReservedAmount, o.ExecutedAt, o.ExecutedPrice, o.CancelReason, o.ID)
	return err
}

func (r *PendingOrderRepo) DeleteAllByUser(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM pending_orders WHERE user_id = $1`, userID)
	return err
}

func (r *PendingOrderRepo) FindPendingSellsBySymbol(ctx context.Context, symbol string) ([]model.PendingOrder, error) {
	var orders []model.PendingOrder
	err := r.db.SelectContext(ctx, &orders,
		`SELECT * FROM pending_orders WHERE symbol = $1 AND type = 'SELL' AND status = 'PENDING'`, symbol)
	return orders, err
}

func (r *PendingOrderRepo) UpdateQuantity(ctx context.Context, id int64, quantity decimal.Decimal) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE pending_orders SET quantity = $1 WHERE id = $2`, quantity, id)
	return err
}

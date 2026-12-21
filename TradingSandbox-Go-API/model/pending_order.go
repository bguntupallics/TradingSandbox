package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type PendingOrder struct {
	ID             int64            `db:"id"`
	UserID         int64            `db:"user_id"`
	Symbol         string           `db:"symbol"`
	Type           string           `db:"type"` // BUY or SELL
	Quantity       decimal.Decimal  `db:"quantity"`
	Status         string           `db:"status"` // PENDING, EXECUTED, CANCELLED, FAILED
	ReservedAmount *decimal.Decimal `db:"reserved_amount"`
	CreatedAt      time.Time        `db:"created_at"`
	ExecutedAt     *time.Time       `db:"executed_at"`
	ExecutedPrice  *decimal.Decimal `db:"executed_price"`
	CancelReason   *string          `db:"cancel_reason"`
}

const (
	OrderStatusPending   = "PENDING"
	OrderStatusExecuted  = "EXECUTED"
	OrderStatusCancelled = "CANCELLED"
	OrderStatusFailed    = "FAILED"
)

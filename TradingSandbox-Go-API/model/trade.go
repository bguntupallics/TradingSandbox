package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type Trade struct {
	ID            int64           `db:"id"`
	UserID        int64           `db:"user_id"`
	Symbol        string          `db:"symbol"`
	Type          string          `db:"type"` // BUY or SELL
	Quantity      decimal.Decimal `db:"quantity"`
	PricePerShare decimal.Decimal `db:"price_per_share"`
	TotalCost     decimal.Decimal `db:"total_cost"`
	ExecutedAt    time.Time       `db:"executed_at"`
}

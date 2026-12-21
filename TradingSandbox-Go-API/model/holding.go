package model

import "github.com/shopspring/decimal"

type Holding struct {
	ID          int64           `db:"id"`
	UserID      int64           `db:"user_id"`
	Symbol      string          `db:"symbol"`
	Quantity    decimal.Decimal `db:"quantity"`
	AverageCost decimal.Decimal `db:"average_cost"`
}

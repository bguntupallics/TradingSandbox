package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type PortfolioSnapshot struct {
	ID            int64           `db:"id"`
	UserID        int64           `db:"user_id"`
	SnapshotDate  time.Time       `db:"snapshot_date"`
	TotalValue    decimal.Decimal `db:"total_value"`
	CashBalance   decimal.Decimal `db:"cash_balance"`
	HoldingsValue decimal.Decimal `db:"holdings_value"`
}

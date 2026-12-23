package model

import (
	"time"

	"github.com/shopspring/decimal"
)

// PortfolioSnapshot is a user's portfolio value for one trading day (Eastern Time).
type PortfolioSnapshot struct {
	ID            int64           `db:"id"`
	UserID        int64           `db:"user_id"`
	SnapshotDate  time.Time       `db:"snapshot_date"`
	TotalValue    decimal.Decimal `db:"total_value"`
	CashBalance   decimal.Decimal `db:"cash_balance"`
	HoldingsValue decimal.Decimal `db:"holdings_value"`
}

// PortfolioValuePoint is a user's portfolio value at a moment in time, recorded
// every few minutes while the market is open. Backs the 1D and 1W charts.
type PortfolioValuePoint struct {
	UserID        int64           `db:"user_id"`
	RecordedAt    time.Time       `db:"recorded_at"`
	TotalValue    decimal.Decimal `db:"total_value"`
	CashBalance   decimal.Decimal `db:"cash_balance"`
	HoldingsValue decimal.Decimal `db:"holdings_value"`
}

// Position is one holding joined with its owner's cash. The holding
// fields are nil for a user with no holdings.
type Position struct {
	UserID       int64            `db:"user_id"`
	CashBalance  decimal.Decimal  `db:"cash_balance"`
	ReservedCash decimal.Decimal  `db:"reserved_cash"`
	Symbol       *string          `db:"symbol"`
	Quantity     *decimal.Decimal `db:"quantity"`
	AverageCost  *decimal.Decimal `db:"average_cost"`
}

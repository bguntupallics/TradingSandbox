package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type StockSplit struct {
	ID            int64           `db:"id"`
	Symbol        string          `db:"symbol"`
	SplitRatio    decimal.Decimal `db:"split_ratio"`
	SplitDate     time.Time       `db:"split_date"`
	ProcessedAt   time.Time       `db:"processed_at"`
	AffectedUsers int             `db:"affected_users"`
}

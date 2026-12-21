package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type DailyPrice struct {
	Symbol       string          `db:"symbol"`
	Date         time.Time       `db:"date"`
	ClosingPrice decimal.Decimal `db:"closing_price"`
}

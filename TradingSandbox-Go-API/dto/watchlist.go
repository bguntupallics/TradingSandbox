package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

type WatchlistItemDTO struct {
	ID           int64            `json:"id"`
	Symbol       string           `json:"symbol"`
	AddedAt      time.Time        `json:"addedAt"`
	CurrentPrice *decimal.Decimal `json:"currentPrice,omitempty"`
}

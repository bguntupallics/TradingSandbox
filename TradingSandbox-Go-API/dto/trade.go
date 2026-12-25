package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

// TradeRequest is an order for a number of shares or a dollar amount, not both.
type TradeRequest struct {
	Symbol   string           `json:"symbol"`
	Quantity decimal.Decimal  `json:"quantity"`
	Amount   *decimal.Decimal `json:"amount"`
	Type     string           `json:"type"` // BUY or SELL
}

type HoldingQuantityDTO struct {
	Symbol   string          `json:"symbol"`
	Quantity decimal.Decimal `json:"quantity"`
}

type TradeResult struct {
	TradeID              int64            `json:"tradeId,omitempty"`
	Symbol               string           `json:"symbol"`
	Type                 string           `json:"type"`
	Quantity             decimal.Decimal  `json:"quantity"`
	Amount               *decimal.Decimal `json:"amount"` // what was asked for, if ordered in dollars
	PricePerShare        decimal.Decimal  `json:"pricePerShare,omitempty"`
	TotalCost            decimal.Decimal  `json:"totalCost,omitempty"`
	RemainingCashBalance decimal.Decimal  `json:"remainingCashBalance,omitempty"`
	ExecutedAt           *time.Time       `json:"executedAt,omitempty"`
	Queued               bool             `json:"queued"`
}

type PortfolioDTO struct {
	CashBalance         decimal.Decimal `json:"cashBalance"`
	ReservedCash        decimal.Decimal `json:"reservedCash"` // set aside for queued buys; part of the total
	HoldingsValue       decimal.Decimal `json:"holdingsValue"`
	TotalPortfolioValue decimal.Decimal `json:"totalPortfolioValue"`
	TotalGainLoss       decimal.Decimal `json:"totalGainLoss"`
	Holdings            []HoldingDTO    `json:"holdings"`
}

// PortfolioCloseDTO is a portfolio at the last close, sent while the market is closed.
type PortfolioCloseDTO struct {
	Value     decimal.Decimal `json:"value"`
	PreMarket bool            `json:"preMarket"` // today's session hasn't started yet
	// Official closing prices of holdings that haven't traded since the close
	UnchangedPrices map[string]decimal.Decimal `json:"unchangedPrices"`
}

type HoldingDTO struct {
	Symbol               string          `json:"symbol"`
	Quantity             decimal.Decimal `json:"quantity"`
	AverageCost          decimal.Decimal `json:"averageCost"`
	CurrentPrice         decimal.Decimal `json:"currentPrice"`
	MarketValue          decimal.Decimal `json:"marketValue"`
	TotalGainLoss        decimal.Decimal `json:"totalGainLoss"`
	TotalGainLossPercent decimal.Decimal `json:"totalGainLossPercent"`
}

type TradeHistoryDTO struct {
	ID            int64           `json:"id"`
	Symbol        string          `json:"symbol"`
	Type          string          `json:"type"`
	Quantity      decimal.Decimal `json:"quantity"`
	PricePerShare decimal.Decimal `json:"pricePerShare"`
	TotalCost     decimal.Decimal `json:"totalCost"`
	ExecutedAt    time.Time       `json:"executedAt"`
}

type PendingOrderDTO struct {
	ID             int64            `json:"id"`
	Symbol         string           `json:"symbol"`
	Type           string           `json:"type"`
	Quantity       decimal.Decimal  `json:"quantity"`
	Amount         *decimal.Decimal `json:"amount"` // set if ordered in dollars; quantity is then 0
	Status         string           `json:"status"`
	ReservedAmount *decimal.Decimal `json:"reservedAmount"`
	CreatedAt      time.Time        `json:"createdAt"`
	ExecutedAt     *time.Time       `json:"executedAt"`
	ExecutedPrice  *decimal.Decimal `json:"executedPrice"`
	CancelReason   *string          `json:"cancelReason"`
}

type PortfolioSnapshotDTO struct {
	Date          string          `json:"date"`
	TotalValue    decimal.Decimal `json:"totalValue"`
	CashBalance   decimal.Decimal `json:"cashBalance"`
	HoldingsValue decimal.Decimal `json:"holdingsValue"`
}

package dto

import "github.com/shopspring/decimal"

type DailyPriceDTO struct {
	Symbol       string          `json:"symbol"`
	Date         string          `json:"date"`
	ClosingPrice decimal.Decimal `json:"closingPrice"`
}

type TradeResponseDTO struct {
	Price     float64 `json:"price"`
	Timestamp string  `json:"timestamp"`
	Volume    int     `json:"volume"`
}

type MarketStatusDTO struct {
	IsOpen    bool   `json:"is_open"`
	NextOpen  string `json:"next_open"`
	NextClose string `json:"next_close"`
}

type PriceDataDTO struct {
	Timestamp string          `json:"timestamp"`
	Open      decimal.Decimal `json:"open"`
	High      decimal.Decimal `json:"high"`
	Low       decimal.Decimal `json:"low"`
	Close     decimal.Decimal `json:"close"`
	Volume    int64           `json:"volume"`
}

type CompanyInfoDTO struct {
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	Exchange    string `json:"exchange"`
	Industry    string `json:"industry"`
	Sector      string `json:"sector"`
	Description string `json:"description"`
	Website     string `json:"website"`
	Logo        string `json:"logo"`
}

type StockSearchResultDTO struct {
	Results []StockSuggestionDTO `json:"results"`
}

type StockSuggestionDTO struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
}

type StockValidationDTO struct {
	Valid   bool   `json:"valid"`
	Symbol  string `json:"symbol"`
	Name    string `json:"name,omitempty"`
	Message string `json:"message,omitempty"`
}

// TimePeriod maps period labels to FastAPI query parameters.
type TimePeriod struct {
	Label     string
	Timeframe string
	DaysBack  int
}

var TimePeriods = map[string]TimePeriod{
	"1d":  {Label: "1d", Timeframe: "5Min", DaysBack: 1},
	"1w":  {Label: "1w", Timeframe: "1Hour", DaysBack: 7},
	"1m":  {Label: "1m", Timeframe: "1Day", DaysBack: 30},
	"3m":  {Label: "3m", Timeframe: "1Day", DaysBack: 90},
	"6m":  {Label: "6m", Timeframe: "1Day", DaysBack: 180},
	"1y":  {Label: "1y", Timeframe: "1Day", DaysBack: 365},
	"all": {Label: "all", Timeframe: "1Week", DaysBack: 7300},
}

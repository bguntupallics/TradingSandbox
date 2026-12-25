package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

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

// MarketHoursDTO is one trading day's regular hours.
type MarketHoursDTO struct {
	Open  time.Time `json:"open"`
	Close time.Time `json:"close"` // earlier than 4 PM on half days
}

// StockDayDTO is what a stock's change on a given day is measured against.
type StockDayDTO struct {
	PreviousClose *decimal.Decimal `json:"previousClose"`
	Close         *decimal.Decimal `json:"close"` // official close, once published
	Hours         *MarketHoursDTO  `json:"hours"` // nil if the market didn't open
}

// MarketStatusDTO is the internal struct for parsing FastAPI's snake_case response.
type MarketStatusDTO struct {
	IsOpen    bool   `json:"is_open"`
	NextOpen  string `json:"next_open"`
	NextClose string `json:"next_close"`
}

// MarketStatusResponse is what we return to the frontend (camelCase, matching Spring Boot).
// Jackson serializes boolean `isOpen` getter as "open" (JavaBean convention drops "is" prefix).
type MarketStatusResponse struct {
	Open      bool   `json:"open"`
	NextOpen  string `json:"nextOpen"`
	NextClose string `json:"nextClose"`
}

func (m *MarketStatusDTO) ToResponse() MarketStatusResponse {
	return MarketStatusResponse{
		Open:      m.IsOpen,
		NextOpen:  m.NextOpen,
		NextClose: m.NextClose,
	}
}

// BarDataDTO matches FastAPI's /bars response: {"symbol":..., "bars":{"SYMBOL":[...]}}
type BarDataDTO struct {
	Symbol    string                `json:"symbol"`
	StartDate string                `json:"start_date"`
	EndDate   string                `json:"end_date"`
	Timeframe string                `json:"timeframe"`
	Bars      map[string][]BarDTO   `json:"bars"`
}

// BarDTO is a single bar from the Alpaca response within BarDataDTO.
type BarDTO struct {
	Timestamp  string  `json:"timestamp"`
	Open       float64 `json:"open"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	Close      float64 `json:"close"`
	Volume     float64 `json:"volume"`
	TradeCount float64 `json:"trade_count"`
	Vwap       float64 `json:"vwap"`
}

// PriceDataDTO is the frontend-facing response for period chart data.
// Matches Spring Boot's PriceDataDto: {symbol, timestamp, dateLabel, closingPrice}
type PriceDataDTO struct {
	Symbol       string          `json:"symbol"`
	Timestamp    string          `json:"timestamp"`
	DateLabel    string          `json:"dateLabel"`
	ClosingPrice decimal.Decimal `json:"closingPrice"`
}

type CompanyInfoDTO struct {
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	Sector        string  `json:"sector"`
	Industry      string  `json:"industry"`
	Description   string  `json:"description"`
	MarketCap     *float64 `json:"marketCap"`
	PeRatio       *float64 `json:"peRatio"`
	Eps           *float64 `json:"eps"`
	DividendYield *float64 `json:"dividendYield"`
	High52w       *float64 `json:"high52w"`
	Low52w        *float64 `json:"low52w"`
	AvgVolume     *int64   `json:"avgVolume"`
	Beta          *float64 `json:"beta"`
}

// companyInfoFastAPI is the internal struct for parsing FastAPI's snake_case response.
type CompanyInfoFastAPI struct {
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	Sector        string  `json:"sector"`
	Industry      string  `json:"industry"`
	Description   string  `json:"description"`
	MarketCap     *float64 `json:"market_cap"`
	PeRatio       *float64 `json:"pe_ratio"`
	Eps           *float64 `json:"eps"`
	DividendYield *float64 `json:"dividend_yield"`
	High52w       *float64 `json:"high_52w"`
	Low52w        *float64 `json:"low_52w"`
	AvgVolume     *int64   `json:"avg_volume"`
	Beta          *float64 `json:"beta"`
}

func (c *CompanyInfoFastAPI) ToDTO() CompanyInfoDTO {
	return CompanyInfoDTO{
		Symbol:        c.Symbol,
		Name:          c.Name,
		Sector:        c.Sector,
		Industry:      c.Industry,
		Description:   c.Description,
		MarketCap:     c.MarketCap,
		PeRatio:       c.PeRatio,
		Eps:           c.Eps,
		DividendYield: c.DividendYield,
		High52w:       c.High52w,
		Low52w:        c.Low52w,
		AvgVolume:     c.AvgVolume,
		Beta:          c.Beta,
	}
}

type StockSearchResultDTO struct {
	Suggestions []StockSuggestionDTO `json:"suggestions"`
}

type StockSuggestionDTO struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Exchange string `json:"exchange"`
}

type StockValidationDTO struct {
	Valid    bool    `json:"valid"`
	Symbol   *string `json:"symbol"`
	Name     *string `json:"name"`
	Exchange *string `json:"exchange"`
	Tradable bool    `json:"tradable"`
	Error    *string `json:"error"`
}

// stockValidationFastAPI is the internal struct for parsing FastAPI's response.
type StockValidationFastAPI struct {
	Valid    bool   `json:"valid"`
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Exchange string `json:"exchange"`
	Tradable bool   `json:"tradable"`
}

func StockValidationValid(symbol, name, exchange string) StockValidationDTO {
	return StockValidationDTO{
		Valid:    true,
		Symbol:   &symbol,
		Name:     &name,
		Exchange: &exchange,
		Tradable: true,
		Error:    nil,
	}
}

func StockValidationInvalid(errMsg string) StockValidationDTO {
	return StockValidationDTO{
		Valid:    false,
		Symbol:   nil,
		Name:     nil,
		Exchange: nil,
		Tradable: false,
		Error:    &errMsg,
	}
}

// TimePeriod maps period labels to FastAPI query parameters.
type TimePeriod struct {
	Label     string
	Timeframe string
	DaysBack  int
}

var TimePeriods = map[string]TimePeriod{
	"1D":  {Label: "1D", Timeframe: "1Min", DaysBack: 1},
	"1W":  {Label: "1W", Timeframe: "1Hour", DaysBack: 7},
	"1M":  {Label: "1M", Timeframe: "1Day", DaysBack: 30},
	"3M":  {Label: "3M", Timeframe: "1Day", DaysBack: 90},
	"6M":  {Label: "6M", Timeframe: "1Day", DaysBack: 180},
	"1Y":  {Label: "1Y", Timeframe: "1Day", DaysBack: 365},
	"5Y":  {Label: "5Y", Timeframe: "1Week", DaysBack: 1825},
	"ALL": {Label: "ALL"}, // from the first trading day; see PriceService.fullHistory
}

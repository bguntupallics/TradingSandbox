package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

var nyLoc *time.Location

func init() {
	var err error
	nyLoc, err = time.LoadLocation("America/New_York")
	if err != nil {
		panic("failed to load America/New_York timezone: " + err.Error())
	}
}

// MarketLocation is the US market timezone (Eastern Time).
func MarketLocation() *time.Location { return nyLoc }

type PriceService struct {
	baseURL   string
	accessKey string
	client    *http.Client
	priceRepo *repo.DailyPriceRepo

	// Market status cache (5-second TTL)
	statusMu      sync.Mutex
	cachedStatus  *dto.MarketStatusDTO
	statusFetched time.Time

	// In-memory caches
	tradeCache   *ttlCache[*dto.TradeResponseDTO]
	companyCache *ttlCache[*dto.CompanyInfoDTO]
	searchCache  *ttlCache[*dto.StockSearchResultDTO]
	closeCache   *ttlCache[*dto.DailyPriceDTO]
}

func NewPriceService(baseURL, accessKey string, priceRepo *repo.DailyPriceRepo) *PriceService {
	return &PriceService{
		baseURL:   baseURL,
		accessKey: accessKey,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		priceRepo:    priceRepo,
		tradeCache:   newTTLCache[*dto.TradeResponseDTO](5*time.Second, 200),
		companyCache: newTTLCache[*dto.CompanyInfoDTO](30*time.Minute, 200),
		searchCache:  newTTLCache[*dto.StockSearchResultDTO](5*time.Minute, 500),
		closeCache:   newTTLCache[*dto.DailyPriceDTO](time.Hour, 500),
	}
}

func (s *PriceService) doGet(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ACCESS-KEY", s.accessKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fastapi returned %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func (s *PriceService) doPost(ctx context.Context, path string, payload any) ([]byte, error) {
	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+path, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ACCESS-KEY", s.accessKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fastapi returned %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func (s *PriceService) GetLatestTrade(ctx context.Context, symbol string) (*dto.TradeResponseDTO, error) {
	if cached, ok := s.tradeCache.Get(symbol); ok {
		return cached, nil
	}
	body, err := s.doGet(ctx, "/latest-trade/"+symbol)
	if err != nil {
		return nil, err
	}
	var result dto.TradeResponseDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	s.tradeCache.Set(symbol, &result)
	return &result, nil
}

// GetLatestTrades fetches current trades for many symbols with one request per 200.
// It always fetches, so callers polling on an interval never see a cached price.
// Symbols without a price are missing from the result.
func (s *PriceService) GetLatestTrades(ctx context.Context, symbols []string) (map[string]*dto.TradeResponseDTO, error) {
	trades := make(map[string]*dto.TradeResponseDTO, len(symbols))
	for chunk := range slices.Chunk(symbols, 200) {
		body, err := s.doGet(ctx, "/latest-trades?symbols="+url.QueryEscape(strings.Join(chunk, ",")))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &trades); err != nil {
			return nil, err
		}
	}
	for symbol, trade := range trades {
		s.tradeCache.Set(symbol, trade)
	}
	return trades, nil
}

func (s *PriceService) FetchMarketStatus(ctx context.Context) (*dto.MarketStatusDTO, error) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()

	if s.cachedStatus != nil && time.Since(s.statusFetched) < 5*time.Second {
		return s.cachedStatus, nil
	}

	body, err := s.doGet(ctx, "/market-status")
	if err != nil {
		return nil, err
	}
	var result dto.MarketStatusDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	s.cachedStatus = &result
	s.statusFetched = time.Now()
	return &result, nil
}

func (s *PriceService) SearchStocks(ctx context.Context, query string, limit int) (*dto.StockSearchResultDTO, error) {
	cacheKey := fmt.Sprintf("%s:%d", query, limit)
	if cached, ok := s.searchCache.Get(cacheKey); ok {
		return cached, nil
	}
	path := fmt.Sprintf("/search/%s?limit=%d", query, limit)
	body, err := s.doGet(ctx, path)
	if err != nil {
		slog.Warn("stock search failed", "err", err)
		return &dto.StockSearchResultDTO{Suggestions: []dto.StockSuggestionDTO{}}, nil
	}
	var result dto.StockSearchResultDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return &dto.StockSearchResultDTO{Suggestions: []dto.StockSuggestionDTO{}}, nil
	}
	s.searchCache.Set(cacheKey, &result)
	return &result, nil
}

func (s *PriceService) ValidateSymbol(ctx context.Context, symbol string) (*dto.StockValidationDTO, error) {
	body, err := s.doGet(ctx, "/validate/"+symbol)
	if err != nil {
		result := dto.StockValidationInvalid("Stock symbol '" + symbol + "' not found or is not tradable")
		return &result, nil
	}
	var raw dto.StockValidationFastAPI
	if err := json.Unmarshal(body, &raw); err != nil {
		result := dto.StockValidationInvalid("Validation error")
		return &result, nil
	}
	result := dto.StockValidationValid(raw.Symbol, raw.Name, raw.Exchange)
	return &result, nil
}

func (s *PriceService) GetCompanyInfo(ctx context.Context, symbol string) (*dto.CompanyInfoDTO, error) {
	if cached, ok := s.companyCache.Get(symbol); ok {
		return cached, nil
	}
	body, err := s.doGet(ctx, "/company-info/"+symbol)
	if err != nil {
		return nil, fmt.Errorf("company info not found for %s", symbol)
	}
	var raw dto.CompanyInfoFastAPI
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	result := raw.ToDTO()
	s.companyCache.Set(symbol, &result)
	return &result, nil
}

// fetchBars calls FastAPI /bars/{symbol} and extracts the bars list from the wrapper.
func (s *PriceService) fetchBars(ctx context.Context, symbol, timeframe, startDate, endDate string) ([]dto.BarDTO, error) {
	path := fmt.Sprintf("/bars/%s?start_date=%s&end_date=%s&timeframe=%s",
		symbol, startDate, endDate, timeframe)
	body, err := s.doGet(ctx, path)
	if err != nil {
		return nil, err
	}
	var barData dto.BarDataDTO
	if err := json.Unmarshal(body, &barData); err != nil {
		return nil, err
	}
	bars := barData.Bars[symbol]
	if bars == nil {
		return []dto.BarDTO{}, nil
	}
	return bars, nil
}

func (s *PriceService) FindByPeriod(ctx context.Context, symbol string, period dto.TimePeriod) ([]dto.PriceDataDTO, error) {
	now := time.Now().In(nyLoc)
	var start time.Time

	if period.Label == "1D" {
		// For intraday, start from market open (9:30 AM) today
		start = time.Date(now.Year(), now.Month(), now.Day(), 9, 30, 0, 0, nyLoc)
	} else {
		start = now.AddDate(0, 0, -period.DaysBack)
	}

	// Spring Boot uses end = now.toLocalDate().plusDays(1)
	end := now.AddDate(0, 0, 1)

	bars, err := s.fetchBars(ctx, symbol, period.Timeframe, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return []dto.PriceDataDTO{}, nil
	}

	// Transform bars into Spring Boot's PriceDataDto format: {symbol, timestamp, dateLabel, closingPrice}
	result := make([]dto.PriceDataDTO, 0, len(bars))
	for _, bar := range bars {
		t, err := time.Parse(time.RFC3339, bar.Timestamp)
		if err != nil {
			t, err = time.Parse("2006-01-02T15:04:05Z", bar.Timestamp)
			if err != nil {
				t, err = time.Parse("2006-01-02T15:04:05", bar.Timestamp)
				if err != nil {
					continue
				}
			}
		}

		// Format dateLabel in America/New_York timezone, same as Spring Boot
		nyTime := t.In(nyLoc)
		var dateLabel string
		if period.Label == "1D" {
			dateLabel = nyTime.Format("3:04 PM")
		} else {
			dateLabel = fmt.Sprintf("%d/%d", nyTime.Month(), nyTime.Day())
		}

		result = append(result, dto.PriceDataDTO{
			Symbol:       symbol,
			Timestamp:    bar.Timestamp,
			DateLabel:    dateLabel,
			ClosingPrice: decimal.NewFromFloat(bar.Close),
		})
	}

	// Sort by timestamp ascending
	sort.Slice(result, func(i, j int) bool {
		return result[i].Timestamp < result[j].Timestamp
	})

	return result, nil
}

// PreviousClose returns the official close of the last trading day before a date,
// adjusted for splits, or nil if there isn't one.
func (s *PriceService) PreviousClose(ctx context.Context, symbol string, before time.Time) (*dto.DailyPriceDTO, error) {
	end := before.Format("2006-01-02")
	key := symbol + ":" + end
	if cached, ok := s.closeCache.Get(key); ok {
		return cached, nil
	}

	// Ten days back spans any run of weekends and holidays
	body, err := s.doGet(ctx, fmt.Sprintf("/bars/%s?start_date=%s&end_date=%s&timeframe=1Day&feed=sip",
		symbol, before.AddDate(0, 0, -10).Format("2006-01-02"), end))
	if err != nil {
		return nil, err
	}
	var data dto.BarDataDTO
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}

	var previous *dto.DailyPriceDTO
	for _, bar := range data.Bars[symbol] { // oldest first
		t, err := time.Parse(time.RFC3339, bar.Timestamp)
		if err != nil {
			return nil, err
		}
		if date := t.In(nyLoc).Format("2006-01-02"); date < end {
			previous = &dto.DailyPriceDTO{Symbol: symbol, Date: date, ClosingPrice: decimal.NewFromFloat(bar.Close)}
		}
	}
	if previous != nil {
		s.closeCache.Set(key, previous)
	}
	return previous, nil
}

func (s *PriceService) FindOne(ctx context.Context, symbol string, date time.Time) (*dto.DailyPriceDTO, error) {
	// Check DB cache first
	dp, err := s.priceRepo.FindBySymbolAndDate(ctx, symbol, date)
	if err != nil {
		return nil, err
	}
	if dp != nil {
		return &dto.DailyPriceDTO{
			Symbol:       dp.Symbol,
			Date:         dp.Date.Format("2006-01-02"),
			ClosingPrice: dp.ClosingPrice,
		}, nil
	}

	// Fetch from FastAPI
	dateStr := date.Format("2006-01-02")
	bars, err := s.fetchBars(ctx, symbol, "1Day", dateStr, dateStr)
	if err != nil || len(bars) == 0 {
		return nil, nil // graceful fallback
	}

	// Cache in DB
	dp = &model.DailyPrice{
		Symbol:       symbol,
		Date:         date,
		ClosingPrice: decimal.NewFromFloat(bars[0].Close),
	}
	_ = s.priceRepo.BatchInsert(ctx, []model.DailyPrice{*dp})

	return &dto.DailyPriceDTO{
		Symbol:       symbol,
		Date:         date.Format("2006-01-02"),
		ClosingPrice: dp.ClosingPrice,
	}, nil
}

func (s *PriceService) FindRange(ctx context.Context, symbol string, start, end time.Time) ([]dto.DailyPriceDTO, error) {
	cached, err := s.priceRepo.FindBySymbolAndDateRange(ctx, symbol, start, end)
	if err != nil {
		return nil, err
	}

	// Build set of cached dates
	cachedDates := make(map[string]bool)
	for _, dp := range cached {
		cachedDates[dp.Date.Format("2006-01-02")] = true
	}

	// Check if we need to fetch more
	needFetch := false
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		if !cachedDates[d.Format("2006-01-02")] {
			needFetch = true
			break
		}
	}

	if needFetch {
		bars, err := s.fetchBars(ctx, symbol, "1Day", start.Format("2006-01-02"), end.Format("2006-01-02"))
		if err == nil && len(bars) > 0 {
			toInsert := make([]model.DailyPrice, 0, len(bars))
			for _, bar := range bars {
				t, err := time.Parse(time.RFC3339, bar.Timestamp)
				if err != nil {
					t, err = time.Parse("2006-01-02T15:04:05Z", bar.Timestamp)
					if err != nil {
						t, err = time.Parse("2006-01-02", bar.Timestamp)
						if err != nil {
							continue
						}
					}
				}
				toInsert = append(toInsert, model.DailyPrice{
					Symbol:       symbol,
					Date:         t,
					ClosingPrice: decimal.NewFromFloat(bar.Close),
				})
			}
			if len(toInsert) > 0 {
				_ = s.priceRepo.BatchInsert(ctx, toInsert)
			}

			// Re-query DB for complete range
			cached, err = s.priceRepo.FindBySymbolAndDateRange(ctx, symbol, start, end)
			if err != nil {
				return nil, err
			}
		}
	}

	result := make([]dto.DailyPriceDTO, len(cached))
	for i, dp := range cached {
		result[i] = dto.DailyPriceDTO{
			Symbol:       dp.Symbol,
			Date:         dp.Date.Format("2006-01-02"),
			ClosingPrice: dp.ClosingPrice,
		}
	}
	return result, nil
}

func (s *PriceService) GetLatestPrice(ctx context.Context, symbol string) (decimal.Decimal, error) {
	trade, err := s.GetLatestTrade(ctx, symbol)
	if err != nil {
		return decimal.Zero, err
	}
	if trade == nil {
		return decimal.Zero, fmt.Errorf("no price data for %s", symbol)
	}
	return decimal.NewFromFloat(trade.Price), nil
}

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type PriceService struct {
	baseURL    string
	accessKey  string
	client     *http.Client
	priceRepo  *repo.DailyPriceRepo

	// Market status cache (5-second TTL)
	statusMu      sync.Mutex
	cachedStatus  *dto.MarketStatusDTO
	statusFetched time.Time
}

func NewPriceService(baseURL, accessKey string, priceRepo *repo.DailyPriceRepo) *PriceService {
	return &PriceService{
		baseURL:   baseURL,
		accessKey: accessKey,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		priceRepo: priceRepo,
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

func (s *PriceService) GetLatestTrade(ctx context.Context, symbol string) (*dto.TradeResponseDTO, error) {
	body, err := s.doGet(ctx, "/latest-trade/"+symbol)
	if err != nil {
		return nil, err
	}
	var result dto.TradeResponseDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return &result, nil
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
	path := fmt.Sprintf("/search/%s?limit=%d", query, limit)
	body, err := s.doGet(ctx, path)
	if err != nil {
		slog.Warn("stock search failed", "err", err)
		return &dto.StockSearchResultDTO{Results: []dto.StockSuggestionDTO{}}, nil
	}
	var result dto.StockSearchResultDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return &dto.StockSearchResultDTO{Results: []dto.StockSuggestionDTO{}}, nil
	}
	return &result, nil
}

func (s *PriceService) ValidateSymbol(ctx context.Context, symbol string) (*dto.StockValidationDTO, error) {
	body, err := s.doGet(ctx, "/validate/"+symbol)
	if err != nil {
		return &dto.StockValidationDTO{Valid: false, Symbol: symbol, Message: "Symbol not found"}, nil
	}
	var result dto.StockValidationDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return &dto.StockValidationDTO{Valid: false, Symbol: symbol, Message: "Validation error"}, nil
	}
	return &result, nil
}

func (s *PriceService) GetCompanyInfo(ctx context.Context, symbol string) (*dto.CompanyInfoDTO, error) {
	body, err := s.doGet(ctx, "/company-info/"+symbol)
	if err != nil {
		return nil, fmt.Errorf("company info not found for %s", symbol)
	}
	var result dto.CompanyInfoDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *PriceService) FindByPeriod(ctx context.Context, symbol string, period dto.TimePeriod) ([]dto.PriceDataDTO, error) {
	path := fmt.Sprintf("/bars/%s?timeframe=%s&days_back=%d", symbol, period.Timeframe, period.DaysBack)
	body, err := s.doGet(ctx, path)
	if err != nil {
		return nil, err
	}
	var result []dto.PriceDataDTO
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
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
	path := fmt.Sprintf("/bars/%s?timeframe=1Day&days_back=1&start=%s&end=%s",
		symbol, date.Format("2006-01-02"), date.Format("2006-01-02"))
	body, err := s.doGet(ctx, path)
	if err != nil {
		return nil, nil // graceful fallback
	}

	var bars []dto.PriceDataDTO
	if err := json.Unmarshal(body, &bars); err != nil || len(bars) == 0 {
		return nil, nil
	}

	// Cache in DB
	dp = &model.DailyPrice{
		Symbol:       symbol,
		Date:         date,
		ClosingPrice: bars[0].Close,
	}
	_ = s.priceRepo.BatchInsert(ctx, []model.DailyPrice{*dp})

	return &dto.DailyPriceDTO{
		Symbol:       symbol,
		Date:         date.Format("2006-01-02"),
		ClosingPrice: bars[0].Close,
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
		// Fetch from FastAPI
		days := int(end.Sub(start).Hours()/24) + 1
		path := fmt.Sprintf("/bars/%s?timeframe=1Day&days_back=%d", symbol, days)
		body, err := s.doGet(ctx, path)
		if err == nil {
			var bars []dto.PriceDataDTO
			if json.Unmarshal(body, &bars) == nil && len(bars) > 0 {
				toInsert := make([]model.DailyPrice, 0, len(bars))
				for _, bar := range bars {
					t, err := time.Parse("2006-01-02T15:04:05Z", bar.Timestamp)
					if err != nil {
						t, err = time.Parse("2006-01-02", bar.Timestamp)
						if err != nil {
							continue
						}
					}
					toInsert = append(toInsert, model.DailyPrice{
						Symbol:       symbol,
						Date:         t,
						ClosingPrice: bar.Close,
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

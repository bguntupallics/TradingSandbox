package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
)

// officialCloseDelay is how long after the close the official price is available.
// Our data plan withholds the last 15 minutes, and the closing auction prints
// slightly after the bell.
const officialCloseDelay = 20 * time.Minute

// MarketHours returns the regular hours of each trading day in a range, keyed by
// marketDate. Weekends and holidays are missing from the result.
func (s *PriceService) MarketHours(ctx context.Context, from, to time.Time) (map[time.Time]dto.MarketHoursDTO, error) {
	start, end := from.Format("2006-01-02"), to.Format("2006-01-02")
	key := start + ":" + end
	if cached, ok := s.hoursCache.Get(key); ok {
		return cached, nil
	}

	body, err := s.doGet(ctx, "/market-hours?start="+start+"&end="+end)
	if err != nil {
		return nil, err
	}
	var days []struct{ Date, Open, Close string }
	if err := json.Unmarshal(body, &days); err != nil {
		return nil, err
	}
	hours := make(map[time.Time]dto.MarketHoursDTO, len(days))
	for _, d := range days {
		open, err := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Open, nyLoc)
		if err != nil {
			return nil, err
		}
		closing, err := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Close, nyLoc)
		if err != nil {
			return nil, err
		}
		hours[marketDate(open)] = dto.MarketHoursDTO{Open: open, Close: closing}
	}
	s.hoursCache.Set(key, hours)
	return hours, nil
}

// LatestSession returns the most recent trading session to have started, and
// whether it is still going. Before the open, that's the previous trading day's.
func (s *PriceService) LatestSession(ctx context.Context, now time.Time) (session dto.MarketHoursDTO, open bool) {
	today := marketDate(now)
	hours, err := s.MarketHours(ctx, today.AddDate(0, 0, -10), today)
	if err != nil || len(hours) == 0 {
		slog.Warn("market hours unavailable, assuming regular ones", "err", err)
		hours = nil
	}
	for d := today; ; d = d.AddDate(0, 0, -1) {
		if start, end, ok := sessionOn(d, hours); ok && !now.Before(start) {
			return dto.MarketHoursDTO{Open: start, Close: end}, now.Before(end)
		}
		if d.Before(today.AddDate(0, 0, -10)) {
			hours = nil // nothing found; weekdays always match
		}
	}
}

// officialCloses returns a symbol's official closing prices, adjusted for splits,
// by marketDate. Today's is only the latest price until the market has closed.
func (s *PriceService) officialCloses(ctx context.Context, symbol string, from, to time.Time) (map[time.Time]decimal.Decimal, error) {
	// The end date is exclusive of that day's bar, so ask for one more day
	body, err := s.doGet(ctx, fmt.Sprintf("/bars/%s?start_date=%s&end_date=%s&timeframe=1Day&feed=sip",
		symbol, from.Format("2006-01-02"), to.AddDate(0, 0, 1).Format("2006-01-02")))
	if err != nil {
		return nil, err
	}
	var data dto.BarDataDTO
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	closes := make(map[time.Time]decimal.Decimal, len(data.Bars[symbol]))
	for _, bar := range data.Bars[symbol] {
		t, err := time.Parse(time.RFC3339, bar.Timestamp)
		if err != nil {
			return nil, err
		}
		closes[marketDate(t)] = decimal.NewFromFloat(bar.Close)
	}
	return closes, nil
}

// StockDay returns the official closes around a date, adjusted for splits.
func (s *PriceService) StockDay(ctx context.Context, symbol string, date time.Time) (*dto.StockDayDTO, error) {
	hours, err := s.MarketHours(ctx, date, date)
	if err != nil {
		return nil, err
	}
	day := &dto.StockDayDTO{}
	final := true // whether the day's own bar is complete
	if h, ok := hours[date]; ok {
		day.Hours = &h
		final = time.Now().After(h.Close.Add(officialCloseDelay))
	}

	key := fmt.Sprintf("%s:%s:%t", symbol, date.Format("2006-01-02"), final)
	if cached, ok := s.dayCache.Get(key); ok {
		return cached, nil
	}

	// Ten days back spans any run of weekends and holidays
	closes, err := s.officialCloses(ctx, symbol, date.AddDate(0, 0, -10), date)
	if err != nil {
		return nil, err
	}
	for d := date.AddDate(0, 0, -10); d.Before(date); d = d.AddDate(0, 0, 1) {
		if price, ok := closes[d]; ok {
			day.PreviousClose = &price
		}
	}
	if price, ok := closes[date]; ok && final {
		day.Close = &price
	}
	s.dayCache.Set(key, day)
	return day, nil
}

// fullHistory returns closing prices since a stock's first trading day.
func (s *PriceService) fullHistory(ctx context.Context, symbol string) ([]dto.PriceDataDTO, error) {
	body, err := s.doGet(ctx, "/full-history/"+symbol)
	if err != nil {
		return nil, err
	}
	var days []struct {
		Timestamp string
		Close     float64
	}
	if err := json.Unmarshal(body, &days); err != nil {
		return nil, err
	}
	result := make([]dto.PriceDataDTO, 0, len(days))
	for _, d := range days {
		t, err := time.Parse(time.RFC3339, d.Timestamp)
		if err != nil {
			return nil, err
		}
		result = append(result, dto.PriceDataDTO{
			Symbol:       symbol,
			Timestamp:    d.Timestamp,
			DateLabel:    t.In(nyLoc).Format("Jan 2, 2006"),
			ClosingPrice: decimal.NewFromFloat(d.Close),
		})
	}
	return result, nil
}

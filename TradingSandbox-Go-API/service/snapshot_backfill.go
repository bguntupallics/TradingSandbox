package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

// reconcileTolerance absorbs rounding when comparing a replayed portfolio with
// the real one.
var reconcileTolerance = decimal.RequireFromString("0.05")

// FillMissingDays stores a daily snapshot for each trading day that has none,
// for example because the server was down. It replays the user's own trades up to
// that day and values them at that day's close, and never changes stored days.
func (s *SnapshotService) FillMissingDays(ctx context.Context) {
	rows, err := s.snapshotRepo.FindAllPositions(ctx)
	if err != nil {
		slog.Error("failed to load portfolios to fill missing days", "err", err)
		return
	}
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].UserID == rows[start].UserID {
			end++
		}
		filled, err := s.fillMissingDays(ctx, rows[start:end])
		if err != nil {
			slog.Error("failed to fill missing days", "userID", rows[start].UserID, "err", err)
		} else if filled > 0 {
			slog.Info("filled missing portfolio days", "userID", rows[start].UserID, "days", filled)
		}
		start = end
	}
}

func (s *SnapshotService) fillMissingDays(ctx context.Context, positions []model.Position) (int, error) {
	userID := positions[0].UserID
	trades, err := s.tradeRepo.FindByUserAll(ctx, userID)
	if err != nil || len(trades) == 0 {
		return 0, err
	}
	for i, j := 0, len(trades)-1; i < j; i, j = i+1, j-1 { // oldest first
		trades[i], trades[j] = trades[j], trades[i]
	}
	if !reconciles(trades, positions) {
		slog.Warn("not filling missing days: trades don't add up to the current portfolio", "userID", userID)
		return 0, nil
	}

	firstDay, today := marketDate(trades[0].ExecutedAt), marketDate(time.Now())
	snaps, err := s.snapshotRepo.FindByUserAfterDate(ctx, userID, firstDay)
	if err != nil {
		return 0, err
	}
	stored := make(map[time.Time]bool, len(snaps))
	for _, snap := range snaps {
		stored[marketDateOf(snap.SnapshotDate)] = true
	}
	var missing []time.Time
	for d := firstDay; d.Before(today); d = d.AddDate(0, 0, 1) {
		if !isWeekend(d) && !stored[d] {
			missing = append(missing, d)
		}
	}
	if len(missing) == 0 {
		return 0, nil
	}

	closes := map[string]map[time.Time]decimal.Decimal{}
	for _, t := range trades {
		if closes[t.Symbol] != nil {
			continue
		}
		if closes[t.Symbol], err = s.priceSvc.dailyCloses(ctx, t.Symbol, missing[0], missing[len(missing)-1]); err != nil {
			return 0, err
		}
	}

	filled := 0
	for _, v := range replayTrades(trades, missing, closes) {
		if err := s.snapshotRepo.InsertMissing(ctx, &model.PortfolioSnapshot{
			UserID: userID, SnapshotDate: v.at, TotalValue: v.cash.Add(v.holdings), CashBalance: v.cash, HoldingsValue: v.holdings,
		}); err != nil {
			return filled, err
		}
		filled++
	}
	return filled, nil
}

// marketDateOf normalizes a DATE read from Postgres for use as a map key.
func marketDateOf(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
}

// ledger is a portfolio rebuilt from trades.
type ledger struct {
	cash   decimal.Decimal
	shares map[string]decimal.Decimal
}

func newLedger() *ledger {
	return &ledger{cash: initialBalance, shares: map[string]decimal.Decimal{}}
}

func (l *ledger) apply(t model.Trade) {
	cost, qty := t.TotalCost, t.Quantity
	if t.Type == "SELL" {
		cost, qty = cost.Neg(), qty.Neg()
	}
	l.cash = l.cash.Sub(cost)
	l.shares[t.Symbol] = l.shares[t.Symbol].Add(qty)
}

// reconciles reports whether replaying every trade gives the current portfolio.
// If not, the trade history is incomplete and can't be used to rebuild the past.
func reconciles(trades []model.Trade, positions []model.Position) bool {
	l := newLedger()
	for _, t := range trades {
		l.apply(t)
	}
	near := func(a, b decimal.Decimal) bool { return a.Sub(b).Abs().LessThanOrEqual(reconcileTolerance) }
	for _, p := range positions {
		if p.Symbol != nil {
			if !near(l.shares[*p.Symbol], *p.Quantity) {
				return false
			}
			delete(l.shares, *p.Symbol)
		}
	}
	for _, qty := range l.shares {
		if !near(qty, decimal.Zero) {
			return false
		}
	}
	return near(l.cash, positions[0].CashBalance.Add(positions[0].ReservedCash))
}

// replayTrades values the portfolio at the close of each day, given trades oldest
// first. Days without a close for every held symbol (such as holidays) are skipped.
func replayTrades(trades []model.Trade, days []time.Time, closes map[string]map[time.Time]decimal.Decimal) []portfolioValue {
	var values []portfolioValue
	l := newLedger()
	next := 0
days:
	for _, day := range days {
		for next < len(trades) && !marketDate(trades[next].ExecutedAt).After(day) {
			l.apply(trades[next])
			next++
		}
		value := portfolioValue{at: day, cash: l.cash}
		for symbol, qty := range l.shares {
			if qty.Abs().LessThanOrEqual(decimal.Zero) {
				continue
			}
			price, ok := closes[symbol][day]
			if !ok {
				continue days
			}
			value.holdings = value.holdings.Add(qty.Mul(price))
		}
		values = append(values, value)
	}
	return values
}

// dailyCloses returns a symbol's split-adjusted closing prices by market date.
func (s *PriceService) dailyCloses(ctx context.Context, symbol string, from, to time.Time) (map[time.Time]decimal.Decimal, error) {
	// The end date is exclusive of that day's bar, so ask for one more day
	bars, err := s.fetchBars(ctx, symbol, "1Day", from.Format("2006-01-02"), to.AddDate(0, 0, 1).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	closes := make(map[time.Time]decimal.Decimal, len(bars))
	for _, bar := range bars {
		t, err := time.Parse(time.RFC3339, bar.Timestamp)
		if err != nil {
			return nil, err
		}
		closes[marketDate(t)] = decimal.NewFromFloat(bar.Close)
	}
	return closes, nil
}

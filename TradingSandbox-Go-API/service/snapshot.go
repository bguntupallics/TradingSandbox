package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

// pointRetention is how long intraday values are kept. Only the 1D and 1W charts
// use them; longer periods read the daily snapshots.
const pointRetention = 10 * 24 * time.Hour

// closeGrace is how long after the close the closing value may be recorded.
const closeGrace = 5 * time.Minute

// AllTime is the number of days that asks GetHistory for everything.
const AllTime = 9999

// SnapshotService stores portfolio values as they happen and serves them back as
// history. Past values always come from storage: recomputing them from current
// holdings would show what today's portfolio used to be worth, not what the
// user's portfolio was worth. Only the most recent value is computed live.
type SnapshotService struct {
	snapshotRepo *repo.PortfolioSnapshotRepo
	userRepo     *repo.UserRepo
	tradeRepo    *repo.TradeRepo
	priceSvc     *PriceService
}

func NewSnapshotService(
	snapshotRepo *repo.PortfolioSnapshotRepo,
	userRepo *repo.UserRepo,
	tradeRepo *repo.TradeRepo,
	priceSvc *PriceService,
) *SnapshotService {
	return &SnapshotService{
		snapshotRepo: snapshotRepo,
		userRepo:     userRepo,
		tradeRepo:    tradeRepo,
		priceSvc:     priceSvc,
	}
}

// portfolioValue is what a portfolio was worth at a moment in time. Cash includes
// money set aside for queued buys, which still belongs to the user.
type portfolioValue struct {
	at       time.Time
	cash     decimal.Decimal
	holdings decimal.Decimal
}

func (v portfolioValue) toDTO(date string) dto.PortfolioSnapshotDTO {
	return dto.PortfolioSnapshotDTO{
		Date:          date,
		TotalValue:    v.cash.Add(v.holdings),
		CashBalance:   v.cash,
		HoldingsValue: v.holdings,
	}
}

// marketDate returns the Eastern Time calendar date of t as midnight UTC, the
// form in which Postgres DATE columns are read and written.
func marketDate(t time.Time) time.Time {
	et := t.In(nyLoc)
	return time.Date(et.Year(), et.Month(), et.Day(), 0, 0, 0, 0, time.UTC)
}

// marketTime returns the given Eastern Time clock time on a marketDate.
func marketTime(date time.Time, hour, min int) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), hour, min, 0, 0, nyLoc)
}

func isWeekend(date time.Time) bool {
	return date.Weekday() == time.Saturday || date.Weekday() == time.Sunday
}

// --- Recording ---

// TakeSnapshot stores a user's value after a trade as an intraday point. If they
// sold everything it is also the day's final value; otherwise the end-of-day job
// stores that.
func (s *SnapshotService) TakeSnapshot(ctx context.Context, user *model.User) error {
	positions, err := s.snapshotRepo.FindPositions(ctx, user.ID)
	if err != nil {
		return err
	}
	value, err := s.valueStrict(ctx, positions, map[string]decimal.Decimal{})
	if err == nil {
		err = s.storePoint(ctx, user.ID, value)
	}
	if err == nil && value.holdings.IsZero() {
		err = s.storeDaily(ctx, user.ID, value)
	}
	if err != nil {
		slog.Warn("portfolio snapshot failed", "userID", user.ID, "err", err)
	}
	return err
}

// SnapshotAllUsersWithHoldings stores every portfolio's value at today's official
// close. Portfolios it can't value are left for FillMissingDays.
func (s *SnapshotService) SnapshotAllUsersWithHoldings(ctx context.Context) {
	now := time.Now()
	session, open := s.priceSvc.LatestSession(ctx, now)
	if open || !marketDate(session.Open).Equal(marketDate(now)) {
		slog.Info("no market session ended today, skipping daily portfolio values")
	} else {
		rows, err := s.snapshotRepo.FindAllPositions(ctx)
		if err != nil {
			slog.Error("failed to load portfolios", "err", err)
			return
		}
		recordAll(rows, "daily", func(userID int64, positions []model.Position) error {
			value, _, err := s.closingValue(ctx, positions, session)
			if err != nil {
				return err
			}
			return s.storeDaily(ctx, userID, value)
		})
	}
	if err := s.snapshotRepo.DeletePointsBefore(ctx, now.Add(-pointRetention)); err != nil {
		slog.Error("failed to prune intraday portfolio values", "err", err)
	}
}

// RecordIntradayValues stores an intraday value for every portfolio.
func (s *SnapshotService) RecordIntradayValues(ctx context.Context) {
	rows, err := s.snapshotRepo.FindAllPositions(ctx)
	if err != nil {
		slog.Error("failed to load portfolios", "err", err)
		return
	}
	prices := s.currentPrices(ctx, rows)
	recordAll(rows, "intraday", func(userID int64, positions []model.Position) error {
		value, err := s.valueStrict(ctx, positions, prices)
		if err != nil {
			return err
		}
		return s.storePoint(ctx, userID, value)
	})
}

// recordAll calls record once per user, given positions ordered by user.
func recordAll(rows []model.Position, kind string, record func(int64, []model.Position) error) {
	recorded, skipped := 0, 0
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].UserID == rows[start].UserID {
			end++
		}
		userID := rows[start].UserID
		if err := record(userID, rows[start:end]); err != nil {
			skipped++
			slog.Error("failed to record portfolio value", "kind", kind, "userID", userID, "err", err)
		} else {
			recorded++
		}
		start = end
	}
	slog.Info("portfolio values recorded", "users", recorded, "skipped", skipped, "kind", kind)
}

// currentPrices looks up every held symbol at once. Any it can't get are left out
// for valueStrict to look up one at a time.
func (s *SnapshotService) currentPrices(ctx context.Context, positions []model.Position) map[string]decimal.Decimal {
	prices := map[string]decimal.Decimal{}
	seen := map[string]bool{}
	var symbols []string
	for _, p := range positions {
		if p.Symbol != nil && !seen[*p.Symbol] {
			seen[*p.Symbol] = true
			symbols = append(symbols, *p.Symbol)
		}
	}
	if len(symbols) == 0 {
		return prices
	}
	trades, err := s.priceSvc.GetLatestTrades(ctx, symbols)
	if err != nil {
		slog.Warn("batch price lookup failed", "symbols", len(symbols), "err", err)
		return prices
	}
	for symbol, trade := range trades {
		prices[symbol] = decimal.NewFromFloat(trade.Price)
	}
	return prices
}

// valueStrict values a portfolio, failing if any price is unavailable. A gap in
// the history is carried forward when read; a guessed value would be permanent.
// prices is a cache shared between calls.
func (s *SnapshotService) valueStrict(ctx context.Context, positions []model.Position, prices map[string]decimal.Decimal) (portfolioValue, error) {
	if len(positions) == 0 {
		return portfolioValue{}, ErrNotFound
	}
	value := portfolioValue{cash: positions[0].CashBalance.Add(positions[0].ReservedCash)}
	for _, p := range positions {
		if p.Symbol == nil {
			continue
		}
		price, ok := prices[*p.Symbol]
		if !ok {
			var err error
			if price, err = s.priceSvc.GetLatestPrice(ctx, *p.Symbol); err != nil {
				return portfolioValue{}, fmt.Errorf("no price for %s: %w", *p.Symbol, err)
			}
			prices[*p.Symbol] = price
		}
		value.holdings = value.holdings.Add(p.Quantity.Mul(price))
	}
	value.at = time.Now()
	return value, nil
}

func (s *SnapshotService) storePoint(ctx context.Context, userID int64, v portfolioValue) error {
	return s.snapshotRepo.InsertPoint(ctx, &model.PortfolioValuePoint{
		UserID: userID, RecordedAt: v.at, TotalValue: v.cash.Add(v.holdings), CashBalance: v.cash, HoldingsValue: v.holdings,
	})
}

func (s *SnapshotService) storeDaily(ctx context.Context, userID int64, v portfolioValue) error {
	return s.snapshotRepo.Upsert(ctx, &model.PortfolioSnapshot{
		UserID: userID, SnapshotDate: marketDate(v.at), TotalValue: v.cash.Add(v.holdings), CashBalance: v.cash, HoldingsValue: v.holdings,
	})
}

// --- Reading ---

// liveValue computes a user's value right now, using average cost for any
// holding whose price is unavailable.
func (s *SnapshotService) liveValue(ctx context.Context, userID int64) (portfolioValue, error) {
	positions, err := s.snapshotRepo.FindPositions(ctx, userID)
	if err != nil {
		return portfolioValue{}, err
	}
	if len(positions) == 0 {
		return portfolioValue{}, ErrNotFound
	}
	value := portfolioValue{cash: positions[0].CashBalance.Add(positions[0].ReservedCash)}
	for _, p := range positions {
		if p.Symbol == nil {
			continue
		}
		price, err := s.priceSvc.GetLatestPrice(ctx, *p.Symbol)
		if err != nil {
			price = *p.AverageCost
		}
		value.holdings = value.holdings.Add(p.Quantity.Mul(price))
	}
	value.at = time.Now()
	return value, nil
}

// closingValue values a portfolio at a finished session's official closing prices.
// Positions can't change after the close, because orders are queued. It also
// returns the closing price of each symbol that hasn't traded since.
func (s *SnapshotService) closingValue(ctx context.Context, positions []model.Position, session dto.MarketHoursDTO) (portfolioValue, map[string]decimal.Decimal, error) {
	if len(positions) == 0 {
		return portfolioValue{}, nil, ErrNotFound
	}
	value := portfolioValue{at: session.Close, cash: positions[0].CashBalance.Add(positions[0].ReservedCash)}
	unchanged := map[string]decimal.Decimal{}
	for _, p := range positions {
		if p.Symbol == nil {
			continue
		}
		day, err := s.priceSvc.StockDay(ctx, *p.Symbol, marketDate(session.Open))
		if err != nil {
			return portfolioValue{}, nil, err
		}
		if day.Close == nil {
			return portfolioValue{}, nil, fmt.Errorf("no official close for %s yet", *p.Symbol)
		}
		value.holdings = value.holdings.Add(p.Quantity.Mul(*day.Close))

		if trade, err := s.priceSvc.GetLatestTrade(ctx, *p.Symbol); err == nil {
			if at, err := time.Parse(time.RFC3339, trade.Timestamp); err == nil && at.After(session.Close) {
				continue
			}
		}
		unchanged[*p.Symbol] = *day.Close
	}
	return value, unchanged, nil
}

// lastClose returns a user's value at the end of the latest session, or nil while
// the market is open. Until official closes are out it uses the value recorded as
// the market closed.
func (s *SnapshotService) lastClose(ctx context.Context, userID int64) (*portfolioValue, map[string]decimal.Decimal, error) {
	session, open := s.priceSvc.LatestSession(ctx, time.Now())
	if open {
		return nil, nil, nil
	}
	positions, err := s.snapshotRepo.FindPositions(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	value, unchanged, err := s.closingValue(ctx, positions, session)
	if err == nil {
		return &value, unchanged, nil
	}

	points, pointsErr := s.snapshotRepo.FindPointsSince(ctx, userID, session.Close)
	if pointsErr != nil {
		return nil, nil, pointsErr
	}
	recorded := recordedClose(points, session)
	if recorded == nil {
		slog.Warn("no closing value available", "userID", userID, "err", err)
	}
	return recorded, nil, nil
}

// recordedClose picks the value recorded just after a session's close, or failing
// that the last one before it.
func recordedClose(points []model.PortfolioValuePoint, session dto.MarketHoursDTO) *portfolioValue {
	var best *portfolioValue
	for _, p := range points {
		if p.RecordedAt.Before(session.Open) || p.RecordedAt.After(session.Close.Add(closeGrace)) {
			continue
		}
		best = &portfolioValue{at: session.Close, cash: p.CashBalance, holdings: p.HoldingsValue}
		if !p.RecordedAt.Before(session.Close) {
			break
		}
	}
	return best
}

// currentValue is where a user's history ends: their live value while the market is
// open, otherwise their value at the last close.
func (s *SnapshotService) currentValue(ctx context.Context, userID int64) (portfolioValue, error) {
	closed, _, err := s.lastClose(ctx, userID)
	if err != nil {
		return portfolioValue{}, err
	}
	if closed != nil {
		return *closed, nil
	}
	return s.liveValue(ctx, userID)
}

// GetClose returns what is needed to separate after-hours moves from a user's
// portfolio value, or nil while the market is open.
func (s *SnapshotService) GetClose(ctx context.Context, username string) (*dto.PortfolioCloseDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}
	value, unchanged, err := s.lastClose(ctx, user.ID)
	if err != nil || value == nil {
		return nil, err
	}
	result := &dto.PortfolioCloseDTO{Value: value.cash.Add(value.holdings), UnchangedPrices: unchanged}

	now := time.Now()
	today := marketDate(now)
	if hours, err := s.priceSvc.MarketHours(ctx, today, today); err == nil {
		h, ok := hours[today]
		result.PreMarket = ok && now.Before(h.Open)
	}
	return result, nil
}

// GetHistory returns one value per day for the last `days` days, ending with
// the current value. Days without a snapshot carry the previous one forward.
// AllTime starts the day before the user's first trade, showing what they began with.
func (s *SnapshotService) GetHistory(ctx context.Context, username string, days int) ([]dto.PortfolioSnapshotDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	current, err := s.currentValue(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	today := marketDate(current.at)

	// History is seeded five years back, so don't draw a flat line before that.
	start := today.AddDate(0, 0, -days)
	if earliest := today.AddDate(-5, 0, 0); start.Before(earliest) {
		start = earliest
	}
	if days >= AllTime {
		start = today.AddDate(0, 0, -30) // nothing bought yet: a short flat line
		first, err := s.tradeRepo.FirstTradeTime(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		if first != nil {
			start = marketDate(*first).AddDate(0, 0, -1)
		}
	}

	stored, err := s.dailyValues(ctx, user.ID, start, today, nil)
	if err != nil {
		return nil, err
	}

	var slots []time.Time
	for d := start; d.Before(today); d = d.AddDate(0, 0, 1) {
		slots = append(slots, marketTime(d, 16, 0))
	}
	result := make([]dto.PortfolioSnapshotDTO, 0, len(slots)+1)
	for _, v := range carryForward(stored, slots) {
		result = append(result, v.toDTO(v.at.Format("2006-01-02")))
	}
	return append(result, current.toDTO(today.Format("2006-01-02"))), nil
}

// GetIntradayHistory returns stored values for the 1D (days=1) and 1W (days=7)
// charts, ending with the current value. 1D is every value recorded in the latest
// session, one a minute, starting from the value carried into the open. 1W is sampled hourly on
// trading days.
func (s *SnapshotService) GetIntradayHistory(ctx context.Context, username string, days int) ([]dto.PortfolioSnapshotDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	current, err := s.currentValue(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	today := marketDate(current.at)
	start := today
	if days > 1 {
		start = today.AddDate(0, 0, -days)
	}

	hours, err := s.priceSvc.MarketHours(ctx, start, today)
	if err != nil {
		slog.Warn("market hours unavailable, assuming regular ones", "err", err)
	}

	daily, err := s.dailyValues(ctx, user.ID, start, today, hours)
	if err != nil {
		return nil, err
	}
	points, err := s.snapshotRepo.FindPointsSince(ctx, user.ID, marketTime(start, 9, 30))
	if err != nil {
		return nil, err
	}
	points = duringSessions(points, hours) // the daily values cover the closes
	stored := mergeValues(daily, points)

	var slots []time.Time
	if days > 1 {
		slots = weekSlots(start, current.at, hours)
	} else {
		slots = daySlots(today, current.at, points, hours)
	}

	result := make([]dto.PortfolioSnapshotDTO, 0, len(slots)+1)
	for _, v := range carryForward(stored, slots) {
		result = append(result, v.toDTO(v.at.In(nyLoc).Format(time.RFC3339)))
	}
	return append(result, current.toDTO(current.at.In(nyLoc).Format(time.RFC3339))), nil
}

// dailyValues loads the daily snapshots in [start, today), preceded by the latest
// earlier one, each timed at that day's close.
func (s *SnapshotService) dailyValues(ctx context.Context, userID int64, start, today time.Time, hours map[time.Time]dto.MarketHoursDTO) ([]portfolioValue, error) {
	snaps, err := s.snapshotRepo.FindByUserAfterDate(ctx, userID, start)
	if err != nil {
		return nil, err
	}
	previous, err := s.snapshotRepo.FindLatestBefore(ctx, userID, start)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		snaps = append([]model.PortfolioSnapshot{*previous}, snaps...)
	}

	values := make([]portfolioValue, 0, len(snaps))
	for _, snap := range snaps {
		if !snap.SnapshotDate.Before(today) {
			break
		}
		at := marketTime(snap.SnapshotDate, 16, 0)
		if h, ok := hours[marketDateOf(snap.SnapshotDate)]; ok {
			at = h.Close
		}
		values = append(values, portfolioValue{
			at: at, cash: snap.CashBalance, holdings: snap.HoldingsValue,
		})
	}
	return values, nil
}

// mergeValues combines daily snapshots and intraday points in time order.
func mergeValues(daily []portfolioValue, points []model.PortfolioValuePoint) []portfolioValue {
	merged := make([]portfolioValue, 0, len(daily)+len(points))
	i := 0
	for _, p := range points {
		for i < len(daily) && daily[i].at.Before(p.RecordedAt) {
			merged = append(merged, daily[i])
			i++
		}
		merged = append(merged, portfolioValue{at: p.RecordedAt, cash: p.CashBalance, holdings: p.HoldingsValue})
	}
	return append(merged, daily[i:]...)
}

// carryForward returns the value at each slot: the latest stored value at or
// before it, or the starting balance if nothing had been stored yet. Both inputs
// must be in time order.
func carryForward(stored []portfolioValue, slots []time.Time) []portfolioValue {
	result := make([]portfolioValue, 0, len(slots))
	current := portfolioValue{cash: initialBalance}
	i := 0
	for _, slot := range slots {
		for i < len(stored) && !stored[i].at.After(slot) {
			current = stored[i]
			i++
		}
		result = append(result, portfolioValue{at: slot, cash: current.cash, holdings: current.holdings})
	}
	return result
}

// sessionOn returns when the market opens and closes on a date, or false if it
// doesn't open. Without a calendar it assumes 9:30 to 4:00 on weekdays.
func sessionOn(date time.Time, hours map[time.Time]dto.MarketHoursDTO) (open, closing time.Time, ok bool) {
	if hours == nil {
		return marketTime(date, 9, 30), marketTime(date, 16, 0), !isWeekend(date)
	}
	h, ok := hours[date]
	return h.Open, h.Close, ok
}

// duringSessions drops points recorded at or after the close.
func duringSessions(points []model.PortfolioValuePoint, hours map[time.Time]dto.MarketHoursDTO) []model.PortfolioValuePoint {
	kept := make([]model.PortfolioValuePoint, 0, len(points))
	for _, p := range points {
		if _, closing, ok := sessionOn(marketDate(p.RecordedAt), hours); ok && p.RecordedAt.Before(closing) {
			kept = append(kept, p)
		}
	}
	return kept
}

// daySlots returns today's open followed by the time of each value recorded during
// the session.
func daySlots(today, now time.Time, points []model.PortfolioValuePoint, hours map[time.Time]dto.MarketHoursDTO) []time.Time {
	open, _, ok := sessionOn(today, hours)
	if !ok || now.Before(open) {
		return nil
	}
	slots := []time.Time{open}
	for _, p := range points {
		if p.RecordedAt.After(open) {
			slots = append(slots, p.RecordedAt)
		}
	}
	return slots
}

// weekSlots returns hourly times during each trading day from start until just
// before now.
func weekSlots(start, now time.Time, hours map[time.Time]dto.MarketHoursDTO) []time.Time {
	var slots []time.Time
	for d := start; !d.After(marketDate(now)); d = d.AddDate(0, 0, 1) {
		open, closing, ok := sessionOn(d, hours)
		if !ok {
			continue
		}
		for t := open; t.Before(closing); t = t.Add(time.Hour) {
			slots = append(slots, t)
		}
		slots = append(slots, closing)
	}
	for len(slots) > 0 && !slots[len(slots)-1].Before(now) {
		slots = slots[:len(slots)-1]
	}
	return slots
}

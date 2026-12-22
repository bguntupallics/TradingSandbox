package service

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type SnapshotService struct {
	snapshotRepo *repo.PortfolioSnapshotRepo
	holdingRepo  *repo.HoldingRepo
	userRepo     *repo.UserRepo
	tradeRepo    *repo.TradeRepo
	priceSvc     *PriceService
}

func NewSnapshotService(
	snapshotRepo *repo.PortfolioSnapshotRepo,
	holdingRepo *repo.HoldingRepo,
	userRepo *repo.UserRepo,
	tradeRepo *repo.TradeRepo,
	priceSvc *PriceService,
) *SnapshotService {
	return &SnapshotService{
		snapshotRepo: snapshotRepo,
		holdingRepo:  holdingRepo,
		userRepo:     userRepo,
		tradeRepo:    tradeRepo,
		priceSvc:     priceSvc,
	}
}

func (s *SnapshotService) TakeSnapshot(ctx context.Context, user *model.User) error {
	holdings, err := s.holdingRepo.FindByUser(ctx, user.ID)
	if err != nil {
		return err
	}

	holdingsValue := decimal.Zero
	for _, h := range holdings {
		trade, err := s.priceSvc.GetLatestTrade(ctx, h.Symbol)
		if err != nil || trade == nil {
			// Use average cost as fallback
			holdingsValue = holdingsValue.Add(h.Quantity.Mul(h.AverageCost))
			continue
		}
		price := decimal.NewFromFloat(trade.Price)
		holdingsValue = holdingsValue.Add(h.Quantity.Mul(price))
	}

	totalValue := user.CashBalance.Add(holdingsValue)
	now := time.Now()

	snap := &model.PortfolioSnapshot{
		UserID:        user.ID,
		SnapshotDate:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()),
		TotalValue:    totalValue,
		CashBalance:   user.CashBalance,
		HoldingsValue: holdingsValue,
	}

	return s.snapshotRepo.Upsert(ctx, snap)
}

func (s *SnapshotService) GetHistory(ctx context.Context, username string, days int) ([]dto.PortfolioSnapshotDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	now := time.Now()
	initialBalance := decimal.NewFromFloat(100000.00)

	// Determine the start of the requested window.
	var windowStart time.Time
	if days > 0 {
		windowStart = now.AddDate(0, 0, -days)
	}

	// Find when the user first traded to know where the $100k flat line ends.
	firstTrade, _ := s.tradeRepo.FindFirstTradeTime(ctx, user.ID)

	// If the user has never traded, return a flat line at $100k with
	// evenly-spaced date labels so the x-axis reflects the time window.
	if firstTrade == nil {
		start := windowStart
		if days <= 0 {
			start = now.AddDate(0, 0, -30)
		}
		return fillFlatLine(start, now, initialBalance), nil
	}

	var snaps []model.PortfolioSnapshot
	if days <= 0 {
		snaps, err = s.snapshotRepo.FindByUserAll(ctx, user.ID)
	} else {
		snaps, err = s.snapshotRepo.FindByUserAfterDate(ctx, user.ID, windowStart)
	}
	if err != nil {
		return nil, err
	}

	result := make([]dto.PortfolioSnapshotDTO, 0, len(snaps)+10)

	// Backfill a $100k flat line from the window start up to the day before
	// the first real data point, with evenly-spaced labels.
	firstDataDate := *firstTrade
	if len(snaps) > 0 && snaps[0].SnapshotDate.Before(firstDataDate) {
		firstDataDate = snaps[0].SnapshotDate
	}

	if days > 0 && firstDataDate.After(windowStart.AddDate(0, 0, 1)) {
		dayBefore := firstDataDate.AddDate(0, 0, -1)
		result = append(result, fillFlatLine(windowStart, dayBefore, initialBalance)...)
	}

	// Build a map of snapshot dates for quick lookup
	snapMap := make(map[string]dto.PortfolioSnapshotDTO, len(snaps))
	for _, snap := range snaps {
		key := snap.SnapshotDate.Format("2006-01-02")
		snapMap[key] = dto.PortfolioSnapshotDTO{
			Date:          key,
			TotalValue:    snap.TotalValue,
			CashBalance:   snap.CashBalance,
			HoldingsValue: snap.HoldingsValue,
		}
	}

	// Compute today's portfolio value for carry-forward to today
	todayDTO := dto.PortfolioSnapshotDTO{
		Date:        now.Format("2006-01-02"),
		CashBalance: user.CashBalance,
	}
	holdings, herr := s.holdingRepo.FindByUser(ctx, user.ID)
	if herr == nil {
		holdingsValue := decimal.Zero
		for _, h := range holdings {
			t, perr := s.priceSvc.GetLatestTrade(ctx, h.Symbol)
			if perr != nil || t == nil {
				holdingsValue = holdingsValue.Add(h.Quantity.Mul(h.AverageCost))
				continue
			}
			holdingsValue = holdingsValue.Add(h.Quantity.Mul(decimal.NewFromFloat(t.Price)))
		}
		todayDTO.TotalValue = user.CashBalance.Add(holdingsValue)
		todayDTO.HoldingsValue = holdingsValue
	}

	// Fill every day from the first data point to today,
	// carrying forward the last known snapshot value for missing days.
	var startDate time.Time
	if len(snaps) > 0 {
		startDate = snaps[0].SnapshotDate
	} else {
		startDate = now
	}

	last := dto.PortfolioSnapshotDTO{
		TotalValue: initialBalance, CashBalance: initialBalance, HoldingsValue: decimal.Zero,
	}
	today := now.Format("2006-01-02")
	for d := startDate; !d.After(now); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if s, ok := snapMap[key]; ok {
			last = s
		}
		if key == today {
			// Use live-computed value for today
			result = append(result, todayDTO)
		} else {
			result = append(result, dto.PortfolioSnapshotDTO{
				Date: key, TotalValue: last.TotalValue, CashBalance: last.CashBalance, HoldingsValue: last.HoldingsValue,
			})
		}
	}

	return result, nil
}

// fillFlatLine generates a data point for every day at the given value
// between start and end so the chart has a smooth, continuous line.
func fillFlatLine(start, end time.Time, value decimal.Decimal) []dto.PortfolioSnapshotDTO {
	var points []dto.PortfolioSnapshotDTO
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		points = append(points, dto.PortfolioSnapshotDTO{
			Date: d.Format("2006-01-02"), TotalValue: value, CashBalance: value, HoldingsValue: decimal.Zero,
		})
	}
	if len(points) == 0 {
		points = append(points, dto.PortfolioSnapshotDTO{
			Date: end.Format("2006-01-02"), TotalValue: value, CashBalance: value, HoldingsValue: decimal.Zero,
		})
	}
	return points
}

// GetBarBasedHistory computes portfolio value at each bar interval using
// market bar data for each held symbol. Works for any period (1D, 1W, etc.).
// Bars before the user's first trade are shown at the initial $100k balance.
func (s *SnapshotService) GetBarBasedHistory(ctx context.Context, username string, period dto.TimePeriod) ([]dto.PortfolioSnapshotDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	holdings, err := s.holdingRepo.FindByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	initialBalance := decimal.NewFromFloat(100000.00)
	cashBalance := user.CashBalance
	now := time.Now().In(nyLoc)

	// If no holdings, return a flat line at the initial balance
	if len(holdings) == 0 {
		if period.DaysBack == 1 {
			// Intraday: two endpoints at market open and now
			start := time.Date(now.Year(), now.Month(), now.Day(), 9, 30, 0, 0, nyLoc)
			return []dto.PortfolioSnapshotDTO{
				{Date: start.Format(time.RFC3339), TotalValue: initialBalance, CashBalance: initialBalance, HoldingsValue: decimal.Zero},
				{Date: now.Format(time.RFC3339), TotalValue: initialBalance, CashBalance: initialBalance, HoldingsValue: decimal.Zero},
			}, nil
		}
		// For multi-day periods, return a point per day
		start := now.AddDate(0, 0, -period.DaysBack)
		return fillFlatLine(start, now, initialBalance), nil
	}

	// Find when the user first traded.
	firstTrade, _ := s.tradeRepo.FindFirstTradeTime(ctx, user.ID)

	// Fetch bars for each held symbol
	symbolBars := make(map[string]map[string]decimal.Decimal)
	allTimestamps := make(map[string]bool)

	for _, h := range holdings {
		bars, err := s.priceSvc.FindByPeriod(ctx, h.Symbol, period)
		if err != nil || len(bars) == 0 {
			continue
		}
		priceMap := make(map[string]decimal.Decimal, len(bars))
		for _, bar := range bars {
			priceMap[bar.Timestamp] = bar.ClosingPrice
			allTimestamps[bar.Timestamp] = true
		}
		symbolBars[h.Symbol] = priceMap
	}

	if len(allTimestamps) == 0 {
		// No bar data available
		holdingsValue := decimal.Zero
		for _, h := range holdings {
			t, err := s.priceSvc.GetLatestTrade(ctx, h.Symbol)
			if err != nil || t == nil {
				holdingsValue = holdingsValue.Add(h.Quantity.Mul(h.AverageCost))
				continue
			}
			holdingsValue = holdingsValue.Add(h.Quantity.Mul(decimal.NewFromFloat(t.Price)))
		}
		totalValue := cashBalance.Add(holdingsValue)
		return []dto.PortfolioSnapshotDTO{
			{Date: now.Format(time.RFC3339), TotalValue: totalValue, CashBalance: cashBalance, HoldingsValue: holdingsValue},
		}, nil
	}

	// Sort all timestamps chronologically
	timestamps := make([]string, 0, len(allTimestamps))
	for ts := range allTimestamps {
		timestamps = append(timestamps, ts)
	}
	sort.Strings(timestamps)

	// Build portfolio value at each timestamp using carry-forward prices.
	// For timestamps before the user's first trade, emit the initial $100k balance.
	result := make([]dto.PortfolioSnapshotDTO, 0, len(timestamps))
	lastPrice := make(map[string]decimal.Decimal)

	for _, ts := range timestamps {
		// If this bar is before the user's first trade, show flat $100k.
		if firstTrade != nil {
			barTime, parseErr := time.Parse(time.RFC3339, ts)
			if parseErr == nil && barTime.Before(*firstTrade) {
				result = append(result, dto.PortfolioSnapshotDTO{
					Date: ts, TotalValue: initialBalance, CashBalance: initialBalance, HoldingsValue: decimal.Zero,
				})
				continue
			}
		}

		holdingsValue := decimal.Zero
		for _, h := range holdings {
			if priceMap := symbolBars[h.Symbol]; priceMap != nil {
				if p, ok := priceMap[ts]; ok {
					lastPrice[h.Symbol] = p
				}
			}
			if p, ok := lastPrice[h.Symbol]; ok {
				holdingsValue = holdingsValue.Add(h.Quantity.Mul(p))
			} else {
				holdingsValue = holdingsValue.Add(h.Quantity.Mul(h.AverageCost))
			}
		}
		totalValue := cashBalance.Add(holdingsValue)
		result = append(result, dto.PortfolioSnapshotDTO{
			Date:          ts,
			TotalValue:    totalValue,
			CashBalance:   cashBalance,
			HoldingsValue: holdingsValue,
		})
	}

	return result, nil
}

func (s *SnapshotService) SnapshotAllUsersWithHoldings(ctx context.Context) {
	users, err := s.userRepo.FindUsersWithHoldings(ctx)
	if err != nil {
		slog.Error("failed to find users with holdings", "err", err)
		return
	}

	for _, user := range users {
		if err := s.TakeSnapshot(ctx, &user); err != nil {
			slog.Error("failed to take snapshot", "user", user.Username, "err", err)
		}
	}

	slog.Info("portfolio snapshots completed", "users", len(users))
}

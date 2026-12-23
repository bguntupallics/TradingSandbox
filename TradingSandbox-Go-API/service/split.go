package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type SplitService struct {
	holdingRepo      *repo.HoldingRepo
	tradeRepo        *repo.TradeRepo
	pendingOrderRepo *repo.PendingOrderRepo
	splitRepo        *repo.StockSplitRepo
	notifRepo        *repo.NotificationRepo
	dailyPriceRepo   *repo.DailyPriceRepo
	userRepo         *repo.UserRepo
	snapshotRepo     *repo.PortfolioSnapshotRepo
	priceSvc         *PriceService
}

func NewSplitService(
	holdingRepo *repo.HoldingRepo,
	tradeRepo *repo.TradeRepo,
	pendingOrderRepo *repo.PendingOrderRepo,
	splitRepo *repo.StockSplitRepo,
	notifRepo *repo.NotificationRepo,
	dailyPriceRepo *repo.DailyPriceRepo,
	userRepo *repo.UserRepo,
	snapshotRepo *repo.PortfolioSnapshotRepo,
	priceSvc *PriceService,
) *SplitService {
	return &SplitService{
		holdingRepo:      holdingRepo,
		tradeRepo:        tradeRepo,
		pendingOrderRepo: pendingOrderRepo,
		splitRepo:        splitRepo,
		notifRepo:        notifRepo,
		dailyPriceRepo:   dailyPriceRepo,
		userRepo:         userRepo,
		snapshotRepo:     snapshotRepo,
		priceSvc:         priceSvc,
	}
}

// ProcessSplits is the main entry point called by the scheduler.
func (s *SplitService) ProcessSplits(ctx context.Context) {
	slog.Info("starting stock split check")

	// 1. Get distinct symbols from holdings and trades
	holdingSymbols, err := s.holdingRepo.FindAllDistinctSymbols(ctx)
	if err != nil {
		slog.Error("failed to get holding symbols for split check", "err", err)
		return
	}
	tradeSymbols, err := s.tradeRepo.FindDistinctSymbols(ctx)
	if err != nil {
		slog.Error("failed to get trade symbols for split check", "err", err)
		return
	}

	// Union of both symbol sets
	symbolSet := make(map[string]bool)
	for _, sym := range holdingSymbols {
		symbolSet[sym] = true
	}
	for _, sym := range tradeSymbols {
		symbolSet[sym] = true
	}

	if len(symbolSet) == 0 {
		slog.Info("stock split check complete", "symbols", 0)
		return
	}

	symbols := make([]string, 0, len(symbolSet))
	for sym := range symbolSet {
		symbols = append(symbols, sym)
	}

	// 2. Call Python batch splits endpoint (3-day lookback)
	body, err := s.priceSvc.doPost(ctx, "/splits/batch?days=3", symbols)
	if err != nil {
		slog.Error("failed to fetch splits from python service", "err", err)
		return
	}

	var splitResp dto.BatchSplitResponseDTO
	if err := json.Unmarshal(body, &splitResp); err != nil {
		slog.Error("failed to parse splits response", "err", err)
		return
	}

	// 3. Process each split
	processed := 0
	for symbol, entries := range splitResp {
		for _, entry := range entries {
			splitDate, err := time.Parse("2006-01-02", entry.Date)
			if err != nil {
				slog.Warn("invalid split date", "symbol", symbol, "date", entry.Date, "err", err)
				continue
			}

			if splitDate.After(marketDate(time.Now())) {
				continue // announced but not effective yet
			}

			// Idempotency check
			already, err := s.splitRepo.IsProcessed(ctx, symbol, splitDate)
			if err != nil {
				slog.Error("failed to check split idempotency", "symbol", symbol, "err", err)
				continue
			}
			if already {
				slog.Debug("split already processed", "symbol", symbol, "date", entry.Date)
				continue
			}

			ratio := decimal.NewFromFloat(entry.Ratio)
			affectedUsers := s.applySplit(ctx, symbol, ratio)

			// Values recorded since the split used the old share count with the new price
			if err := s.snapshotRepo.DeletePointsForHolders(ctx, symbol, marketTime(splitDate, 0, 0)); err != nil {
				slog.Error("failed to clear intraday values for split", "symbol", symbol, "err", err)
			}

			// Record split in DB
			split := &model.StockSplit{
				Symbol:        symbol,
				SplitRatio:    ratio,
				SplitDate:     splitDate,
				ProcessedAt:   time.Now(),
				AffectedUsers: affectedUsers,
			}
			if err := s.splitRepo.Create(ctx, split); err != nil {
				slog.Error("failed to record stock split", "symbol", symbol, "err", err)
			}

			processed++
			slog.Info("processed stock split",
				"symbol", symbol,
				"ratio", entry.Ratio,
				"date", entry.Date,
				"affected_users", affectedUsers,
			)
		}
	}

	slog.Info("stock split check complete", "symbols_checked", len(symbols), "splits_processed", processed)
}

// applySplit adjusts holdings, trades, pending orders, and clears price cache for a split.
func (s *SplitService) applySplit(ctx context.Context, symbol string, ratio decimal.Decimal) int {
	affectedUserIDs := make(map[int64]bool)

	// 1. Adjust holdings: quantity *= ratio, average_cost /= ratio
	holdings, err := s.holdingRepo.FindAllBySymbol(ctx, symbol)
	if err != nil {
		slog.Error("failed to find holdings for split", "symbol", symbol, "err", err)
	}
	for _, h := range holdings {
		h.Quantity = h.Quantity.Mul(ratio)
		h.AverageCost = h.AverageCost.Div(ratio)
		if _, err := s.holdingRepo.UpdateDirect(ctx, &h); err != nil {
			slog.Error("failed to update holding for split", "id", h.ID, "err", err)
		}
		affectedUserIDs[h.UserID] = true
	}

	// 2. Adjust trades: quantity *= ratio, price_per_share /= ratio (total_cost unchanged)
	trades, err := s.tradeRepo.FindAllBySymbol(ctx, symbol)
	if err != nil {
		slog.Error("failed to find trades for split", "symbol", symbol, "err", err)
	}
	for _, t := range trades {
		newQty := t.Quantity.Mul(ratio)
		newPrice := t.PricePerShare.Div(ratio)
		if err := s.tradeRepo.UpdateSplitAdjustment(ctx, t.ID, newQty, newPrice); err != nil {
			slog.Error("failed to update trade for split", "id", t.ID, "err", err)
		}
		affectedUserIDs[t.UserID] = true
	}

	// 3. Adjust pending SELL orders: quantity *= ratio
	pendingSells, err := s.pendingOrderRepo.FindPendingSellsBySymbol(ctx, symbol)
	if err != nil {
		slog.Error("failed to find pending sells for split", "symbol", symbol, "err", err)
	}
	for _, o := range pendingSells {
		newQty := o.Quantity.Mul(ratio)
		if err := s.pendingOrderRepo.UpdateQuantity(ctx, o.ID, newQty); err != nil {
			slog.Error("failed to update pending order for split", "id", o.ID, "err", err)
		}
		affectedUserIDs[o.UserID] = true
	}

	// 4. Clear daily price cache for the symbol
	if err := s.dailyPriceRepo.DeleteBySymbol(ctx, symbol); err != nil {
		slog.Error("failed to clear daily prices for split", "symbol", symbol, "err", err)
	}

	// 5. Notify affected users
	desc := describeSplit(symbol, ratio)
	for userID := range affectedUserIDs {
		user, err := s.userRepo.FindByID(ctx, userID)
		if err != nil || user == nil {
			continue
		}
		n := &model.Notification{
			UserID:    user.ID,
			Type:      model.NotifStockSplit,
			Title:     "Stock Split: " + symbol,
			Message:   desc,
			IsRead:    false,
			CreatedAt: time.Now(),
		}
		if err := s.notifRepo.Create(ctx, n); err != nil {
			slog.Error("failed to create split notification", "user_id", userID, "err", err)
		}
	}

	return len(affectedUserIDs)
}

// describeSplit returns a human-readable description of a split.
func describeSplit(symbol string, ratio decimal.Decimal) string {
	// Forward split: ratio > 1 (e.g., 4:1)
	// Reverse split: ratio < 1 (e.g., 1:10 → ratio = 0.1)
	if ratio.GreaterThan(decimal.NewFromInt(1)) {
		return fmt.Sprintf("%s executed a %s-for-1 stock split. Your share count has been multiplied and cost basis adjusted accordingly.", symbol, ratio.StringFixed(0))
	}
	// Reverse split
	inverse := decimal.NewFromInt(1).Div(ratio)
	return fmt.Sprintf("%s executed a 1-for-%s reverse stock split. Your share count and cost basis have been adjusted accordingly.", symbol, inverse.StringFixed(0))
}

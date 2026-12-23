package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type TradingService struct {
	userRepo         *repo.UserRepo
	tradeRepo        *repo.TradeRepo
	holdingRepo      *repo.HoldingRepo
	pendingOrderRepo *repo.PendingOrderRepo
	notifRepo        *repo.NotificationRepo
	priceSvc         *PriceService
	snapshotSvc      *SnapshotService
}

func NewTradingService(
	userRepo *repo.UserRepo,
	tradeRepo *repo.TradeRepo,
	holdingRepo *repo.HoldingRepo,
	pendingOrderRepo *repo.PendingOrderRepo,
	notifRepo *repo.NotificationRepo,
	priceSvc *PriceService,
	snapshotSvc *SnapshotService,
) *TradingService {
	return &TradingService{
		userRepo:         userRepo,
		tradeRepo:        tradeRepo,
		holdingRepo:      holdingRepo,
		pendingOrderRepo: pendingOrderRepo,
		notifRepo:        notifRepo,
		priceSvc:         priceSvc,
		snapshotSvc:      snapshotSvc,
	}
}

// parseTradeRequest validates a request and returns its normalized symbol and type.
func parseTradeRequest(req dto.TradeRequest) (symbol, tradeType string, err error) {
	symbol = strings.ToUpper(strings.TrimSpace(req.Symbol))
	tradeType = strings.ToUpper(strings.TrimSpace(req.Type))

	if tradeType != "BUY" && tradeType != "SELL" {
		return "", "", fmt.Errorf("%w: trade type must be BUY or SELL", ErrInvalidArgument)
	}
	if req.Quantity.LessThanOrEqual(decimal.Zero) {
		return "", "", fmt.Errorf("%w: quantity must be positive", ErrInvalidArgument)
	}
	// Quantities are stored to 2 decimals. Anything finer would be rounded in the
	// holding but not in the cash paid for it, creating or destroying money.
	if !req.Quantity.Equal(req.Quantity.Round(2)) {
		return "", "", fmt.Errorf("%w: quantity can have at most 2 decimal places", ErrInvalidArgument)
	}
	return symbol, tradeType, nil
}

func (s *TradingService) ExecuteTrade(ctx context.Context, username string, req dto.TradeRequest) (*dto.TradeResult, error) {
	symbol, tradeType, err := parseTradeRequest(req)
	if err != nil {
		return nil, err
	}

	// Check market status
	status, err := s.priceSvc.FetchMarketStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to check market status: %w", err)
	}
	if !status.IsOpen {
		return nil, ErrMarketClosed
	}

	// Get current price
	price, err := s.priceSvc.GetLatestPrice(ctx, symbol)
	if err != nil {
		return nil, fmt.Errorf("failed to get price for %s: %w", symbol, err)
	}

	// Begin transaction with pessimistic lock
	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	user, err := s.userRepo.FindByUsernameForUpdate(ctx, tx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	now := time.Now()
	totalCost := req.Quantity.Mul(price)

	var trade *model.Trade

	switch tradeType {
	case "BUY":
		trade, err = s.executeBuy(ctx, tx, user, symbol, req.Quantity, price, totalCost, now)
	case "SELL":
		trade, err = s.executeSell(ctx, tx, user, symbol, req.Quantity, price, totalCost, now)
	}
	if err != nil {
		return nil, err
	}

	// Update user balance
	if err := s.userRepo.UpdateTx(ctx, tx, user); err != nil {
		return nil, fmt.Errorf("updating user: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	// Post-commit: notification + snapshot (best effort)
	go func() {
		bgCtx := context.Background()
		refID := trade.ID
		refType := "TRADE"
		msg := fmt.Sprintf("%s %s shares of %s at $%s", tradeType, req.Quantity.StringFixed(2), symbol, price.StringFixed(2))
		notif := &model.Notification{
			UserID:        user.ID,
			Type:          model.NotifTradeExecuted,
			Title:         fmt.Sprintf("Trade Executed: %s %s", tradeType, symbol),
			Message:       msg,
			IsRead:        false,
			CreatedAt:     time.Now(),
			ReferenceID:   &refID,
			ReferenceType: &refType,
		}
		_ = s.notifRepo.Create(bgCtx, notif)

		// Refresh user for snapshot
		freshUser, err := s.userRepo.FindByUsername(bgCtx, username)
		if err == nil && freshUser != nil {
			_ = s.snapshotSvc.TakeSnapshot(bgCtx, freshUser)
		}
	}()

	return &dto.TradeResult{
		TradeID:              trade.ID,
		Symbol:               symbol,
		Type:                 tradeType,
		Quantity:             req.Quantity,
		PricePerShare:        price,
		TotalCost:            totalCost,
		RemainingCashBalance: user.CashBalance,
		ExecutedAt:           &now,
		Queued:               false,
	}, nil
}

func (s *TradingService) executeBuy(ctx context.Context, tx *sqlx.Tx, user *model.User, symbol string, qty, price, totalCost decimal.Decimal, now time.Time) (*model.Trade, error) {
	if user.CashBalance.LessThan(totalCost) {
		return nil, fmt.Errorf("%w: need $%s but only have $%s", ErrInsufficientFunds, totalCost.StringFixed(2), user.CashBalance.StringFixed(2))
	}

	user.CashBalance = user.CashBalance.Sub(totalCost)

	// Update or create holding
	holding, err := s.holdingRepo.FindByUserAndSymbolTx(ctx, tx, user.ID, symbol)
	if err != nil {
		return nil, err
	}

	if holding != nil {
		// Average cost: (oldQty*oldAvg + newQty*price) / combinedQty
		oldTotal := holding.Quantity.Mul(holding.AverageCost)
		newTotal := qty.Mul(price)
		combinedQty := holding.Quantity.Add(qty)
		holding.AverageCost = oldTotal.Add(newTotal).Div(combinedQty)
		holding.Quantity = combinedQty
		if err := s.holdingRepo.UpdateTx(ctx, tx, holding); err != nil {
			return nil, err
		}
	} else {
		holding = &model.Holding{
			UserID:      user.ID,
			Symbol:      symbol,
			Quantity:    qty,
			AverageCost: price,
		}
		if err := s.holdingRepo.CreateTx(ctx, tx, holding); err != nil {
			return nil, err
		}
	}

	trade := &model.Trade{
		UserID:        user.ID,
		Symbol:        symbol,
		Type:          "BUY",
		Quantity:      qty,
		PricePerShare: price,
		TotalCost:     totalCost,
		ExecutedAt:    now,
	}
	if err := s.tradeRepo.CreateTx(ctx, tx, trade); err != nil {
		return nil, err
	}

	return trade, nil
}

func (s *TradingService) executeSell(ctx context.Context, tx *sqlx.Tx, user *model.User, symbol string, qty, price, totalCost decimal.Decimal, now time.Time) (*model.Trade, error) {
	holding, err := s.holdingRepo.FindByUserAndSymbolTx(ctx, tx, user.ID, symbol)
	if err != nil {
		return nil, err
	}
	if holding == nil || holding.Quantity.LessThan(qty) {
		available := decimal.Zero
		if holding != nil {
			available = holding.Quantity
		}
		return nil, fmt.Errorf("%w: want to sell %s but only have %s shares of %s", ErrInsufficientShares, qty.StringFixed(2), available.StringFixed(2), symbol)
	}

	user.CashBalance = user.CashBalance.Add(totalCost)

	remaining := holding.Quantity.Sub(qty)
	if remaining.IsZero() {
		if err := s.holdingRepo.DeleteTx(ctx, tx, holding.ID); err != nil {
			return nil, err
		}
	} else {
		holding.Quantity = remaining
		if err := s.holdingRepo.UpdateTx(ctx, tx, holding); err != nil {
			return nil, err
		}
	}

	trade := &model.Trade{
		UserID:        user.ID,
		Symbol:        symbol,
		Type:          "SELL",
		Quantity:      qty,
		PricePerShare: price,
		TotalCost:     totalCost,
		ExecutedAt:    now,
	}
	if err := s.tradeRepo.CreateTx(ctx, tx, trade); err != nil {
		return nil, err
	}

	return trade, nil
}

// QueueOrder saves an order to execute at the next market open. A BUY sets aside
// its estimated cost now; the difference is settled when it executes.
func (s *TradingService) QueueOrder(ctx context.Context, username string, req dto.TradeRequest) (*dto.TradeResult, error) {
	symbol, tradeType, err := parseTradeRequest(req)
	if err != nil {
		return nil, err
	}

	order := &model.PendingOrder{
		Symbol:    symbol,
		Type:      tradeType,
		Quantity:  req.Quantity,
		Status:    model.OrderStatusPending,
		CreatedAt: time.Now(),
	}
	if tradeType == "BUY" {
		price, err := s.priceSvc.GetLatestPrice(ctx, symbol)
		if err != nil {
			return nil, fmt.Errorf("failed to get price for reservation: %w", err)
		}
		reserved := req.Quantity.Mul(price)
		order.ReservedAmount = &reserved
	}

	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	user, err := s.userRepo.FindByUsernameForUpdate(ctx, tx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}
	order.UserID = user.ID

	if tradeType == "BUY" {
		if user.CashBalance.LessThan(*order.ReservedAmount) {
			return nil, fmt.Errorf("%w: insufficient funds to reserve for order", ErrInsufficientFunds)
		}
		user.CashBalance = user.CashBalance.Sub(*order.ReservedAmount)
		if err := s.userRepo.UpdateTx(ctx, tx, user); err != nil {
			return nil, fmt.Errorf("updating user: %w", err)
		}
	} else {
		holding, err := s.holdingRepo.FindByUserAndSymbolTx(ctx, tx, user.ID, symbol)
		if err != nil {
			return nil, err
		}
		if holding == nil || holding.Quantity.LessThan(req.Quantity) {
			return nil, fmt.Errorf("%w: insufficient shares to queue sell order", ErrInsufficientShares)
		}
	}

	if err := s.pendingOrderRepo.CreateTx(ctx, tx, order); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	s.notify(ctx, user.ID, model.NotifOrderQueued,
		fmt.Sprintf("Order Queued: %s %s", tradeType, symbol),
		fmt.Sprintf("Your %s order for %s shares of %s has been queued and will execute when the market opens.", tradeType, req.Quantity.StringFixed(2), symbol))

	return &dto.TradeResult{
		Symbol:               symbol,
		Type:                 tradeType,
		Quantity:             req.Quantity,
		RemainingCashBalance: user.CashBalance,
		Queued:               true,
	}, nil
}

func (s *TradingService) CancelPendingOrder(ctx context.Context, username string, orderID int64) error {
	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Lock the user before reading the order, so the status check below can't race
	// with another cancellation or with the order executing.
	user, err := s.userRepo.FindByUsernameForUpdate(ctx, tx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	order, err := s.pendingOrderRepo.FindByIDTx(ctx, tx, orderID)
	if err != nil || order == nil {
		return ErrNotFound
	}
	if order.UserID != user.ID {
		return ErrForbidden
	}
	if order.Status != model.OrderStatusPending {
		return fmt.Errorf("%w: order is not pending", ErrInvalidArgument)
	}

	if err := s.closeUnfilledOrder(ctx, tx, user, order, model.OrderStatusCancelled, "Cancelled by user"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	s.notify(ctx, user.ID, model.NotifOrderCancelled,
		fmt.Sprintf("Order Cancelled: %s %s", order.Type, order.Symbol),
		fmt.Sprintf("Your %s order for %s shares of %s has been cancelled.", order.Type, order.Quantity.StringFixed(2), order.Symbol))
	return nil
}

// closeUnfilledOrder ends an order without a trade, returning any reserved cash.
func (s *TradingService) closeUnfilledOrder(ctx context.Context, tx *sqlx.Tx, user *model.User, order *model.PendingOrder, status, reason string) error {
	if order.ReservedAmount != nil {
		user.CashBalance = user.CashBalance.Add(*order.ReservedAmount)
		if err := s.userRepo.UpdateTx(ctx, tx, user); err != nil {
			return fmt.Errorf("updating user: %w", err)
		}
	}
	order.Status = status
	order.CancelReason = &reason
	return s.pendingOrderRepo.UpdateTx(ctx, tx, order)
}

func (s *TradingService) ExecuteQueuedOrders(ctx context.Context) {
	orders, err := s.pendingOrderRepo.FindByStatus(ctx, model.OrderStatusPending)
	if err != nil {
		slog.Error("failed to fetch pending orders", "err", err)
		return
	}

	for _, order := range orders {
		if err := s.executeQueuedOrder(ctx, order.ID, order.UserID, order.Symbol); err != nil {
			slog.Error("failed to execute queued order", "orderID", order.ID, "err", err)
		}
	}
}

// executeQueuedOrder fills one order at the current price. If it can't be
// attempted (no price, database error) it stays pending and is retried.
func (s *TradingService) executeQueuedOrder(ctx context.Context, orderID, userID int64, symbol string) error {
	price, err := s.priceSvc.GetLatestPrice(ctx, symbol)
	if err != nil {
		return fmt.Errorf("no price for %s: %w", symbol, err)
	}

	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	user, err := s.userRepo.FindByIDForUpdate(ctx, tx, userID)
	if err != nil {
		return fmt.Errorf("finding user: %w", err)
	}
	order, err := s.pendingOrderRepo.FindByIDTx(ctx, tx, orderID)
	if err != nil {
		return fmt.Errorf("finding order: %w", err)
	}
	if user == nil || order == nil || order.Status != model.OrderStatusPending {
		return nil // cancelled or reset in the meantime
	}

	// Fill against the full balance, including the cash set aside for this order.
	availableUser := *user
	if order.ReservedAmount != nil {
		availableUser.CashBalance = user.CashBalance.Add(*order.ReservedAmount)
	}
	now := time.Now()
	totalCost := order.Quantity.Mul(price)
	if order.Type == "BUY" {
		_, err = s.executeBuy(ctx, tx, &availableUser, order.Symbol, order.Quantity, price, totalCost, now)
	} else {
		_, err = s.executeSell(ctx, tx, &availableUser, order.Symbol, order.Quantity, price, totalCost, now)
	}

	if errors.Is(err, ErrInsufficientFunds) || errors.Is(err, ErrInsufficientShares) {
		reason := "Insufficient funds at execution time"
		if errors.Is(err, ErrInsufficientShares) {
			reason = "Insufficient shares at execution time"
		}
		if err := s.closeUnfilledOrder(ctx, tx, user, order, model.OrderStatusFailed, reason); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		s.notify(ctx, user.ID, model.NotifOrderFailed, fmt.Sprintf("Order Failed: %s %s", order.Type, order.Symbol), reason)
		return nil
	}
	if err != nil {
		return err
	}

	if err := s.userRepo.UpdateTx(ctx, tx, &availableUser); err != nil {
		return fmt.Errorf("updating user: %w", err)
	}
	order.Status = model.OrderStatusExecuted
	order.ExecutedAt = &now
	order.ExecutedPrice = &price
	if err := s.pendingOrderRepo.UpdateTx(ctx, tx, order); err != nil {
		return fmt.Errorf("updating order: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	s.notify(ctx, user.ID, model.NotifOrderExecuted,
		fmt.Sprintf("Queued Order Executed: %s %s", order.Type, order.Symbol),
		fmt.Sprintf("Your queued %s order for %s shares of %s executed at $%s", order.Type, order.Quantity.StringFixed(2), order.Symbol, price.StringFixed(2)))
	_ = s.snapshotSvc.TakeSnapshot(ctx, user) // logs its own failures
	return nil
}

// notify creates a notification, best effort.
func (s *TradingService) notify(ctx context.Context, userID int64, kind, title, message string) {
	if err := s.notifRepo.Create(ctx, &model.Notification{
		UserID:    userID,
		Type:      kind,
		Title:     title,
		Message:   message,
		CreatedAt: time.Now(),
	}); err != nil {
		slog.Warn("failed to create notification", "userID", userID, "type", kind, "err", err)
	}
}

func (s *TradingService) GetPortfolio(ctx context.Context, username string) (*dto.PortfolioDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	// Cash, reservations and holdings come from one query so the total is consistent.
	positions, err := s.snapshotSvc.snapshotRepo.FindPositions(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if len(positions) == 0 {
		return nil, ErrNotFound
	}
	cash, reserved := positions[0].CashBalance, positions[0].ReservedCash

	holdingsValue := decimal.Zero
	totalCostBasis := decimal.Zero
	holdingDTOs := make([]dto.HoldingDTO, 0, len(positions))

	for _, p := range positions {
		if p.Symbol == nil {
			continue
		}
		h := model.Holding{Symbol: *p.Symbol, Quantity: *p.Quantity, AverageCost: *p.AverageCost}
		currentPrice := h.AverageCost // fallback
		trade, err := s.priceSvc.GetLatestTrade(ctx, h.Symbol)
		if err == nil && trade != nil {
			currentPrice = decimal.NewFromFloat(trade.Price)
		}

		marketValue := h.Quantity.Mul(currentPrice)
		costBasis := h.Quantity.Mul(h.AverageCost)
		gainLoss := marketValue.Sub(costBasis)
		gainLossPercent := decimal.Zero
		if !costBasis.IsZero() {
			gainLossPercent = gainLoss.Div(costBasis).Mul(decimal.NewFromInt(100))
		}

		holdingsValue = holdingsValue.Add(marketValue)
		totalCostBasis = totalCostBasis.Add(costBasis)

		holdingDTOs = append(holdingDTOs, dto.HoldingDTO{
			Symbol:               h.Symbol,
			Quantity:             h.Quantity,
			AverageCost:          h.AverageCost,
			CurrentPrice:         currentPrice,
			MarketValue:          marketValue,
			TotalGainLoss:        gainLoss,
			TotalGainLossPercent: gainLossPercent,
		})
	}

	totalPortfolio := cash.Add(reserved).Add(holdingsValue)
	totalGainLoss := holdingsValue.Sub(totalCostBasis)

	return &dto.PortfolioDTO{
		CashBalance:         cash,
		ReservedCash:        reserved,
		HoldingsValue:       holdingsValue,
		TotalPortfolioValue: totalPortfolio,
		TotalGainLoss:       totalGainLoss,
		Holdings:            holdingDTOs,
	}, nil
}

func (s *TradingService) GetTradeHistoryPaginated(ctx context.Context, username string, page, size int) (*dto.PageResponse[dto.TradeHistoryDTO], error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	total, err := s.tradeRepo.CountByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	trades, err := s.tradeRepo.FindByUserPaginated(ctx, user.ID, page*size, size)
	if err != nil {
		return nil, err
	}

	items := make([]dto.TradeHistoryDTO, len(trades))
	for i, t := range trades {
		items[i] = tradeToHistoryDTO(t)
	}

	result := dto.NewPageResponse(items, page, size, total)
	return &result, nil
}

func (s *TradingService) GetTradeHistoryAll(ctx context.Context, username string) ([]dto.TradeHistoryDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	trades, err := s.tradeRepo.FindByUserAll(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	result := make([]dto.TradeHistoryDTO, len(trades))
	for i, t := range trades {
		result[i] = tradeToHistoryDTO(t)
	}
	return result, nil
}

func (s *TradingService) GetPendingOrders(ctx context.Context, username string) ([]dto.PendingOrderDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	orders, err := s.pendingOrderRepo.FindByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	result := make([]dto.PendingOrderDTO, len(orders))
	for i, o := range orders {
		result[i] = *pendingOrderToDTO(&o)
	}
	return result, nil
}

func tradeToHistoryDTO(t model.Trade) dto.TradeHistoryDTO {
	return dto.TradeHistoryDTO{
		ID:            t.ID,
		Symbol:        t.Symbol,
		Type:          t.Type,
		Quantity:      t.Quantity,
		PricePerShare: t.PricePerShare,
		TotalCost:     t.TotalCost,
		ExecutedAt:    t.ExecutedAt,
	}
}

func pendingOrderToDTO(o *model.PendingOrder) *dto.PendingOrderDTO {
	return &dto.PendingOrderDTO{
		ID:             o.ID,
		Symbol:         o.Symbol,
		Type:           o.Type,
		Quantity:       o.Quantity,
		Status:         o.Status,
		ReservedAmount: o.ReservedAmount,
		CreatedAt:      o.CreatedAt,
		ExecutedAt:     o.ExecutedAt,
		ExecutedPrice:  o.ExecutedPrice,
		CancelReason:   o.CancelReason,
	}
}

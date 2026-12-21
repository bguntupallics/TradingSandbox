package service

import (
	"context"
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

func (s *TradingService) ExecuteTrade(ctx context.Context, username string, req dto.TradeRequest) (*dto.TradeResult, error) {
	symbol := strings.ToUpper(strings.TrimSpace(req.Symbol))
	tradeType := strings.ToUpper(strings.TrimSpace(req.Type))

	if tradeType != "BUY" && tradeType != "SELL" {
		return nil, fmt.Errorf("%w: trade type must be BUY or SELL", ErrInvalidArgument)
	}
	if req.Quantity.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: quantity must be positive", ErrInvalidArgument)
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

func (s *TradingService) QueueOrder(ctx context.Context, username string, req dto.TradeRequest) (*dto.PendingOrderDTO, error) {
	symbol := strings.ToUpper(strings.TrimSpace(req.Symbol))
	tradeType := strings.ToUpper(strings.TrimSpace(req.Type))

	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	order := &model.PendingOrder{
		UserID:    user.ID,
		Symbol:    symbol,
		Type:      tradeType,
		Quantity:  req.Quantity,
		Status:    model.OrderStatusPending,
		CreatedAt: time.Now(),
	}

	if tradeType == "BUY" {
		// Get current price to estimate reservation
		price, err := s.priceSvc.GetLatestPrice(ctx, symbol)
		if err != nil {
			return nil, fmt.Errorf("failed to get price for reservation: %w", err)
		}
		reservedAmount := req.Quantity.Mul(price)
		if user.CashBalance.LessThan(reservedAmount) {
			return nil, fmt.Errorf("%w: insufficient funds to reserve for order", ErrInsufficientFunds)
		}
		order.ReservedAmount = &reservedAmount

		// Deduct reserved amount from balance
		user.CashBalance = user.CashBalance.Sub(reservedAmount)
		if err := s.userRepo.Update(ctx, user); err != nil {
			return nil, err
		}
	} else if tradeType == "SELL" {
		// Validate holding exists with sufficient quantity
		holding, err := s.holdingRepo.FindByUserAndSymbol(ctx, user.ID, symbol)
		if err != nil {
			return nil, err
		}
		if holding == nil || holding.Quantity.LessThan(req.Quantity) {
			return nil, fmt.Errorf("%w: insufficient shares to queue sell order", ErrInsufficientShares)
		}
	}

	if err := s.pendingOrderRepo.Create(ctx, order); err != nil {
		return nil, err
	}

	// Notification
	notif := &model.Notification{
		UserID:    user.ID,
		Type:      model.NotifOrderQueued,
		Title:     fmt.Sprintf("Order Queued: %s %s", tradeType, symbol),
		Message:   fmt.Sprintf("Your %s order for %s shares of %s has been queued and will execute when the market opens.", tradeType, req.Quantity.StringFixed(2), symbol),
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)

	return pendingOrderToDTO(order), nil
}

func (s *TradingService) CancelPendingOrder(ctx context.Context, username string, orderID int64) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}

	order, err := s.pendingOrderRepo.FindByID(ctx, orderID)
	if err != nil || order == nil {
		return ErrNotFound
	}
	if order.UserID != user.ID {
		return ErrForbidden
	}
	if order.Status != model.OrderStatusPending {
		return fmt.Errorf("%w: order is not pending", ErrInvalidArgument)
	}

	// Refund reserved amount for BUY orders
	if order.Type == "BUY" && order.ReservedAmount != nil {
		user.CashBalance = user.CashBalance.Add(*order.ReservedAmount)
		if err := s.userRepo.Update(ctx, user); err != nil {
			return err
		}
	}

	order.Status = model.OrderStatusCancelled
	reason := "Cancelled by user"
	order.CancelReason = &reason
	if err := s.pendingOrderRepo.Update(ctx, order); err != nil {
		return err
	}

	// Notification
	notif := &model.Notification{
		UserID:    user.ID,
		Type:      model.NotifOrderCancelled,
		Title:     fmt.Sprintf("Order Cancelled: %s %s", order.Type, order.Symbol),
		Message:   fmt.Sprintf("Your %s order for %s shares of %s has been cancelled.", order.Type, order.Quantity.StringFixed(2), order.Symbol),
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)

	return nil
}

func (s *TradingService) ExecuteQueuedOrders(ctx context.Context) {
	orders, err := s.pendingOrderRepo.FindByStatus(ctx, model.OrderStatusPending)
	if err != nil {
		slog.Error("failed to fetch pending orders", "err", err)
		return
	}

	for _, order := range orders {
		if err := s.executeQueuedOrder(ctx, &order); err != nil {
			slog.Error("failed to execute queued order", "orderID", order.ID, "err", err)
		}
	}
}

func (s *TradingService) executeQueuedOrder(ctx context.Context, order *model.PendingOrder) error {
	// Get current price
	price, err := s.priceSvc.GetLatestPrice(ctx, order.Symbol)
	if err != nil {
		s.failOrder(ctx, order, fmt.Sprintf("Failed to get price: %v", err))
		return err
	}

	// Get user
	var user model.User
	if err := s.userRepo.FindByIDRaw(ctx, order.UserID, &user); err != nil {
		s.failOrder(ctx, order, "User not found")
		return err
	}

	// Refund reservation first (for BUY orders)
	if order.Type == "BUY" && order.ReservedAmount != nil {
		user.CashBalance = user.CashBalance.Add(*order.ReservedAmount)
	}

	totalCost := order.Quantity.Mul(price)
	now := time.Now()

	if order.Type == "BUY" {
		if user.CashBalance.LessThan(totalCost) {
			s.failOrder(ctx, order, "Insufficient funds at execution time")
			// Save the refund
			_ = s.userRepo.Update(ctx, &user)
			return ErrInsufficientFunds
		}
		user.CashBalance = user.CashBalance.Sub(totalCost)

		// Update holding
		holding, _ := s.holdingRepo.FindByUserAndSymbol(ctx, user.ID, order.Symbol)
		if holding != nil {
			oldTotal := holding.Quantity.Mul(holding.AverageCost)
			newTotal := order.Quantity.Mul(price)
			combinedQty := holding.Quantity.Add(order.Quantity)
			holding.AverageCost = oldTotal.Add(newTotal).Div(combinedQty)
			holding.Quantity = combinedQty
			// Use direct DB update since we're not in a tx here
			_, err := s.holdingRepo.UpdateDirect(ctx, holding)
			if err != nil {
				return err
			}
		} else {
			_ = s.holdingRepo.CreateDirect(ctx, &model.Holding{
				UserID:      user.ID,
				Symbol:      order.Symbol,
				Quantity:    order.Quantity,
				AverageCost: price,
			})
		}
	} else {
		// SELL
		holding, _ := s.holdingRepo.FindByUserAndSymbol(ctx, user.ID, order.Symbol)
		if holding == nil || holding.Quantity.LessThan(order.Quantity) {
			s.failOrder(ctx, order, "Insufficient shares at execution time")
			if order.ReservedAmount != nil {
				_ = s.userRepo.Update(ctx, &user)
			}
			return ErrInsufficientShares
		}
		user.CashBalance = user.CashBalance.Add(totalCost)

		remaining := holding.Quantity.Sub(order.Quantity)
		if remaining.IsZero() {
			_ = s.holdingRepo.DeleteDirect(ctx, holding.ID)
		} else {
			holding.Quantity = remaining
			_, _ = s.holdingRepo.UpdateDirect(ctx, holding)
		}
	}

	// Save user
	if err := s.userRepo.Update(ctx, &user); err != nil {
		return err
	}

	// Record trade
	trade := &model.Trade{
		UserID:        user.ID,
		Symbol:        order.Symbol,
		Type:          order.Type,
		Quantity:      order.Quantity,
		PricePerShare: price,
		TotalCost:     totalCost,
		ExecutedAt:    now,
	}
	_ = s.tradeRepo.CreateDirect(ctx, trade)

	// Update order
	order.Status = model.OrderStatusExecuted
	order.ExecutedAt = &now
	order.ExecutedPrice = &price
	_ = s.pendingOrderRepo.Update(ctx, order)

	// Notification
	notif := &model.Notification{
		UserID:    user.ID,
		Type:      model.NotifOrderExecuted,
		Title:     fmt.Sprintf("Queued Order Executed: %s %s", order.Type, order.Symbol),
		Message:   fmt.Sprintf("Your queued %s order for %s shares of %s executed at $%s", order.Type, order.Quantity.StringFixed(2), order.Symbol, price.StringFixed(2)),
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)

	// Snapshot
	_ = s.snapshotSvc.TakeSnapshot(ctx, &user)

	return nil
}

func (s *TradingService) failOrder(ctx context.Context, order *model.PendingOrder, reason string) {
	order.Status = model.OrderStatusFailed
	order.CancelReason = &reason
	_ = s.pendingOrderRepo.Update(ctx, order)

	notif := &model.Notification{
		UserID:    order.UserID,
		Type:      model.NotifOrderFailed,
		Title:     fmt.Sprintf("Order Failed: %s %s", order.Type, order.Symbol),
		Message:   reason,
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	_ = s.notifRepo.Create(ctx, notif)
}

func (s *TradingService) GetPortfolio(ctx context.Context, username string) (*dto.PortfolioDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	holdings, err := s.holdingRepo.FindByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	holdingsValue := decimal.Zero
	totalCostBasis := decimal.Zero
	holdingDTOs := make([]dto.HoldingDTO, 0, len(holdings))

	for _, h := range holdings {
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

	totalPortfolio := user.CashBalance.Add(holdingsValue)
	totalGainLoss := holdingsValue.Sub(totalCostBasis)

	return &dto.PortfolioDTO{
		CashBalance:         user.CashBalance,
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

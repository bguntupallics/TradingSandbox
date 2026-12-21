package scheduler

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type OrderExecutor struct {
	tradingSvc *service.TradingService
	priceSvc   *service.PriceService
	wasOpen    atomic.Bool
}

func NewOrderExecutor(tradingSvc *service.TradingService, priceSvc *service.PriceService) *OrderExecutor {
	return &OrderExecutor{
		tradingSvc: tradingSvc,
		priceSvc:   priceSvc,
	}
}

func (e *OrderExecutor) Run(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.check(ctx)
		}
	}
}

func (e *OrderExecutor) check(ctx context.Context) {
	status, err := e.priceSvc.FetchMarketStatus(ctx)
	if err != nil {
		return
	}

	if status.IsOpen {
		// Market just opened — execute queued orders
		if e.wasOpen.CompareAndSwap(false, true) {
			slog.Info("market opened, executing queued orders")
			e.tradingSvc.ExecuteQueuedOrders(ctx)
		}
	} else {
		e.wasOpen.Store(false)
	}
}

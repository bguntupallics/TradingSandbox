package scheduler

import (
	"context"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

// retryInterval is how often orders still pending while the market is open are retried.
const retryInterval = time.Minute

type OrderExecutor struct {
	tradingSvc *service.TradingService
	priceSvc   *service.PriceService
	lastRun    time.Time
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
		// Execute queued orders at the open, then retry any that couldn't be filled
		if time.Since(e.lastRun) >= retryInterval {
			e.tradingSvc.ExecuteQueuedOrders(ctx)
			e.lastRun = time.Now()
		}
	} else {
		e.lastRun = time.Time{}
	}
}

package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type Scheduler struct {
	orderExec *OrderExecutor
	cronJobs  *cron.Cron
	cancel    context.CancelFunc
}

func New(tradingSvc *service.TradingService, snapshotSvc *service.SnapshotService, priceSvc *service.PriceService, splitSvc *service.SplitService) *Scheduler {
	return &Scheduler{
		orderExec: NewOrderExecutor(tradingSvc, priceSvc),
	}
}

func (s *Scheduler) Start(ctx context.Context, snapshotSvc *service.SnapshotService, splitSvc *service.SplitService) {
	childCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	// Start order executor (1-second ticker)
	go s.orderExec.Run(childCtx)

	// Single cron instance for all scheduled jobs. Specs are in Eastern Time.
	s.cronJobs = cron.New(
		cron.WithSeconds(),
		cron.WithLocation(service.MarketLocation()),
		cron.WithChain(cron.SkipIfStillRunning(cron.DiscardLogger)),
	)

	// Intraday portfolio values: every 5 minutes while the market is open, plus
	// one reading just after it closes to capture the closing value.
	wasOpen := false
	_, err := s.cronJobs.AddFunc("0 */5 9-16 * * 1-5", func() {
		status, err := s.orderExec.priceSvc.FetchMarketStatus(childCtx)
		if err != nil {
			slog.Warn("skipping intraday portfolio values: market status unavailable", "err", err)
			return
		}
		if status.IsOpen || wasOpen {
			snapshotSvc.RecordIntradayValues(childCtx)
		}
		wasOpen = status.IsOpen
	})
	if err != nil {
		slog.Error("failed to schedule intraday value cron", "err", err)
	}

	// Portfolio snapshot cron: 4:30 PM ET, Mon-Fri
	_, err = s.cronJobs.AddFunc("30 30 16 * * 1-5", func() {
		slog.Info("running portfolio snapshot job")
		snapshotSvc.SnapshotAllUsersWithHoldings(childCtx)
		snapshotSvc.FillMissingDays(childCtx)
	})
	if err != nil {
		slog.Error("failed to schedule snapshot cron", "err", err)
	}

	// Stock split cron: before the open and after the close, Mon-Fri. Both run
	// before a value is recorded that would need the new share count.
	_, err = s.cronJobs.AddFunc("0 15 9,16 * * 1-5", func() {
		splitSvc.ProcessSplits(context.Background())
	})
	if err != nil {
		slog.Error("failed to schedule split cron", "err", err)
	}

	s.cronJobs.Start()

	// Catch up on days missed while the server was down, once dependencies are up
	go func() {
		select {
		case <-childCtx.Done():
		case <-time.After(2 * time.Minute):
			snapshotSvc.FillMissingDays(childCtx)
		}
	}()

	slog.Info("schedulers started")
}

func (s *Scheduler) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	if s.cronJobs != nil {
		s.cronJobs.Stop()
	}
	slog.Info("schedulers stopped")
}

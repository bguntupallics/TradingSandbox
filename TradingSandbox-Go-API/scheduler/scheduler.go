package scheduler

import (
	"context"
	"log/slog"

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

	// Single cron instance for all scheduled jobs
	s.cronJobs = cron.New(cron.WithSeconds())

	// Portfolio snapshot cron: 4:30 PM ET = 21:30 UTC, Mon-Fri
	_, err := s.cronJobs.AddFunc("30 30 21 * * 1-5", func() {
		slog.Info("running portfolio snapshot job")
		snapshotSvc.SnapshotAllUsersWithHoldings(context.Background())
	})
	if err != nil {
		slog.Error("failed to schedule snapshot cron", "err", err)
	}

	// Stock split cron: 5:00 PM ET = 22:00 UTC, Mon-Fri
	_, err = s.cronJobs.AddFunc("0 0 22 * * 1-5", func() {
		splitSvc.ProcessSplits(context.Background())
	})
	if err != nil {
		slog.Error("failed to schedule split cron", "err", err)
	}

	s.cronJobs.Start()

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

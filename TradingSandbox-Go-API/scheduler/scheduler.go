package scheduler

import (
	"context"
	"log/slog"

	"github.com/robfig/cron/v3"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type Scheduler struct {
	orderExec   *OrderExecutor
	snapshotCron *cron.Cron
	cancel       context.CancelFunc
}

func New(tradingSvc *service.TradingService, snapshotSvc *service.SnapshotService, priceSvc *service.PriceService) *Scheduler {
	return &Scheduler{
		orderExec: NewOrderExecutor(tradingSvc, priceSvc),
	}
}

func (s *Scheduler) Start(ctx context.Context, snapshotSvc *service.SnapshotService) {
	childCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	// Start order executor (1-second ticker)
	go s.orderExec.Run(childCtx)

	// Start portfolio snapshot cron: 4:30 PM ET = 21:30 UTC, Mon-Fri
	s.snapshotCron = cron.New(cron.WithSeconds())
	_, err := s.snapshotCron.AddFunc("30 30 21 * * 1-5", func() {
		slog.Info("running portfolio snapshot job")
		snapshotSvc.SnapshotAllUsersWithHoldings(context.Background())
	})
	if err != nil {
		slog.Error("failed to schedule snapshot cron", "err", err)
	}
	s.snapshotCron.Start()

	slog.Info("schedulers started")
}

func (s *Scheduler) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	if s.snapshotCron != nil {
		s.snapshotCron.Stop()
	}
	slog.Info("schedulers stopped")
}

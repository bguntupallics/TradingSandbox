package service

import (
	"context"
	"log/slog"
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
	priceSvc     *PriceService
}

func NewSnapshotService(
	snapshotRepo *repo.PortfolioSnapshotRepo,
	holdingRepo *repo.HoldingRepo,
	userRepo *repo.UserRepo,
	priceSvc *PriceService,
) *SnapshotService {
	return &SnapshotService{
		snapshotRepo: snapshotRepo,
		holdingRepo:  holdingRepo,
		userRepo:     userRepo,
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

	var snaps []model.PortfolioSnapshot
	if days <= 0 {
		snaps, err = s.snapshotRepo.FindByUserAll(ctx, user.ID)
	} else {
		after := time.Now().AddDate(0, 0, -days)
		snaps, err = s.snapshotRepo.FindByUserAfterDate(ctx, user.ID, after)
	}
	if err != nil {
		return nil, err
	}

	result := make([]dto.PortfolioSnapshotDTO, len(snaps))
	for i, snap := range snaps {
		result[i] = dto.PortfolioSnapshotDTO{
			Date:          snap.SnapshotDate.Format("2006-01-02"),
			TotalValue:    snap.TotalValue,
			CashBalance:   snap.CashBalance,
			HoldingsValue: snap.HoldingsValue,
		}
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

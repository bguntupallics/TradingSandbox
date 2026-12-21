package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type WatchlistService struct {
	watchlistRepo *repo.WatchlistRepo
	userRepo      *repo.UserRepo
	priceSvc      *PriceService
}

func NewWatchlistService(watchlistRepo *repo.WatchlistRepo, userRepo *repo.UserRepo, priceSvc *PriceService) *WatchlistService {
	return &WatchlistService{watchlistRepo: watchlistRepo, userRepo: userRepo, priceSvc: priceSvc}
}

func (s *WatchlistService) GetWatchlist(ctx context.Context, username string) ([]dto.WatchlistItemDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	items, err := s.watchlistRepo.FindByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	result := make([]dto.WatchlistItemDTO, len(items))
	for i, item := range items {
		d := dto.WatchlistItemDTO{
			ID:      item.ID,
			Symbol:  item.Symbol,
			AddedAt: item.AddedAt,
		}
		// Try to fetch current price
		trade, err := s.priceSvc.GetLatestTrade(ctx, item.Symbol)
		if err == nil && trade != nil {
			price := decimal.NewFromFloat(trade.Price)
			d.CurrentPrice = &price
		} else if err != nil {
			slog.Debug("failed to fetch price for watchlist item", "symbol", item.Symbol, "err", err)
		}
		result[i] = d
	}

	return result, nil
}

func (s *WatchlistService) Add(ctx context.Context, username, symbol string) (*dto.WatchlistItemDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	symbol = strings.ToUpper(strings.TrimSpace(symbol))

	exists, err := s.watchlistRepo.Exists(ctx, user.ID, symbol)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf("%w: symbol already in watchlist", ErrDuplicate)
	}

	item := &model.WatchlistItem{
		UserID:  user.ID,
		Symbol:  symbol,
		AddedAt: time.Now(),
	}
	if err := s.watchlistRepo.Create(ctx, item); err != nil {
		return nil, err
	}

	return &dto.WatchlistItemDTO{
		ID:      item.ID,
		Symbol:  item.Symbol,
		AddedAt: item.AddedAt,
	}, nil
}

func (s *WatchlistService) Remove(ctx context.Context, username, symbol string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	return s.watchlistRepo.DeleteByUserAndSymbol(ctx, user.ID, strings.ToUpper(strings.TrimSpace(symbol)))
}

func (s *WatchlistService) IsWatching(ctx context.Context, username, symbol string) (bool, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return false, ErrNotFound
	}
	return s.watchlistRepo.Exists(ctx, user.ID, strings.ToUpper(strings.TrimSpace(symbol)))
}

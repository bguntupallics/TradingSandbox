package service

import (
	"context"
	"strings"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type SearchHistoryDTO struct {
	ID         int64     `json:"id"`
	Symbol     string    `json:"symbol"`
	SearchedAt time.Time `json:"searchedAt"`
}

type SearchHistoryService struct {
	searchHistoryRepo *repo.SearchHistoryRepo
	userRepo          *repo.UserRepo
}

func NewSearchHistoryService(searchHistoryRepo *repo.SearchHistoryRepo, userRepo *repo.UserRepo) *SearchHistoryService {
	return &SearchHistoryService{searchHistoryRepo: searchHistoryRepo, userRepo: userRepo}
}

func (s *SearchHistoryService) RecordSearch(ctx context.Context, username, symbol string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	return s.searchHistoryRepo.Upsert(ctx, user.ID, symbol)
}

// RemoveSearch deletes a symbol from a user's history. Removing one that isn't there
// is not an error.
func (s *SearchHistoryService) RemoveSearch(ctx context.Context, username, symbol string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	return s.searchHistoryRepo.Delete(ctx, user.ID, symbol)
}

// ClearSearches deletes a user's whole history, including searches too old to be listed.
func (s *SearchHistoryService) ClearSearches(ctx context.Context, username string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	return s.searchHistoryRepo.DeleteAll(ctx, user.ID)
}

func (s *SearchHistoryService) GetRecentSearches(ctx context.Context, username string) ([]SearchHistoryDTO, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	items, err := s.searchHistoryRepo.FindRecentByUser(ctx, user.ID, 10)
	if err != nil {
		return nil, err
	}

	result := make([]SearchHistoryDTO, len(items))
	for i, item := range items {
		result[i] = SearchHistoryDTO{
			ID:         item.ID,
			Symbol:     item.Symbol,
			SearchedAt: item.SearchedAt,
		}
	}
	return result, nil
}

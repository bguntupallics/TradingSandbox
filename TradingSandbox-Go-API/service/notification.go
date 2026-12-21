package service

import (
	"context"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

type NotificationService struct {
	notifRepo *repo.NotificationRepo
	userRepo  *repo.UserRepo
}

func NewNotificationService(notifRepo *repo.NotificationRepo, userRepo *repo.UserRepo) *NotificationService {
	return &NotificationService{notifRepo: notifRepo, userRepo: userRepo}
}

func (s *NotificationService) Create(ctx context.Context, user *model.User, notifType, title, message string, refID *int64, refType *string) error {
	n := &model.Notification{
		UserID:        user.ID,
		Type:          notifType,
		Title:         title,
		Message:       message,
		IsRead:        false,
		CreatedAt:     time.Now(),
		ReferenceID:   refID,
		ReferenceType: refType,
	}
	return s.notifRepo.Create(ctx, n)
}

func (s *NotificationService) GetPaginated(ctx context.Context, username string, page, size int) (*dto.PageResponse[dto.NotificationDTO], error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, ErrNotFound
	}

	total, err := s.notifRepo.CountByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	notifications, err := s.notifRepo.FindByUserPaginated(ctx, user.ID, page*size, size)
	if err != nil {
		return nil, err
	}

	items := make([]dto.NotificationDTO, len(notifications))
	for i, n := range notifications {
		items[i] = notifToDTO(n)
	}

	result := dto.NewPageResponse(items, page, size, total)
	return &result, nil
}

func (s *NotificationService) GetUnreadCount(ctx context.Context, username string) (int64, error) {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return 0, ErrNotFound
	}
	return s.notifRepo.CountUnread(ctx, user.ID)
}

func (s *NotificationService) MarkAsRead(ctx context.Context, username string, id int64) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	return s.notifRepo.MarkAsRead(ctx, id, user.ID)
}

func (s *NotificationService) MarkAllAsRead(ctx context.Context, username string) error {
	user, err := s.userRepo.FindByUsername(ctx, username)
	if err != nil || user == nil {
		return ErrNotFound
	}
	return s.notifRepo.MarkAllAsRead(ctx, user.ID)
}

func notifToDTO(n model.Notification) dto.NotificationDTO {
	return dto.NotificationDTO{
		ID:            n.ID,
		Type:          n.Type,
		Title:         n.Title,
		Message:       n.Message,
		Read:          n.IsRead,
		CreatedAt:     n.CreatedAt,
		ReferenceID:   n.ReferenceID,
		ReferenceType: n.ReferenceType,
	}
}

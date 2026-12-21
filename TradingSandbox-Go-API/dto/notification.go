package dto

import "time"

type NotificationDTO struct {
	ID            int64   `json:"id"`
	Type          string  `json:"type"`
	Title         string  `json:"title"`
	Message       string  `json:"message"`
	Read          bool    `json:"read"`
	CreatedAt     time.Time `json:"createdAt"`
	ReferenceID   *int64  `json:"referenceId"`
	ReferenceType *string `json:"referenceType"`
}

package model

import "time"

type SearchHistoryItem struct {
	ID         int64     `db:"id"`
	UserID     int64     `db:"user_id"`
	Symbol     string    `db:"symbol"`
	SearchedAt time.Time `db:"searched_at"`
}

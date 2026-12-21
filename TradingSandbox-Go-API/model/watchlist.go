package model

import "time"

type WatchlistItem struct {
	ID      int64     `db:"id"`
	UserID  int64     `db:"user_id"`
	Symbol  string    `db:"symbol"`
	AddedAt time.Time `db:"added_at"`
}

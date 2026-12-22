package model

import "time"

type Notification struct {
	ID            int64   `db:"id"`
	UserID        int64   `db:"user_id"`
	Type          string  `db:"type"`
	Title         string  `db:"title"`
	Message       string  `db:"message"`
	IsRead        bool    `db:"is_read"`
	CreatedAt     time.Time `db:"created_at"`
	ReferenceID   *int64  `db:"reference_id"`
	ReferenceType *string `db:"reference_type"`
}

const (
	NotifTradeExecuted    = "TRADE_EXECUTED"
	NotifOrderQueued      = "ORDER_QUEUED"
	NotifOrderExecuted    = "ORDER_EXECUTED"
	NotifOrderFailed      = "ORDER_FAILED"
	NotifOrderCancelled   = "ORDER_CANCELLED"
	NotifAccountVerified  = "ACCOUNT_VERIFIED"
	NotifAccountReset     = "ACCOUNT_RESET"
	NotifPasswordReset    = "PASSWORD_RESET"
	NotifWelcome          = "WELCOME"
	NotifStockSplit       = "STOCK_SPLIT"
)

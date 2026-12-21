package service

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrBadCredentials    = errors.New("invalid email or password")
	ErrEmailNotVerified  = errors.New("email not verified")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrInsufficientShares = errors.New("insufficient shares")
	ErrDuplicate         = errors.New("duplicate")
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrMarketClosed      = errors.New("market is currently closed")
	ErrForbidden         = errors.New("forbidden")
)

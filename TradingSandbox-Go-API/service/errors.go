package service

import "errors"

var (
	ErrNotFound           = errors.New("not found")
	ErrBadCredentials     = errors.New("invalid email or password")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrInsufficientShares = errors.New("insufficient shares")
	ErrDuplicate          = errors.New("duplicate")
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrMarketClosed       = errors.New("market is currently closed")
	ErrForbidden          = errors.New("forbidden")
	ErrTooManyAttempts    = errors.New("Too many failed attempts. Try again in 15 minutes.") //lint:ignore ST1005 shown to users
)

// inputError is an ErrInvalidArgument whose message is shown to the user as is.
type inputError string

func (e inputError) Error() string { return string(e) }
func (e inputError) Unwrap() error { return ErrInvalidArgument }

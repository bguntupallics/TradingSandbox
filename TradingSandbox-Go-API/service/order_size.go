package service

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
)

const (
	shareDecimals = 6 // the precision shares are stored at
	cashDecimals  = 4 // the precision cash is stored at
)

var (
	minOrderAmount = decimal.NewFromInt(1)
	maxOrderSize   = decimal.NewFromInt(1_000_000_000) // shares or dollars
	smallestShare  = decimal.New(1, -shareDecimals)
)

// orderSize is how much to trade: a number of shares, or a dollar amount. Exactly
// one of them is set.
type orderSize struct {
	shares decimal.Decimal
	amount *decimal.Decimal
}

func (o orderSize) inDollars() bool { return o.amount != nil }

// describe returns the size for messages, such as "$50.00 of AAPL" or
// "2.5 shares of AAPL".
func (o orderSize) describe(symbol string) string {
	if o.inDollars() {
		return fmt.Sprintf("$%s of %s", o.amount.StringFixed(2), symbol)
	}
	return describeShares(o.shares, symbol)
}

func describeShares(shares decimal.Decimal, symbol string) string {
	unit := "shares"
	if shares.Equal(decimal.NewFromInt(1)) {
		unit = "share"
	}
	return fmt.Sprintf("%s %s of %s", shares, unit, symbol)
}

// Rounding below never favors the trader, whichever way an order is sized:
// anything else could be repeated to create cash from nothing.

// buy returns the shares an order gets at a price and what they cost. A dollar
// order costs exactly its amount.
func (o orderSize) buy(price decimal.Decimal) (shares, cost decimal.Decimal, err error) {
	if !price.IsPositive() {
		return shares, cost, fmt.Errorf("invalid price %s", price)
	}
	if !o.inDollars() {
		return o.shares, o.shares.Mul(price).RoundUp(cashDecimals), nil
	}
	shares, _ = o.amount.QuoRem(price, shareDecimals) // rounds down
	if shares.IsZero() {
		return shares, cost, inputError("That amount is too small to buy any of this stock")
	}
	return shares, *o.amount, nil
}

// sell returns the shares an order uses up at a price and the cash it brings in. A
// dollar order brings in exactly its amount, unless that is everything held.
func (o orderSize) sell(price, held decimal.Decimal, symbol string) (shares, proceeds decimal.Decimal, err error) {
	if !price.IsPositive() {
		return shares, proceeds, fmt.Errorf("invalid price %s", price)
	}
	if !o.inDollars() {
		if o.shares.GreaterThan(held) {
			return shares, proceeds, fmt.Errorf("%w: you have %s", ErrInsufficientShares, describeShares(held, symbol))
		}
		return o.shares, o.shares.Mul(price).RoundDown(cashDecimals), nil
	}

	// Compare in cents, which is what the user sees, so selling the displayed value
	// sells everything rather than failing or leaving a sliver behind
	value := held.Mul(price)
	if o.amount.GreaterThan(value.Round(2)) {
		return shares, proceeds, fmt.Errorf("%w: your %s is worth $%s", ErrInsufficientShares, symbol, value.StringFixed(2))
	}
	shares, remainder := o.amount.QuoRem(price, shareDecimals)
	if !remainder.IsZero() {
		shares = shares.Add(smallestShare) // rounds up
	}
	if o.amount.Equal(value.Round(2)) || shares.GreaterThanOrEqual(held) {
		return held, value.RoundDown(cashDecimals), nil
	}
	return shares, *o.amount, nil
}

// parseTradeRequest validates a request and returns its normalized symbol, type and
// size.
func parseTradeRequest(req dto.TradeRequest) (symbol, tradeType string, size orderSize, err error) {
	symbol = strings.ToUpper(strings.TrimSpace(req.Symbol))
	tradeType = strings.ToUpper(strings.TrimSpace(req.Type))
	if tradeType != "BUY" && tradeType != "SELL" {
		return "", "", size, inputError("Trade type must be BUY or SELL")
	}

	switch {
	case req.Amount != nil && !req.Quantity.IsZero():
		return "", "", size, inputError("Enter either a number of shares or a dollar amount, not both")
	case req.Amount != nil:
		if err := checkSize(*req.Amount, 2, "Amount"); err != nil {
			return "", "", size, err
		}
		if req.Amount.LessThan(minOrderAmount) {
			return "", "", size, inputError("Dollar orders must be at least $1")
		}
	default:
		if err := checkSize(req.Quantity, shareDecimals, "Quantity"); err != nil {
			return "", "", size, err
		}
	}
	return symbol, tradeType, orderSize{shares: req.Quantity, amount: req.Amount}, nil
}

// checkSize validates a number entered by a user. Finer precision than we store
// would be rounded in one place but not another.
func checkSize(n decimal.Decimal, places int32, name string) error {
	if !n.IsPositive() {
		return inputError(name + " must be greater than zero")
	}
	// Checked first: arithmetic on numbers with huge exponents is very slow
	if n.Exponent() > 9 || n.Exponent() < -30 || n.GreaterThan(maxOrderSize) {
		return inputError(name + " is out of range")
	}
	if !n.Equal(n.Round(places)) {
		return inputError(fmt.Sprintf("%s can have at most %d decimal places", name, places))
	}
	return nil
}

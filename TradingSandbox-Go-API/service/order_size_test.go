package service

import (
	"errors"
	"math/rand"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
)

var dec = decimal.RequireFromString

func dollars(s string) orderSize {
	amount := dec(s)
	return orderSize{amount: &amount}
}

func inShares(s string) orderSize { return orderSize{shares: dec(s)} }

func TestBuySize(t *testing.T) {
	for _, tt := range []struct {
		size                orderSize
		price, shares, cost string
	}{
		{dollars("100"), "341.535", "0.292795", "100"}, // shares round down, cost is exact
		{dollars("100"), "50", "2", "100"},
		{dollars("1"), "750000", "0.000001", "1"},
		{inShares("2.5"), "10.01", "2.5", "25.025"},
		{inShares("0.000001"), "10.01", "0.000001", "0.0001"}, // cost rounds up
	} {
		shares, cost, err := tt.size.buy(dec(tt.price))
		if err != nil || !shares.Equal(dec(tt.shares)) || !cost.Equal(dec(tt.cost)) {
			t.Errorf("%+v at %s: got %s shares for %s (%v)", tt.size, tt.price, shares, cost, err)
		}
	}
	if _, _, err := dollars("1").buy(dec("2000000")); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("too little for any shares: got %v", err)
	}
	if _, _, err := dollars("1").buy(decimal.Zero); err == nil {
		t.Error("a zero price should fail")
	}
}

func TestSellSize(t *testing.T) {
	for name, tt := range map[string]struct {
		size                          orderSize
		price, held, shares, proceeds string
	}{
		"dollars round shares up":              {dollars("100"), "341.535", "5", "0.292796", "100"},
		"dollars that divide evenly":           {dollars("100"), "50", "5", "2", "100"},
		"displayed value sells everything":     {dollars("150.46"), "150.4567", "1", "1", "150.4567"},
		"value rounded down sells everything":  {dollars("150.45"), "150.4549", "1", "1", "150.4549"},
		"a cent less keeps the rest":           {dollars("150.45"), "150.46", "1", "0.999934", "150.45"},
		"shares":                               {inShares("0.292795"), "341.535", "0.292795", "0.292795", "99.9997"},
		"tiny share sales round proceeds down": {inShares("0.000001"), "50", "1", "0.000001", "0"},
	} {
		shares, proceeds, err := tt.size.sell(dec(tt.price), dec(tt.held), "AAPL")
		if err != nil || !shares.Equal(dec(tt.shares)) || !proceeds.Equal(dec(tt.proceeds)) {
			t.Errorf("%s: got %s shares for %s (%v)", name, shares, proceeds, err)
		}
	}
	for name, size := range map[string]orderSize{"dollars": dollars("50.01"), "shares": inShares("1.000001")} {
		if _, _, err := size.sell(dec("50"), dec("1"), "AAPL"); !errors.Is(err, ErrInsufficientShares) {
			t.Errorf("more than held in %s: got %v", name, err)
		}
	}
}

// Whatever the mix of orders at a fixed price, nobody ends up with more than they
// started with.
func TestTradingNeverCreatesMoney(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for range 200 {
		price := decimal.New(rng.Int63n(5_000_000)+1, -4)
		start := decimal.NewFromInt(100_000)
		cash, held := start, decimal.Zero
		for range 60 {
			size := orderSize{shares: decimal.New(rng.Int63n(3_000_000)+1, -shareDecimals)}
			if rng.Intn(2) == 0 {
				amount := decimal.New(rng.Int63n(50_000)+100, -2)
				size = orderSize{amount: &amount}
			}
			if rng.Intn(2) == 0 {
				if shares, cost, err := size.buy(price); err == nil && cost.LessThanOrEqual(cash) {
					cash, held = cash.Sub(cost), held.Add(shares)
				}
			} else if shares, proceeds, err := size.sell(price, held, "X"); err == nil {
				cash, held = cash.Add(proceeds), held.Sub(shares)
			}
			if held.IsNegative() || !held.Equal(held.Round(shareDecimals)) || !cash.Equal(cash.Round(cashDecimals)) {
				t.Fatalf("invalid state: cash %s, held %s", cash, held)
			}
			if worth := cash.Add(held.Mul(price)); worth.GreaterThan(start) {
				t.Fatalf("made money at a fixed price of %s: worth %s", price, worth)
			}
		}
	}
}

func TestParseTradeRequest(t *testing.T) {
	amount := func(s string) *decimal.Decimal { d := dec(s); return &d }
	for name, tt := range map[string]struct {
		req dto.TradeRequest
		ok  bool
	}{
		"shares":                 {dto.TradeRequest{Quantity: dec("1.5")}, true},
		"smallest share":         {dto.TradeRequest{Quantity: dec("0.000001")}, true},
		"trailing zeros":         {dto.TradeRequest{Quantity: dec("2.00000000")}, true},
		"finer than we store":    {dto.TradeRequest{Quantity: dec("0.0000001")}, false},
		"no size":                {dto.TradeRequest{}, false},
		"negative shares":        {dto.TradeRequest{Quantity: dec("-1")}, false},
		"enormous shares":        {dto.TradeRequest{Quantity: dec("1e9999")}, false},
		"dollars":                {dto.TradeRequest{Amount: amount("25.50")}, true},
		"one dollar":             {dto.TradeRequest{Amount: amount("1")}, true},
		"under a dollar":         {dto.TradeRequest{Amount: amount("0.99")}, false},
		"zero dollars":           {dto.TradeRequest{Amount: amount("0")}, false},
		"negative dollars":       {dto.TradeRequest{Amount: amount("-5")}, false},
		"fractions of a cent":    {dto.TradeRequest{Amount: amount("5.001")}, false},
		"enormous dollars":       {dto.TradeRequest{Amount: amount("1e9999")}, false},
		"both shares and amount": {dto.TradeRequest{Quantity: dec("1"), Amount: amount("5")}, false},
	} {
		tt.req.Symbol, tt.req.Type = " aapl ", "buy"
		symbol, tradeType, _, err := parseTradeRequest(tt.req)
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v", name, err)
		}
		if err == nil && (symbol != "AAPL" || tradeType != "BUY") {
			t.Errorf("%s: got %s %s", name, tradeType, symbol)
		}
		if err != nil && !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: %v should be an input error", name, err)
		}
	}
}

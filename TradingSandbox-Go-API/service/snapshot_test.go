package service

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/model"
)

func et(day, hour, min int) time.Time {
	return time.Date(2026, time.March, day, hour, min, 0, 0, nyLoc)
}

func TestCarryForward(t *testing.T) {
	stored := mergeValues(
		[]portfolioValue{{at: et(3, 16, 0), cash: decimal.NewFromInt(103)}, {at: et(4, 16, 0), cash: decimal.NewFromInt(104)}},
		[]model.PortfolioValuePoint{
			{RecordedAt: et(4, 10, 0), CashBalance: decimal.NewFromInt(50), HoldingsValue: decimal.NewFromInt(51)},
			{RecordedAt: et(5, 10, 0), CashBalance: decimal.NewFromInt(105)},
		},
	)
	slots := []time.Time{et(2, 16, 0), et(4, 9, 30), et(4, 10, 30), et(4, 16, 0), et(5, 9, 30), et(5, 10, 0)}
	want := []int64{100000, 103, 101, 104, 104, 105}

	for i, v := range carryForward(stored, slots) {
		if got := v.cash.Add(v.holdings); !got.Equal(decimal.NewFromInt(want[i])) {
			t.Errorf("%s: got %s, want %d", slots[i], got, want[i])
		}
	}
}

func TestMarketDateUsesEasternTime(t *testing.T) {
	// 9 PM ET is already the next day in UTC, which is where the server runs.
	got := marketDate(et(4, 21, 0).UTC())
	if want := time.Date(2026, time.March, 4, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestWeekSlots(t *testing.T) {
	// Fri Mar 6 to Mon Mar 9 at 11:00, spanning a weekend and the DST change.
	slots := weekSlots(time.Date(2026, time.March, 6, 0, 0, 0, 0, time.UTC), et(9, 11, 0), nil)
	if len(slots) != 10 { // 8 on Friday, then 9:30 and 10:30 on Monday
		t.Fatalf("got %d slots: %v", len(slots), slots)
	}
	if !slots[8].Equal(et(9, 9, 30)) {
		t.Errorf("first Monday slot is %s", slots[8])
	}
}

func TestDaySlots(t *testing.T) {
	today := time.Date(2026, time.March, 9, 0, 0, 0, 0, time.UTC)
	points := []model.PortfolioValuePoint{
		{RecordedAt: et(6, 15, 0)}, {RecordedAt: et(9, 9, 31)}, {RecordedAt: et(9, 16, 0)}, {RecordedAt: et(9, 16, 30)},
	}
	if slots := daySlots(today, et(9, 8, 0), points, nil); slots != nil {
		t.Errorf("before the open: got %v, want none", slots)
	}
	// The open and 9:31; not last week's point, nor those from the close on
	if slots := daySlots(today, et(9, 17, 0), duringSessions(points, nil), nil); len(slots) != 2 || !slots[0].Equal(et(9, 9, 30)) {
		t.Errorf("got %v", slots)
	}
}

func trade(kind, symbol string, qty, cost int64, at time.Time) model.Trade {
	return model.Trade{Type: kind, Symbol: symbol, Quantity: decimal.NewFromInt(qty), TotalCost: decimal.NewFromInt(cost), ExecutedAt: at}
}

func TestReplayTradesUsesHoldingsOfThatDay(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, time.March, d, 0, 0, 0, 0, time.UTC) }
	price := decimal.NewFromInt
	trades := []model.Trade{
		trade("BUY", "OLD", 10, 1000, et(3, 10, 0)),
		trade("SELL", "OLD", 10, 1500, et(5, 10, 0)),
		trade("BUY", "NEW", 5, 500, et(5, 10, 1)),
	}
	closes := map[string]map[time.Time]decimal.Decimal{
		"OLD": {day(2): price(90), day(3): price(110), day(4): price(120), day(5): price(1)},
		"NEW": {day(2): price(1), day(3): price(1), day(4): price(1), day(5): price(200)},
	}
	// Flat before the first buy; the 6th has no closes (a holiday) and is skipped.
	want := []int64{100000, 100100, 100200, 101000}
	got := replayTrades(trades, []time.Time{day(2), day(3), day(4), day(5), day(6)}, closes)
	if len(got) != len(want) {
		t.Fatalf("got %d values, want %d", len(got), len(want))
	}
	for i, v := range got {
		if total := v.cash.Add(v.holdings); !total.Equal(decimal.NewFromInt(want[i])) {
			t.Errorf("%s: got %s, want %d", v.at.Format("Jan 2"), total, want[i])
		}
	}
}

func TestReconciles(t *testing.T) {
	trades := []model.Trade{trade("BUY", "AAPL", 10, 1000, et(3, 10, 0))}
	symbol, qty := "AAPL", decimal.NewFromInt(10)
	position := func(cash, reserved int64) []model.Position {
		return []model.Position{{CashBalance: decimal.NewFromInt(cash), ReservedCash: decimal.NewFromInt(reserved), Symbol: &symbol, Quantity: &qty}}
	}
	if !reconciles(trades, position(94000, 5000)) {
		t.Error("cash reserved for a queued buy should count")
	}
	if reconciles(trades, position(94000, 0)) {
		t.Error("missing cash should not reconcile")
	}
}

func TestParseTradeRequestRejectsFineQuantities(t *testing.T) {
	for qty, ok := range map[string]bool{"0.01": true, "1.50": true, "2.000": true, "0.004": false, "1.005": false, "0": false, "-1": false} {
		_, _, err := parseTradeRequest(dto.TradeRequest{Symbol: "AAPL", Type: "BUY", Quantity: decimal.RequireFromString(qty)})
		if (err == nil) != ok {
			t.Errorf("%s: err = %v", qty, err)
		}
	}
}

func TestSlotsFollowMarketHours(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, time.March, d, 0, 0, 0, 0, time.UTC) }
	// The 4th closes at 1 PM and the 5th is a holiday
	hours := map[time.Time]dto.MarketHoursDTO{
		day(4): {Open: et(4, 9, 30), Close: et(4, 13, 0)},
		day(6): {Open: et(6, 9, 30), Close: et(6, 16, 0)},
	}
	slots := weekSlots(day(4), et(6, 9, 45), hours)
	if len(slots) != 6 || !slots[4].Equal(et(4, 13, 0)) || !slots[5].Equal(et(6, 9, 30)) {
		t.Errorf("week: got %v", slots)
	}
	points := []model.PortfolioValuePoint{{RecordedAt: et(4, 12, 0)}, {RecordedAt: et(4, 13, 1)}, {RecordedAt: et(4, 14, 0)}}
	if slots := daySlots(day(4), et(4, 13, 0), duringSessions(points, hours), hours); len(slots) != 2 {
		t.Errorf("half day: got %v", slots)
	}
	if slots := daySlots(day(5), et(5, 15, 0), nil, hours); slots != nil {
		t.Errorf("holiday: got %v", slots)
	}
}

func TestRecordedClose(t *testing.T) {
	session := dto.MarketHoursDTO{Open: et(4, 9, 30), Close: et(4, 13, 0)}
	point := func(at time.Time, cash int64) model.PortfolioValuePoint {
		return model.PortfolioValuePoint{RecordedAt: at, CashBalance: decimal.NewFromInt(cash)}
	}
	for name, tt := range map[string]struct {
		points []model.PortfolioValuePoint
		want   int64 // 0 for none
	}{
		"just after the close": {[]model.PortfolioValuePoint{point(et(4, 12, 59), 1), point(et(4, 13, 0), 2), point(et(4, 13, 1), 3)}, 2},
		"last one before it":   {[]model.PortfolioValuePoint{point(et(4, 12, 58), 1), point(et(4, 16, 30), 2)}, 1},
		"none that day":        {[]model.PortfolioValuePoint{point(et(3, 15, 0), 1)}, 0},
	} {
		got := recordedClose(tt.points, session)
		if (got == nil) != (tt.want == 0) || got != nil && (!got.cash.Equal(decimal.NewFromInt(tt.want)) || !got.at.Equal(session.Close)) {
			t.Errorf("%s: got %+v, want %d", name, got, tt.want)
		}
	}
}

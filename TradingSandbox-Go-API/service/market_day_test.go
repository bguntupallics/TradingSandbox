package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStockDay(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/market-hours") {
			if day := r.URL.Query().Get("start"); day == "2026-03-09" {
				fmt.Fprintf(w, `[{"date":"%s","open":"09:30","close":"13:00"}]`, day)
			} else if day == "2100-03-09" { // hasn't closed yet
				fmt.Fprintf(w, `[{"date":"%s","open":"09:30","close":"16:00"}]`, day)
			} else {
				fmt.Fprint(w, `[]`)
			}
			return
		}
		requests++
		if r.URL.Query().Get("feed") != "sip" {
			t.Errorf("should use official closes: %s", r.URL)
		}
		// Daily bars are stamped midnight Eastern
		fmt.Fprint(w, `{"bars":{"NVDA":[
			{"timestamp":"2026-03-05T05:00:00Z","close":100},
			{"timestamp":"2026-03-06T05:00:00Z","close":110},
			{"timestamp":"2026-03-09T04:00:00Z","close":120},
			{"timestamp":"2100-03-09T05:00:00Z","close":130}]}}`)
	}))
	defer server.Close()
	s := NewPriceService(server.URL, "k", nil)
	ctx := context.Background()

	monday := time.Date(2026, time.March, 9, 0, 0, 0, 0, time.UTC)
	for range 2 {
		day, err := s.StockDay(ctx, "NVDA", monday)
		if err != nil {
			t.Fatal(err)
		}
		if day.PreviousClose.IntPart() != 110 || day.Close.IntPart() != 120 {
			t.Errorf("got previous %s, close %s", day.PreviousClose, day.Close)
		}
		if !day.Hours.Close.Equal(et(9, 13, 0)) {
			t.Errorf("half day closes at %s", day.Hours.Close)
		}
	}
	if requests != 1 {
		t.Errorf("made %d price requests, want 1", requests)
	}

	open, err := s.StockDay(ctx, "NVDA", time.Date(2100, time.March, 9, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if open.Close != nil {
		t.Errorf("a day that hasn't closed has close %s", open.Close)
	}
	saturday, err := s.StockDay(ctx, "NVDA", monday.AddDate(0, 0, -2))
	if err != nil {
		t.Fatal(err)
	}
	if saturday.Hours != nil || saturday.PreviousClose.IntPart() != 110 {
		t.Errorf("got %+v", saturday)
	}
}

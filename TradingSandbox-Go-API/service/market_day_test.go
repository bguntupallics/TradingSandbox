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

func TestLatestSession(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		// Thursday the 5th closes early and Friday the 6th is a holiday
		fmt.Fprint(w, `[{"date":"2026-03-04","open":"09:30","close":"16:00"},
			{"date":"2026-03-05","open":"09:30","close":"13:00"},
			{"date":"2026-03-09","open":"09:30","close":"16:00"}]`)
	}))
	defer server.Close()

	for _, tt := range []struct {
		now, close time.Time
		open       bool
	}{
		{et(5, 12, 0), et(5, 13, 0), true},
		{et(5, 13, 0), et(5, 13, 0), false},
		{et(8, 12, 0), et(5, 13, 0), false}, // Sunday after the holiday
		{et(9, 9, 0), et(5, 13, 0), false},  // before Monday's open
		{et(9, 9, 30), et(9, 16, 0), true},
	} {
		got, open := NewPriceService(server.URL, "k", nil).LatestSession(context.Background(), tt.now)
		if !got.Close.Equal(tt.close) || open != tt.open {
			t.Errorf("%s: got close %s, open %t", tt.now, got.Close, open)
		}
	}

	status = http.StatusServiceUnavailable
	got, _ := NewPriceService(server.URL, "k", nil).LatestSession(context.Background(), et(8, 12, 0))
	if !got.Close.Equal(et(6, 16, 0)) {
		t.Errorf("without a calendar: got %s, want Friday at 4 PM", got.Close)
	}
}

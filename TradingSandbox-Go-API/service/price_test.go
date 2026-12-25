package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPreviousClose(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Query().Get("feed") != "sip" {
			t.Errorf("should use official closes: %s", r.URL)
		}
		// Daily bars are stamped midnight Eastern. Monday's own bar must be ignored.
		fmt.Fprint(w, `{"bars":{"NVDA":[
			{"timestamp":"2026-03-05T05:00:00Z","close":100},
			{"timestamp":"2026-03-06T05:00:00Z","close":110},
			{"timestamp":"2026-03-09T04:00:00Z","close":120}]}}`)
	}))
	defer server.Close()
	s := NewPriceService(server.URL, "k", nil)

	monday := time.Date(2026, time.March, 9, 0, 0, 0, 0, time.UTC)
	for range 2 {
		got, err := s.PreviousClose(context.Background(), "NVDA", monday)
		if err != nil {
			t.Fatal(err)
		}
		if got.Date != "2026-03-06" || got.ClosingPrice.IntPart() != 110 {
			t.Errorf("got %+v, want Friday's close", got)
		}
	}
	if requests != 1 {
		t.Errorf("made %d requests, want 1", requests)
	}
}

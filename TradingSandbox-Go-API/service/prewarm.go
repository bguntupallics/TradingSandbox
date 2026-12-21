package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/repo"
)

// Top 30 most-traded US tickers for prewarm tier 1.
var popularSymbols = []string{
	"AAPL", "MSFT", "NVDA", "GOOGL", "AMZN", "META", "TSLA", "BRK.B",
	"AVGO", "JPM", "LLY", "V", "UNH", "MA", "XOM", "COST", "HD",
	"PG", "JNJ", "NFLX", "ABBV", "CRM", "BAC", "AMD", "KO",
	"PEP", "MRK", "TMO", "ORCL", "DIS",
}

const maxPrewarmSymbols = 100

// PrewarmCompanyInfo fetches company info for popular + user-held symbols
// to populate the Go and Python caches before users request them.
func PrewarmCompanyInfo(
	ctx context.Context,
	priceSvc *PriceService,
	holdingRepo *repo.HoldingRepo,
	watchlistRepo *repo.WatchlistRepo,
) {
	// Collect user-driven symbols from DB
	symbolSet := make(map[string]bool)
	for _, s := range popularSymbols {
		symbolSet[s] = true
	}

	if holdings, err := holdingRepo.FindAllDistinctSymbols(ctx); err == nil {
		for _, s := range holdings {
			symbolSet[s] = true
		}
	} else {
		slog.Warn("prewarm: failed to query holding symbols", "err", err)
	}

	if watchlist, err := watchlistRepo.FindAllDistinctSymbols(ctx); err == nil {
		for _, s := range watchlist {
			symbolSet[s] = true
		}
	} else {
		slog.Warn("prewarm: failed to query watchlist symbols", "err", err)
	}

	// Build capped list
	symbols := make([]string, 0, len(symbolSet))
	for s := range symbolSet {
		symbols = append(symbols, s)
		if len(symbols) >= maxPrewarmSymbols {
			break
		}
	}

	slog.Info("prewarm: starting company info prefetch", "symbols", len(symbols))

	fetched := 0
	for _, sym := range symbols {
		// Respect context cancellation
		if ctx.Err() != nil {
			break
		}

		_, err := priceSvc.GetCompanyInfo(ctx, sym)
		if err != nil {
			slog.Debug("prewarm: failed to fetch company info", "symbol", sym, "err", err)
			continue
		}
		fetched++

		// Throttle to avoid overwhelming yfinance / Python API
		time.Sleep(200 * time.Millisecond)
	}

	slog.Info("prewarm: company info prefetch complete", "fetched", fetched, "total", len(symbols))
}

package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

const (
	pollInterval    = 5 * time.Second
	maxSymbols      = 200 // one upstream request
	maxConnsPerUser = 3
)

// Hub maintains the set of active clients and broadcasts price updates.
type Hub struct {
	clients    map[*Client]bool
	unregister chan *Client

	mu         sync.RWMutex
	lastPrices map[string]float64
	userConns  map[string]int

	priceSvc *service.PriceService
}

func NewHub(priceSvc *service.PriceService) *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		unregister: make(chan *Client),
		lastPrices: make(map[string]float64),
		userConns:  make(map[string]int),
		priceSvc:   priceSvc,
	}
}

// TryRegister attempts to register a client, enforcing per-user connection limits.
// Returns true if the client was accepted, false if the user has too many connections.
func (h *Hub) TryRegister(client *Client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if client.UserID != "" && h.userConns[client.UserID] >= maxConnsPerUser {
		slog.Warn("ws connection limit exceeded", "user", client.UserID, "limit", maxConnsPerUser)
		return false
	}

	h.clients[client] = true
	if client.UserID != "" {
		h.userConns[client.UserID]++
	}
	slog.Info("ws client connected", "user", client.UserID, "total", len(h.clients))
	return true
}

// Run starts the hub's main loop. Cancel the context to stop it.
func (h *Hub) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			for client := range h.clients {
				close(client.send)
				delete(h.clients, client)
			}
			h.mu.Unlock()
			return

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				close(client.send)
				delete(h.clients, client)
				if client.UserID != "" {
					h.userConns[client.UserID]--
					if h.userConns[client.UserID] <= 0 {
						delete(h.userConns, client.UserID)
					}
				}
			}
			h.mu.Unlock()
			slog.Info("ws client disconnected", "user", client.UserID, "total", len(h.clients))

		case <-ticker.C:
			h.pollAndBroadcast(ctx)
		}
	}
}

// pollAndBroadcast aggregates unique symbols, polls prices, and broadcasts changes.
func (h *Hub) pollAndBroadcast(ctx context.Context) {
	h.mu.RLock()
	if len(h.clients) == 0 {
		h.mu.RUnlock()
		return
	}

	// Aggregate unique symbols across all clients
	symbolSet := make(map[string]bool)
	for client := range h.clients {
		for _, sym := range client.GetSubscriptions() {
			symbolSet[sym] = true
		}
	}
	h.mu.RUnlock()

	if len(symbolSet) == 0 {
		return
	}

	// Clean up lastPrices for symbols no longer subscribed
	h.mu.Lock()
	for sym := range h.lastPrices {
		if !symbolSet[sym] {
			delete(h.lastPrices, sym)
		}
	}
	h.mu.Unlock()

	// Cap at maxSymbols to keep it to one request
	symbols := make([]string, 0, len(symbolSet))
	for sym := range symbolSet {
		symbols = append(symbols, sym)
		if len(symbols) >= maxSymbols {
			break
		}
	}

	ctx, cancel := context.WithTimeout(ctx, pollInterval)
	defer cancel()
	trades, err := h.priceSvc.GetLatestTrades(ctx, symbols)
	if err != nil {
		slog.Warn("ws price poll failed", "symbols", len(symbols), "err", err)
		return
	}

	for sym, trade := range trades {
		// Check if price changed
		h.mu.Lock()
		lastPrice, exists := h.lastPrices[sym]
		if exists && lastPrice == trade.Price {
			h.mu.Unlock()
			continue
		}
		h.lastPrices[sym] = trade.Price
		h.mu.Unlock()

		// Build update message
		update := PriceUpdate{
			Type:      "price_update",
			Symbol:    sym,
			Price:     trade.Price,
			Timestamp: trade.Timestamp,
		}
		data, err := json.Marshal(update)
		if err != nil {
			continue
		}

		// Broadcast to subscribed clients
		h.mu.RLock()
		for client := range h.clients {
			if client.IsSubscribed(sym) {
				client.Send(data)
			}
		}
		h.mu.RUnlock()
	}
}

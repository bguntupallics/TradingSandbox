package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type TradeHandler struct {
	tradingSvc  *service.TradingService
	snapshotSvc *service.SnapshotService
}

func NewTradeHandler(tradingSvc *service.TradingService, snapshotSvc *service.SnapshotService) *TradeHandler {
	return &TradeHandler{tradingSvc: tradingSvc, snapshotSvc: snapshotSvc}
}

func (h *TradeHandler) ExecuteTrade(w http.ResponseWriter, r *http.Request) {
	var req dto.TradeRequest
	if err := decodeJSON(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.tradingSvc.ExecuteTrade(r.Context(), getUsername(r), req)
	if err != nil {
		if errors.Is(err, service.ErrMarketClosed) {
			// Auto-queue the order
			queued, qErr := h.tradingSvc.QueueOrder(r.Context(), getUsername(r), req)
			if qErr != nil {
				handleServiceError(w, r, qErr)
				return
			}
			respondJSON(w, http.StatusOK, queued)
			return
		}
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *TradeHandler) GetPortfolio(w http.ResponseWriter, r *http.Request) {
	portfolio, err := h.tradingSvc.GetPortfolio(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, portfolio)
}

func (h *TradeHandler) GetHolding(w http.ResponseWriter, r *http.Request) {
	holding, err := h.tradingSvc.GetHolding(r.Context(), getUsername(r), chi.URLParam(r, "symbol"))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, holding)
}

func (h *TradeHandler) GetTradeHistory(w http.ResponseWriter, r *http.Request) {
	pageStr := r.URL.Query().Get("page")
	sizeStr := r.URL.Query().Get("size")

	if pageStr != "" && sizeStr != "" {
		page, _ := strconv.Atoi(pageStr)
		size, _ := strconv.Atoi(sizeStr)
		if size <= 0 {
			size = 20
		}
		result, err := h.tradingSvc.GetTradeHistoryPaginated(r.Context(), getUsername(r), page, size)
		if err != nil {
			handleServiceError(w, r, err)
			return
		}
		respondJSON(w, http.StatusOK, result)
		return
	}

	// Return all trades as a list
	trades, err := h.tradingSvc.GetTradeHistoryAll(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, trades)
}

func (h *TradeHandler) GetPendingOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.tradingSvc.GetPendingOrders(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, orders)
}

func (h *TradeHandler) CancelPendingOrder(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid order ID")
		return
	}

	if err := h.tradingSvc.CancelPendingOrder(r.Context(), getUsername(r), id); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetPortfolioClose returns the portfolio at the last close, or null while the
// market is open.
func (h *TradeHandler) GetPortfolioClose(w http.ResponseWriter, r *http.Request) {
	result, err := h.snapshotSvc.GetClose(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *TradeHandler) GetPortfolioHistory(w http.ResponseWriter, r *http.Request) {
	daysStr := r.URL.Query().Get("days")
	days := 30
	if daysStr != "" {
		if d, err := strconv.Atoi(daysStr); err == nil {
			days = d
		}
	}

	var history []dto.PortfolioSnapshotDTO
	var err error
	if days == 1 || days == 7 {
		history, err = h.snapshotSvc.GetIntradayHistory(r.Context(), getUsername(r), days)
	} else {
		history, err = h.snapshotSvc.GetHistory(r.Context(), getUsername(r), days)
	}
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, history)
}

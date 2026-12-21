package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type WatchlistHandler struct {
	watchlistSvc *service.WatchlistService
}

func NewWatchlistHandler(watchlistSvc *service.WatchlistService) *WatchlistHandler {
	return &WatchlistHandler{watchlistSvc: watchlistSvc}
}

func (h *WatchlistHandler) GetWatchlist(w http.ResponseWriter, r *http.Request) {
	items, err := h.watchlistSvc.GetWatchlist(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, items)
}

func (h *WatchlistHandler) Add(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	item, err := h.watchlistSvc.Add(r.Context(), getUsername(r), symbol)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, item)
}

func (h *WatchlistHandler) Remove(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	if err := h.watchlistSvc.Remove(r.Context(), getUsername(r), symbol); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *WatchlistHandler) IsWatching(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	watching, err := h.watchlistSvc.IsWatching(r.Context(), getUsername(r), symbol)
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, map[string]bool{"watching": watching})
}

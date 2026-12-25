package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

type SearchHistoryHandler struct {
	searchHistorySvc *service.SearchHistoryService
}

func NewSearchHistoryHandler(searchHistorySvc *service.SearchHistoryService) *SearchHistoryHandler {
	return &SearchHistoryHandler{searchHistorySvc: searchHistorySvc}
}

func (h *SearchHistoryHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	items, err := h.searchHistorySvc.GetRecentSearches(r.Context(), getUsername(r))
	if err != nil {
		handleServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, items)
}

func (h *SearchHistoryHandler) RecordSearch(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	if err := h.searchHistorySvc.RecordSearch(r.Context(), getUsername(r), symbol); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SearchHistoryHandler) RemoveSearch(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	if err := h.searchHistorySvc.RemoveSearch(r.Context(), getUsername(r), symbol); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SearchHistoryHandler) ClearHistory(w http.ResponseWriter, r *http.Request) {
	if err := h.searchHistorySvc.ClearSearches(r.Context(), getUsername(r)); err != nil {
		handleServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

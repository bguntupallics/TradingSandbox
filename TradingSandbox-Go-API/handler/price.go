package handler

import (
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/bhargavguntupalli/tradingsandbox-go-api/dto"
	"github.com/bhargavguntupalli/tradingsandbox-go-api/service"
)

var symbolPattern = regexp.MustCompile(`^[A-Z]{1,5}$`)

type PriceHandler struct {
	priceSvc *service.PriceService
}

func NewPriceHandler(priceSvc *service.PriceService) *PriceHandler {
	return &PriceHandler{priceSvc: priceSvc}
}

func validateSymbol(symbol string) bool {
	return symbolPattern.MatchString(symbol)
}

func (h *PriceHandler) GetOne(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	dateStr := chi.URLParam(r, "date")

	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid date format")
		return
	}

	result, err := h.priceSvc.FindOne(r.Context(), symbol, date)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch price")
		return
	}
	if result == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// StockDay returns the official closes used to measure a stock's change on a date.
func (h *PriceHandler) StockDay(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	date, err := time.Parse("2006-01-02", chi.URLParam(r, "date"))
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid date format")
		return
	}
	result, err := h.priceSvc.StockDay(r.Context(), symbol, date)
	if err != nil {
		slog.Warn("failed to load stock day", "symbol", symbol, "err", err)
		respondError(w, http.StatusServiceUnavailable, "Failed to fetch closing prices")
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// MarketHours returns a date's regular hours, or null if the market is closed.
func (h *PriceHandler) MarketHours(w http.ResponseWriter, r *http.Request) {
	date, err := time.Parse("2006-01-02", chi.URLParam(r, "date"))
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid date format")
		return
	}
	hours, err := h.priceSvc.MarketHours(r.Context(), date, date)
	if err != nil {
		slog.Warn("failed to load market hours", "err", err)
		respondError(w, http.StatusServiceUnavailable, "Failed to fetch market hours")
		return
	}
	if day, ok := hours[date]; ok {
		respondJSON(w, http.StatusOK, day)
		return
	}
	respondJSON(w, http.StatusOK, nil)
}

func (h *PriceHandler) LastWeek(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	end := time.Now()
	start := end.AddDate(0, 0, -7)
	result, err := h.priceSvc.FindRange(r.Context(), symbol, start, end)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch prices")
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) LastMonth(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	end := time.Now()
	start := end.AddDate(0, -1, 0)
	result, err := h.priceSvc.FindRange(r.Context(), symbol, start, end)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch prices")
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) LastYear(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	end := time.Now()
	start := end.AddDate(-1, 0, 0)
	result, err := h.priceSvc.FindRange(r.Context(), symbol, start, end)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch prices")
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) LatestTrade(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	result, err := h.priceSvc.GetLatestTrade(r.Context(), symbol)
	if err != nil || result == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) MarketStatus(w http.ResponseWriter, r *http.Request) {
	result, err := h.priceSvc.FetchMarketStatus(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch market status")
		return
	}
	// Convert to camelCase response matching Spring Boot's Jackson output
	respondJSON(w, http.StatusOK, result.ToResponse())
}

func (h *PriceHandler) GetByPeriod(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	period := chi.URLParam(r, "period")

	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}

	tp, ok := dto.TimePeriods[strings.ToUpper(period)]
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	result, err := h.priceSvc.FindByPeriod(r.Context(), symbol, tp)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch price data")
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) SearchStocks(w http.ResponseWriter, r *http.Request) {
	query := chi.URLParam(r, "query")
	limitStr := r.URL.Query().Get("limit")
	limit := 10
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil {
			limit = l
		}
	}
	result, err := h.priceSvc.SearchStocks(r.Context(), query, limit)
	if err != nil {
		respondJSON(w, http.StatusOK, dto.StockSearchResultDTO{Suggestions: []dto.StockSuggestionDTO{}})
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) ValidateSymbol(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	result, err := h.priceSvc.ValidateSymbol(r.Context(), symbol)
	if err != nil || !result.Valid {
		respondJSON(w, http.StatusNotFound, result)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

func (h *PriceHandler) GetCompanyInfo(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if !validateSymbol(symbol) {
		respondError(w, http.StatusBadRequest, "Invalid stock symbol: must be 1-5 uppercase letters")
		return
	}
	result, err := h.priceSvc.GetCompanyInfo(r.Context(), symbol)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, result)
}

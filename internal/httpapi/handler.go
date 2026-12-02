package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
)

const maxUnixSeconds int64 = 253402300799

type PriceService interface {
	All(ctx context.Context, ticker string) ([]domain.Price, error)
	Latest(ctx context.Context, ticker string) (domain.Price, error)
	InRange(ctx context.Context, ticker string, from, to time.Time) ([]domain.Price, error)
}

type Handler struct {
	prices PriceService
	logger *slog.Logger
}

func NewHandler(prices PriceService, logger *slog.Logger) *Handler {
	return &Handler{prices: prices, logger: logger}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("GET /api/v1/prices", h.listPrices)
	mux.HandleFunc("GET /api/v1/prices/latest", h.latestPrice)
	mux.HandleFunc("GET /api/v1/prices/range", h.pricesInRange)

	return mux
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (h *Handler) listPrices(w http.ResponseWriter, r *http.Request) {
	ticker, err := requiredQuery(r, "ticker")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	prices, err := h.prices.All(r.Context(), ticker)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toPricesResponse(prices))
}

func (h *Handler) latestPrice(w http.ResponseWriter, r *http.Request) {
	ticker, err := requiredQuery(r, "ticker")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	price, err := h.prices.Latest(r.Context(), ticker)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toPriceResponse(price))
}

func (h *Handler) pricesInRange(w http.ResponseWriter, r *http.Request) {
	ticker, err := requiredQuery(r, "ticker")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	from, err := unixTimeQuery(r, "from")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	to, err := unixTimeQuery(r, "to")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	prices, err := h.prices.InRange(r.Context(), ticker, from, to)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toPricesResponse(prices))
}

func requiredQuery(r *http.Request, name string) (string, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return "", fmt.Errorf("query parameter %q is required", name)
	}

	return value, nil
}

func unixTimeQuery(r *http.Request, name string) (time.Time, error) {
	value, err := requiredQuery(r, name)
	if err != nil {
		return time.Time{}, err
	}

	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil || seconds < 0 || seconds > maxUnixSeconds {
		return time.Time{}, fmt.Errorf("query parameter %q must be a unix timestamp in seconds from 0 to %d", name, maxUnixSeconds)
	}

	return time.Unix(seconds, 0).UTC(), nil
}

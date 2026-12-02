package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
)

type healthResponse struct {
	Status string `json:"status"`
}

type priceResponse struct {
	Ticker    string          `json:"ticker"`
	Price     decimal.Decimal `json:"price"`
	Timestamp int64           `json:"timestamp"`
}

type pricesResponse struct {
	Prices []priceResponse `json:"prices"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func toPriceResponse(price domain.Price) priceResponse {
	return priceResponse{
		Ticker:    price.Ticker,
		Price:     price.Value,
		Timestamp: price.FetchedAt.Unix(),
	}
}

func toPricesResponse(prices []domain.Price) pricesResponse {
	list := make([]priceResponse, 0, len(prices))
	for _, price := range prices {
		list = append(list, toPriceResponse(price))
	}

	return pricesResponse{Prices: list}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrUnsupportedTicker), errors.Is(err, domain.ErrInvalidTimeRange):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrPriceNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		h.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

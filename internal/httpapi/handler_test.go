package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/httpapi"
)

type rangeCall struct {
	ticker   string
	from, to time.Time
}

type fakeService struct {
	prices     []domain.Price
	latest     domain.Price
	err        error
	tickers    []string
	rangeCalls []rangeCall
}

func (f *fakeService) All(_ context.Context, ticker string) ([]domain.Price, error) {
	f.tickers = append(f.tickers, ticker)
	return f.prices, f.err
}

func (f *fakeService) Latest(_ context.Context, ticker string) (domain.Price, error) {
	f.tickers = append(f.tickers, ticker)
	return f.latest, f.err
}

func (f *fakeService) InRange(_ context.Context, ticker string, from, to time.Time) ([]domain.Price, error) {
	f.tickers = append(f.tickers, ticker)
	f.rangeCalls = append(f.rangeCalls, rangeCall{ticker: ticker, from: from, to: to})
	return f.prices, f.err
}

func testPrice(ticker, value string, unix int64) domain.Price {
	return domain.Price{ID: 1, Ticker: ticker, Value: decimal.RequireFromString(value), FetchedAt: time.Unix(unix, 0).UTC()}
}

func serve(t *testing.T, svc httpapi.PriceService, logs *bytes.Buffer, method, target string) *httptest.ResponseRecorder {
	t.Helper()

	logger := slog.New(slog.NewJSONHandler(logs, nil))
	rec := httptest.NewRecorder()
	httpapi.NewHandler(svc, logger).Routes().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, target, nil))

	return rec
}

func TestHandler(t *testing.T) {
	btc := testPrice("btc_usd", "60155.55", 1796200956)
	eth := testPrice("eth_usd", "3500.12345678", 1796201016)
	unsupported := fmt.Errorf("%w: %q", domain.ErrUnsupportedTicker, "doge_usd")

	tests := []struct {
		name        string
		method      string
		target      string
		svc         *fakeService
		wantStatus  int
		wantBody    string
		wantTickers []string
	}{
		{
			name:       "health",
			method:     http.MethodGet,
			target:     "/health",
			svc:        &fakeService{},
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ok"}`,
		},
		{
			name:        "all prices",
			method:      http.MethodGet,
			target:      "/api/v1/prices?ticker=btc_usd",
			svc:         &fakeService{prices: []domain.Price{btc, testPrice("btc_usd", "60200", 1796201016)}},
			wantStatus:  http.StatusOK,
			wantBody:    `{"prices":[{"ticker":"btc_usd","price":"60155.55","timestamp":1796200956},{"ticker":"btc_usd","price":"60200","timestamp":1796201016}]}`,
			wantTickers: []string{"btc_usd"},
		},
		{
			name:        "all prices empty",
			method:      http.MethodGet,
			target:      "/api/v1/prices?ticker=eth_usd",
			svc:         &fakeService{},
			wantStatus:  http.StatusOK,
			wantBody:    `{"prices":[]}`,
			wantTickers: []string{"eth_usd"},
		},
		{
			name:       "all prices without ticker",
			method:     http.MethodGet,
			target:     "/api/v1/prices",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"ticker\" is required"}`,
		},
		{
			name:        "all prices unsupported ticker",
			method:      http.MethodGet,
			target:      "/api/v1/prices?ticker=doge_usd",
			svc:         &fakeService{err: unsupported},
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"error":"unsupported ticker: \"doge_usd\""}`,
			wantTickers: []string{"doge_usd"},
		},
		{
			name:        "latest price",
			method:      http.MethodGet,
			target:      "/api/v1/prices/latest?ticker=eth_usd",
			svc:         &fakeService{latest: eth},
			wantStatus:  http.StatusOK,
			wantBody:    `{"ticker":"eth_usd","price":"3500.12345678","timestamp":1796201016}`,
			wantTickers: []string{"eth_usd"},
		},
		{
			name:       "latest price without ticker",
			method:     http.MethodGet,
			target:     "/api/v1/prices/latest?ticker=",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"ticker\" is required"}`,
		},
		{
			name:        "latest price not found",
			method:      http.MethodGet,
			target:      "/api/v1/prices/latest?ticker=btc_usd",
			svc:         &fakeService{err: fmt.Errorf("get latest btc_usd price: %w", domain.ErrPriceNotFound)},
			wantStatus:  http.StatusNotFound,
			wantBody:    `{"error":"get latest btc_usd price: price not found"}`,
			wantTickers: []string{"btc_usd"},
		},
		{
			name:        "prices in range",
			method:      http.MethodGet,
			target:      "/api/v1/prices/range?ticker=btc_usd&from=1796200000&to=1796210000",
			svc:         &fakeService{prices: []domain.Price{btc}},
			wantStatus:  http.StatusOK,
			wantBody:    `{"prices":[{"ticker":"btc_usd","price":"60155.55","timestamp":1796200956}]}`,
			wantTickers: []string{"btc_usd"},
		},
		{
			name:       "prices in range without from",
			method:     http.MethodGet,
			target:     "/api/v1/prices/range?ticker=btc_usd&to=10",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"from\" is required"}`,
		},
		{
			name:       "prices in range without to",
			method:     http.MethodGet,
			target:     "/api/v1/prices/range?ticker=btc_usd&from=10",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"to\" is required"}`,
		},
		{
			name:       "prices in range with invalid from",
			method:     http.MethodGet,
			target:     "/api/v1/prices/range?ticker=btc_usd&from=abc&to=10",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"from\" must be a unix timestamp in seconds from 0 to 253402300799"}`,
		},
		{
			name:       "prices in range with fractional to",
			method:     http.MethodGet,
			target:     "/api/v1/prices/range?ticker=btc_usd&from=1&to=10.5",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"to\" must be a unix timestamp in seconds from 0 to 253402300799"}`,
		},
		{
			name:       "prices in range with negative from",
			method:     http.MethodGet,
			target:     "/api/v1/prices/range?ticker=btc_usd&from=-1&to=10",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"from\" must be a unix timestamp in seconds from 0 to 253402300799"}`,
		},
		{
			name:       "prices in range with to after year 9999",
			method:     http.MethodGet,
			target:     "/api/v1/prices/range?ticker=btc_usd&from=1&to=9223372036854775806",
			svc:        &fakeService{},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"query parameter \"to\" must be a unix timestamp in seconds from 0 to 253402300799"}`,
		},
		{
			name:        "prices in range with upper bound",
			method:      http.MethodGet,
			target:      "/api/v1/prices/range?ticker=btc_usd&from=0&to=253402300799",
			svc:         &fakeService{},
			wantStatus:  http.StatusOK,
			wantBody:    `{"prices":[]}`,
			wantTickers: []string{"btc_usd"},
		},
		{
			name:        "prices in range with from after to",
			method:      http.MethodGet,
			target:      "/api/v1/prices/range?ticker=btc_usd&from=20&to=10",
			svc:         &fakeService{err: fmt.Errorf("%w: from 20 is after to 10", domain.ErrInvalidTimeRange)},
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"error":"invalid time range: from 20 is after to 10"}`,
			wantTickers: []string{"btc_usd"},
		},
		{
			name:       "method not allowed",
			method:     http.MethodPost,
			target:     "/api/v1/prices?ticker=btc_usd",
			svc:        &fakeService{},
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "unknown route",
			method:     http.MethodGet,
			target:     "/api/v1/unknown",
			svc:        &fakeService{},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			rec := serve(t, tt.svc, &logs, tt.method, tt.target)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" {
				if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
					t.Errorf("body = %s, want %s", got, tt.wantBody)
				}
				if got := rec.Header().Get("Content-Type"); got != "application/json" {
					t.Errorf("Content-Type = %q, want application/json", got)
				}
			}
			if fmt.Sprint(tt.svc.tickers) != fmt.Sprint(tt.wantTickers) {
				t.Errorf("service called with %v, want %v", tt.svc.tickers, tt.wantTickers)
			}
			if logs.Len() != 0 {
				t.Errorf("unexpected logs: %s", logs.String())
			}
		})
	}
}

func TestHandler_PricesInRange_PassesUnixBounds(t *testing.T) {
	svc := &fakeService{}

	rec := serve(t, svc, &bytes.Buffer{}, http.MethodGet, "/api/v1/prices/range?ticker=eth_usd&from=1796200000&to=1796210000")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if len(svc.rangeCalls) != 1 {
		t.Fatalf("InRange called %d times, want 1", len(svc.rangeCalls))
	}
	call := svc.rangeCalls[0]
	if call.from.Unix() != 1796200000 || call.to.Unix() != 1796210000 {
		t.Errorf("range = [%d, %d], want [1796200000, 1796210000]", call.from.Unix(), call.to.Unix())
	}
	if call.from.Location() != time.UTC || call.to.Location() != time.UTC {
		t.Errorf("range locations = %v, %v, want UTC", call.from.Location(), call.to.Location())
	}
}

func TestHandler_InternalErrorHidesDetails(t *testing.T) {
	routes := []string{
		"/api/v1/prices?ticker=btc_usd",
		"/api/v1/prices/latest?ticker=btc_usd",
		"/api/v1/prices/range?ticker=btc_usd&from=1&to=2",
	}

	for _, target := range routes {
		t.Run(target, func(t *testing.T) {
			var logs bytes.Buffer
			svc := &fakeService{err: errors.New("db is down: password=secret")}

			rec := serve(t, svc, &logs, http.MethodGet, target)

			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
			}
			if got, want := strings.TrimSpace(rec.Body.String()), `{"error":"internal server error"}`; got != want {
				t.Errorf("body = %s, want %s", got, want)
			}
			if !strings.Contains(logs.String(), "db is down") {
				t.Errorf("error is not logged, logs: %s", logs.String())
			}
		})
	}
}

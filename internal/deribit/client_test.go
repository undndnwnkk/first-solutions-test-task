package deribit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/deribit"
)

const (
	basePath      = "/api/v2"
	indexName     = "btc_usd"
	wantPath      = basePath + "/public/get_index_price"
	successBody   = `{"jsonrpc":"2.0","result":{"estimated_delivery_price":59754.03,"index_price":59754.03},"usIn":1796196232512794,"usOut":1796196232513059,"usDiff":265,"testnet":false}`
	apiErrorBody  = `{"jsonrpc":"2.0","error":{"code":-32602,"data":{"reason":"invalid index","param":"index_name"},"message":"Invalid params"},"testnet":false}`
	htmlErrorBody = `<html><body>502 Bad Gateway</body></html>`
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *deribit.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return deribit.NewClient(server.Client(), server.URL+basePath)
}

func respondWith(t *testing.T, status int, body string) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want %s", r.Method, http.MethodGet)
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		if got := r.URL.Query().Get("index_name"); got != indexName {
			t.Errorf("index_name = %q, want %q", got, indexName)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestClient_IndexPrice_Success(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantPrice string
	}{
		{
			name:      "real deribit response",
			body:      successBody,
			wantPrice: "59754.03",
		},
		{
			name:      "precision beyond float64 is preserved",
			body:      `{"jsonrpc":"2.0","result":{"index_price":98765432109876.12345678}}`,
			wantPrice: "98765432109876.12345678",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient(t, respondWith(t, http.StatusOK, tt.body))

			got, err := client.IndexPrice(context.Background(), indexName)
			if err != nil {
				t.Fatalf("IndexPrice() unexpected error: %v", err)
			}

			if want := decimal.RequireFromString(tt.wantPrice); !got.Equal(want) {
				t.Errorf("IndexPrice() = %s, want %s", got, want)
			}
		})
	}
}

func TestClient_IndexPrice_APIError(t *testing.T) {
	client := newTestClient(t, respondWith(t, http.StatusBadRequest, apiErrorBody))

	_, err := client.IndexPrice(context.Background(), indexName)

	var apiErr *deribit.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("IndexPrice() error = %v, want *deribit.APIError", err)
	}
	if apiErr.Code != -32602 {
		t.Errorf("APIError.Code = %d, want -32602", apiErr.Code)
	}
	if apiErr.Message != "Invalid params" {
		t.Errorf("APIError.Message = %q, want %q", apiErr.Message, "Invalid params")
	}
}

func TestClient_IndexPrice_InvalidResponse(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"html instead of json", http.StatusBadGateway, htmlErrorBody},
		{"non-200 status without error field", http.StatusInternalServerError, `{"jsonrpc":"2.0"}`},
		{"no result", http.StatusOK, `{"jsonrpc":"2.0"}`},
		{"empty result", http.StatusOK, `{"jsonrpc":"2.0","result":{}}`},
		{"null index price", http.StatusOK, `{"jsonrpc":"2.0","result":{"index_price":null}}`},
		{"zero index price", http.StatusOK, `{"jsonrpc":"2.0","result":{"index_price":0}}`},
		{"negative index price", http.StatusOK, `{"jsonrpc":"2.0","result":{"index_price":-1.5}}`},
		{"index price as text", http.StatusOK, `{"jsonrpc":"2.0","result":{"index_price":"abc"}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient(t, respondWith(t, tt.status, tt.body))

			got, err := client.IndexPrice(context.Background(), indexName)
			if err == nil {
				t.Fatalf("IndexPrice() = %s, want error", got)
			}

			var apiErr *deribit.APIError
			if errors.As(err, &apiErr) {
				t.Errorf("IndexPrice() error = %v, want non-API error", err)
			}
		})
	}
}

func TestClient_IndexPrice_ContextDeadline(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := client.IndexPrice(ctx, indexName)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("IndexPrice() error = %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestClient_IndexPrice_ServerUnavailable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	baseURL := server.URL + basePath
	server.Close()

	client := deribit.NewClient(&http.Client{Timeout: time.Second}, baseURL)

	if _, err := client.IndexPrice(context.Background(), indexName); err == nil {
		t.Fatal("IndexPrice() expected error for unavailable server, got nil")
	}
}

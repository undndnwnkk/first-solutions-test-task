package deribit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/shopspring/decimal"
)

const maxResponseBytes = 1 << 20

type Client struct {
	httpClient *http.Client
	baseURL    string
}

func NewClient(httpClient *http.Client, baseURL string) *Client {
	return &Client{httpClient: httpClient, baseURL: baseURL}
}

type indexPriceResponse struct {
	Result *indexPriceResult `json:"result"`
	Error  *APIError         `json:"error"`
}

type indexPriceResult struct {
	IndexPrice decimal.Decimal `json:"index_price"`
}

type APIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("deribit api error %d: %s", e.Code, e.Message)
}

func (c *Client) IndexPrice(ctx context.Context, indexName string) (decimal.Decimal, error) {
	endpoint, err := url.JoinPath(c.baseURL, "public", "get_index_price")
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("build deribit url: %w", err)
	}

	params := url.Values{
		"index_name": {indexName},
	}.Encode()

	fullURL := endpoint + "?" + params

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("create deribit request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("send deribit request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	limitedBody := io.LimitReader(resp.Body, maxResponseBytes)
	var body indexPriceResponse

	if err := json.NewDecoder(limitedBody).Decode(&body); err != nil {
		return decimal.Decimal{}, fmt.Errorf("decode deribit response (status: %d): %w", resp.StatusCode, err)
	}

	if body.Error != nil {
		return decimal.Decimal{}, body.Error
	}

	if resp.StatusCode != http.StatusOK {
		return decimal.Decimal{}, fmt.Errorf("deribit unexpected status: %d", resp.StatusCode)
	}

	if body.Result == nil {
		return decimal.Decimal{}, errors.New("deribit response has no result")
	}

	if !body.Result.IndexPrice.IsPositive() {
		return decimal.Decimal{}, fmt.Errorf("deribit returned non-positive index price: %s", body.Result.IndexPrice)
	}

	return body.Result.IndexPrice, nil
}

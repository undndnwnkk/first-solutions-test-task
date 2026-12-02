package domain

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

var (
	ErrPriceNotFound     = errors.New("price not found")
	ErrUnsupportedTicker = errors.New("unsupported ticker")
	ErrInvalidTimeRange  = errors.New("invalid time range")
)

type Price struct {
	ID        int64
	Ticker    string
	Value     decimal.Decimal
	FetchedAt time.Time
}

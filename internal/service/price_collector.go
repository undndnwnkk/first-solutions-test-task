package service

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
)

type IndexPriceProvider interface {
	IndexPrice(ctx context.Context, indexName string) (decimal.Decimal, error)
}

type PriceSaver interface {
	Save(ctx context.Context, price domain.Price) error
}

type PriceCollector struct {
	provider IndexPriceProvider
	saver    PriceSaver
}

func NewPriceCollector(provider IndexPriceProvider, saver PriceSaver) *PriceCollector {
	return &PriceCollector{provider: provider, saver: saver}
}

func (c *PriceCollector) Collect(ctx context.Context, ticker string) error {
	indexPrice, err := c.provider.IndexPrice(ctx, ticker)
	if err != nil {
		return fmt.Errorf("fetch %s index price: %w", ticker, err)
	}

	price := domain.Price{
		Ticker:    ticker,
		Value:     indexPrice,
		FetchedAt: time.Now().UTC(),
	}

	if err := c.saver.Save(ctx, price); err != nil {
		return fmt.Errorf("save %s index price: %w", ticker, err)
	}

	return nil
}

package service

import (
	"context"
	"fmt"
	"time"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
)

type PriceReader interface {
	ListByTicker(ctx context.Context, ticker string) ([]domain.Price, error)
	Latest(ctx context.Context, ticker string) (domain.Price, error)
	ListByTickerInRange(ctx context.Context, ticker string, from, to time.Time) ([]domain.Price, error)
}

type PriceQuery struct {
	reader  PriceReader
	tickers map[string]struct{}
}

func NewPriceQuery(reader PriceReader, tickers []string) *PriceQuery {
	set := make(map[string]struct{}, len(tickers))
	for _, ticker := range tickers {
		set[ticker] = struct{}{}
	}

	return &PriceQuery{reader: reader, tickers: set}
}

func (q *PriceQuery) All(ctx context.Context, ticker string) ([]domain.Price, error) {
	if err := q.validateTicker(ticker); err != nil {
		return nil, err
	}

	prices, err := q.reader.ListByTicker(ctx, ticker)
	if err != nil {
		return nil, fmt.Errorf("list %s prices: %w", ticker, err)
	}

	return prices, nil
}

func (q *PriceQuery) Latest(ctx context.Context, ticker string) (domain.Price, error) {
	if err := q.validateTicker(ticker); err != nil {
		return domain.Price{}, err
	}

	price, err := q.reader.Latest(ctx, ticker)
	if err != nil {
		return domain.Price{}, fmt.Errorf("get latest %s price: %w", ticker, err)
	}

	return price, nil
}

func (q *PriceQuery) InRange(ctx context.Context, ticker string, from, to time.Time) ([]domain.Price, error) {
	if err := q.validateTicker(ticker); err != nil {
		return nil, err
	}

	if from.After(to) {
		return nil, fmt.Errorf("%w: from %d is after to %d", domain.ErrInvalidTimeRange, from.Unix(), to.Unix())
	}

	prices, err := q.reader.ListByTickerInRange(ctx, ticker, from, to)
	if err != nil {
		return nil, fmt.Errorf("list %s prices in range: %w", ticker, err)
	}

	return prices, nil
}

func (q *PriceQuery) validateTicker(ticker string) error {
	if _, ok := q.tickers[ticker]; !ok {
		return fmt.Errorf("%w: %q", domain.ErrUnsupportedTicker, ticker)
	}

	return nil
}

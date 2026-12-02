package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
)

const (
	insertPriceQuery = `
		INSERT INTO prices (ticker, price, fetched_at)
		VALUES ($1, $2, $3)`

	selectPricesByTickerQuery = `
		SELECT id, ticker, price, fetched_at
		FROM prices
		WHERE ticker = $1
		ORDER BY fetched_at`

	selectLatestPriceQuery = `
		SELECT id, ticker, price, fetched_at
		FROM prices
		WHERE ticker = $1
		ORDER BY fetched_at DESC
		LIMIT 1`

	selectPricesInRangeQuery = `
		SELECT id, ticker, price, fetched_at
		FROM prices
		WHERE ticker = $1 AND fetched_at BETWEEN $2 AND $3
		ORDER BY fetched_at`
)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type PriceRepository struct {
	db DBTX
}

func NewPriceRepository(db DBTX) *PriceRepository {
	return &PriceRepository{db: db}
}

func (r *PriceRepository) Save(ctx context.Context, price domain.Price) error {
	if _, err := r.db.Exec(ctx, insertPriceQuery, price.Ticker, price.Value, price.FetchedAt.Unix()); err != nil {
		return fmt.Errorf("insert price: %w", err)
	}

	return nil
}

func (r *PriceRepository) ListByTicker(ctx context.Context, ticker string) ([]domain.Price, error) {
	prices, err := r.list(ctx, selectPricesByTickerQuery, ticker)
	if err != nil {
		return nil, fmt.Errorf("select prices by ticker: %w", err)
	}

	return prices, nil
}

func (r *PriceRepository) Latest(ctx context.Context, ticker string) (domain.Price, error) {
	price, err := scanPrice(r.db.QueryRow(ctx, selectLatestPriceQuery, ticker))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Price{}, domain.ErrPriceNotFound
	}
	if err != nil {
		return domain.Price{}, fmt.Errorf("select latest price: %w", err)
	}

	return price, nil
}

func (r *PriceRepository) ListByTickerInRange(ctx context.Context, ticker string, from, to time.Time) ([]domain.Price, error) {
	prices, err := r.list(ctx, selectPricesInRangeQuery, ticker, from.Unix(), to.Unix())
	if err != nil {
		return nil, fmt.Errorf("select prices in range: %w", err)
	}

	return prices, nil
}

func (r *PriceRepository) list(ctx context.Context, query string, args ...any) ([]domain.Price, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Price, error) {
		return scanPrice(row)
	})
}

func scanPrice(row pgx.Row) (domain.Price, error) {
	var (
		price     domain.Price
		fetchedAt int64
	)

	if err := row.Scan(&price.ID, &price.Ticker, &price.Value, &fetchedAt); err != nil {
		return domain.Price{}, err
	}

	price.FetchedAt = time.Unix(fetchedAt, 0).UTC()

	return price, nil
}

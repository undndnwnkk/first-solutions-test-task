//go:build integration

package repository_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/postgres"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/repository"
)

const (
	testTicker  = "test_btc_usd"
	otherTicker = "test_eth_usd"
	emptyTicker = "test_empty"
)

func newTestRepository(t *testing.T) *repository.PriceRepository {
	t.Helper()

	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not set")
	}

	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
	})

	return repository.NewPriceRepository(tx)
}

func mustSave(t *testing.T, repo *repository.PriceRepository, ticker, value string, fetchedAt int64) {
	t.Helper()

	price := domain.Price{
		Ticker:    ticker,
		Value:     decimal.RequireFromString(value),
		FetchedAt: time.Unix(fetchedAt, 0),
	}
	if err := repo.Save(context.Background(), price); err != nil {
		t.Fatalf("Save(%s, %s, %d): %v", ticker, value, fetchedAt, err)
	}
}

func assertPrice(t *testing.T, got domain.Price, wantTicker, wantValue string, wantFetchedAt int64) {
	t.Helper()

	if got.ID == 0 {
		t.Error("ID = 0, want generated id")
	}
	if got.Ticker != wantTicker {
		t.Errorf("Ticker = %q, want %q", got.Ticker, wantTicker)
	}
	if !got.Value.Equal(decimal.RequireFromString(wantValue)) {
		t.Errorf("Value = %s, want %s", got.Value, wantValue)
	}
	if got.FetchedAt.Unix() != wantFetchedAt {
		t.Errorf("FetchedAt = %d, want %d", got.FetchedAt.Unix(), wantFetchedAt)
	}
}

func assertFetchedAt(t *testing.T, prices []domain.Price, want ...int64) {
	t.Helper()

	if len(prices) != len(want) {
		t.Fatalf("got %d prices, want %d", len(prices), len(want))
	}
	for i, price := range prices {
		if price.FetchedAt.Unix() != want[i] {
			t.Errorf("prices[%d].FetchedAt = %d, want %d", i, price.FetchedAt.Unix(), want[i])
		}
	}
}

func TestPriceRepository_Latest(t *testing.T) {
	repo := newTestRepository(t)

	mustSave(t, repo, testTicker, "65000.5", 1_700_000_060)
	mustSave(t, repo, testTicker, "65100.12345678", 1_700_000_120)
	mustSave(t, repo, testTicker, "64900", 1_700_000_000)
	mustSave(t, repo, otherTicker, "3500", 1_700_000_180)

	got, err := repo.Latest(context.Background(), testTicker)
	if err != nil {
		t.Fatalf("Latest() unexpected error: %v", err)
	}

	assertPrice(t, got, testTicker, "65100.12345678", 1_700_000_120)
}

func TestPriceRepository_Latest_NotFound(t *testing.T) {
	repo := newTestRepository(t)

	_, err := repo.Latest(context.Background(), emptyTicker)
	if !errors.Is(err, domain.ErrPriceNotFound) {
		t.Fatalf("Latest() error = %v, want %v", err, domain.ErrPriceNotFound)
	}
}

func TestPriceRepository_ListByTicker(t *testing.T) {
	repo := newTestRepository(t)

	mustSave(t, repo, testTicker, "65100", 1_700_000_120)
	mustSave(t, repo, testTicker, "64900", 1_700_000_000)
	mustSave(t, repo, otherTicker, "3500", 1_700_000_060)
	mustSave(t, repo, testTicker, "65000", 1_700_000_060)

	got, err := repo.ListByTicker(context.Background(), testTicker)
	if err != nil {
		t.Fatalf("ListByTicker() unexpected error: %v", err)
	}

	assertFetchedAt(t, got, 1_700_000_000, 1_700_000_060, 1_700_000_120)
	assertPrice(t, got[0], testTicker, "64900", 1_700_000_000)
}

func TestPriceRepository_ListByTicker_Empty(t *testing.T) {
	repo := newTestRepository(t)

	got, err := repo.ListByTicker(context.Background(), emptyTicker)
	if err != nil {
		t.Fatalf("ListByTicker() unexpected error: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("ListByTicker() = %#v, want empty non-nil slice", got)
	}
}

func TestPriceRepository_ListByTickerInRange(t *testing.T) {
	repo := newTestRepository(t)

	for _, fetchedAt := range []int64{1_700_000_000, 1_700_000_060, 1_700_000_120, 1_700_000_180} {
		mustSave(t, repo, testTicker, "65000", fetchedAt)
	}
	mustSave(t, repo, otherTicker, "3500", 1_700_000_060)

	tests := []struct {
		name     string
		from, to int64
		want     []int64
	}{
		{"bounds are inclusive", 1_700_000_060, 1_700_000_120, []int64{1_700_000_060, 1_700_000_120}},
		{"covers everything", 1_600_000_000, 1_800_000_000, []int64{1_700_000_000, 1_700_000_060, 1_700_000_120, 1_700_000_180}},
		{"nothing in range", 1_800_000_000, 1_900_000_000, []int64{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.ListByTickerInRange(context.Background(), testTicker, time.Unix(tt.from, 0), time.Unix(tt.to, 0))
			if err != nil {
				t.Fatalf("ListByTickerInRange() unexpected error: %v", err)
			}

			assertFetchedAt(t, got, tt.want...)
		})
	}
}

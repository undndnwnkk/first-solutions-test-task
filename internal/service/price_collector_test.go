package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/service"
)

type fakeProvider struct {
	price decimal.Decimal
	err   error
	calls []string
}

func (f *fakeProvider) IndexPrice(_ context.Context, indexName string) (decimal.Decimal, error) {
	f.calls = append(f.calls, indexName)
	return f.price, f.err
}

type fakeSaver struct {
	err   error
	saved []domain.Price
}

func (f *fakeSaver) Save(_ context.Context, price domain.Price) error {
	if f.err != nil {
		return f.err
	}

	f.saved = append(f.saved, price)

	return nil
}

func TestPriceCollector_Collect_Success(t *testing.T) {
	provider := &fakeProvider{price: decimal.RequireFromString("59754.03")}
	saver := &fakeSaver{}
	collector := service.NewPriceCollector(provider, saver)

	before := time.Now()
	err := collector.Collect(context.Background(), "btc_usd")
	after := time.Now()

	if err != nil {
		t.Fatalf("Collect() unexpected error: %v", err)
	}

	if len(provider.calls) != 1 || provider.calls[0] != "btc_usd" {
		t.Errorf("provider calls = %v, want [btc_usd]", provider.calls)
	}

	if len(saver.saved) != 1 {
		t.Fatalf("saved %d prices, want 1", len(saver.saved))
	}

	saved := saver.saved[0]
	if saved.Ticker != "btc_usd" {
		t.Errorf("saved Ticker = %q, want %q", saved.Ticker, "btc_usd")
	}
	if !saved.Value.Equal(provider.price) {
		t.Errorf("saved Value = %s, want %s", saved.Value, provider.price)
	}
	if saved.FetchedAt.Before(before) || saved.FetchedAt.After(after) {
		t.Errorf("saved FetchedAt = %v, want between %v and %v", saved.FetchedAt, before, after)
	}
	if saved.FetchedAt.Location() != time.UTC {
		t.Errorf("saved FetchedAt location = %v, want UTC", saved.FetchedAt.Location())
	}
}

func TestPriceCollector_Collect_ProviderError(t *testing.T) {
	providerErr := errors.New("deribit is down")
	saver := &fakeSaver{}
	collector := service.NewPriceCollector(&fakeProvider{err: providerErr}, saver)

	err := collector.Collect(context.Background(), "btc_usd")
	if !errors.Is(err, providerErr) {
		t.Fatalf("Collect() error = %v, want wrapped %v", err, providerErr)
	}

	if len(saver.saved) != 0 {
		t.Errorf("saved %d prices, want 0", len(saver.saved))
	}
}

func TestPriceCollector_Collect_SaverError(t *testing.T) {
	saverErr := errors.New("database is down")
	provider := &fakeProvider{price: decimal.RequireFromString("3500")}
	collector := service.NewPriceCollector(provider, &fakeSaver{err: saverErr})

	err := collector.Collect(context.Background(), "eth_usd")
	if !errors.Is(err, saverErr) {
		t.Fatalf("Collect() error = %v, want wrapped %v", err, saverErr)
	}
}

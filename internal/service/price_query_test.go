package service_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/domain"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/service"
)

type rangeCall struct {
	ticker   string
	from, to time.Time
}

type fakeReader struct {
	prices      []domain.Price
	latest      domain.Price
	err         error
	listCalls   []string
	latestCalls []string
	rangeCalls  []rangeCall
}

func (f *fakeReader) ListByTicker(_ context.Context, ticker string) ([]domain.Price, error) {
	f.listCalls = append(f.listCalls, ticker)
	return f.prices, f.err
}

func (f *fakeReader) Latest(_ context.Context, ticker string) (domain.Price, error) {
	f.latestCalls = append(f.latestCalls, ticker)
	return f.latest, f.err
}

func (f *fakeReader) ListByTickerInRange(_ context.Context, ticker string, from, to time.Time) ([]domain.Price, error) {
	f.rangeCalls = append(f.rangeCalls, rangeCall{ticker: ticker, from: from, to: to})
	return f.prices, f.err
}

func (f *fakeReader) totalCalls() int {
	return len(f.listCalls) + len(f.latestCalls) + len(f.rangeCalls)
}

func newQuery(reader service.PriceReader) *service.PriceQuery {
	return service.NewPriceQuery(reader, []string{"btc_usd", "eth_usd"})
}

func testPrice(ticker, value string, unix int64) domain.Price {
	return domain.Price{Ticker: ticker, Value: decimal.RequireFromString(value), FetchedAt: time.Unix(unix, 0).UTC()}
}

func TestPriceQuery_UnsupportedTicker(t *testing.T) {
	tests := []struct {
		name   string
		ticker string
		call   func(*service.PriceQuery, string) error
	}{
		{"all", "doge_usd", func(q *service.PriceQuery, ticker string) error {
			_, err := q.All(context.Background(), ticker)
			return err
		}},
		{"latest", "BTC_USD", func(q *service.PriceQuery, ticker string) error {
			_, err := q.Latest(context.Background(), ticker)
			return err
		}},
		{"in range", "", func(q *service.PriceQuery, ticker string) error {
			_, err := q.InRange(context.Background(), ticker, time.Unix(0, 0), time.Unix(10, 0))
			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &fakeReader{}

			err := tt.call(newQuery(reader), tt.ticker)
			if !errors.Is(err, domain.ErrUnsupportedTicker) {
				t.Fatalf("error = %v, want %v", err, domain.ErrUnsupportedTicker)
			}
			if reader.totalCalls() != 0 {
				t.Errorf("reader called %d times, want 0", reader.totalCalls())
			}
		})
	}
}

func TestPriceQuery_All(t *testing.T) {
	want := []domain.Price{testPrice("btc_usd", "60000", 100), testPrice("btc_usd", "60100", 160)}
	reader := &fakeReader{prices: want}

	got, err := newQuery(reader).All(context.Background(), "btc_usd")
	if err != nil {
		t.Fatalf("All() unexpected error: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("All() = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(reader.listCalls, []string{"btc_usd"}) {
		t.Errorf("reader calls = %v, want [btc_usd]", reader.listCalls)
	}
}

func TestPriceQuery_Latest(t *testing.T) {
	want := testPrice("eth_usd", "3500.5", 200)
	reader := &fakeReader{latest: want}

	got, err := newQuery(reader).Latest(context.Background(), "eth_usd")
	if err != nil {
		t.Fatalf("Latest() unexpected error: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Latest() = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(reader.latestCalls, []string{"eth_usd"}) {
		t.Errorf("reader calls = %v, want [eth_usd]", reader.latestCalls)
	}
}

func TestPriceQuery_InRange(t *testing.T) {
	tests := []struct {
		name     string
		from, to time.Time
	}{
		{"regular range", time.Unix(100, 0), time.Unix(200, 0)},
		{"single point", time.Unix(150, 0), time.Unix(150, 0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := []domain.Price{testPrice("btc_usd", "60000", 150)}
			reader := &fakeReader{prices: want}

			got, err := newQuery(reader).InRange(context.Background(), "btc_usd", tt.from, tt.to)
			if err != nil {
				t.Fatalf("InRange() unexpected error: %v", err)
			}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("InRange() = %v, want %v", got, want)
			}
			wantCalls := []rangeCall{{ticker: "btc_usd", from: tt.from, to: tt.to}}
			if !reflect.DeepEqual(reader.rangeCalls, wantCalls) {
				t.Errorf("reader calls = %v, want %v", reader.rangeCalls, wantCalls)
			}
		})
	}
}

func TestPriceQuery_InRange_FromAfterTo(t *testing.T) {
	reader := &fakeReader{}

	_, err := newQuery(reader).InRange(context.Background(), "btc_usd", time.Unix(200, 0), time.Unix(100, 0))
	if !errors.Is(err, domain.ErrInvalidTimeRange) {
		t.Fatalf("InRange() error = %v, want %v", err, domain.ErrInvalidTimeRange)
	}
	if reader.totalCalls() != 0 {
		t.Errorf("reader called %d times, want 0", reader.totalCalls())
	}
}

func TestPriceQuery_ReaderErrors(t *testing.T) {
	dbErr := errors.New("database is down")

	tests := []struct {
		name    string
		err     error
		call    func(*service.PriceQuery) error
		wantErr error
	}{
		{"all", dbErr, func(q *service.PriceQuery) error {
			_, err := q.All(context.Background(), "btc_usd")
			return err
		}, dbErr},
		{"latest not found", domain.ErrPriceNotFound, func(q *service.PriceQuery) error {
			_, err := q.Latest(context.Background(), "btc_usd")
			return err
		}, domain.ErrPriceNotFound},
		{"in range", dbErr, func(q *service.PriceQuery) error {
			_, err := q.InRange(context.Background(), "btc_usd", time.Unix(0, 0), time.Unix(10, 0))
			return err
		}, dbErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call(newQuery(&fakeReader{err: tt.err}))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want wrapped %v", err, tt.wantErr)
			}
		})
	}
}

package tasks_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/hibiken/asynq"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/tasks"
)

type fakeCollector struct {
	err   error
	calls []string
}

func (f *fakeCollector) Collect(_ context.Context, ticker string) error {
	f.calls = append(f.calls, ticker)
	return f.err
}

func newHandler(collector tasks.PriceCollector) *tasks.CollectIndexPriceHandler {
	return tasks.NewCollectIndexPriceHandler(collector, slog.New(slog.DiscardHandler))
}

func TestNewCollectIndexPriceTask(t *testing.T) {
	task, err := tasks.NewCollectIndexPriceTask("btc_usd")
	if err != nil {
		t.Fatalf("NewCollectIndexPriceTask() unexpected error: %v", err)
	}

	if task.Type() != tasks.TypeCollectIndexPrice {
		t.Errorf("Type() = %q, want %q", task.Type(), tasks.TypeCollectIndexPrice)
	}

	var payload tasks.CollectIndexPricePayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.Ticker != "btc_usd" {
		t.Errorf("payload.Ticker = %q, want %q", payload.Ticker, "btc_usd")
	}
}

func TestCollectIndexPriceHandler_ProcessTask_Success(t *testing.T) {
	collector := &fakeCollector{}
	task, err := tasks.NewCollectIndexPriceTask("eth_usd")
	if err != nil {
		t.Fatalf("NewCollectIndexPriceTask() unexpected error: %v", err)
	}

	if err := newHandler(collector).ProcessTask(context.Background(), task); err != nil {
		t.Fatalf("ProcessTask() unexpected error: %v", err)
	}

	if len(collector.calls) != 1 || collector.calls[0] != "eth_usd" {
		t.Errorf("collector calls = %v, want [eth_usd]", collector.calls)
	}
}

func TestCollectIndexPriceHandler_ProcessTask_InvalidPayload(t *testing.T) {
	tests := []struct {
		name    string
		payload string
	}{
		{"not json", `not json`},
		{"empty object", `{}`},
		{"empty ticker", `{"ticker":""}`},
		{"ticker of wrong type", `{"ticker":42}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := &fakeCollector{}
			task := asynq.NewTask(tasks.TypeCollectIndexPrice, []byte(tt.payload))

			err := newHandler(collector).ProcessTask(context.Background(), task)
			if !errors.Is(err, asynq.SkipRetry) {
				t.Fatalf("ProcessTask() error = %v, want %v", err, asynq.SkipRetry)
			}

			if len(collector.calls) != 0 {
				t.Errorf("collector calls = %v, want none", collector.calls)
			}
		})
	}
}

func TestCollectIndexPriceHandler_ProcessTask_CollectorError(t *testing.T) {
	collectorErr := errors.New("deribit is down")
	task, err := tasks.NewCollectIndexPriceTask("btc_usd")
	if err != nil {
		t.Fatalf("NewCollectIndexPriceTask() unexpected error: %v", err)
	}

	err = newHandler(&fakeCollector{err: collectorErr}).ProcessTask(context.Background(), task)

	if !errors.Is(err, collectorErr) {
		t.Fatalf("ProcessTask() error = %v, want %v", err, collectorErr)
	}
	if errors.Is(err, asynq.SkipRetry) {
		t.Error("ProcessTask() error must be retryable, got SkipRetry")
	}
}

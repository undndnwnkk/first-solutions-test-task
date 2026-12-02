package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/hibiken/asynq"
)

const TypeCollectIndexPrice = "price:collect_index"

type CollectIndexPricePayload struct {
	Ticker string `json:"ticker"`
}

func NewCollectIndexPriceTask(ticker string) (*asynq.Task, error) {
	data, err := json.Marshal(CollectIndexPricePayload{Ticker: ticker})
	if err != nil {
		return nil, fmt.Errorf("encode %s payload: %w", TypeCollectIndexPrice, err)
	}

	return asynq.NewTask(TypeCollectIndexPrice, data), nil
}

type PriceCollector interface {
	Collect(ctx context.Context, ticker string) error
}

type CollectIndexPriceHandler struct {
	collector PriceCollector
	logger    *slog.Logger
}

func NewCollectIndexPriceHandler(collector PriceCollector, logger *slog.Logger) *CollectIndexPriceHandler {
	return &CollectIndexPriceHandler{collector: collector, logger: logger}
}

func (h *CollectIndexPriceHandler) ProcessTask(ctx context.Context, task *asynq.Task) error {
	var payload CollectIndexPricePayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return fmt.Errorf("decode %s payload: %w: %w", task.Type(), err, asynq.SkipRetry)
	}

	if payload.Ticker == "" {
		return fmt.Errorf("%s payload has empty ticker: %w", task.Type(), asynq.SkipRetry)
	}

	if err := h.collector.Collect(ctx, payload.Ticker); err != nil {
		return err
	}

	h.logger.Info("index price collected", "ticker", payload.Ticker)

	return nil
}

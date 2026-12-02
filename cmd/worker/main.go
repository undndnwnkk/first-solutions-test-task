package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/config"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/deribit"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/postgres"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/repository"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/service"
	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/tasks"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "worker: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	pool, err := postgres.NewPool(ctx, cfg.Postgres.DSN)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr})
	defer func() { _ = redisClient.Close() }()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("connect to redis: %w", err)
	}

	collector := service.NewPriceCollector(
		deribit.NewClient(&http.Client{Timeout: cfg.Deribit.Timeout}, cfg.Deribit.BaseURL),
		repository.NewPriceRepository(pool),
	)

	mux := asynq.NewServeMux()
	mux.Handle(tasks.TypeCollectIndexPrice, tasks.NewCollectIndexPriceHandler(collector, logger))

	server := newTaskServer(redisClient, cfg.Worker, logger)

	scheduler, err := newTaskScheduler(redisClient, cfg.Worker, cfg.Tickers, logger)
	if err != nil {
		return err
	}

	if err := server.Start(mux); err != nil {
		return fmt.Errorf("start task server: %w", err)
	}

	if err := scheduler.Start(); err != nil {
		server.Shutdown()
		return fmt.Errorf("start task scheduler: %w", err)
	}

	logger.Info("worker started", "tickers", cfg.Tickers, "schedule", cfg.Worker.Schedule)

	<-ctx.Done()

	logger.Info("shutdown signal received")
	scheduler.Shutdown()
	server.Shutdown()
	logger.Info("worker stopped")

	return nil
}

func newTaskServer(redisClient redis.UniversalClient, cfg config.WorkerConfig, logger *slog.Logger) *asynq.Server {
	return asynq.NewServerFromRedisClient(redisClient, asynq.Config{
		Concurrency:     cfg.Concurrency,
		ShutdownTimeout: cfg.ShutdownTimeout,
		RetryDelayFunc: func(retried int, _ error, _ *asynq.Task) time.Duration {
			return time.Duration(retried+1) * cfg.RetryDelay
		},
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
			retried, _ := asynq.GetRetryCount(ctx)
			maxRetry, _ := asynq.GetMaxRetry(ctx)

			logger.Error("task failed",
				"type", task.Type(),
				"payload", string(task.Payload()),
				"retried", retried,
				"max_retry", maxRetry,
				"error", err,
			)
		}),
		Logger:   tasks.NewAsynqLogger(logger),
		LogLevel: asynq.DebugLevel,
	})
}

func newTaskScheduler(redisClient redis.UniversalClient, cfg config.WorkerConfig, tickers []string, logger *slog.Logger) (*asynq.Scheduler, error) {
	scheduler := asynq.NewSchedulerFromRedisClient(redisClient, &asynq.SchedulerOpts{
		Location: time.UTC,
		Logger:   tasks.NewAsynqLogger(logger),
		LogLevel: asynq.DebugLevel,
		PostEnqueueFunc: func(info *asynq.TaskInfo, err error) {
			if err != nil {
				logger.Error("enqueue task failed", "error", err)
				return
			}

			logger.Debug("task enqueued", "id", info.ID, "type", info.Type, "payload", string(info.Payload))
		},
	})

	for _, ticker := range tickers {
		task, err := tasks.NewCollectIndexPriceTask(ticker)
		if err != nil {
			return nil, fmt.Errorf("create %s task: %w", ticker, err)
		}

		if _, err := scheduler.Register(cfg.Schedule, task,
			asynq.MaxRetry(cfg.MaxRetry),
			asynq.Timeout(cfg.TaskTimeout),
		); err != nil {
			return nil, fmt.Errorf("register %s task with schedule %q: %w", ticker, cfg.Schedule, err)
		}
	}

	return scheduler, nil
}

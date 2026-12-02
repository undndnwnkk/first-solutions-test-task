package config

import (
	"log/slog"
	"reflect"
	"testing"
	"time"
)

const testDSN = "postgres://user:password@localhost:5432/prices?sslmode=disable"

func TestLoad_Defaults(t *testing.T) {
	cfg, err := load(map[string]string{"POSTGRES_DSN": testDSN})
	if err != nil {
		t.Fatalf("load() unexpected error: %v", err)
	}

	want := &Config{
		HTTP: HTTPConfig{
			Addr:              ":8080",
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       60 * time.Second,
			ShutdownTimeout:   10 * time.Second,
		},
		Postgres: PostgresConfig{DSN: testDSN},
		Redis:    RedisConfig{Addr: "localhost:6379"},
		Deribit: DeribitConfig{
			BaseURL: "https://www.deribit.com/api/v2",
			Timeout: 5 * time.Second,
		},
		Worker: WorkerConfig{
			Schedule:        "@every 1m",
			Concurrency:     2,
			TaskTimeout:     30 * time.Second,
			MaxRetry:        3,
			RetryDelay:      5 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		Tickers:  []string{"btc_usd", "eth_usd"},
		LogLevel: slog.LevelInfo,
	}

	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("load() =\n%+v\nwant\n%+v", cfg, want)
	}
}

func TestLoad_Overrides(t *testing.T) {
	cfg, err := load(map[string]string{
		"POSTGRES_DSN":          testDSN,
		"HTTP_ADDR":             ":9090",
		"HTTP_SHUTDOWN_TIMEOUT": "3s",
		"REDIS_ADDR":            "redis:6379",
		"DERIBIT_BASE_URL":      "https://test.deribit.com/api/v2",
		"DERIBIT_TIMEOUT":       "1500ms",
		"TICKERS":               "btc_usd",
		"LOG_LEVEL":             "debug",
		"WORKER_SCHEDULE":       "*/5 * * * *",
		"WORKER_CONCURRENCY":    "8",
		"WORKER_MAX_RETRY":      "0",
		"WORKER_RETRY_DELAY":    "2s",
	})
	if err != nil {
		t.Fatalf("load() unexpected error: %v", err)
	}

	checks := []struct {
		name      string
		got, want any
	}{
		{"HTTP.Addr", cfg.HTTP.Addr, ":9090"},
		{"HTTP.ShutdownTimeout", cfg.HTTP.ShutdownTimeout, 3 * time.Second},
		{"Redis.Addr", cfg.Redis.Addr, "redis:6379"},
		{"Deribit.BaseURL", cfg.Deribit.BaseURL, "https://test.deribit.com/api/v2"},
		{"Deribit.Timeout", cfg.Deribit.Timeout, 1500 * time.Millisecond},
		{"Tickers", cfg.Tickers, []string{"btc_usd"}},
		{"LogLevel", cfg.LogLevel, slog.LevelDebug},
		{"Worker.Schedule", cfg.Worker.Schedule, "*/5 * * * *"},
		{"Worker.Concurrency", cfg.Worker.Concurrency, 8},
		{"Worker.MaxRetry", cfg.Worker.MaxRetry, 0},
		{"Worker.RetryDelay", cfg.Worker.RetryDelay, 2 * time.Second},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestLoad_EmptyValueFallsBackToDefault(t *testing.T) {
	cfg, err := load(map[string]string{
		"POSTGRES_DSN":    testDSN,
		"DERIBIT_TIMEOUT": "",
	})
	if err != nil {
		t.Fatalf("load() unexpected error: %v", err)
	}

	if cfg.Deribit.Timeout != 5*time.Second {
		t.Errorf("Deribit.Timeout = %v, want default 5s", cfg.Deribit.Timeout)
	}
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name        string
		environment map[string]string
	}{
		{
			name:        "missing postgres dsn",
			environment: map[string]string{},
		},
		{
			name:        "empty postgres dsn",
			environment: map[string]string{"POSTGRES_DSN": ""},
		},
		{
			name: "invalid duration",
			environment: map[string]string{
				"POSTGRES_DSN":      testDSN,
				"HTTP_READ_TIMEOUT": "ten seconds",
			},
		},
		{
			name: "invalid log level",
			environment: map[string]string{
				"POSTGRES_DSN": testDSN,
				"LOG_LEVEL":    "verbose",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := load(tt.environment); err == nil {
				t.Error("load() expected error, got nil")
			}
		})
	}
}

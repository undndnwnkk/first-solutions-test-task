package config

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	HTTP     HTTPConfig     `envPrefix:"HTTP_"`
	Postgres PostgresConfig `envPrefix:"POSTGRES_"`
	Redis    RedisConfig    `envPrefix:"REDIS_"`
	Deribit  DeribitConfig  `envPrefix:"DERIBIT_"`
	Worker   WorkerConfig   `envPrefix:"WORKER_"`

	Tickers  []string   `env:"TICKERS" envDefault:"btc_usd,eth_usd" envSeparator:","`
	LogLevel slog.Level `env:"LOG_LEVEL" envDefault:"INFO"`
}

type HTTPConfig struct {
	Addr              string        `env:"ADDR" envDefault:":8080"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" envDefault:"5s"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout      time.Duration `env:"WRITE_TIMEOUT" envDefault:"10s"`
	IdleTimeout       time.Duration `env:"IDLE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout   time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

type PostgresConfig struct {
	DSN string `env:"DSN,required,notEmpty"`
}

type RedisConfig struct {
	Addr string `env:"ADDR" envDefault:"localhost:6379"`
}

type DeribitConfig struct {
	BaseURL string        `env:"BASE_URL" envDefault:"https://www.deribit.com/api/v2"`
	Timeout time.Duration `env:"TIMEOUT" envDefault:"5s"`
}

type WorkerConfig struct {
	Schedule        string        `env:"SCHEDULE" envDefault:"@every 1m"`
	Concurrency     int           `env:"CONCURRENCY" envDefault:"2"`
	TaskTimeout     time.Duration `env:"TASK_TIMEOUT" envDefault:"30s"`
	MaxRetry        int           `env:"MAX_RETRY" envDefault:"3"`
	RetryDelay      time.Duration `env:"RETRY_DELAY" envDefault:"5s"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

func Load() (*Config, error) {
	return load(nil)
}

func load(environment map[string]string) (*Config, error) {
	cfg, err := env.ParseAsWithOptions[Config](env.Options{Environment: environment})
	if err != nil {
		return nil, fmt.Errorf("parse environment: %w", err)
	}

	return &cfg, nil
}

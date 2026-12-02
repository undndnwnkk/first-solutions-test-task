package tasks_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"gitlab.com/undndnwnkk/first-solutions-test-task/internal/tasks"
)

func TestAsynqLogger_WritesToSlog(t *testing.T) {
	tests := []struct {
		name      string
		log       func(*tasks.AsynqLogger)
		wantLevel string
		wantMsg   string
	}{
		{"debug", func(l *tasks.AsynqLogger) { l.Debug("queue ", "default") }, "DEBUG", "queue default"},
		{"info", func(l *tasks.AsynqLogger) { l.Info("Starting processing") }, "INFO", "Starting processing"},
		{"warn", func(l *tasks.AsynqLogger) { l.Warn("retry ", 3) }, "WARN", "retry 3"},
		{"error", func(l *tasks.AsynqLogger) { l.Error("redis is down") }, "ERROR", "redis is down"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

			tt.log(tasks.NewAsynqLogger(logger))

			var record struct {
				Level     string `json:"level"`
				Msg       string `json:"msg"`
				Component string `json:"component"`
			}
			if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
				t.Fatalf("decode log record %q: %v", buf.String(), err)
			}

			if record.Level != tt.wantLevel {
				t.Errorf("level = %q, want %q", record.Level, tt.wantLevel)
			}
			if record.Msg != tt.wantMsg {
				t.Errorf("msg = %q, want %q", record.Msg, tt.wantMsg)
			}
			if record.Component != "asynq" {
				t.Errorf("component = %q, want %q", record.Component, "asynq")
			}
		})
	}
}

package logger

import (
	"log/slog"
	"os"
)

// New creates a structured JSON logger with the service name attached,
// formatted for centralized log aggregation (Promtail + Loki).
func New(serviceName string, level slog.Level) *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
	})
	return slog.New(handler).With(slog.String("service", serviceName))
}

// Package observability wires structured logging and Prometheus metrics for the
// service.
package observability

import (
	"log/slog"
	"os"
)

// NewLogger returns a JSON structured logger at the given level.
func NewLogger(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}

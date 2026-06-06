// Package config loads service configuration from the environment with sane
// defaults so the binary runs out of the box on the in-memory backend.
package config

import (
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	GRPCAddr    string
	MetricsAddr string
	LogLevel    slog.Level
	Backend     string // "memory" (default) or "postgres"
	PostgresDSN string
}

func Load() Config {
	return Config{
		GRPCAddr:    env("BOOKING_GRPC_ADDR", ":9090"),
		MetricsAddr: env("BOOKING_METRICS_ADDR", ":2112"),
		LogLevel:    parseLevel(env("BOOKING_LOG_LEVEL", "info")),
		Backend:     env("BOOKING_BACKEND", "memory"),
		PostgresDSN: env("BOOKING_POSTGRES_DSN", ""),
	}
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

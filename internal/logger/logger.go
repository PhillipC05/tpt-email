// Package logger provides a shared structured slog logger for the gateway.
package logger

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

var Default *slog.Logger

func init() {
	Default = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// Init configures the global logger from level and format strings.
// Call this early in main() after loading config.
func Init(level, format string) {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: lvl}
	var handler slog.Handler
	var w io.Writer = os.Stderr

	if strings.ToLower(format) == "json" {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}
	Default = slog.New(handler)
	slog.SetDefault(Default)
}

// With returns a logger with the given key-value pairs attached.
func With(args ...any) *slog.Logger {
	return Default.With(args...)
}

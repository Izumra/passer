package logger

import (
	"log/slog"
	"os"
)

const (
	LocalEnv = iota
	TestEnv
	ProdEnv
)

func SetupLogger(env int) *slog.Logger {
	switch env {
	case LocalEnv:
		return slog.New(slog.NewTextHandler(
			os.Stdout,
			&slog.HandlerOptions{Level: slog.LevelDebug},
		))
	case TestEnv:
		return slog.New(slog.NewTextHandler(
			os.Stdout,
			&slog.HandlerOptions{Level: slog.LevelInfo},
		))
	case ProdEnv:
		return slog.New(slog.NewJSONHandler(
			os.Stdout,
			&slog.HandlerOptions{Level: slog.LevelInfo},
		))
	default:
		return slog.New(slog.NewTextHandler(
			os.Stdout,
			&slog.HandlerOptions{Level: slog.LevelDebug},
		))
	}
}

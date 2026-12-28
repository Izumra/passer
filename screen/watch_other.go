//go:build !windows

package screen

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"time"

	"golang.design/x/clipboard"
)

func WatchInput(ctx context.Context, logger *slog.Logger) <-chan Event {
	if logger == nil {
		logger = slog.Default()
	}
	out := make(chan Event, 4)
	go func() {
		defer close(out)
		ch := clipboard.Watch(ctx, clipboard.FmtImage)
		var last [32]byte
		var lastAt time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case b, ok := <-ch:
				if !ok {
					return
				}
				if len(b) < 32 {
					continue
				}
				sum := sha256.Sum256(b)
				if sum == last && time.Since(lastAt) < 800*time.Millisecond {
					continue
				}
				last, lastAt = sum, time.Now()
				png := append([]byte(nil), b...)
				logger.Info("clipboard image", slog.String("source", "clipboard"), slog.Int("bytes", len(png)))
				select {
				case out <- Event{PNG: png, Source: "clipboard"}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

//go:build windows

package screen

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"time"
)

// WatchInput reports screenshots the user takes with Print Screen or Win+Shift+S.
// Win+Shift+S is the snipping tool: the image is the selection copied to the clipboard.
// Print Screen copies the screen bitmap to the clipboard.
func WatchInput(ctx context.Context, logger *slog.Logger) <-chan Event {
	if logger == nil {
		logger = slog.Default()
	}
	out := make(chan Event, 4)
	go func() {
		defer close(out)
		go func() {
			if err := runHotkeyHook(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("не удалось перехватить Print Screen и Win+Shift+S, снимки из буфера всё равно отправляются", slog.Any("cause", err))
				keys.setHook(false)
			}
		}()

		seq, _, _ := procGetClipboardSequenceNumber.Call()
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()

		var last [32]byte
		var lastAt time.Time

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cur, _, _ := procGetClipboardSequenceNumber.Call()
				if cur == seq {
					continue
				}
				png, kind, err := readClipboardImage()
				if err != nil {
					continue
				}
				seq = cur
				if kind == "" || len(png) < 32 {
					continue
				}
				source := keys.classify(kind)
				if source == "" {
					continue
				}
				sum := sha256.Sum256(png)
				if sum == last && time.Since(lastAt) < 800*time.Millisecond {
					continue
				}
				last, lastAt = sum, time.Now()
				owned := append([]byte(nil), png...)
				logger.Info("screenshot hotkey", slog.String("source", source), slog.Int("bytes", len(owned)))
				select {
				case out <- Event{PNG: owned, Source: source}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

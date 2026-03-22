package shutdownwatch

import (
	"context"
	"log/slog"
	"os"
	"time"

	"example.com/passer/connector"
	"example.com/passer/example.com/passer"
)

// Run держит gRPC-стрим ClientShutdownWatch: при сигнале с сервера (кнопка в веб-морде) завершает процесс.
func Run(ctx context.Context, logger *slog.Logger, cn *connector.Client, machineID string) {
	const retry = 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		p := cn.PasserClient(ctx)
		if p == nil {
			pause(ctx, retry)
			continue
		}
		stream, err := p.ClientShutdownWatch(ctx, &passer.ShutdownWatchRequest{Mashine: machineID})
		if err != nil {
			pause(ctx, retry)
			continue
		}
		_, err = stream.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			pause(ctx, retry)
			continue
		}
		logger.Warn("Сервер запросил завершение клиента — выход")
		os.Exit(0)
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

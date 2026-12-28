package client

import (
	"context"
	"log/slog"
	"time"

	"example.com/passer/example.com/passer"
	"example.com/passer/screen"
)

const screenshotReconnect = 2 * time.Second

// ManageScreenshots keeps a stream to the server: hotkey captures are pushed,
// and a capture command from the web UI is answered with a fresh PNG.
func (s *Service) ManageScreenshots(ctx context.Context) {
	events := screen.WatchInput(ctx, s.logger)
	var pending []*passer.Screenshot

	for {
		if ctx.Err() != nil {
			return
		}

		server := s.passer.PasserClient(ctx)
		if server == nil {
			msg, ok := waitShot(ctx, events, screenshotReconnect)
			if !ok {
				return
			}
			if msg != nil {
				msg.Mashine = s.machine
				pending = enqueueShot(pending, msg)
			}
			s.logger.Warn("Screenshot stream: no server connection, retrying...")
			continue
		}

		connCtx, cancel := context.WithCancel(ctx)
		stream, err := server.Screenshots(connCtx)
		if err != nil {
			cancel()
			s.logger.Warn("Screenshot stream not opened, retrying...", slog.Any("cause", err))
			if !sleepShot(ctx, screenshotReconnect) {
				return
			}
			continue
		}

		hello := &passer.Screenshot{Mashine: s.machine}
		if len(pending) > 0 {
			hello = pending[0]
			pending = pending[1:]
		}
		if err := stream.Send(hello); err != nil {
			cancel()
			if hello.GetPng() != nil {
				pending = append([]*passer.Screenshot{hello}, pending...)
			}
			s.logger.Warn("Screenshot hello not sent, retrying...", slog.Any("cause", err))
			if !sleepShot(ctx, screenshotReconnect) {
				return
			}
			continue
		}
		for len(pending) > 0 {
			msg := pending[0]
			if err := stream.Send(msg); err != nil {
				cancel()
				s.logger.Warn("Queued screenshot not sent, retrying...", slog.Any("cause", err))
				if !sleepShot(ctx, screenshotReconnect) {
					return
				}
				goto NEXT
			}
			pending = pending[1:]
		}

		s.logger.Info("Screenshot stream connected", slog.String("mashine", s.machine))
		if !s.pumpScreenshots(connCtx, stream, events, &pending) {
			cancel()
			return
		}
		cancel()
		if !sleepShot(ctx, screenshotReconnect) {
			return
		}
	NEXT:
	}
}

func (s *Service) pumpScreenshots(
	ctx context.Context,
	stream passer.Passer_ScreenshotsClient,
	events <-chan screen.Event,
	pending *[]*passer.Screenshot,
) (reconnect bool) {
	cmdCh := make(chan *passer.ScreenshotCommand, 4)
	errCh := make(chan error, 1)
	go func() {
		for {
			cmd, err := stream.Recv()
			if err != nil {
				errCh <- err
				return
			}
			cmdCh <- cmd
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return false
		case ev, ok := <-events:
			if !ok {
				return false
			}
			msg := shotFromEvent(s.machine, ev)
			if err := stream.Send(msg); err != nil {
				*pending = enqueueShot(*pending, msg)
				s.logger.Warn("Screenshot not sent, reconnecting...", slog.Any("cause", err))
				return true
			}
			s.logger.Info("Screenshot sent",
				slog.String("mashine", s.machine),
				slog.String("source", msg.Source),
				slog.Int("bytes", len(msg.Png)),
			)
		case cmd := <-cmdCh:
			if cmd == nil || !cmd.GetCapture() {
				continue
			}
			msg := s.captureForRequest()
			if err := stream.Send(msg); err != nil {
				s.logger.Warn("Requested screenshot not sent, reconnecting...", slog.Any("cause", err))
				return true
			}
			s.logger.Info("Requested screenshot sent",
				slog.String("mashine", s.machine),
				slog.Int("bytes", len(msg.Png)),
				slog.String("error", msg.Error),
			)
		case err := <-errCh:
			s.logger.Warn("Screenshot stream ended, reconnecting...", slog.Any("cause", err))
			return true
		}
	}
}

func (s *Service) captureForRequest() *passer.Screenshot {
	msg := &passer.Screenshot{
		Mashine:        s.machine,
		Source:         "request",
		CapturedUnixMs: time.Now().UnixMilli(),
	}
	png, err := screen.CapturePNG()
	if err != nil {
		msg.Error = err.Error()
		s.logger.Warn("Screen capture failed", slog.Any("cause", err))
		return msg
	}
	msg.Png = png
	return msg
}

func shotFromEvent(machine string, ev screen.Event) *passer.Screenshot {
	return &passer.Screenshot{
		Mashine:        machine,
		Png:            ev.PNG,
		Source:         ev.Source,
		CapturedUnixMs: time.Now().UnixMilli(),
	}
}

func enqueueShot(pending []*passer.Screenshot, msg *passer.Screenshot) []*passer.Screenshot {
	const maxPending = 4
	pending = append(pending, msg)
	if len(pending) > maxPending {
		pending = pending[len(pending)-maxPending:]
	}
	return pending
}

func waitShot(ctx context.Context, events <-chan screen.Event, d time.Duration) (*passer.Screenshot, bool) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, false
	case <-timer.C:
		return nil, true
	case ev, ok := <-events:
		if !ok {
			return nil, false
		}
		return shotFromEvent("", ev), true
	}
}

func sleepShot(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

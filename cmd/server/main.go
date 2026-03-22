package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/passer/logger"
	"example.com/passer/server"
	"example.com/passer/server/web"
	"example.com/passer/server/service/buffer"
	filechanges "example.com/passer/server/service/file_changes"
	"example.com/passer/server/service/presence"
	"example.com/passer/server/service/shutdown"
	"google.golang.org/grpc"
)

func main() {
	logger := logger.SetupLogger(logger.LocalEnv)
	ctx := context.Background()

	listener, err := net.Listen("tcp", ":5001")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer()

	bm := buffer.New(ctx)
	fcm := filechanges.New(ctx)
	sd := shutdown.New()
	pr := presence.New(func(m string) {
		bm.RemoveMachine(m)
		fcm.RemoveMachine(m)
	})
	server.RegServerHandlers(s, bm, fcm, sd, pr)

	log.Println("Server is running on :5001")

	webAddr := ":8080"
	if v := os.Getenv("PASSER_WEB_ADDR"); v != "" {
		webAddr = v
	}

	httpServer := &http.Server{
		Addr:    webAddr,
		Handler: web.NewMux(bm, fcm, sd, pr),
	}

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("HTTP server error", slog.Any("cause", err))
		}
	}()

	chanExit := make(chan os.Signal, 1)
	servChan := make(chan error, 1)
	signal.Notify(chanExit, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		if err := s.Serve(listener); err != nil {
			servChan <- err
		}
	}()

	select {
	case err := <-servChan:
		logger.Error("Error while processing grpc requests", slog.Any("err", err))
	case <-chanExit:
		s.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = httpServer.Shutdown(ctx)
		cancel()
		logger.Warn("ClipboardManager был остановлен")
	}
}

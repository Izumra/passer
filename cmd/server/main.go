package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"example.com/passer/logger"
	"example.com/passer/screen"
	"example.com/passer/server"
	"example.com/passer/server/service/buffer"
	filechanges "example.com/passer/server/service/file_changes"
	"example.com/passer/server/service/presence"
	"example.com/passer/server/service/screenshot"
	"example.com/passer/server/service/shutdown"
	"example.com/passer/server/ui"
	"google.golang.org/grpc"
)

func webURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}

func main() {
	logger := logger.SetupLogger(logger.LocalEnv)
	ctx := context.Background()
	screen.EnableDPI()

	listener, err := net.Listen("tcp", ":5001")
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	const maxMsg = 64 << 20
	s := grpc.NewServer(
		grpc.MaxRecvMsgSize(maxMsg),
		grpc.MaxSendMsgSize(maxMsg),
	)

	bm := buffer.New(ctx)
	fcm := filechanges.New(ctx)
	sd := shutdown.New()
	shots := screenshot.New()
	pr := presence.New(func(m string) {
		bm.RemoveMachine(m)
		fcm.RemoveMachine(m)
	})
	server.RegServerHandlers(s, bm, fcm, sd, pr, shots)

	webAddr := ":8080"
	if v := os.Getenv("PASSER_WEB_ADDR"); v != "" {
		webAddr = v
	}

	log.Println("Server is running on :5001")
	log.Printf("Web UI on %s", webURL(webAddr))

	mux := http.NewServeMux()
	ui.Register(mux, shots, pr.OnlineMachines)
	httpServer := &http.Server{
		Addr:              webAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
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

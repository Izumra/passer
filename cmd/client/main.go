package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"example.com/passer/client"
	"example.com/passer/config"
	"example.com/passer/connector"
	"example.com/passer/logger"
	"example.com/passer/screen"
	"example.com/passer/shutdownwatch"
	"golang.design/x/clipboard"
)

func main() {
	logger := logger.SetupLogger(logger.LocalEnv)
	ctx := context.Background()
	screen.EnableDPI()

	cfg, err := config.LoadOrCreateConfig()
	if err != nil {
		logger.Error("Ошибка загрузки конфигурации клиента", slog.Any("cause", err))
		os.Exit(1)
	}

	if err := clipboard.Init(); err != nil {
		logger.Error("Ошибка инициализации буфера обмена", slog.Any("cause", err))
		os.Exit(1)
	}
	logger.Info("current clipboard ", slog.Any("data", string(clipboard.Read(clipboard.FmtText))))

	logger.Info("Client config loaded",
		slog.String("server_address", cfg.ServerAddress),
		slog.String("machine_id", cfg.MachineID),
	)

	cnctr := connector.NewClient(ctx, logger, cfg.ServerAddress)

	cli, err := client.New(logger, cfg.MachineID, cnctr)
	if err != nil {
		logger.Error("Ошибка при настройке наблюдателя изменений", slog.Any("cause", err))
		os.Exit(1)
	}

	go cli.ManageBuffer(ctx)
	go cli.SubscribeUserFolderEvents(ctx)
	go cli.ManageScreenshots(ctx)
	go shutdownwatch.Run(ctx, logger, cnctr, cfg.MachineID)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Warn("ClipboardManager был остановлен")
}

package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"example.com/passer/client"
	"example.com/passer/config"
	"example.com/passer/connector"
	"example.com/passer/logger"
	"golang.design/x/clipboard"
	"golang.design/x/hotkey"
	"golang.design/x/hotkey/mainthread"
)

func MonitorKeyboards() {
	logger := logger.SetupLogger(logger.LocalEnv)
	ctx := context.Background()
	cfg, err := config.LoadOrCreateConfig()
	if err != nil {
		logger.Error("Ошибка загрузки конфигурации клиента", slog.Any("cause", err))
		return
	}

	err = clipboard.Init()
	if err != nil {
		logger.Error("Ошибка инициализации буфера обмена", slog.Any("cause", err))
		return
	}
	logger.Info("current clipboard ", slog.Any("data", string(clipboard.Read(clipboard.FmtText))))

	subscribeEventsHK := hotkey.New(
		[]hotkey.Modifier{
			hotkey.ModCtrl,
			hotkey.ModShift,
		}, hotkey.KeyZ,
	)

	unsubscribeEventsHK := hotkey.New(
		[]hotkey.Modifier{
			hotkey.ModCtrl,
			hotkey.ModShift,
		}, hotkey.KeyX,
	)

	err = subscribeEventsHK.Register()
	if err != nil {
		logger.Error(
			"Не удалось зарегестрировать комбинацию клавиш подписи на события в папке пользователя",
			slog.Any("cause", err),
		)
		return
	}

	err = unsubscribeEventsHK.Register()
	if err != nil {
		logger.Error(
			"Не удалось зарегестрировать комбинацию клавиш отписки на события в папке пользователя",
			slog.Any("cause", err),
		)
		return
	}

	logger.Info("Client config loaded",
		slog.String("server_address", cfg.ServerAddress),
		slog.String("machine_id", cfg.MachineID),
	)

	cnctr := connector.NewClient(ctx, logger, cfg.ServerAddress)

	client, err := client.New(logger, cfg.MachineID, cnctr)
	if err != nil {
		logger.Error(
			"Ошибка при настройке наблюдателя изменений",
			slog.Any("cause", err),
		)
		return
	}

	tempCTX, cancel := context.WithCancel(ctx)
	defer cancel()

	go client.SubscribeUserFolderEvents(ctx)
	go client.ManageBuffer(ctx)
	go func(ctx context.Context) {
		for {
			select {
			case <-subscribeEventsHK.Keydown():
				client.SubscribeUserFolderEvents(ctx)
				logger.Info("Subscribing for changes in homedir!")
			case <-unsubscribeEventsHK.Keydown():
				logger.Info("Unsubscribing for changes in homedir!")
				cancel()
				return
			case <-ctx.Done():
				return
			}
		}
	}(tempCTX)
}

func main() {
	mainthread.Init(MonitorKeyboards)
	chanExit := make(chan os.Signal, 1)
	signal.Notify(chanExit, syscall.SIGTERM, syscall.SIGINT)
	<-chanExit
	log.Println("ClipboardManager был остановлен")
}

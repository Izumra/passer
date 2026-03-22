package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"example.com/passer/client"
	"example.com/passer/config"
	"example.com/passer/connector"
	"example.com/passer/locker"
	"example.com/passer/logger"
	"golang.design/x/clipboard"
	"golang.design/x/hotkey"
	"golang.design/x/hotkey/mainthread"
)

var (
	monMu      sync.Mutex
	monRunning bool
	monCancel  context.CancelFunc = func() {}
	monWg      sync.WaitGroup
)

func stopMonitoring() {
	monMu.Lock()
	if !monRunning {
		monMu.Unlock()
		log.Println("Мониторинг уже остановлен")
		return
	}
	monCancel()
	monRunning = false
	monMu.Unlock()
	monWg.Wait()
	log.Println("Мониторинг буфера и файлов выключен")
}

func MonitorKeyboards() {
	logger := logger.SetupLogger(logger.LocalEnv)
	ctx := context.Background()

	lockDir, err := os.Getwd()
	if err != nil {
		lockDir = "."
	}
	releaseLock, err := locker.AcquireSingleInstance(lockDir)
	if err != nil {
		logger.Error("Не удалось занять блокировку одного экземпляра", slog.Any("cause", err))
		return
	}
	defer releaseLock()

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
		[]hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift},
		hotkey.KeyZ,
	)
	unsubscribeEventsHK := hotkey.New(
		[]hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift},
		hotkey.KeyX,
	)

	if err = subscribeEventsHK.Register(); err != nil {
		logger.Error("Не удалось зарегистрировать Ctrl+Shift+Z", slog.Any("cause", err))
		return
	}
	if err = unsubscribeEventsHK.Register(); err != nil {
		logger.Error("Не удалось зарегистрировать Ctrl+Shift+X", slog.Any("cause", err))
		return
	}

	logger.Info("Client config loaded",
		slog.String("server_address", cfg.ServerAddress),
		slog.String("machine_id", cfg.MachineID),
	)
	logger.Info("Управление: Ctrl+Shift+Z — включить мониторинг буфера и файлов; Ctrl+Shift+X — выключить")

	cnctr := connector.NewClient(ctx, logger, cfg.ServerAddress)

	cli, err := client.New(logger, cfg.MachineID, cnctr)
	if err != nil {
		logger.Error("Ошибка при настройке наблюдателя изменений", slog.Any("cause", err))
		return
	}

	startMonitoring := func() {
		monMu.Lock()
		if monRunning {
			monMu.Unlock()
			logger.Info("Мониторинг уже запущен")
			return
		}
		mctx, cancel := context.WithCancel(ctx)
		monCancel = cancel
		monRunning = true
		monMu.Unlock()

		monWg.Add(2)
		go func() {
			defer monWg.Done()
			cli.ManageBuffer(mctx)
		}()
		go func() {
			defer monWg.Done()
			cli.SubscribeUserFolderEvents(mctx)
		}()
		logger.Info("Мониторинг буфера и файлов включён")
	}

	go func() {
		for {
			select {
			case <-subscribeEventsHK.Keydown():
				startMonitoring()
			case <-unsubscribeEventsHK.Keydown():
				stopMonitoring()
			}
		}
	}()
}

func main() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	mainthread.Init(MonitorKeyboards)

	<-sigCh
	stopMonitoring()
	log.Println("ClipboardManager был остановлен")
}

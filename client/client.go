package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"

	"example.com/passer/connector"
	"example.com/passer/example.com/passer"
	"github.com/sgtdi/fswatcher"
	"golang.design/x/clipboard"
)

type FileChanges struct {
	Path string
	Data []byte
}

type Service struct {
	machine string
	logger  *slog.Logger
	mu      sync.RWMutex
	watcher fswatcher.Watcher
	passer  *connector.Client

	// Signals to ManageBuffer that it should try to reconnect.
	// Buffered to avoid spamming reconnect attempts.
	bufferReconnectCh chan struct{}
}

func New(logger *slog.Logger, address string, cnctr *connector.Client) (*Service, error) {
	service := new(Service)
	service.passer = cnctr
	service.logger = logger
	service.bufferReconnectCh = make(chan struct{}, 1)

	// `address` is machine id (provided by config).
	service.machine = address

	logger.Info("Client machine id", slog.String("mashine", service.machine))

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("Ошибка при получении пути домaшней директории пользователя: %v", err)
	}

	_ = homeDir

	var watcher fswatcher.Watcher
	switch runtime.GOOS {
	case "windows":

		watcher, err = fswatcher.New(
			// fswatcher.WithPath(fmt.Sprintf("%s/Projects/passer", homeDir)),
			fswatcher.WithPath(fmt.Sprintf("%s\\source\\repos\\", homeDir)),
			fswatcher.WithCooldown(200*time.Millisecond),
			fswatcher.WithIncRegex(".cpp"),
		)
	case "linux":
		watcher, err = fswatcher.New(
			fswatcher.WithPath(fmt.Sprintf("%s/Projects/passer", homeDir)),
			// fswatcher.WithPath(fmt.Sprintf("%s\\source\\repos\\", homeDir)),
			fswatcher.WithCooldown(200*time.Millisecond),
			fswatcher.WithIncRegex(".cpp"),
		)

	}

	if err != nil {
		return nil, err
	}

	service.watcher = watcher

	return service, nil
}

func (s *Service) signalBufferReconnect() {
	select {
	case s.bufferReconnectCh <- struct{}{}:
	default:
	}
}

const clipboardDebounce = 120 * time.Millisecond

// debouncedClipboardFlush coalesces rapid clipboard notifications into one flush (full buffer read).
func debouncedClipboardFlush(wctx context.Context, ch <-chan []byte) <-chan struct{} {
	flush := make(chan struct{}, 1)
	go func() {
		var t *time.Timer
		for {
			select {
			case <-wctx.Done():
				if t != nil {
					t.Stop()
				}
				return
			case _, ok := <-ch:
				if !ok {
					if t != nil {
						t.Stop()
					}
					return
				}
				if t != nil {
					t.Stop()
				}
				t = time.AfterFunc(clipboardDebounce, func() {
					select {
					case flush <- struct{}{}:
					default:
					}
				})
			}
		}
	}()
	return flush
}

func readClipboardText() []byte {
	b := clipboard.Read(clipboard.FmtText)
	if b == nil {
		return []byte{}
	}
	return b
}

func (s *Service) ManageBuffer(ctx context.Context) {
	watchCtx, watchCancel := context.WithCancel(ctx)
	defer watchCancel()
	clipboardChan := clipboard.Watch(watchCtx, clipboard.FmtText)
	clipFlush := debouncedClipboardFlush(watchCtx, clipboardChan)
	reconnectDelay := 2 * time.Second
	var pendingClipboard []byte
	var suppressNextMatch []byte

	restartClipboardWatch := func() {
		watchCancel()
		watchCtx, watchCancel = context.WithCancel(ctx)
		clipboardChan = clipboard.Watch(watchCtx, clipboard.FmtText)
		clipFlush = debouncedClipboardFlush(watchCtx, clipboardChan)
	}

	for {
		if ctx.Err() != nil {
			return
		}
		server := s.passer.PasserClient(ctx)
		if server == nil {
			s.logger.Warn("Connection with server not established, retrying...")
			select {
			case <-clipFlush:
				pendingClipboard = readClipboardText()
			case <-time.After(reconnectDelay):
			case <-ctx.Done():
				return
			}
			continue
		}

		connCtx, cancel := context.WithCancel(ctx)
		stream, err := server.BufferChanges(connCtx)
		if err != nil {
			cancel()
			s.logger.Warn("Not connected to stream clipboard data, retrying...", slog.Any("cause", err))
			select {
			case <-clipFlush:
				pendingClipboard = readClipboardText()
			case <-time.After(reconnectDelay):
			case <-ctx.Done():
				return
			}
			continue
		}

		// Important: send initial state immediately so server knows machine id
		// and can push incoming messages without waiting first local copy event.
		if pendingClipboard == nil {
			pendingClipboard = readClipboardText()
		}
		if err := stream.Send(&passer.State{Mashine: s.machine, Data: pendingClipboard}); err != nil {
			cancel()
			s.logger.Warn("Failed to send initial clipboard state", slog.Any("cause", err))
			time.Sleep(reconnectDelay)
			continue
		}
		pendingClipboard = nil

		recvErrCh := make(chan error, 1)
		recvMsgCh := make(chan *passer.State, 1)
		go func() {
			for {
				message, err := stream.Recv()
				if err != nil {
					recvErrCh <- err
					return
				}
				recvMsgCh <- message
			}
		}()

		s.logger.Info("Buffer stream connected", slog.String("mashine", s.machine))

		for {
			select {
			case <-clipFlush:
				data := readClipboardText()
				if suppressNextMatch != nil && bytes.Equal(suppressNextMatch, data) {
					s.logger.Info("Ignoring clipboard event from server write")
					suppressNextMatch = nil
					continue
				}

				preview := ""
				if len(data) > 0 {
					preview = string(data)
					if len(preview) > 60 {
						preview = preview[:60] + "..."
					}
				}
				s.logger.Info(
					"Clipboard changed",
					slog.String("mashine", s.machine),
					slog.Int("bytes", len(data)),
					slog.String("preview", preview),
				)

				if err := stream.Send(&passer.State{Mashine: s.machine, Data: data}); err != nil {
					pendingClipboard = data
					s.logger.Warn("Clipboard state not sent, reconnecting...", slog.Any("cause", err))
					cancel()
					goto RECONNECT
				}

			case message := <-recvMsgCh:
				text := string(message.Data)
				if len(text) > 120 {
					text = text[:120] + "..."
				}
				s.logger.Info(
					"Received buffer from server",
					slog.String("mashine", message.Mashine),
					slog.Int("bytes", len(message.Data)),
					slog.String("preview", text),
				)

				// Pause local clipboard watcher, atomically overwrite clipboard
				// with server payload, then enable watcher back.
				restartClipboardWatch()
				suppressNextMatch = append([]byte(nil), message.Data...)
				clipboard.Write(clipboard.FmtText, message.Data)

			case err := <-recvErrCh:
				if err != nil {
					s.logger.Warn("Stream recv ended, reconnecting...", slog.Any("cause", err))
				} else {
					s.logger.Warn("Stream recv ended, reconnecting...")
				}
				cancel()
				goto RECONNECT

			case <-ctx.Done():
				cancel()
				return
			}
		}

	RECONNECT:
		restartClipboardWatch()
		select {
		case <-clipFlush:
			pendingClipboard = readClipboardText()
		case <-s.bufferReconnectCh:
		case <-time.After(reconnectDelay):
		case <-ctx.Done():
			return
		}
	}
}

func (s *Service) SubscribeUserFolderEvents(ctx context.Context) {
	server := s.passer.PasserClient(ctx)
	if server == nil {
		s.logger.Warn("Connection with server not established")
		return
	}

	go func() {
		err := s.watcher.Watch(ctx)
		if err != nil {
			s.logger.Error(
				"Ошибка при наблюдении за изменениями файлов",
				slog.Any("cause", err),
			)
		}
		s.logger.Info("Files no more listens")
	}()

	s.logger.Info("Процесс наблюдения за изменениями файлов начат")

	stream, err := server.SendHomeFilesChanges(ctx)
	if err != nil {
		s.logger.Error(
			"Ошибка при подключении к серверу обработки изменений файлов",
			slog.Any("err", err))
	}

	eventsCh := s.watcher.Events()
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Наблюдение за файлами остановлено")
			return
		case event, ok := <-eventsCh:
			if !ok {
				s.logger.Info("Канал событий файлов закрыт")
				return
			}

			s.logger.Info(
				"Файл изменен\n",
				slog.String("EventPath", event.Path),
			)

			// Some editors save using atomic replace and/or may keep a file temporarily locked.
			// Retry a few times instead of failing immediately.
			var content []byte
			var readErr error
			for i := 0; i < 8; i++ {
				content, readErr = os.ReadFile(event.Path)
				if readErr == nil {
					break
				}
				time.Sleep(120 * time.Millisecond)
			}
			if readErr != nil {
				s.logger.Warn(
					"Err reading changed file after retries",
					slog.Any("cause", readErr),
					slog.String("EventPath", event.Path),
				)
				continue
			}

			fileData := new(passer.FileChanges)
			fileData.File = event.Path
			fileData.Mashine = s.machine
			fileData.Data = content

			if stream == nil {
				stream, err = server.SendHomeFilesChanges(ctx)
				if err != nil {
					s.logger.Error(
						"Ошибка при подключении к серверу обработки изменений файлов",
						slog.Any("err", err))
				}
				s.signalBufferReconnect()
				continue
			}

			if sendErr := stream.Send(fileData); sendErr != nil {
				s.logger.Error("Ошибка при отправке сообщения", slog.Any("err", sendErr))
				if sendErr == io.EOF {
					if _, recvErr := stream.CloseAndRecv(); recvErr != nil {
						s.logger.Error("Stream closed with error", slog.Any("recv_err", recvErr))
					} else {
						s.logger.Info("Server processed file")
					}
				}

				stream, err = server.SendHomeFilesChanges(ctx)
				if err != nil {
					s.logger.Error(
						"Ошибка при подключении к серверу обработки изменений файлов",
						slog.Any("err", err))
				}
				s.signalBufferReconnect()
			} else {
				s.logger.Info(
					"Sent file change",
					slog.String("mashine", s.machine),
					slog.String("file", event.Path),
					slog.Int("bytes", len(content)),
				)
				s.signalBufferReconnect()
			}
		}
	}
}

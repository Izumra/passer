package server

import (
	"context"
	"errors"
	"io"
	"log"

	"example.com/passer/example.com/passer"
	"example.com/passer/server/service/buffer"
	"example.com/passer/server/service/presence"
	"example.com/passer/server/service/screenshot"
	"example.com/passer/server/service/shutdown"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Action struct {
	Action string
	Data   []byte
}

type BufferManager interface {
	UpdateBuffer(mashine string, data []byte)
	SubscribeUpdates(mashine string) (<-chan buffer.Buffer, error)
	CurrentBufferState(mashine string) (buffer.Buffer, error)
	GetMashines() []string
}

type FileCodesManager interface {
	UpdateFile(mashine string, file string, data []byte)
	GetMashines() []string
}

type Handler struct {
	passer.UnimplementedPasserServer
	buffersService   BufferManager
	fileCodesService FileCodesManager
	shutdownSvc      *shutdown.Service
	presence         *presence.Service
	shots            *screenshot.Service
}

func RegServerHandlers(server *grpc.Server, bm BufferManager, fcm FileCodesManager, sd *shutdown.Service, pr *presence.Service, shots *screenshot.Service) {
	passer.RegisterPasserServer(server, &Handler{
		buffersService:   bm,
		fileCodesService: fcm,
		shutdownSvc:      sd,
		presence:         pr,
		shots:            shots,
	})
}

func (h *Handler) GetMachines(_ context.Context, _ *emptypb.Empty) (*passer.MachinesList, error) {
	return &passer.MachinesList{Machines: h.presence.OnlineMachines()}, nil
}

func (h *Handler) ClientShutdownWatch(req *passer.ShutdownWatchRequest, stream passer.Passer_ClientShutdownWatchServer) error {
	ch := h.shutdownSvc.Subscribe(req.Mashine)
	defer h.shutdownSvc.Unsubscribe(req.Mashine, ch)
	select {
	case <-stream.Context().Done():
		return nil
	case <-ch:
		return stream.Send(&emptypb.Empty{})
	}
}

func (h *Handler) BufferChanges(stream passer.Passer_BufferChangesServer) error {
	mashine := ""
	defer func() {
		if mashine != "" {
			h.presence.Disconnect(mashine)
		}
	}()

	for {
		mes, err := stream.Recv()
		if err == io.EOF {
			log.Println("Client closed send stream")
			return nil
		}
		if err != nil {
			log.Printf("Error receiving message: %v", err)
			return err
		}

		h.buffersService.UpdateBuffer(mes.Mashine, mes.Data)

		if mashine == "" {
			m := mes.Mashine
			updates, err := h.buffersService.SubscribeUpdates(m)
			if err != nil {
				log.Printf("Error subscribing to updates: %v", err)
				continue
			}
			mashine = m
			h.presence.Connect(mashine)

			if current, err := h.buffersService.CurrentBufferState(mashine); err == nil {
				_ = stream.Send(&passer.State{
					Mashine: mashine,
					Data:    current.Data,
				})
			} else if !errors.Is(err, buffer.ErrMashineBufferLeer) {
				log.Printf("Error reading current buffer: %v", err)
			}

			go func(m string, updates <-chan buffer.Buffer) {
				for data := range updates {
					sendedData := &passer.State{
						Mashine: m,
						Data:    data.Data,
					}
					err := stream.Send(sendedData)
					if err != nil {
						log.Printf("Error while sending clipboard data to user: %v", err)
					}
				}
			}(mashine, updates)
		}
	}
}

func (h *Handler) SendHomeFilesChanges(stream passer.Passer_SendHomeFilesChangesServer) error {
	mashine := ""
	defer func() {
		if mashine != "" {
			h.presence.Disconnect(mashine)
		}
	}()
	for {
		mes, err := stream.Recv()
		if err == io.EOF {
			log.Println("Client closed send stream")
			return stream.SendAndClose(&emptypb.Empty{})
		}
		if err != nil {
			log.Printf("Error receiving message: %v", err)
			return err
		}

		if mashine == "" {
			mashine = mes.Mashine
			h.presence.Connect(mashine)
		}

		h.fileCodesService.UpdateFile(mes.Mashine, mes.File, mes.Data)
	}
}

func (h *Handler) Screenshots(stream passer.Passer_ScreenshotsServer) error {
	msg, err := stream.Recv()
	if err != nil {
		return err
	}
	machine := msg.GetMashine()
	if machine == "" {
		return status.Error(codes.InvalidArgument, "mashine is required")
	}

	commands := h.shots.Attach(machine)
	h.presence.Connect(machine)
	defer func() {
		h.shots.Detach(machine, commands)
		h.presence.Disconnect(machine)
	}()

	go func() {
		for {
			select {
			case <-stream.Context().Done():
				return
			case _, ok := <-commands:
				if !ok {
					return
				}
				if err := stream.Send(&passer.ScreenshotCommand{Capture: true}); err != nil {
					return
				}
			}
		}
	}()

	h.acceptShot(machine, msg)
	for {
		msg, err = stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		h.acceptShot(machine, msg)
	}
}

func (h *Handler) acceptShot(machine string, msg *passer.Screenshot) {
	if msg.GetError() != "" {
		log.Printf("screenshot error from %s: %s", machine, msg.GetError())
		h.shots.Fail(machine, msg.GetError())
		return
	}
	png := msg.GetPng()
	if len(png) < 8 || string(png[:8]) != "\x89PNG\r\n\x1a\n" {
		if msg.GetSource() == "request" {
			h.shots.Fail(machine, "клиент прислал пустой скриншот")
		}
		return
	}
	if len(png) > 64<<20 {
		h.shots.Fail(machine, "скриншот слишком большой")
		return
	}
	source := msg.GetSource()
	switch source {
	case "printscreen", "snip", "request", "clipboard":
	default:
		source = "clipboard"
	}
	shot := h.shots.Push(machine, source, png)
	if source == "request" {
		h.shots.Deliver(machine, shot)
	}
	log.Printf("screenshot %s from %s (%s, %d bytes)", shot.ID, machine, source, len(png))
}

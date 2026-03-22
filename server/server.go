package server

import (
	"context"
	"errors"
	"io"
	"log"

	"example.com/passer/example.com/passer"
	"example.com/passer/server/service/buffer"
	"example.com/passer/server/service/shutdown"
	"google.golang.org/grpc"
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
}

func RegServerHandlers(server *grpc.Server, bm BufferManager, fcm FileCodesManager, sd *shutdown.Service) {
	passer.RegisterPasserServer(server, &Handler{
		buffersService:   bm,
		fileCodesService: fcm,
		shutdownSvc:      sd,
	})
}

func (h *Handler) GetMachines(_ context.Context, _ *emptypb.Empty) (*passer.MachinesList, error) {
	set := make(map[string]struct{})
	for _, m := range h.buffersService.GetMashines() {
		set[m] = struct{}{}
	}
	for _, m := range h.fileCodesService.GetMashines() {
		set[m] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for m := range set {
		out = append(out, m)
	}
	return &passer.MachinesList{Machines: out}, nil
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
			mashine = mes.Mashine
			updates, err := h.buffersService.SubscribeUpdates(mashine)
			if err != nil {
				log.Printf("Error subscribing to updates: %v", err)
				mashine = ""
				continue
			}

			if current, err := h.buffersService.CurrentBufferState(mashine); err == nil {
				_ = stream.Send(&passer.State{
					Mashine: mashine,
					Data:    current.Data,
				})
			} else if !errors.Is(err, buffer.ErrMashineBufferLeer) {
				log.Printf("Error reading current buffer: %v", err)
			}

			go func() {
				for data := range updates {
					sendedData := &passer.State{
						Mashine: mashine,
						Data:    data.Data,
					}
					err := stream.Send(sendedData)
					if err != nil {
						log.Printf("Error while sending clipboard data to user: %v", err)
					}
				}
			}()
		}
	}
}

func (h *Handler) SendHomeFilesChanges(stream passer.Passer_SendHomeFilesChangesServer) error {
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

		h.fileCodesService.UpdateFile(mes.Mashine, mes.File, mes.Data)
	}
}

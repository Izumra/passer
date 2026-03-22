package buffer

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"time"
)

var ErrMashineBufferLeer = errors.New("machine buffer is empty")

type Buffer struct {
	Data       []byte
	LastChange time.Time
}

type Service struct {
	mashinesBuffers    map[string]Buffer
	subscribersBuffers map[string][]chan Buffer
	mu                 sync.RWMutex
}

func New(ctx context.Context) *Service {
	service := &Service{
		mashinesBuffers:    make(map[string]Buffer),
		subscribersBuffers: make(map[string][]chan Buffer),
	}

	go func(ctx context.Context) {
		ticker := time.NewTicker(time.Minute * 20)
		for {
			select {
			case <-ticker.C:
				service.mu.Lock()
				for mashine := range service.mashinesBuffers {
					if time.Since(service.mashinesBuffers[mashine].LastChange) > time.Minute*20 {
						delete(service.mashinesBuffers, mashine)
					}
				}
				service.mu.Unlock()
			case <-ctx.Done():
				ticker.Stop()
				return
			}
		}
	}(ctx)

	return service
}

func (s *Service) SubscribeUpdates(mashine string) (<-chan Buffer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.subscribersBuffers == nil {
		s.subscribersBuffers = make(map[string][]chan Buffer)
	}

	subscribeChan := make(chan Buffer, 100)
	s.subscribersBuffers[mashine] = append(s.subscribersBuffers[mashine], subscribeChan)

	return subscribeChan, nil
}

func (s *Service) GetMashines() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	mashines := make([]string, 0, len(s.mashinesBuffers))
	for mashine := range s.mashinesBuffers {
		mashines = append(mashines, mashine)
	}
	return mashines
}

func (s *Service) UpdateBuffer(mashine string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if prev, ok := s.mashinesBuffers[mashine]; ok && bytes.Equal(prev.Data, data) {
		// Don't broadcast identical buffer values back to subscribers.
		// This avoids echo loops when the desktop client writes clipboard.
		prev.LastChange = time.Now()
		s.mashinesBuffers[mashine] = prev
		return
	}

	now := time.Now()
	s.mashinesBuffers[mashine] = Buffer{
		Data:       data,
		LastChange: now,
	}

	// Отправляем обновление всем подписчикам.
	if subscribers, ok := s.subscribersBuffers[mashine]; ok {
		payload := Buffer{Data: data, LastChange: now}
		for _, ch := range subscribers {
			select {
			case ch <- payload:
			default:
				// Канал заполнен, пропускаем.
			}
		}
	}
}

func (s *Service) CurrentBufferState(mashine string) (Buffer, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	buffer, ok := s.mashinesBuffers[mashine]
	if !ok {
		return Buffer{}, ErrMashineBufferLeer
	}

	return buffer, nil
}

// RemoveMachine deletes stored buffer and closes subscriber channels (SSE / grpc fan-out ends).
func (s *Service) RemoveMachine(mashine string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.mashinesBuffers, mashine)
	for _, ch := range s.subscribersBuffers[mashine] {
		close(ch)
	}
	delete(s.subscribersBuffers, mashine)
}

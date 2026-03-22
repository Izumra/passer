package shutdown

import "sync"

// Service notifies subscribed clients when admin requests shutdown for a machine.
type Service struct {
	mu   sync.Mutex
	subs map[string][]chan struct{}
}

func New() *Service {
	return &Service{
		subs: make(map[string][]chan struct{}),
	}
}

// Subscribe registers a channel for shutdown signals for mashine. Caller must call Unsubscribe when done.
func (s *Service) Subscribe(mashine string) chan struct{} {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.subs[mashine] = append(s.subs[mashine], ch)
	s.mu.Unlock()
	return ch
}

func (s *Service) Unsubscribe(mashine string, ch chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.subs[mashine]
	for i, c := range list {
		if c == ch {
			s.subs[mashine] = append(list[:i], list[i+1:]...)
			close(ch)
			break
		}
	}
	if len(s.subs[mashine]) == 0 {
		delete(s.subs, mashine)
	}
}

// Trigger sends shutdown signal to all subscribers of mashine.
func (s *Service) Trigger(mashine string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.subs[mashine] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

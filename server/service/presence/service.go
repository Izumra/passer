package presence

import (
	"slices"
	"sync"
)

// Service tracks how many gRPC streams are open per machine (buffer + files).
// When the last stream closes, onZero is called so stale buffer/files can be dropped.
type Service struct {
	mu     sync.Mutex
	counts map[string]int
	onZero func(machine string)
}

func New(onZero func(machine string)) *Service {
	return &Service{
		counts: make(map[string]int),
		onZero: onZero,
	}
}

func (s *Service) Connect(machine string) {
	if machine == "" {
		return
	}
	s.mu.Lock()
	s.counts[machine]++
	s.mu.Unlock()
}

func (s *Service) Disconnect(machine string) {
	if machine == "" {
		return
	}
	s.mu.Lock()
	c, ok := s.counts[machine]
	if !ok {
		s.mu.Unlock()
		return
	}
	c--
	var fire bool
	if c <= 0 {
		delete(s.counts, machine)
		fire = true
	} else {
		s.counts[machine] = c
	}
	s.mu.Unlock()
	if fire && s.onZero != nil {
		s.onZero(machine)
	}
}

func (s *Service) OnlineMachines() []string {
	s.mu.Lock()
	out := make([]string, 0, len(s.counts))
	for m := range s.counts {
		out = append(out, m)
	}
	s.mu.Unlock()
	slices.Sort(out)
	return out
}

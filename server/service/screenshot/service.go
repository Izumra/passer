package screenshot

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"example.com/passer/screen"
	"github.com/teris-io/shortid"
)

const maxShots = 24

var ErrOffline = errors.New("клиент не подключён")

type Shot struct {
	ID      string
	Machine string
	Source  string
	PNG     []byte
	At      time.Time
}

type waiter struct {
	id int
	ch chan waitResult
}

type waitResult struct {
	shot Shot
	err  error
}

// Service stores recent screenshots and forwards capture requests to clients.
type Service struct {
	mu       sync.RWMutex
	order    []string
	shots    map[string]Shot
	commands map[string]chan struct{}
	waiters  map[string][]*waiter
	nextWait int
}

func New() *Service {
	return &Service{
		shots:    make(map[string]Shot),
		commands: make(map[string]chan struct{}),
		waiters:  make(map[string][]*waiter),
	}
}

func (s *Service) LocalSupported() bool {
	return screen.CaptureSupported()
}

func (s *Service) Attach(machine string) chan struct{} {
	ch := make(chan struct{}, 8)
	s.mu.Lock()
	s.commands[machine] = ch
	s.mu.Unlock()
	return ch
}

func (s *Service) Detach(machine string, ch chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.commands[machine]
	if !ok || cur != ch {
		return
	}
	delete(s.commands, machine)
	for _, w := range s.waiters[machine] {
		select {
		case w.ch <- waitResult{err: ErrOffline}:
		default:
		}
	}
	delete(s.waiters, machine)
}

func (s *Service) Push(machine, source string, png []byte) Shot {
	id, err := shortid.Generate()
	if err != nil || id == "" {
		id = time.Now().UTC().Format("20060102150405.000000000")
	}
	shot := Shot{
		ID:      id,
		Machine: machine,
		Source:  source,
		PNG:     append([]byte(nil), png...),
		At:      time.Now(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shots[shot.ID] = shot
	s.order = append([]string{shot.ID}, s.order...)
	if len(s.order) > maxShots {
		drop := s.order[maxShots:]
		s.order = s.order[:maxShots]
		for _, old := range drop {
			delete(s.shots, old)
		}
	}
	return shot
}

func (s *Service) Deliver(machine string, shot Shot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.popWaiterLocked(machine, waitResult{shot: shot})
}

func (s *Service) Fail(machine, message string) {
	if message == "" {
		message = "не удалось сделать скриншот"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.popWaiterLocked(machine, waitResult{err: errors.New(message)})
}

func (s *Service) popWaiterLocked(machine string, res waitResult) {
	ws := s.waiters[machine]
	if len(ws) == 0 {
		return
	}
	w := ws[0]
	s.waiters[machine] = ws[1:]
	select {
	case w.ch <- res:
	default:
	}
}

func (s *Service) removeWaiter(machine string, id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws := s.waiters[machine]
	for i, w := range ws {
		if w.id == id {
			s.waiters[machine] = append(ws[:i], ws[i+1:]...)
			return
		}
	}
}

// Request asks a connected client to capture its screen and waits for the PNG.
func (s *Service) Request(ctx context.Context, machine string) (Shot, error) {
	s.mu.Lock()
	cmd, online := s.commands[machine]
	if !online {
		s.mu.Unlock()
		return Shot{}, ErrOffline
	}
	w := &waiter{id: s.nextWait, ch: make(chan waitResult, 1)}
	s.nextWait++
	s.waiters[machine] = append(s.waiters[machine], w)
	s.mu.Unlock()
	defer s.removeWaiter(machine, w.id)

	select {
	case cmd <- struct{}{}:
	case <-ctx.Done():
		return Shot{}, ctx.Err()
	}

	select {
	case res := <-w.ch:
		if res.err != nil {
			return Shot{}, res.err
		}
		return res.shot, nil
	case <-ctx.Done():
		return Shot{}, ctx.Err()
	}
}

// CaptureLocal takes a screenshot of the machine running the server.
func (s *Service) CaptureLocal() (Shot, error) {
	if !screen.CaptureSupported() {
		return Shot{}, errors.New("скриншот сервера доступен только когда сервер запущен в Windows")
	}
	png, err := screen.CapturePNG()
	if err != nil {
		return Shot{}, err
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "server"
	}
	return s.Push(host, "server", png), nil
}

func (s *Service) List() []Shot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Shot, 0, len(s.order))
	for _, id := range s.order {
		shot, ok := s.shots[id]
		if !ok {
			continue
		}
		meta := shot
		meta.PNG = nil
		out = append(out, meta)
	}
	return out
}

func (s *Service) Get(id string) (Shot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	shot, ok := s.shots[id]
	return shot, ok
}

package filechanges

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/teris-io/shortid"
)

var (
	ErrLeerFileCodesStorage = errors.New("")
	ErrCodeForFileNotFound  = errors.New("CodeForFileNotFound")
)

type State struct {
	Id         string
	FilePath   string
	Data       []byte
	LastChange time.Time
}

type File struct {
	Id         string
	Path       string
	LastChange time.Time
}

type Service struct {
	mashineFilesCodes map[string]map[string]State
	mu                sync.RWMutex
}

func New(ctx context.Context) *Service {
	service := &Service{
		mashineFilesCodes: make(map[string]map[string]State),
	}

	go func(ctx context.Context) {
		ticker := time.NewTicker(time.Minute * 15)
		for {
			select {
			case <-ticker.C:
				service.mu.Lock()
				for mashine := range service.mashineFilesCodes {
					for ind := range service.mashineFilesCodes[mashine] {
						if time.Since(service.mashineFilesCodes[mashine][ind].LastChange) < time.Minute*15 {
							delete(service.mashineFilesCodes[mashine], ind)
						}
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

func (s *Service) GetMashines() []string {
	s.mu.RLock()
	mashines := make([]string, 0)
	for mashine := range s.mashineFilesCodes {
		mashines = append(mashines, mashine)
	}
	s.mu.RUnlock()

	return mashines
}

func (s *Service) GetMashineFiles(mashine string) ([]File, error) {
	s.mu.RLock()
	states, ok := s.mashineFilesCodes[mashine]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrLeerFileCodesStorage
	}

	files := make([]File, 0)
	for ind := range states {
		files = append(files, File{
			Id:         states[ind].Id,
			Path:       states[ind].FilePath,
			LastChange: states[ind].LastChange,
		})
	}

	return files, nil
}

func (s *Service) GetFileCode(mashine string, id string) ([]byte, error) {
	s.mu.RLock()
	state, ok := s.mashineFilesCodes[mashine][id]
	s.mu.RUnlock()

	if !ok {
		return nil, ErrCodeForFileNotFound
	}

	return state.Data, nil
}

// RemoveMachine drops all cached files for a machine (client fully offline).
func (s *Service) RemoveMachine(mashine string) {
	s.mu.Lock()
	delete(s.mashineFilesCodes, mashine)
	s.mu.Unlock()
}

func (s *Service) UpdateFile(mashine string, file string, data []byte) {
	s.mu.Lock()
	files, ok := s.mashineFilesCodes[mashine]
	if !ok {
		files = make(map[string]State, 0)
		s.mashineFilesCodes[mashine] = files
	}

	isFounded := false
	var serchedFile State
	for ind := range files {
		if s.mashineFilesCodes[mashine][ind].FilePath == file {
			isFounded = true

			serchedFile = files[ind]
			serchedFile.Data = data
			serchedFile.LastChange = time.Now()
			break
		}
	}
	if !isFounded {
		id, _ := shortid.Generate()
		serchedFile.Id = id
		serchedFile.FilePath = file
		serchedFile.Data = data
		serchedFile.LastChange = time.Now()
	}

	files[serchedFile.Id] = serchedFile

	s.mu.Unlock()
}

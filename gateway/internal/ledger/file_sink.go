package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

type FileSink struct {
	mu   sync.Mutex
	file *os.File
}

func NewFileSink(path string) (*FileSink, error) {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0640)
	if err != nil {
		return nil, fmt.Errorf("open ledger file: %w", err)
	}
	return &FileSink{file: file}, nil
}

func (s *FileSink) Write(_ context.Context, event Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	n, err := s.file.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return fmt.Errorf("short ledger write: %d of %d bytes", n, len(data))
	}
	return nil
}

func (s *FileSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.file.Close()
}

type FailedSink struct {
	Err error
}

func (s FailedSink) Write(context.Context, Event) error { return s.Err }
func (s FailedSink) Close() error                       { return nil }

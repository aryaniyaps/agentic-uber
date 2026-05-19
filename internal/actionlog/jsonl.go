package actionlog

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

// Store writes and reads append-only JSONL action events.
type Store interface {
	Append(context.Context, domain.ActionEntry) error
	ReadAll(context.Context) ([]domain.ActionEntry, error)
	Path() string
}

// JSONLStore persists action entries in a JSONL file.
type JSONLStore struct {
	path string
	mu   sync.Mutex
}

// NewJSONLStore creates a JSONL store and parent directories.
func NewJSONLStore(path string) (*JSONLStore, error) {
	if path == "" {
		return nil, errors.New("actionlog: path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("actionlog: create log directory: %w", err)
	}
	return &JSONLStore{path: path}, nil
}

// Path returns the backing JSONL path.
func (s *JSONLStore) Path() string {
	return s.path
}

// Append adds one action entry.
func (s *JSONLStore) Append(_ context.Context, entry domain.ActionEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("actionlog: marshal entry: %w", err)
	}

	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("actionlog: open log file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("actionlog: write entry: %w", err)
	}
	return nil
}

// ReadAll returns all entries in order.
func (s *JSONLStore) ReadAll(_ context.Context) ([]domain.ActionEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.Open(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("actionlog: open log file: %w", err)
	}
	defer f.Close()

	out := make([]domain.ActionEntry, 0)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var entry domain.ActionEntry
		if err := json.Unmarshal(sc.Bytes(), &entry); err != nil {
			return nil, fmt.Errorf("actionlog: decode entry: %w", err)
		}
		out = append(out, entry)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("actionlog: scan entries: %w", err)
	}
	return out, nil
}

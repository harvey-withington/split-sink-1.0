// Package settings keeps the few choices that belong to the app and not to a
// project.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/harvey-withington/split-sink-1.0/app/internal/swap"
)

const file = "settings.json"

// Values are the choices. Their zero values are the defaults.
type Values struct {
	Version int `json:"version"`
	// AIAccess lets AI tools see projects and start a sync, over MCP.
	AIAccess bool `json:"aiAccess"`
}

// Settings is the choices and where they are kept.
type Settings struct {
	path string

	mu     sync.Mutex
	values Values
}

// Open reads the settings in dir.
func Open(dir string) (*Settings, error) {
	s := &Settings{path: filepath.Join(dir, file), values: Values{Version: 1}}
	raw, err := swap.Read(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.values); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

// Get is the choices now.
func (s *Settings) Get() Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values
}

// Change saves a change to the choices.
func (s *Settings) Change(change func(*Values)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := s.values
	change(&values)
	raw, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	if err := swap.Write(s.path, raw, 0o600); err != nil {
		return err
	}
	s.values = values
	return nil
}

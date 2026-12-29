package extensions

import (
	"drydock/internal/domain"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// ExtDockwatch is the official extension ID for local port/process and emulator monitoring.
	ExtDockwatch = "dockwatch"
	// ExtWorktrees is the official extension ID for Git worktree management.
	ExtWorktrees = "worktrees"
)

type catalogEntry struct {
	ID          string
	Name        string
	Description string
}

var officialCatalog = []catalogEntry{
	{
		ID:          ExtDockwatch,
		Name:        "Dockwatch",
		Description: "Monitor local listening ports, dev servers, and Android/iOS emulators.",
	},
	{
		ID:          ExtWorktrees,
		Name:        "Git Worktrees",
		Description: "Inspect and manage Git worktrees across your universe project folders.",
	},
}

type persistedState struct {
	Enabled map[string]bool `json:"enabled"`
}

// Store persists opt-in extension enablement in ~/.config/drydock/extensions.json.
type Store struct {
	mu   sync.RWMutex
	path string
}

// NewStore creates an extension registry store backed by the given file path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// NewDefaultStore creates an extension registry store at ~/.config/drydock/extensions.json.
func NewDefaultStore() *Store {
	home, _ := os.UserHomeDir()
	if home == "" {
		return NewStore("extensions.json")
	}
	return NewStore(filepath.Join(home, ".config", "drydock", "extensions.json"))
}

// List returns the official extensions catalog with their current enabled state.
func (s *Store) List() ([]domain.ExtensionInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	state, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	return buildCatalogList(state), nil
}

// IsEnabled reports whether the given extension ID is currently enabled.
func (s *Store) IsEnabled(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !isKnownExtension(id) {
		return false
	}
	state, err := s.readLocked()
	if err != nil {
		return false
	}
	return state.Enabled[id]
}

// SetEnabled enables or disables an official extension and returns the updated catalog.
func (s *Store) SetEnabled(id string, enabled bool) ([]domain.ExtensionInfo, error) {
	if !isKnownExtension(id) {
		return nil, fmt.Errorf("unknown extension: %q", id)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	state, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	state.Enabled[id] = enabled

	if err := s.writeLocked(state); err != nil {
		return nil, err
	}
	return buildCatalogList(state), nil
}

// EnabledIDs returns the sorted-by-catalog slice of currently enabled extension IDs.
func (s *Store) EnabledIDs() ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	state, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(officialCatalog))
	for _, entry := range officialCatalog {
		if state.Enabled[entry.ID] {
			ids = append(ids, entry.ID)
		}
	}
	return ids, nil
}

// SetEnabledIDs replaces the enabled extension set using the provided list of IDs.
// Unknown IDs are ignored so config bundles remain forward-compatible.
func (s *Store) SetEnabledIDs(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	state := persistedState{Enabled: make(map[string]bool, len(officialCatalog))}
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if isKnownExtension(trimmed) {
			state.Enabled[trimmed] = true
		}
	}
	return s.writeLocked(state)
}

func (s *Store) readLocked() (persistedState, error) {
	state := persistedState{Enabled: make(map[string]bool, len(officialCatalog))}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return state, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return state, nil
	}
	var raw persistedState
	if err := json.Unmarshal(data, &raw); err != nil {
		return state, err
	}
	for _, entry := range officialCatalog {
		if raw.Enabled != nil && raw.Enabled[entry.ID] {
			state.Enabled[entry.ID] = true
		}
	}
	return state, nil
}

func (s *Store) writeLocked(state persistedState) error {
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(s.path, 0o600)
}

func buildCatalogList(state persistedState) []domain.ExtensionInfo {
	out := make([]domain.ExtensionInfo, 0, len(officialCatalog))
	for _, entry := range officialCatalog {
		out = append(out, domain.ExtensionInfo{
			ID:          entry.ID,
			Name:        entry.Name,
			Description: entry.Description,
			Enabled:     state.Enabled[entry.ID],
		})
	}
	return out
}

func isKnownExtension(id string) bool {
	for _, entry := range officialCatalog {
		if entry.ID == id {
			return true
		}
	}
	return false
}

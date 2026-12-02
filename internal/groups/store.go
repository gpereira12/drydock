package groups

import (
	"drydock/internal/domain"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Store persists user-defined container groups in a JSON file.
type Store struct {
	mu   sync.RWMutex
	path string
}

// NewStore creates a group store backed by the given file path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// NewDefaultStore creates a group store at ~/.config/drydock/groups.json.
func NewDefaultStore() *Store {
	home, _ := os.UserHomeDir()
	if home == "" {
		return NewStore("groups.json")
	}
	return NewStore(filepath.Join(home, ".config", "drydock", "groups.json"))
}

// List returns all saved custom container groups.
func (s *Store) List() ([]domain.ContainerGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readLocked()
}

// Save creates or updates a custom group and returns the updated list.
func (s *Store) Save(group domain.ContainerGroup) ([]domain.ContainerGroup, error) {
	group.Name = strings.TrimSpace(group.Name)
	if group.Name == "" {
		return nil, errors.New("group name is required")
	}
	if group.ID == "" {
		group.ID = slugify(group.Name)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.readLocked()
	if err != nil {
		return nil, err
	}

	updated := false
	for i := range items {
		if items[i].ID == group.ID {
			items[i] = group
			updated = true
			break
		}
	}
	if !updated {
		items = append(items, group)
	}

	if err := s.writeLocked(items); err != nil {
		return nil, err
	}
	return items, nil
}

// Delete removes a custom group by ID and returns the updated list.
func (s *Store) Delete(id string) ([]domain.ContainerGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.readLocked()
	if err != nil {
		return nil, err
	}

	filtered := make([]domain.ContainerGroup, 0, len(items))
	for _, g := range items {
		if g.ID != id {
			filtered = append(filtered, g)
		}
	}

	if err := s.writeLocked(filtered); err != nil {
		return nil, err
	}
	return filtered, nil
}

// MatchesContainer reports whether a container belongs to the given custom group.
func MatchesContainer(g domain.ContainerGroup, c domain.ContainerSummary) bool {
	cName := strings.ToLower(c.Name)
	cImg := strings.ToLower(c.Image)
	cProj := strings.ToLower(c.ComposeProject)

	for _, name := range g.ContainerNames {
		if strings.EqualFold(strings.TrimSpace(name), c.Name) {
			return true
		}
	}
	for _, pat := range g.MatchPatterns {
		p := strings.ToLower(strings.TrimSpace(pat))
		if p == "" {
			continue
		}
		if strings.Contains(cName, p) || strings.Contains(cImg, p) || strings.Contains(cProj, p) {
			return true
		}
	}
	return false
}

func (s *Store) readLocked() ([]domain.ContainerGroup, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return []domain.ContainerGroup{}, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return []domain.ContainerGroup{}, nil
	}
	var items []domain.ContainerGroup
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) writeLocked(items []domain.ContainerGroup) error {
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}

func slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "group"
	}
	return out
}

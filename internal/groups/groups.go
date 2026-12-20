// Package groups stores named groups of SSH hosts. A group is the unit used by
// the TUI to open several hosts in one tmux session.
package groups

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
)

const groupsFileName = "groups.json"

// Group is a named set of host aliases.
type Group struct {
	Name    string    `json:"name"`
	Hosts   []string  `json:"hosts"`
	Updated time.Time `json:"updated"`
}

// ErrEmptyName is returned when a group name is blank.
var ErrEmptyName = errors.New("group name cannot be empty")

// Store persists named host groups in the SSHm config directory.
type Store struct {
	mu     sync.RWMutex
	path   string
	groups []Group
}

// NewStore opens the group file, treating a missing file as an empty list.
func NewStore() (*Store, error) {
	configDir, err := config.GetSSHMConfigDir()
	if err != nil {
		return nil, err
	}
	return newStore(filepath.Join(configDir, groupsFileName))
}

func newStore(path string) (*Store, error) {
	store := &Store{path: path}
	if err := store.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	store.sort()
	return store, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var groups []Group
	if err := json.Unmarshal(data, &groups); err != nil {
		return err
	}
	s.groups = groups
	return nil
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.groups, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.path, data, 0600)
}

// Path returns the backing groups.json file path.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Reload reloads the groups list from disk.
func (s *Store) Reload() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groups = nil
	if err := s.load(); err != nil && !os.IsNotExist(err) {
		return err
	}
	s.sort()
	return nil
}

func (s *Store) sort() {
	sort.Slice(s.groups, func(i, j int) bool {
		return strings.ToLower(s.groups[i].Name) < strings.ToLower(s.groups[j].Name)
	})
}

// List returns the groups sorted by name.
func (s *Store) List() []Group {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.groups) == 0 {
		return nil
	}
	out := make([]Group, len(s.groups))
	for i, group := range s.groups {
		out[i] = group
		out[i].Hosts = append([]string(nil), group.Hosts...)
	}
	return out
}

// Save creates or updates a group, matching names case-insensitively.
func (s *Store) Save(group Group) error {
	return s.Update("", group)
}

// Update creates or updates a group, removing the previous name when it changed.
// Names are matched case-insensitively.
func (s *Store) Update(previous string, group Group) error {
	name := strings.TrimSpace(group.Name)
	if name == "" {
		return ErrEmptyName
	}
	if s == nil {
		return errors.New("group store is not available")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	group.Name = name
	group.Hosts = cleanHosts(group.Hosts)
	group.Updated = time.Now()

	kept := make([]Group, 0, len(s.groups)+1)
	for _, existing := range s.groups {
		if strings.EqualFold(existing.Name, name) || (previous != "" && strings.EqualFold(existing.Name, previous)) {
			continue
		}
		kept = append(kept, existing)
	}
	s.groups = append(kept, group)
	s.sort()
	return s.save()
}

// Delete removes a group by name, matched case-insensitively.
func (s *Store) Delete(name string) error {
	if s == nil {
		return errors.New("group store is not available")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	kept := make([]Group, 0, len(s.groups))
	for _, existing := range s.groups {
		if !strings.EqualFold(existing.Name, name) {
			kept = append(kept, existing)
		}
	}
	if len(kept) == len(s.groups) {
		return nil
	}
	s.groups = kept
	return s.save()
}

func cleanHosts(hosts []string) []string {
	seen := make(map[string]bool, len(hosts))
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		host = strings.TrimSpace(host)
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		out = append(out, host)
	}
	return out
}

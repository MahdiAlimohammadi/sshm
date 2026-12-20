package tmux

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
)

const recentFileName = "recent_tmux_sessions.json"

// RecentSession is a multi-host tmux session remembered across runs so it can
// be reopened from the TUI.
type RecentSession struct {
	Name    string    `json:"name"`
	Hosts   []string  `json:"hosts"`
	Layout  Layout    `json:"layout"`
	Created time.Time `json:"created"`
}

// RecentStore persists the most recent multi-host tmux sessions, newest first,
// capped at limit entries. A limit of 0 disables storing.
type RecentStore struct {
	mu       sync.RWMutex
	path     string
	limit    int
	sessions []RecentSession
}

// NewRecentStore opens the recent-session list stored in the SSHm config
// directory. A missing file is treated as an empty list.
func NewRecentStore(limit int) (*RecentStore, error) {
	configDir, err := config.GetSSHMConfigDir()
	if err != nil {
		return nil, err
	}
	return newRecentStore(filepath.Join(configDir, recentFileName), limit)
}

func newRecentStore(path string, limit int) (*RecentStore, error) {
	if limit < 0 {
		limit = 0
	}
	store := &RecentStore{path: path, limit: limit}
	if err := store.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	store.trim()
	return store, nil
}

func (s *RecentStore) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var sessions []RecentSession
	if err := json.Unmarshal(data, &sessions); err != nil {
		return err
	}
	s.sessions = sessions
	return nil
}

func (s *RecentStore) trim() {
	if s.limit <= 0 {
		s.sessions = nil
		return
	}
	if len(s.sessions) > s.limit {
		s.sessions = s.sessions[:s.limit]
	}
}

func (s *RecentStore) save() error {
	data, err := json.MarshalIndent(s.sessions, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.path, data, 0600)
}

// Add remembers session as the most recent entry. An identical entry (same
// name, hosts and layout) is replaced instead of duplicated, so reopening a
// remembered session moves it to the top.
func (s *RecentStore) Add(session RecentSession) error {
	if s == nil || s.limit <= 0 {
		return nil
	}
	if len(session.Hosts) == 0 {
		return nil
	}
	if session.Created.IsZero() {
		session.Created = time.Now()
	}
	session.Hosts = append([]string(nil), session.Hosts...)

	s.mu.Lock()
	defer s.mu.Unlock()

	kept := make([]RecentSession, 0, len(s.sessions)+1)
	for _, existing := range s.sessions {
		if sameRecentSession(existing, session) {
			continue
		}
		kept = append(kept, existing)
	}
	s.sessions = append([]RecentSession{session}, kept...)
	s.trim()
	return s.save()
}

func sameRecentSession(a, b RecentSession) bool {
	return a.Name == b.Name && a.Layout == b.Layout && reflect.DeepEqual(a.Hosts, b.Hosts)
}

// List returns the remembered sessions, newest first.
func (s *RecentStore) List() []RecentSession {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.sessions) == 0 {
		return nil
	}
	out := make([]RecentSession, len(s.sessions))
	for i, session := range s.sessions {
		out[i] = session
		out[i].Hosts = append([]string(nil), session.Hosts...)
	}
	return out
}

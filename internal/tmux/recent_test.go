package tmux

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecentStoreKeepsNewestEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), recentFileName)
	store, err := newRecentStore(path, 10)
	if err != nil {
		t.Fatalf("newRecentStore() error = %v", err)
	}
	if got := store.List(); len(got) != 0 {
		t.Fatalf("new store has %d entries, want 0", len(got))
	}

	for i := 0; i < 12; i++ {
		session := RecentSession{
			Name:    fmt.Sprintf("session-%d", i),
			Hosts:   []string{fmt.Sprintf("host-%d", i)},
			Layout:  LayoutTiled,
			Created: time.Unix(int64(i), 0),
		}
		if err := store.Add(session); err != nil {
			t.Fatalf("Add(%q) error = %v", session.Name, err)
		}
	}

	list := store.List()
	if len(list) != 10 {
		t.Fatalf("len(List()) = %d, want 10", len(list))
	}
	if list[0].Name != "session-11" {
		t.Errorf("newest entry = %q, want session-11", list[0].Name)
	}
	if list[len(list)-1].Name != "session-2" {
		t.Errorf("oldest kept entry = %q, want session-2", list[len(list)-1].Name)
	}

	// Reloading the file must keep the same entries and order.
	reloaded, err := newRecentStore(path, 10)
	if err != nil {
		t.Fatalf("reload error = %v", err)
	}
	if got := reloaded.List(); len(got) != len(list) || got[0].Name != list[0].Name {
		t.Errorf("reloaded list = %v, want %v", got, list)
	}
}

func TestRecentStoreReplacesIdenticalEntry(t *testing.T) {
	store, err := newRecentStore(filepath.Join(t.TempDir(), recentFileName), 10)
	if err != nil {
		t.Fatalf("newRecentStore() error = %v", err)
	}

	first := RecentSession{Name: "prod", Hosts: []string{"web-1", "web-2"}, Layout: LayoutTiled}
	if err := store.Add(first); err != nil {
		t.Fatalf("Add(first) error = %v", err)
	}
	second := RecentSession{Name: "other", Hosts: []string{"db-1"}, Layout: LayoutEvenVertical}
	if err := store.Add(second); err != nil {
		t.Fatalf("Add(second) error = %v", err)
	}
	again := RecentSession{Name: "prod", Hosts: []string{"web-1", "web-2"}, Layout: LayoutTiled}
	if err := store.Add(again); err != nil {
		t.Fatalf("Add(again) error = %v", err)
	}

	list := store.List()
	if len(list) != 2 {
		t.Fatalf("len(List()) = %d, want 2", len(list))
	}
	if list[0].Name != "prod" || list[1].Name != "other" {
		t.Errorf("order = %q, %q; want prod, other", list[0].Name, list[1].Name)
	}
}

func TestRecentStoreZeroLimitDisables(t *testing.T) {
	store, err := newRecentStore(filepath.Join(t.TempDir(), recentFileName), 0)
	if err != nil {
		t.Fatalf("newRecentStore() error = %v", err)
	}
	if err := store.Add(RecentSession{Name: "prod", Hosts: []string{"web-1"}, Layout: LayoutTiled}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if got := store.List(); len(got) != 0 {
		t.Errorf("List() = %v, want empty when the limit is 0", got)
	}
}

func TestRecentStoreTrimsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), recentFileName)
	store, err := newRecentStore(path, 10)
	if err != nil {
		t.Fatalf("newRecentStore() error = %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := store.Add(RecentSession{
			Name:   fmt.Sprintf("s-%d", i),
			Hosts:  []string{"host"},
			Layout: LayoutTiled,
		}); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}

	trimmed, err := newRecentStore(path, 2)
	if err != nil {
		t.Fatalf("reload error = %v", err)
	}
	if got := trimmed.List(); len(got) != 2 || got[0].Name != "s-4" || got[1].Name != "s-3" {
		t.Errorf("trimmed list = %v, want [s-4 s-3]", got)
	}
}

func TestRecentStoreListIsACopy(t *testing.T) {
	store, err := newRecentStore(filepath.Join(t.TempDir(), recentFileName), 10)
	if err != nil {
		t.Fatalf("newRecentStore() error = %v", err)
	}
	if err := store.Add(RecentSession{Name: "prod", Hosts: []string{"web-1"}, Layout: LayoutTiled}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	list := store.List()
	list[0].Hosts[0] = "changed"
	if got := store.List()[0].Hosts[0]; got != "web-1" {
		t.Errorf("store hosts mutated through List(): %q", got)
	}
}

func TestRecentStoreInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), recentFileName)
	if err := os.WriteFile(path, []byte("not-json"), 0600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := newRecentStore(path, 10); err == nil {
		t.Error("newRecentStore() with corrupt file returned nil error")
	}
}

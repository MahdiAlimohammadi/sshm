package groups

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveListAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), groupsFileName)
	store, err := newStore(path)
	if err != nil {
		t.Fatalf("newStore() error = %v", err)
	}
	if got := store.List(); len(got) != 0 {
		t.Fatalf("new store has %d groups, want 0", len(got))
	}

	if err := store.Save(Group{Name: "prod", Hosts: []string{"web-1", "web-2"}}); err != nil {
		t.Fatalf("Save(prod) error = %v", err)
	}
	if err := store.Save(Group{Name: "db", Hosts: []string{"db-1", "db-1", " "}}); err != nil {
		t.Fatalf("Save(db) error = %v", err)
	}

	list := store.List()
	if len(list) != 2 || list[0].Name != "db" || list[1].Name != "prod" {
		t.Fatalf("List() = %v, want db then prod", list)
	}
	if len(list[0].Hosts) != 1 || list[0].Hosts[0] != "db-1" {
		t.Errorf("db hosts = %v, want [db-1]", list[0].Hosts)
	}

	reloaded, err := newStore(path)
	if err != nil {
		t.Fatalf("reload error = %v", err)
	}
	if got := reloaded.List(); len(got) != 2 || got[1].Name != "prod" {
		t.Errorf("reloaded groups = %v", got)
	}
}

func TestStoreUpdateRenamesGroup(t *testing.T) {
	store, err := newStore(filepath.Join(t.TempDir(), groupsFileName))
	if err != nil {
		t.Fatalf("newStore() error = %v", err)
	}
	if err := store.Save(Group{Name: "old", Hosts: []string{"a"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := store.Update("old", Group{Name: "new", Hosts: []string{"a", "b"}}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	list := store.List()
	if len(list) != 1 || list[0].Name != "new" {
		t.Fatalf("List() = %v, want one group named new", list)
	}
	if len(list[0].Hosts) != 2 {
		t.Errorf("hosts = %v, want 2", list[0].Hosts)
	}
}

func TestStoreSaveReplacesCaseInsensitiveName(t *testing.T) {
	store, err := newStore(filepath.Join(t.TempDir(), groupsFileName))
	if err != nil {
		t.Fatalf("newStore() error = %v", err)
	}
	if err := store.Save(Group{Name: "Prod", Hosts: []string{"a"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := store.Save(Group{Name: "prod", Hosts: []string{"b"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	list := store.List()
	if len(list) != 1 || list[0].Name != "prod" || list[0].Hosts[0] != "b" {
		t.Errorf("List() = %v, want one updated prod group", list)
	}
}

func TestStoreDelete(t *testing.T) {
	store, err := newStore(filepath.Join(t.TempDir(), groupsFileName))
	if err != nil {
		t.Fatalf("newStore() error = %v", err)
	}
	if err := store.Save(Group{Name: "prod", Hosts: []string{"a"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := store.Delete("PROD"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if got := store.List(); len(got) != 0 {
		t.Errorf("List() = %v, want empty", got)
	}
}

func TestStoreRejectsEmptyName(t *testing.T) {
	store, err := newStore(filepath.Join(t.TempDir(), groupsFileName))
	if err != nil {
		t.Fatalf("newStore() error = %v", err)
	}
	if err := store.Save(Group{Name: "  ", Hosts: []string{"a"}}); err == nil {
		t.Error("Save() with blank name returned nil error")
	}
}

func TestStoreListIsACopy(t *testing.T) {
	store, err := newStore(filepath.Join(t.TempDir(), groupsFileName))
	if err != nil {
		t.Fatalf("newStore() error = %v", err)
	}
	if err := store.Save(Group{Name: "prod", Hosts: []string{"a"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	list := store.List()
	list[0].Hosts[0] = "changed"
	if got := store.List()[0].Hosts[0]; got != "a" {
		t.Errorf("store hosts mutated through List(): %q", got)
	}
}

func TestStoreInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), groupsFileName)
	if err := os.WriteFile(path, []byte("not-json"), 0600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := newStore(path); err == nil {
		t.Error("newStore() with corrupt file returned nil error")
	}
}

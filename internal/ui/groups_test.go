package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/tmux"

	tea "github.com/charmbracelet/bubbletea"
)

func withGroupStore(t *testing.T, m Model) Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	store, err := groups.NewStore()
	if err != nil {
		t.Fatalf("groups.NewStore() error = %v", err)
	}
	m.groupStore = store
	return m
}

func TestGroupFormSavesTypedNameAndSelectedHosts(t *testing.T) {
	hosts := []config.SSHHost{
		{Name: "web-1", Hostname: "10.0.0.1"},
		{Name: "web-2", Hostname: "10.0.0.2"},
		{Name: "db-1", Hostname: "10.0.0.3"},
	}
	form := NewGroupForm("", hosts, []string{"web-2"}, "", NewStyles(80), 80, 24)
	for _, key := range typed("prod") {
		form, _ = form.Update(key)
	}
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyTab})
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyDown})
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyDown})
	form, _ = form.Update(spaceKey)
	_, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter returned no command")
	}
	msg, ok := cmd().(groupSaveMsg)
	if !ok {
		t.Fatalf("command returned %T, want groupSaveMsg", cmd())
	}
	if msg.group.Name != "prod" {
		t.Errorf("group name = %q, want prod", msg.group.Name)
	}
	if strings.Join(msg.group.Hosts, ",") != "web-2,db-1" {
		t.Errorf("group hosts = %v, want [web-2 db-1]", msg.group.Hosts)
	}
}

func TestGroupFormRequiresNameAndHost(t *testing.T) {
	hosts := []config.SSHHost{{Name: "web-1"}}
	form := NewGroupForm("", hosts, nil, "", NewStyles(80), 80, 24)
	form, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("Enter without a name should not submit")
	}
	if form.invalid == "" {
		t.Error("expected an inline name error")
	}

	form.nameInput.SetValue("prod")
	form, cmd = form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("Enter without hosts should not submit")
	}
	if form.invalid == "" {
		t.Error("expected an inline host error")
	}
}

func TestGKeyOpensGroupsView(t *testing.T) {
	m := withGroupStore(t, createTestModel())
	if err := m.groupStore.Save(groups.Group{Name: "prod", Hosts: []string{"server1", "server2"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if m.viewMode != ViewGroups {
		t.Fatalf("viewMode = %v, want ViewGroups", m.viewMode)
	}
	if m.groupsForm == nil || len(m.groupsForm.groups) != 1 {
		t.Fatalf("groupsForm = %#v, want one group", m.groupsForm)
	}
	if got := m.View(); !strings.Contains(got, "Groups") {
		t.Errorf("groups view does not contain its title")
	}
}

func TestShiftGCreatesGroupFromMarks(t *testing.T) {
	m := withGroupStore(t, createTestModel())
	m.table.Focus()
	m, _ = press(t, m, spaceKey, tea.KeyMsg{Type: tea.KeyDown}, spaceKey)
	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if m.viewMode != ViewGroupForm {
		t.Fatalf("viewMode = %v, want ViewGroupForm", m.viewMode)
	}
	if m.groupForm == nil || len(m.groupForm.selectedHosts()) != 2 {
		t.Fatalf("group form selected = %v, want 2 hosts", m.groupForm)
	}

	for _, key := range typed("prod") {
		m, cmd = press(t, m, key)
	}
	m, cmd = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter returned no command")
	}
	updated, _ := m.Update(cmd())
	m = updated.(Model)
	if m.viewMode != ViewGroups {
		t.Fatalf("viewMode after save = %v, want ViewGroups", m.viewMode)
	}
	list := m.groupStore.List()
	if len(list) != 1 || list[0].Name != "prod" {
		t.Fatalf("saved groups = %v, want prod", list)
	}
}

func TestEditAndDeleteGroup(t *testing.T) {
	m := withGroupStore(t, createTestModel())
	if err := m.groupStore.Save(groups.Group{Name: "prod", Hosts: []string{"server1"}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})

	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Fatal("edit returned no command")
	}
	updated, _ := m.Update(cmd())
	m = updated.(Model)
	if m.viewMode != ViewGroupForm {
		t.Fatalf("edit did not open the form: view=%v", m.viewMode)
	}
	if m.groupForm == nil || m.groupForm.previous != "prod" {
		t.Fatalf("group form = %#v, want previous prod", m.groupForm)
	}
	m, cmd = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("cancel returned no command")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if m.viewMode != ViewGroups {
		t.Fatalf("cancel returned to %v, want ViewGroups", m.viewMode)
	}

	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if m.groupsForm.confirmDelete != "prod" {
		t.Fatalf("confirmDelete = %q, want prod", m.groupsForm.confirmDelete)
	}
	m, cmd = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatal("delete confirmation returned no command")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if got := m.groupStore.List(); len(got) != 0 {
		t.Errorf("groups after delete = %v, want empty", got)
	}
}

func TestGroupOpenUsesGroupNameInTmuxPicker(t *testing.T) {
	form := NewTmuxFormFor([]string{"web-1", "web-2"}, "prod", NewStyles(80), 80, 24)
	if got := form.nameInput.Value(); got != "prod" {
		t.Errorf("prefilled session name = %q, want prod", got)
	}
	if len(form.hosts) != 2 {
		t.Errorf("hosts = %v, want 2", form.hosts)
	}
}

func TestListViewUsesK9sChrome(t *testing.T) {
	m := createTestModel()
	view := m.View()
	for _, want := range []string{"SSHM", "Hosts", "/"} {
		if !strings.Contains(view, want) {
			t.Errorf("list view does not contain %q", want)
		}
	}
}

func TestGroupOpenMessageOpensTmuxForm(t *testing.T) {
	if !tmux.Available() {
		t.Skip("tmux is not installed")
	}
	m := createTestModel()
	updated, _ := m.Update(groupOpenMsg{group: groups.Group{Name: "prod", Hosts: []string{"server1", "server2"}}})
	m = updated.(Model)
	if m.viewMode != ViewTmux {
		t.Fatalf("viewMode = %v, want ViewTmux", m.viewMode)
	}
	if m.tmuxForm == nil || m.tmuxForm.nameInput.Value() != "prod" {
		t.Fatalf("tmux form = %#v, want prefilled prod name", m.tmuxForm)
	}
}

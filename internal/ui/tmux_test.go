package ui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/tmux"
	tea "github.com/charmbracelet/bubbletea"
)

var spaceKey = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}

func TestSpaceMarksAndUnmarksHost(t *testing.T) {
	m, _ := press(t, createTestModel(), spaceKey)
	if got := m.selectedHosts; len(got) != 1 || got[0] != "server1" {
		t.Fatalf("selectedHosts = %v, want [server1]", got)
	}
	if rows := m.table.Rows(); len(rows) == 0 || rows[0][0] != "▸[x]" {
		t.Errorf("first row marker = %q, want ▸[x]", rows[0][0])
	}

	m, _ = press(t, m, spaceKey)
	if len(m.selectedHosts) != 0 {
		t.Errorf("selectedHosts = %v, want empty", m.selectedHosts)
	}
}

func TestSelectionKeepsOrder(t *testing.T) {
	m := createTestModel()
	m.table.Focus()
	m, _ = press(t, m,
		tea.KeyMsg{Type: tea.KeyDown}, spaceKey,
		tea.KeyMsg{Type: tea.KeyDown}, spaceKey,
	)
	want := []string{"server2", "server3"}
	if len(m.selectedHosts) != len(want) {
		t.Fatalf("selectedHosts = %v, want %v", m.selectedHosts, want)
	}
	for i := range want {
		if m.selectedHosts[i] != want[i] {
			t.Errorf("selectedHosts = %v, want %v", m.selectedHosts, want)
		}
	}
}

func TestCtrlASelectsAllListedHosts(t *testing.T) {
	m, _ := press(t, createTestModel(), tea.KeyMsg{Type: tea.KeyCtrlA})
	if len(m.selectedHosts) != len(m.filteredHosts) {
		t.Errorf("selectedHosts = %v, want %d hosts", m.selectedHosts, len(m.filteredHosts))
	}

	// Pressing it again must not add duplicates.
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyCtrlA})
	if len(m.selectedHosts) != len(m.filteredHosts) {
		t.Errorf("duplicate selections after second Ctrl+A: %v", m.selectedHosts)
	}
}

func TestCtrlXClearsMarks(t *testing.T) {
	m, _ := press(t, createTestModel(), tea.KeyMsg{Type: tea.KeyCtrlA}, tea.KeyMsg{Type: tea.KeyCtrlX})
	if len(m.selectedHosts) != 0 {
		t.Errorf("selectedHosts = %v, want empty", m.selectedHosts)
	}
}

func TestTMuxFormSubmitsChosenLayout(t *testing.T) {
	form := NewTmuxForm([]string{"web-1", "web-2"}, NewStyles(80), 80, 24)
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter returned no command")
	}
	msg, ok := cmd().(tmuxSubmitMsg)
	if !ok {
		t.Fatalf("command returned %T, want tmuxSubmitMsg", cmd())
	}
	if msg.layout != tmux.LayoutEvenHorizontal {
		t.Errorf("layout = %q, want %q", msg.layout, tmux.LayoutEvenHorizontal)
	}
	if len(msg.hosts) != 2 || msg.hosts[0] != "web-1" {
		t.Errorf("hosts = %v, want [web-1 web-2]", msg.hosts)
	}
	if msg.sessionName != "" {
		t.Errorf("sessionName = %q, want empty when the name is skipped", msg.sessionName)
	}
}

func TestTMuxFormAcceptsTypedSessionName(t *testing.T) {
	form := NewTmuxForm([]string{"web-1", "web-2"}, NewStyles(80), 80, 24)
	if !form.nameFocused {
		t.Fatal("name input should be focused by default")
	}
	for _, r := range "prod cluster" {
		form, _ = form.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if form.cursor != 0 {
		t.Errorf("typing changed the layout cursor to %d", form.cursor)
	}
	_, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	msg, ok := cmd().(tmuxSubmitMsg)
	if !ok {
		t.Fatalf("command returned %T, want tmuxSubmitMsg", cmd())
	}
	if msg.sessionName != "prod cluster" {
		t.Errorf("sessionName = %q, want %q", msg.sessionName, "prod cluster")
	}
}

func TestTMuxFormTabSwitchesToLayoutKeys(t *testing.T) {
	form := NewTmuxForm([]string{"web-1"}, NewStyles(80), 80, 24)
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyTab})
	if form.nameFocused {
		t.Fatal("Tab should move focus to the layout list")
	}
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if form.cursor != 1 {
		t.Errorf("cursor = %d, want 1 after j in the layout list", form.cursor)
	}
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !form.nameFocused {
		t.Error("Tab should move focus back to the name input")
	}
}

func TestTMuxFormRequiresHosts(t *testing.T) {
	form := NewTmuxForm(nil, NewStyles(80), 80, 24)
	form, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("Enter without hosts should not submit")
	}
	if form.invalid == "" {
		t.Error("expected an inline error message")
	}
}

func TestTmuxViewsRender(t *testing.T) {
	m := createTestModel()
	m.selectedHosts = []string{"server1", "server2"}
	if got := m.View(); got == "" {
		t.Error("list view is empty")
	}

	form := NewTmuxForm(m.selectedHosts, m.styles, 80, 24)
	m.tmuxForm = form
	m.viewMode = ViewTmux
	if got := m.View(); got == "" {
		t.Error("tmux view is empty")
	}
	for _, info := range tmux.Layouts {
		form.cursor = 0
		for i, candidate := range form.layouts {
			if candidate.Layout == info.Layout {
				form.cursor = i
			}
		}
		if got := form.View(); got == "" {
			t.Errorf("view for layout %q is empty", info.Layout)
		}
	}
}

func TestTmuxKeyOpensLayoutPicker(t *testing.T) {
	if !tmux.Available() {
		t.Skip("tmux is not installed")
	}
	m := createTestModel()
	m.table.Focus()
	m, _ = press(t, m,
		spaceKey,
		tea.KeyMsg{Type: tea.KeyDown}, spaceKey, // mark two hosts
	)
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m.viewMode != ViewTmux {
		t.Fatalf("viewMode = %v, want ViewTmux", m.viewMode)
	}
	if m.tmuxForm == nil || len(m.tmuxForm.hosts) != 2 {
		t.Fatalf("tmux form hosts = %v, want 2", m.tmuxForm)
	}
}

func testRecentSessions() []tmux.RecentSession {
	return []tmux.RecentSession{
		{
			Name:    "sshm-web-1",
			Hosts:   []string{"web-1", "web-2"},
			Layout:  tmux.LayoutEvenHorizontal,
			Created: time.Now().Add(-5 * time.Minute),
		},
		{
			Name:    "prod",
			Hosts:   []string{"db-1"},
			Layout:  tmux.LayoutTiled,
			Created: time.Now().Add(-time.Hour),
		},
	}
}

func TestRecentFormSubmitsSelectedSession(t *testing.T) {
	form := NewRecentForm(testRecentSessions(), NewStyles(80), 80, 24)
	_, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter returned no command")
	}
	msg, ok := cmd().(tmuxSubmitMsg)
	if !ok {
		t.Fatalf("command returned %T, want tmuxSubmitMsg", cmd())
	}
	if msg.sessionName != "sshm-web-1" || msg.layout != tmux.LayoutEvenHorizontal {
		t.Errorf("got name=%q layout=%q, want sshm-web-1 / even-horizontal", msg.sessionName, msg.layout)
	}
	if len(msg.hosts) != 2 || msg.hosts[0] != "web-1" || msg.hosts[1] != "web-2" {
		t.Errorf("hosts = %v, want [web-1 web-2]", msg.hosts)
	}
}

func TestRecentFormNavigationAndCancel(t *testing.T) {
	form := NewRecentForm(testRecentSessions(), NewStyles(80), 80, 24)
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyDown})
	if form.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", form.cursor)
	}
	form, _ = form.Update(tea.KeyMsg{Type: tea.KeyDown})
	if form.cursor != 0 {
		t.Fatalf("cursor = %d, want wrap to 0", form.cursor)
	}

	_, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Esc returned no command")
	}
	if _, ok := cmd().(tmuxCancelMsg); !ok {
		t.Fatalf("Esc returned %T, want tmuxCancelMsg", cmd())
	}
}

func TestRecentFormEmptyViewAndEnter(t *testing.T) {
	form := NewRecentForm(nil, NewStyles(80), 80, 24)
	if got := form.View(); got == "" {
		t.Error("empty recent view is blank")
	}
	if _, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Error("Enter with no remembered sessions should not submit")
	}
}

func TestRecentFormViewRendersSessions(t *testing.T) {
	form := NewRecentForm(testRecentSessions(), NewStyles(80), 80, 24)
	if got := form.View(); got == "" {
		t.Error("recent view is empty")
	}
}

func withRecentStore(t *testing.T, m Model, limit int) Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	store, err := tmux.NewRecentStore(limit)
	if err != nil {
		t.Fatalf("NewRecentStore() error = %v", err)
	}
	m.recentStore = store
	return m
}

func TestTmuxSubmitRemembersSession(t *testing.T) {
	m := withRecentStore(t, createTestModel(), 10)
	updated, _ := m.Update(tmuxSubmitMsg{
		hosts:       []string{"server1", "server2"},
		layout:      tmux.LayoutEvenVertical,
		sessionName: "My Cluster",
	})
	m = updated.(Model)

	list := m.recentStore.List()
	if len(list) != 1 {
		t.Fatalf("recent sessions = %v, want 1 entry", list)
	}
	if list[0].Name != "My-Cluster" {
		t.Errorf("remembered name = %q, want My-Cluster", list[0].Name)
	}
	if list[0].Layout != tmux.LayoutEvenVertical {
		t.Errorf("remembered layout = %q, want even-vertical", list[0].Layout)
	}
	if len(list[0].Hosts) != 2 || list[0].Hosts[0] != "server1" {
		t.Errorf("remembered hosts = %v, want [server1 server2]", list[0].Hosts)
	}
}

func TestShiftROpensRecentSessions(t *testing.T) {
	if !tmux.Available() {
		t.Skip("tmux is not installed")
	}
	m := withRecentStore(t, createTestModel(), 10)
	if err := m.recentStore.Add(tmux.RecentSession{
		Name:   "prod",
		Hosts:  []string{"server1", "server2"},
		Layout: tmux.LayoutTiled,
	}); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'R'}})
	if m.viewMode != ViewRecent {
		t.Fatalf("viewMode = %v, want ViewRecent", m.viewMode)
	}
	if m.recentForm == nil || len(m.recentForm.sessions) != 1 {
		t.Fatalf("recentForm = %#v, want 1 session", m.recentForm)
	}

	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter returned no command")
	}
	updated, _ := m.Update(cmd())
	m = updated.(Model)
	if m.viewMode != ViewList {
		t.Errorf("viewMode after Enter = %v, want ViewList", m.viewMode)
	}
	if m.recentForm != nil {
		t.Error("recentForm should be cleared after reopening")
	}
	list := m.recentStore.List()
	if len(list) != 1 || list[0].Name != "prod" {
		t.Errorf("reopened session should be moved to the top without duplicating: %v", list)
	}
}

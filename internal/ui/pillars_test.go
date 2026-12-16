package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/tmux"

	tea "github.com/charmbracelet/bubbletea"
)

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

// pillarModel returns a dashboard with one saved group and one remembered
// session so every pillar has something to show.
func pillarModel(t *testing.T) Model {
	t.Helper()
	m := withGroupStore(t, withRecentStore(t, createTestModel(), 10))
	if err := m.groupStore.Save(groups.Group{
		Name:  "prod",
		Hosts: []string{"server1", "server2"},
	}); err != nil {
		t.Fatalf("saving group: %v", err)
	}
	if err := m.recentStore.Add(tmux.RecentSession{
		Name:   "prod",
		Hosts:  []string{"server1", "server2"},
		Layout: tmux.LayoutEvenVertical,
	}); err != nil {
		t.Fatalf("saving recent session: %v", err)
	}
	return m
}

func TestPillarKeysSwitchSections(t *testing.T) {
	m := pillarModel(t)

	m, _ = press(t, m, runeKey('2'))
	if m.viewMode != ViewGroups {
		t.Fatalf("after 2: viewMode = %v, want ViewGroups", m.viewMode)
	}
	if m.groupsForm == nil || len(m.groupsForm.groups) != 1 {
		t.Fatalf("groups pillar = %#v, want one group", m.groupsForm)
	}

	m, _ = press(t, m, runeKey('3'))
	if m.viewMode != ViewRecent {
		t.Fatalf("after 3: viewMode = %v, want ViewRecent", m.viewMode)
	}
	if m.recentForm == nil || len(m.recentForm.sessions) != 1 {
		t.Fatalf("recent pillar = %#v, want one session", m.recentForm)
	}

	m, _ = press(t, m, runeKey('1'))
	if m.viewMode != ViewList {
		t.Fatalf("after 1: viewMode = %v, want ViewList", m.viewMode)
	}
}

func TestArrowKeysCycleSections(t *testing.T) {
	m := pillarModel(t)
	steps := []struct {
		key  tea.KeyMsg
		want ViewMode
	}{
		{tea.KeyMsg{Type: tea.KeyRight}, ViewGroups},
		{tea.KeyMsg{Type: tea.KeyRight}, ViewRecent},
		{tea.KeyMsg{Type: tea.KeyRight}, ViewList},
		{tea.KeyMsg{Type: tea.KeyLeft}, ViewRecent},
		{tea.KeyMsg{Type: tea.KeyLeft}, ViewGroups},
		{tea.KeyMsg{Type: tea.KeyLeft}, ViewList},
	}
	for _, step := range steps {
		m, _ = press(t, m, step.key)
		if m.viewMode != step.want {
			t.Fatalf("after %s: viewMode = %v, want %v", step.key, m.viewMode, step.want)
		}
	}
}

func TestSectionKeysDoNotHijackSearch(t *testing.T) {
	m := pillarModel(t)
	m, _ = press(t, m, slash, runeKey('1'))
	if m.viewMode != ViewList {
		t.Fatalf("typing 1 in the filter switched to %v", m.viewMode)
	}
	if got := m.searchInput.Value(); got != "1" {
		t.Errorf("search value = %q, want %q", got, "1")
	}
}

func TestPillarsShareTheDashboardShell(t *testing.T) {
	m := pillarModel(t)
	m.width, m.height = 100, 24
	m.styles = NewStyles(m.width)

	for _, mode := range []ViewMode{ViewList, ViewGroups, ViewRecent} {
		m.viewMode = mode
		switch mode {
		case ViewGroups:
			m.refreshGroups("")
		case ViewRecent:
			m.refreshRecent()
		}
		view := m.View()
		for _, label := range []string{"VIEWS", "HOSTS", "GROUPS", "RECENT"} {
			if !strings.Contains(view, label) {
				t.Errorf("view %v missing sidebar label %q", mode, label)
			}
		}
		assertViewFits(t, fmt.Sprintf("pillar-%v", mode), view, m.width, m.height)
	}
}

func TestNarrowPillarsUseSectionTabs(t *testing.T) {
	m := pillarModel(t)
	m.width, m.height = 60, 20
	m.styles = NewStyles(m.width)
	m.viewMode = ViewGroups
	m.refreshGroups("")

	view := m.View()
	if strings.Contains(view, "VIEWS") {
		t.Error("narrow dashboard should not render the sidebar")
	}
	for _, label := range []string{"1 HOSTS", "2 GROUPS", "3 RECENT"} {
		if !strings.Contains(view, label) {
			t.Errorf("narrow dashboard missing tab %q", label)
		}
	}
	assertViewFits(t, "narrow-pillars", view, m.width, m.height)
}

func TestPillarViewsFitResponsiveSizes(t *testing.T) {
	sizes := []struct{ width, height int }{
		{100, 24},
		{60, 20},
		{36, 12},
	}
	for _, size := range sizes {
		w, h := size.width, size.height
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			m := pillarModel(t)
			m.width, m.height = w, h
			m.styles = NewStyles(w)
			m.updateTableColumns()
			m.updateTableRows()

			for _, mode := range []ViewMode{ViewList, ViewGroups, ViewRecent} {
				m.viewMode = mode
				switch mode {
				case ViewGroups:
					m.refreshGroups("")
				case ViewRecent:
					m.refreshRecent()
				}
				assertViewFits(t, fmt.Sprintf("pillar-%v", mode), m.View(), w, h)
			}
		})
	}
}

func TestHostsPillarShowsEveryHost(t *testing.T) {
	m := createTestModel()
	m.width, m.height = 100, 24
	m.styles = NewStyles(m.width)
	m.updateTableColumns()
	m.updateTableRows()

	view := m.View()
	for _, host := range []string{"server1", "server2", "server3", "web-server", "db-server"} {
		if !strings.Contains(view, host) {
			t.Errorf("hosts pillar does not show %q", host)
		}
	}
	if !strings.Contains(view, "▸1  HOSTS") {
		t.Error("active pillar should have the ▸ cursor marker")
	}
}

func TestGroupsPillarFiltering(t *testing.T) {
	m := pillarModel(t)
	if err := m.groupStore.Save(groups.Group{
		Name:  "staging",
		Hosts: []string{"server3"},
	}); err != nil {
		t.Fatalf("saving group: %v", err)
	}
	m, _ = press(t, m, runeKey('2'))
	if len(m.groupsForm.groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(m.groupsForm.groups))
	}

	// "/" focuses the pane filter; digits while filtering stay in the filter.
	m, _ = press(t, m, runeKey('/'), runeKey('p'), runeKey('r'), runeKey('o'))
	if !m.groupsForm.filtering {
		t.Fatal("groups filter should be focused")
	}
	if got := m.groupsForm.filterInput.Value(); got != "pro" {
		t.Errorf("filter = %q, want pro", got)
	}
	if len(m.groupsForm.groups) != 1 || m.groupsForm.groups[0].Name != "prod" {
		t.Errorf("filtered groups = %v, want [prod]", m.groupsForm.groups)
	}

	// A digit must not switch pillars while filtering.
	m, _ = press(t, m, runeKey('3'))
	if m.viewMode != ViewGroups {
		t.Fatalf("digit switched pillars while filtering: %v", m.viewMode)
	}
	if got := m.groupsForm.filterInput.Value(); got != "pro3" {
		t.Errorf("filter after digit = %q, want pro3", got)
	}
	if len(m.groupsForm.groups) != 0 {
		t.Errorf("groups for %q = %d, want 0", "pro3", len(m.groupsForm.groups))
	}
	if view := m.View(); !strings.Contains(view, "No groups match the filter.") {
		t.Errorf("empty filter view missing explanation: %q", view)
	}

	// Esc clears the text while keeping the filter open.
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.groupsForm.filterInput.Value() != "" || !m.groupsForm.filtering {
		t.Errorf("first Esc: filter=%q filtering=%v, want empty and still filtering",
			m.groupsForm.filterInput.Value(), m.groupsForm.filtering)
	}
	if len(m.groupsForm.groups) != 2 {
		t.Errorf("groups after clear = %d, want 2", len(m.groupsForm.groups))
	}

	// Second Esc leaves the filter.
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.groupsForm.filtering {
		t.Error("second Esc should leave the filter")
	}
}

func TestRecentPillarFiltering(t *testing.T) {
	m := pillarModel(t)
	if err := m.recentStore.Add(tmux.RecentSession{
		Name:   "staging-db",
		Hosts:  []string{"server3"},
		Layout: tmux.LayoutTiled,
	}); err != nil {
		t.Fatalf("saving recent session: %v", err)
	}
	m, _ = press(t, m, runeKey('3'))
	if len(m.recentForm.sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(m.recentForm.sessions))
	}

	m, _ = press(t, m, runeKey('/'), runeKey('t'), runeKey('i'), runeKey('l'), runeKey('e'), runeKey('d'))
	if !m.recentForm.filtering {
		t.Fatal("recent filter should be focused")
	}
	if len(m.recentForm.sessions) != 1 || m.recentForm.sessions[0].Name != "staging-db" {
		t.Errorf("filtered sessions = %v, want [staging-db]", m.recentForm.sessions)
	}

	// Tab keeps the filter applied but returns keyboard focus to the list.
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.recentForm.filtering {
		t.Error("Tab should leave the filter")
	}
	if got := m.recentForm.filterInput.Value(); got != "tiled" {
		t.Errorf("filter after Tab = %q, want tiled", got)
	}
	if len(m.recentForm.sessions) != 1 {
		t.Errorf("sessions after Tab = %d, want 1", len(m.recentForm.sessions))
	}
	if view := m.View(); !strings.Contains(view, "1/2 sessions") {
		t.Errorf("breadcrumb should show filtered count, got %q", view)
	}
}

func TestActiveFilterFitsResponsiveSizes(t *testing.T) {
	for _, size := range []struct{ width, height int }{{36, 12}, {60, 20}} {
		w, h := size.width, size.height
		m := pillarModel(t)
		m.width, m.height = w, h
		m.styles = NewStyles(w)
		m.updateTableColumns()
		m.updateTableRows()
		m.viewMode = ViewGroups
		m.refreshGroups("")
		m.groupsForm.filtering = true
		m.groupsForm.filterInput.Focus()
		m.groupsForm.filterInput.SetValue("prod")
		m.groupsForm.applyFilter()
		assertViewFits(t, fmt.Sprintf("groups-filtered-%dx%d", w, h), m.View(), w, h)

		m.viewMode = ViewRecent
		m.refreshRecent()
		m.recentForm.filtering = true
		m.recentForm.filterInput.Focus()
		m.recentForm.filterInput.SetValue("prod")
		m.recentForm.applyFilter()
		assertViewFits(t, fmt.Sprintf("recent-filtered-%dx%d", w, h), m.View(), w, h)
	}
}

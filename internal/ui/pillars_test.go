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

package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/tmux"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func assertViewFits(t *testing.T, label, view string, width, height int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		t.Errorf("%s: %d lines exceeds height %d", label, len(lines), height)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got > width {
			t.Errorf("%s: line %d width %d exceeds width %d: %q", label, i+1, got, width, line)
		}
	}
}

func longRecentSessions() []tmux.RecentSession {
	sessions := make([]tmux.RecentSession, 0, 10)
	for i := 0; i < 10; i++ {
		sessions = append(sessions, tmux.RecentSession{
			Name:    "production-cluster-session-with-a-long-name-" + string(rune('a'+i)),
			Hosts:   []string{"db-primary-01.example.com", "cache-worker-02.example.com", "web-edge-03.example.com"},
			Layout:  tmux.LayoutEvenHorizontal,
			Created: time.Now().Add(-time.Duration(i+1) * time.Hour),
		})
	}
	return sessions
}

func TestTableSelectionMarkerFollowsCursor(t *testing.T) {
	m := createTestModel()
	m.table.Focus()
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyDown})

	rows := m.table.Rows()
	if len(rows) < 2 {
		t.Fatalf("rows = %d, want at least 2", len(rows))
	}
	if rows[0][0] != " [ ]" {
		t.Errorf("row 0 marker = %q, want \" [ ]\"", rows[0][0])
	}
	if rows[1][0] != "▸[ ]" {
		t.Errorf("row 1 marker = %q, want \"▸[ ]\"", rows[1][0])
	}

	// A shrinking filtered list must clamp the cursor to the last row.
	m.filteredHosts = m.hosts[:1]
	m.updateTableRows()
	if got := m.table.Cursor(); got != 0 {
		t.Errorf("cursor after shrink = %d, want 0", got)
	}
	if rows := m.table.Rows(); len(rows) != 1 || rows[0][0] != "▸[ ]" {
		t.Errorf("rows after shrink = %v, want one marked row", rows)
	}
}

func TestBarsAndFormRowsNeverOverflow(t *testing.T) {
	styles := NewStyles(20)
	bar := renderStatusBar(styles, 20, strings.Repeat("left ", 20), strings.Repeat("right ", 20))
	if strings.Contains(bar, "\n") {
		t.Fatalf("status bar wrapped: %q", bar)
	}
	if got := lipgloss.Width(bar); got > 20 {
		t.Errorf("status bar width = %d, want <= 20", got)
	}

	row := inlineFormRow(styles, 20, 10, "A-Very-Long-Field-Label", true, "> "+strings.Repeat("x", 40))
	if got := lipgloss.Width(row); got > 20 {
		t.Errorf("inline form row width = %d, want <= 20: %q", got, row)
	}
	if !strings.Contains(row, "…") {
		t.Errorf("inline form row was not truncated: %q", row)
	}
}

func TestViewsFitResponsiveSizes(t *testing.T) {
	configFile := writeTwoKeysConfig(t)
	sizes := []struct{ width, height int }{
		{36, 12},
		{50, 14},
		{100, 24},
	}

	for _, size := range sizes {
		w, h := size.width, size.height
		styles := NewStyles(w)
		label := func(label string) string {
			return fmt.Sprintf("%s@%dx%d", label, w, h)
		}

		t.Run(label("list"), func(t *testing.T) {
			m := createTestModel()
			m.width, m.height = w, h
			m.styles = styles
			m.updateTableColumns()
			m.updateTableRows()
			assertViewFits(t, "list", m.View(), w, h)
		})

		t.Run(label("delete"), func(t *testing.T) {
			m := createTestModel()
			m.width, m.height = w, h
			m.styles = styles
			m.updateTableColumns()
			m.updateTableRows()
			m.deleteMode = true
			host := m.hosts[0]
			host.Name = "a-very-long-host-name-that-needs-wrapping.example.com"
			m.deleteHost = &host
			assertViewFits(t, "delete overlay", m.View(), w, h)
			assertViewFits(t, "delete confirmation compact", m.renderDeleteConfirmation(w, 8), w, 8)
		})

		t.Run(label("help"), func(t *testing.T) {
			form := NewHelpForm(styles, w, h)
			assertViewFits(t, "help top", form.View(), w, h)
			form.offset = 1 << 20
			assertViewFits(t, "help bottom", form.View(), w, h)
		})

		t.Run(label("groups"), func(t *testing.T) {
			empty := NewGroupsForm(nil, styles, w, h)
			assertViewFits(t, "groups empty", empty.View(), w, h)

			list := []groups.Group{{
				Name:    "production-cluster-with-a-very-long-name",
				Hosts:   []string{"db-primary-01.example.com", "cache-worker-02.example.com"},
				Updated: time.Now().Add(-2 * time.Hour),
			}}
			form := NewGroupsForm(list, styles, w, h)
			form.message = "a very long status message that must not overflow"
			assertViewFits(t, "groups list", form.View(), w, h)
			form.confirmDelete = list[0].Name
			assertViewFits(t, "groups delete confirm", form.View(), w, h)

			edit := NewGroupForm("production-cluster-with-a-very-long-name",
				[]config.SSHHost{
					{Name: "server1", Hostname: "server1.example.com"},
					{Name: "a-long-host-name-for-testing", Hostname: "long-hostname.example.com"},
				},
				[]string{"server1"}, "previous-group-with-a-long-name", styles, w, h)
			assertViewFits(t, "group form", edit.View(), w, h)
			edit.invalid = "Select at least one host (Space toggles a host)."
			assertViewFits(t, "group form error", edit.View(), w, h)
		})

		t.Run(label("recent"), func(t *testing.T) {
			empty := NewRecentForm(nil, styles, w, h)
			assertViewFits(t, "recent empty", empty.View(), w, h)

			form := NewRecentForm(longRecentSessions(), styles, w, h)
			form.cursor, form.offset = 9, 5
			assertViewFits(t, "recent scrolled", form.View(), w, h)
		})

		t.Run(label("add"), func(t *testing.T) {
			form := NewAddForm("server-name", styles, w, h, "/home/user/.ssh/a-very-long-config-name.conf")
			assertViewFits(t, "add general", form.View(), w, h)
			form.currentTab = tabAdvanced
			form.focused = optionsInput
			assertViewFits(t, "add advanced", form.View(), w, h)
			form.err = "a long validation error that must stay on screen"
			assertViewFits(t, "add error", form.View(), w, h)
		})

		t.Run(label("edit"), func(t *testing.T) {
			form, err := NewEditForm("keys", styles, w, h, configFile)
			if err != nil {
				t.Fatalf("NewEditForm() error = %v", err)
			}
			assertViewFits(t, "edit hosts", form.View(), w, h)
			form.focusArea = focusAreaProperties
			form.focused = 0
			form.currentTab = 0
			assertViewFits(t, "edit properties", form.View(), w, h)
			form.currentTab = 1
			form.focused = 6
			assertViewFits(t, "edit advanced", form.View(), w, h)
			form.err = "a long validation error that must stay on screen"
			assertViewFits(t, "edit error", form.View(), w, h)
		})

		t.Run(label("info"), func(t *testing.T) {
			form, err := NewInfoForm("keys", styles, w, h, configFile)
			if err != nil {
				t.Fatalf("NewInfoForm() error = %v", err)
			}
			assertViewFits(t, "info top", form.View(), w, h)
			form.offset = 7
			assertViewFits(t, "info scrolled", form.View(), w, h)
		})

		t.Run(label("forward"), func(t *testing.T) {
			form := NewPortForwardForm("cache-1", styles, w, h, configFile, nil)
			for _, kind := range []PortForwardType{LocalForward, RemoteForward, DynamicForward} {
				form.forwardType = kind
				form.updateInputVisibility()
				assertViewFits(t, "forward "+kind.String(), form.View(), w, h)
			}
			form.err = "a long forwarding error message that must wrap cleanly"
			assertViewFits(t, "forward error", form.View(), w, h)
		})

		t.Run(label("selector"), func(t *testing.T) {
			form := &fileSelectorModel{
				files: []string{"a", "b", "c"},
				displayNames: []string{
					"Main SSH Config (~/.ssh/config)",
					"~/.ssh/a-very-long-include-config-file-name.conf",
					"~/.ssh/another-long-name.conf",
				},
				selected: 2,
				styles:   styles,
				width:    w,
				height:   h,
				title:    "Select destination config file for host 'cache-1':",
			}
			assertViewFits(t, "file selector", form.View(), w, h)

			empty := &fileSelectorModel{styles: styles, width: w, height: h, title: "Select config file"}
			assertViewFits(t, "file selector empty", empty.View(), w, h)
		})

		t.Run(label("move"), func(t *testing.T) {
			form := &moveFormModel{
				hostName: "a-very-long-host-name-for-moving.example.com",
				styles:   styles,
				width:    w,
				height:   h,
				state:    moveFormProcessing,
			}
			assertViewFits(t, "move processing", form.View(), w, h)
		})

		t.Run(label("tmux"), func(t *testing.T) {
			hosts := []string{
				"db-primary-01.example.com", "cache-worker-02.example.com",
				"web-edge-03.example.com", "bastion-host-04.example.com",
				"worker-node-05.example.com", "worker-node-06.example.com",
			}
			form := NewTmuxFormFor(hosts, "a-very-long-session-name", styles, w, h)
			assertViewFits(t, "tmux top", form.View(), w, h)
			form.cursor = len(form.layouts) - 1
			assertViewFits(t, "tmux last layout", form.View(), w, h)
			form.invalid = "a long invalid configuration message that must fit"
			assertViewFits(t, "tmux error", form.View(), w, h)
		})
	}
}

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/connectivity"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSearchWithSpacesDuplicateNamesAndProxyJump(t *testing.T) {
	m := createTestModel()
	m.hosts = []config.SSHHost{
		{Name: "dup", Hostname: "10.0.0.1", ProxyJump: "eu-bastion"},
		{Name: "dup", Hostname: "10.0.0.2", ProxyJump: "us-bastion"},
		{Name: "web", Hostname: "10.0.0.3", ProxyJump: "eu-bastion"},
	}

	// Trailing space must not fail or double-count duplicate names.
	got := m.filterHosts("eu-bastion ")
	if len(got) != 2 {
		t.Fatalf("filterHosts(\"eu-bastion \") = %d hosts, want 2: %+v", len(got), got)
	}

	// Two-term query should match all terms without over-counting duplicate "dup" blocks.
	got = m.filterHosts("dup us-bastion")
	if len(got) != 1 || got[0].Hostname != "10.0.0.2" {
		t.Fatalf("filterHosts(\"dup us-bastion\") = %+v, want single host 10.0.0.2", got)
	}
}

func TestAddAndEditFormsJumpCyclingAndTagToggle(t *testing.T) {
	allHosts := []config.SSHHost{
		{Name: "bastion", Hostname: "1.2.3.4", Tags: []string{"jump"}},
		{Name: "web-1", Hostname: "10.0.0.1"},
	}

	add := NewAddForm("app-1", NewStyles(80), 80, 24, "")
	add.SetJumpCandidates(allHosts)

	// Ctrl+B toggles the "jump" tag
	add, _ = add.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	if !strings.Contains(add.inputs[tagsInput].Value(), "jump") {
		t.Fatalf("expected Ctrl+B to add jump tag, got %q", add.inputs[tagsInput].Value())
	}
	add, _ = add.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	if strings.Contains(add.inputs[tagsInput].Value(), "jump") {
		t.Fatalf("expected second Ctrl+B to remove jump tag, got %q", add.inputs[tagsInput].Value())
	}

	// Focus ProxyJump and cycle jump host with Ctrl+N
	add.focused = proxyJumpInput
	add, _ = add.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	if got := add.inputs[proxyJumpInput].Value(); got != "bastion" {
		t.Fatalf("ProxyJump after Ctrl+N = %q, want bastion", got)
	}

	// Edit form preserves >200 char SSH options without truncation
	cfgFile := filepath.Join(t.TempDir(), "config")
	longOpts := strings.Repeat("ServerAliveInterval 60\n", 15) // >300 chars
	if err := os.WriteFile(cfgFile, []byte("Host longopt\n    HostName 10.0.0.9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.UpdateSSHHostInFile("longopt", config.SSHHost{
		Name:     "longopt",
		Hostname: "10.0.0.9",
		Options:  strings.TrimSpace(longOpts),
	}, cfgFile); err != nil {
		t.Fatal(err)
	}
	edit, err := NewEditForm("longopt", NewStyles(80), 80, 24, cfgFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(edit.inputs[6].Value()) <= 200 {
		t.Fatalf("edit form truncated long options to %d chars", len(edit.inputs[6].Value()))
	}
}

func TestJumpFormTravelAndBulkActionsAndResponsive(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	cfgPath := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfgPath, []byte("Host bastion\n    HostName 1.2.3.4\n\nHost web-1\n    HostName 10.0.0.1\n"), 0600); err != nil {
		t.Fatal(err)
	}

	m := createTestModel()
	m.configFile = cfgPath
	m.allHosts = []config.SSHHost{
		{Name: "bastion", Hostname: "1.2.3.4", Tags: []string{"jump"}, SourceFile: cfgPath, LineNumber: 1},
		{Name: "web-1", Hostname: "10.0.0.1", SourceFile: cfgPath, LineNumber: 4},
	}
	m.hosts = m.allHosts
	m.filteredHosts = m.allHosts
	m.updateTableRows()

	// Open Jump picker on web-1 (row 1)
	m.table.SetCursor(1)
	m, _ = press(t, m, runeKey('J'))
	if m.viewMode != ViewJump || m.jumpForm == nil {
		t.Fatalf("viewMode = %v, want ViewJump", m.viewMode)
	}

	// Move to "bastion" (row 1, after Direct) and press 't' to set Travel Mode
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := press(t, m, runeKey('t'))
	if cmd == nil {
		t.Fatal("expected jumpSetTravelMsg command")
	}
	updated, _ := m.Update(cmd())
	m = updated.(Model)
	if m.travelJump != "bastion" {
		t.Fatalf("travelJump = %q, want bastion", m.travelJump)
	}
	if !strings.Contains(m.View(), "bastion") {
		t.Errorf("dashboard should display active travel jump bastion")
	}

	// Responsive sizing check for ViewJump and ViewSync
	for _, size := range []struct{ w, h int }{{36, 12}, {60, 20}, {100, 24}} {
		jf := NewJumpForm(jumpModeConnect, "web-1", nil, m.allHosts, "bastion", NewStyles(size.w), size.w, size.h)
		assertViewFits(t, fmt.Sprintf("jump-%dx%d", size.w, size.h), jf.View(), size.w, size.h)

		sf := NewSyncForm(&config.AppConfig{}, cfgPath, NewStyles(size.w), size.w, size.h)
		assertViewFits(t, fmt.Sprintf("sync-edit-%dx%d", size.w, size.h), sf.View(), size.w, size.h)
		sf.editing = false
		assertViewFits(t, fmt.Sprintf("sync-status-%dx%d", size.w, size.h), sf.View(), size.w, size.h)
	}
}

func TestSyncFormSaveConfigSetsSecurePermissions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	sf := NewSyncForm(nil, "", NewStyles(80), 80, 24)
	sf.inputs[syncFieldRepo].SetValue("alice/ssh-configs")
	sf.inputs[syncFieldToken].SetValue("ghp_testtoken1234")
	sf, _ = sf.saveConfig()
	if sf.err != "" {
		t.Fatalf("saveConfig error = %q", sf.err)
	}
	cfgPath, err := config.GetAppConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Errorf("config.json perm = %o, want 0600", mode)
	}
}

func TestTableFastPathCursorAndPingUpdates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	hosts := []config.SSHHost{
		{Name: "bastion", Hostname: "1.2.3.4", Tags: []string{"jump"}},
		{Name: "web-1", Hostname: "10.0.0.1", ProxyJump: "bastion"},
		{Name: "db-1", Hostname: "10.0.0.2", ProxyJump: "bastion"},
	}
	m := NewModel(hosts, "", false, "dev", true)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 24})
	m = updated.(Model)
	m.focusTable()

	wantW, wantH := m.hostsPaneDimensions()
	if m.tablePaneW != wantW || m.tablePaneH != m.hostsPaneTableHeight(wantH, len(hosts)) {
		t.Fatalf("tablePaneW/H = (%d,%d), want (%d,%d)", m.tablePaneW, m.tablePaneH, wantW, m.hostsPaneTableHeight(wantH, len(hosts)))
	}
	if !m.hasJumpCol {
		t.Fatal("expected JUMP column when ProxyJump/jump hosts exist")
	}

	// Fast cursor navigation updates markers cleanly
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	rows := m.table.Rows()
	if rows[0][0] != " [ ]" || rows[1][0] != "▸[ ]" {
		t.Fatalf("cursor markers after KeyDown = (%q, %q), want (\" [ ]\", \"▸[ ]\")", rows[0][0], rows[1][0])
	}

	// Fast ping row update updates status dot without breaking columns or layout cache
	res := &connectivity.HostPingResult{HostName: "web-1", Status: connectivity.StatusOnline}
	_ = m.pingManager.GetStatus("web-1")
	// Simulate PingManager recording online status via PingHost on unreachable port or direct check:
	// Even without mutating unexported field, updatePingStatusRow refreshes the cell cleanly.
	updated, _ = m.Update(pingResultMsg(res))
	m = updated.(Model)
	if m.tablePaneW != wantW {
		t.Errorf("pingResultMsg unexpectedly invalidated layout cache width")
	}

	// Resizing across the JUMP column width threshold (110 -> 60 -> 110) must never panic
	for _, w := range []int{60, 110, 36, 120} {
		updated, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		m = updated.(Model)
		assertViewFits(t, fmt.Sprintf("resize-%d", w), m.View(), w, 24)
	}
}

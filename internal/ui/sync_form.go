package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/ghsync"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	syncFieldRepo = iota
	syncFieldBranch
	syncFieldPath
	syncFieldTarget
	syncFieldGroups
	syncFieldToken
)

type (
	syncCloseMsg  struct{}
	syncStatusMsg struct {
		status *ghsync.SyncStatus
		err    error
	}
	syncActionDoneMsg struct {
		result *ghsync.SyncResult
		appCfg *config.AppConfig
		err    error
	}
)

type syncFormModel struct {
	appConfig   *config.AppConfig
	configFile  string
	status      *ghsync.SyncStatus
	editing     bool
	inputs      []textinput.Model
	focused     int
	localTarget string // "include" or "main"
	syncGroups  bool
	busy        bool
	busyLabel   string
	message     string
	err         string
	styles      Styles
	width       int
	height      int
}

// NewSyncForm builds the GitHub SSH config sync screen.
func NewSyncForm(appCfg *config.AppConfig, configFile string, styles Styles, width, height int) *syncFormModel {
	if appCfg == nil {
		def := config.GetDefaultAppConfig()
		appCfg = &def
	}
	syncCfg := appCfg.GitHubSync

	inputs := make([]textinput.Model, 6)
	inputs[syncFieldRepo] = textinput.New()
	inputs[syncFieldRepo].Placeholder = "owner/ssh-configs"
	inputs[syncFieldRepo].CharLimit = 200
	inputs[syncFieldRepo].Focus()

	inputs[syncFieldBranch] = textinput.New()
	inputs[syncFieldBranch].Placeholder = "main"
	inputs[syncFieldBranch].CharLimit = 100

	inputs[syncFieldPath] = textinput.New()
	inputs[syncFieldPath].Placeholder = "ssh/config"
	inputs[syncFieldPath].CharLimit = 300

	inputs[syncFieldTarget] = textinput.New()
	inputs[syncFieldTarget].Placeholder = "←/→ toggle: include or main"
	inputs[syncFieldTarget].CharLimit = 20

	inputs[syncFieldGroups] = textinput.New()
	inputs[syncFieldGroups].Placeholder = "←/→ toggle: yes or no"
	inputs[syncFieldGroups].CharLimit = 10

	inputs[syncFieldToken] = textinput.New()
	inputs[syncFieldToken].Placeholder = "ghp_... (optional if SSHM_GITHUB_TOKEN set)"
	inputs[syncFieldToken].EchoMode = textinput.EchoPassword
	inputs[syncFieldToken].EchoCharacter = '•'
	inputs[syncFieldToken].CharLimit = 300

	localTarget := "include"
	syncGroups := true
	if syncCfg != nil {
		inputs[syncFieldRepo].SetValue(syncCfg.Repo)
		inputs[syncFieldBranch].SetValue(syncCfg.Branch)
		inputs[syncFieldPath].SetValue(syncCfg.Path)
		localTarget = syncCfg.EffectiveLocalTarget()
		syncGroups = syncCfg.SyncGroups
		if syncCfg.Token != "" {
			inputs[syncFieldToken].Placeholder = "saved in config.json (leave blank to keep)"
		}
	}
	inputs[syncFieldTarget].SetValue(targetDescription(localTarget))
	inputs[syncFieldGroups].SetValue(yesNo(syncGroups))

	editing := !syncCfg.IsConfigured()
	m := &syncFormModel{
		appConfig:   appCfg,
		configFile:  configFile,
		editing:     editing,
		inputs:      inputs,
		focused:     syncFieldRepo,
		localTarget: localTarget,
		syncGroups:  syncGroups,
		styles:      styles,
		width:       width,
		height:      height,
	}
	return m
}

func targetDescription(target string) string {
	if target == "main" {
		return "main (~/.ssh/config)"
	}
	return "include (~/.ssh/sshm_github.conf)"
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func (m *syncFormModel) Init() tea.Cmd {
	if m.editing {
		return textinput.Blink
	}
	return m.fetchStatusCmd()
}

func (m *syncFormModel) fetchStatusCmd() tea.Cmd {
	m.busy = true
	m.busyLabel = "Checking GitHub..."
	m.err = ""
	cfgCopy := m.cloneAppConfig()
	cfgFile := m.configFile
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client := ghsync.NewClient(cfgFile)
		st, err := client.Status(ctx, cfgCopy)
		return syncStatusMsg{status: st, err: err}
	}
}

func (m *syncFormModel) pullCmd(force bool) tea.Cmd {
	m.busy = true
	if force {
		m.busyLabel = "Force pulling from GitHub..."
	} else {
		m.busyLabel = "Pulling from GitHub..."
	}
	m.err = ""
	m.message = ""
	cfgCopy := m.cloneAppConfig()
	cfgFile := m.configFile
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		client := ghsync.NewClient(cfgFile)
		res, err := client.Pull(ctx, cfgCopy, force)
		return syncActionDoneMsg{result: res, appCfg: cfgCopy, err: err}
	}
}

func (m *syncFormModel) pushCmd(force bool) tea.Cmd {
	m.busy = true
	if force {
		m.busyLabel = "Force pushing to GitHub..."
	} else {
		m.busyLabel = "Pushing to GitHub..."
	}
	m.err = ""
	m.message = ""
	cfgCopy := m.cloneAppConfig()
	cfgFile := m.configFile
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		client := ghsync.NewClient(cfgFile)
		res, err := client.Push(ctx, cfgCopy, "", force)
		return syncActionDoneMsg{result: res, appCfg: cfgCopy, err: err}
	}
}

func (m *syncFormModel) cloneAppConfig() *config.AppConfig {
	if m.appConfig == nil {
		def := config.GetDefaultAppConfig()
		return &def
	}
	cp := *m.appConfig
	if m.appConfig.GitHubSync != nil {
		gs := *m.appConfig.GitHubSync
		cp.GitHubSync = &gs
	}
	return &cp
}

func (m *syncFormModel) Update(msg tea.Msg) (*syncFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil

	case syncStatusMsg:
		m.busy = false
		m.busyLabel = ""
		if msg.err != nil {
			m.err = msg.err.Error()
		} else {
			m.status = msg.status
			m.err = ""
		}
		return m, nil

	case syncActionDoneMsg:
		m.busy = false
		m.busyLabel = ""
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		if msg.appCfg != nil {
			m.appConfig = msg.appCfg
		}
		if msg.result != nil {
			m.message = msg.result.Message
		}
		return m, m.fetchStatusCmd()

	case tea.KeyMsg:
		if m.busy {
			if msg.String() == "esc" || msg.String() == "ctrl+c" {
				return m, func() tea.Msg { return syncCloseMsg{} }
			}
			return m, nil
		}

		if m.editing {
			return m.updateEditing(msg)
		}

		switch msg.String() {
		case "esc", "q", "ctrl+c":
			return m, func() tea.Msg { return syncCloseMsg{} }
		case "c":
			m.editing = true
			m.err = ""
			m.focused = syncFieldRepo
			return m, m.focusEditField()
		case "r":
			return m, m.fetchStatusCmd()
		case "p", "enter":
			return m, m.pullCmd(false)
		case "P":
			return m, m.pullCmd(true)
		case "u":
			return m, m.pushCmd(false)
		case "U":
			return m, m.pushCmd(true)
		}
	}
	return m, nil
}

func (m *syncFormModel) updateEditing(msg tea.KeyMsg) (*syncFormModel, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		if m.appConfig != nil && m.appConfig.GitHubSync.IsConfigured() {
			m.editing = false
			m.err = ""
			return m, nil
		}
		return m, func() tea.Msg { return syncCloseMsg{} }
	case "ctrl+s":
		return m.saveConfig()
	case "tab", "down":
		m.focused = (m.focused + 1) % len(m.inputs)
		return m, m.focusEditField()
	case "shift+tab", "up":
		m.focused = (m.focused - 1 + len(m.inputs)) % len(m.inputs)
		return m, m.focusEditField()
	case "enter":
		if m.focused == len(m.inputs)-1 {
			return m.saveConfig()
		}
		m.focused++
		return m, m.focusEditField()
	case "left", "right", " ":
		if m.focused == syncFieldTarget {
			if m.localTarget == "include" {
				m.localTarget = "main"
			} else {
				m.localTarget = "include"
			}
			m.inputs[syncFieldTarget].SetValue(targetDescription(m.localTarget))
			return m, nil
		}
		if m.focused == syncFieldGroups {
			m.syncGroups = !m.syncGroups
			m.inputs[syncFieldGroups].SetValue(yesNo(m.syncGroups))
			return m, nil
		}
	}

	if m.focused == syncFieldTarget || m.focused == syncFieldGroups {
		return m, nil
	}
	var cmd tea.Cmd
	m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	return m, cmd
}

func (m *syncFormModel) focusEditField() tea.Cmd {
	var cmds []tea.Cmd
	for i := range m.inputs {
		if i == m.focused {
			cmds = append(cmds, m.inputs[i].Focus())
		} else {
			m.inputs[i].Blur()
		}
	}
	return tea.Batch(cmds...)
}

func (m *syncFormModel) saveConfig() (*syncFormModel, tea.Cmd) {
	rawRepo := strings.TrimSpace(m.inputs[syncFieldRepo].Value())
	repo, err := ghsync.NormalizeRepo(rawRepo)
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	branch := strings.TrimSpace(m.inputs[syncFieldBranch].Value())
	if branch == "" {
		branch = "main"
	}
	remotePath := strings.TrimSpace(m.inputs[syncFieldPath].Value())
	if remotePath == "" {
		remotePath = "ssh/config"
	}
	tokenInput := strings.TrimSpace(m.inputs[syncFieldToken].Value())

	cfg := m.cloneAppConfig()
	if cfg.GitHubSync == nil {
		cfg.GitHubSync = &config.GitHubSyncConfig{}
	}
	cfg.GitHubSync.Repo = repo
	cfg.GitHubSync.Branch = branch
	cfg.GitHubSync.Path = remotePath
	cfg.GitHubSync.LocalTarget = m.localTarget
	cfg.GitHubSync.SyncGroups = m.syncGroups
	if tokenInput != "" {
		cfg.GitHubSync.Token = tokenInput
	}

	if err := config.SaveAppConfig(cfg); err != nil {
		m.err = fmt.Sprintf("save config: %v", err)
		return m, nil
	}
	m.appConfig = cfg
	m.editing = false
	m.err = ""
	m.message = "GitHub sync settings saved (0600)"
	m.inputs[syncFieldToken].SetValue("")
	return m, m.fetchStatusCmd()
}

func (m *syncFormModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	top := renderTopBar(m.styles, width, "github sync", "")
	if m.editing {
		return m.renderEditView(top, width, height)
	}
	return m.renderStatusView(top, width, height)
}

func (m *syncFormModel) renderEditView(top string, width, height int) string {
	crumbInfo := "private or public GitHub repo"
	if m.err != "" {
		crumbInfo = "✖ " + m.err
	}
	crumb := renderBreadcrumb(m.styles, width, "GitHub Sync › Setup", crumbInfo)

	labelW := min(16, max(12, width/3))
	inputW := max(8, width-labelW-6)
	for i := range m.inputs {
		m.inputs[i].Width = inputW
	}

	labels := []string{"Repository *", "Branch", "Remote Path", "Local Target", "Sync Groups", "GitHub Token"}
	var lines []string
	if m.err != "" {
		for _, part := range wrapText("✖ "+m.err, max(width-3, 8)) {
			lines = append(lines, m.styles.ErrorText.Render(" "+part))
		}
	}
	for i, label := range labels {
		lines = append(lines, inlineFormRow(m.styles, width, labelW, label, m.focused == i, m.inputs[i].View()))
		if m.focused == i && (i == syncFieldTarget || i == syncFieldGroups) {
			lines = append(lines, m.styles.HelpText.Render("  "+truncateText("use ←/→ or Space to toggle", max(width-3, 8))))
		}
		if m.focused == i && i == syncFieldToken {
			lines = append(lines, m.styles.HelpText.Render("  "+truncateText("saved with 0600 perms, or use SSHM_GITHUB_TOKEN env var", max(width-3, 8))))
		}
	}

	visible := max(height-3, 1)
	if len(lines) > visible {
		lines = lines[:visible]
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB/↑↓", "navigate"),
		keyHint(m.styles, "←/→", "toggle"),
		keyHint(m.styles, "CTRL+S", "save"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft, m.styles.StatusCount.Render(fmt.Sprintf("%d/%d", m.focused+1, len(labels))))

	content := lipgloss.JoinVertical(lipgloss.Left, append([]string{top, crumb}, lines...)...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

func (m *syncFormModel) renderStatusView(top string, width, height int) string {
	crumbInfo := "multi-device config sync"
	if m.busyLabel != "" {
		crumbInfo = m.busyLabel
	} else if m.status != nil {
		crumbInfo = syncStateLabel(m.status.State)
	}
	crumb := renderBreadcrumb(m.styles, width, "GitHub Sync", crumbInfo)

	var lines []string
	if m.err != "" {
		for _, part := range wrapText("✖ "+m.err, max(width-3, 8)) {
			lines = append(lines, m.styles.ErrorText.Render(" "+part))
		}
	}
	if m.message != "" {
		lines = append(lines, m.styles.StatusKey.Render(" "+truncateText("✓ "+m.message, max(width-2, 8))))
	}

	syncCfg := m.appConfig.GitHubSync
	repo, branch, remotePath, localTarget, syncGroups := "—", "main", "ssh/config", "include", false
	tokenDisplay := "not set"
	lastSync := "never"
	if syncCfg != nil {
		repo = syncCfg.Repo
		branch = syncCfg.EffectiveBranch()
		remotePath = syncCfg.EffectivePath()
		localTarget = targetDescription(syncCfg.EffectiveLocalTarget())
		syncGroups = syncCfg.SyncGroups
		tok, src := syncCfg.EffectiveToken()
		if tok != "" {
			if src == "env" {
				tokenDisplay = "env var (SSHM_GITHUB_TOKEN / GITHUB_TOKEN)"
			} else {
				tail := tok
				if len(tail) > 4 {
					tail = tail[len(tail)-4:]
				}
				tokenDisplay = "config.json (••••" + tail + ")"
			}
		}
		if syncCfg.LastSyncedAt != "" {
			if parsed, err := time.Parse(time.RFC3339, syncCfg.LastSyncedAt); err == nil {
				lastSync = formatTimeAgo(parsed)
			} else {
				lastSync = syncCfg.LastSyncedAt
			}
		}
	}

	stateText := "unknown"
	localPath := "—"
	if m.busy {
		stateText = m.busyLabel
	} else if m.status != nil {
		stateText = syncStateLabel(m.status.State)
		if m.status.LocalPath != "" {
			localPath = m.status.LocalPath
		}
	}

	rows := []struct{ k, v string }{
		{"Status", stateText},
		{"Repository", fmt.Sprintf("%s (%s)", repo, branch)},
		{"Remote File", remotePath},
		{"Local File", localPath + " [" + localTarget + "]"},
		{"Sync Groups", yesNo(syncGroups)},
		{"Token", tokenDisplay},
		{"Last Synced", lastSync},
	}
	if m.status != nil && m.status.SyncGroups && m.status.GroupsState != "" {
		rows = append(rows, struct{ k, v string }{"Groups Status", syncStateLabel(m.status.GroupsState)})
	}

	labelW := min(16, max(12, width/4))
	valW := max(width-labelW-4, 8)
	for _, r := range rows {
		lbl := m.styles.FocusedLabel.Render(padRightText(r.k+":", labelW))
		val := m.styles.HelpText.Render(truncateText(r.v, valW))
		lines = append(lines, " "+lbl+" "+val)
	}

	visible := max(height-3, 1)
	if len(lines) > visible {
		lines = lines[:visible]
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "p", "pull"),
		keyHint(m.styles, "u", "push"),
		keyHint(m.styles, "P/U", "force"),
		keyHint(m.styles, "r", "refresh"),
		keyHint(m.styles, "c", "config"),
		keyHint(m.styles, "ESC", "back"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft, "")

	content := lipgloss.JoinVertical(lipgloss.Left, append([]string{top, crumb}, lines...)...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

func syncStateLabel(state ghsync.SyncState) string {
	switch state {
	case ghsync.StateInSync:
		return "✓ in sync"
	case ghsync.StateLocalAhead:
		return "↑ local ahead (push)"
	case ghsync.StateRemoteAhead:
		return "↓ remote ahead (pull)"
	case ghsync.StateLocalMissing:
		return "↓ not pulled locally yet (pull)"
	case ghsync.StateRemoteMissing:
		return "↑ not pushed to GitHub yet (push)"
	case ghsync.StateDiverged:
		return "⚡ diverged (pull or force push)"
	case ghsync.StateBothMissing:
		return "○ neither local nor remote exists"
	case ghsync.StateNotConfigured:
		return "not configured"
	default:
		return string(state)
	}
}

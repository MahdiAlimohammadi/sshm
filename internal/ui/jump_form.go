package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type jumpFormMode int

const (
	jumpModeConnect jumpFormMode = iota
	jumpModeBulk
)

type (
	jumpConnectMsg struct {
		targetHost string
		jumpHost   string // empty means direct (--no-jump)
	}
	jumpSetTravelMsg struct {
		jumpHost string // empty clears travel jump
	}
	jumpBulkApplyMsg struct {
		hosts    []string
		jumpHost string // empty clears ProxyJump
	}
	jumpCancelMsg struct{}
)

type jumpOption struct {
	value    string
	label    string
	detail   string
	isJump   bool
	isDirect bool
	isCustom bool
}

type jumpFormModel struct {
	mode        jumpFormMode
	targetHost  string
	bulkHosts   []string
	travelJump  string
	candidates  []config.SSHHost
	options     []jumpOption
	filterInput textinput.Model
	filtering   bool
	cursor      int
	styles      Styles
	width       int
	height      int
	err         string
}

// NewJumpForm builds the Jump Server & Travel Mode picker.
func NewJumpForm(mode jumpFormMode, targetHost string, bulkHosts []string, allHosts []config.SSHHost, travelJump string, styles Styles, width, height int) *jumpFormModel {
	candidates := config.JumpHostCandidates(allHosts, targetHost)
	fi := newPaneFilterInput("filter jump hosts or type user@jump:port")
	m := &jumpFormModel{
		mode:        mode,
		targetHost:  targetHost,
		bulkHosts:   append([]string(nil), bulkHosts...),
		travelJump:  travelJump,
		candidates:  candidates,
		filterInput: fi,
		styles:      styles,
		width:       width,
		height:      height,
	}
	m.rebuildOptions()
	return m
}

func (m *jumpFormModel) Init() tea.Cmd {
	return nil
}

func (m *jumpFormModel) rebuildOptions() {
	query := strings.TrimSpace(m.filterInput.Value())
	opts := make([]jumpOption, 0, len(m.candidates)+2)

	// Direct / clear option always first when travel jump is active or in bulk mode or no filter.
	if query == "" || strings.Contains("direct clear none", strings.ToLower(query)) {
		detail := "connect directly without -J"
		if m.mode == jumpModeBulk {
			detail = "clear ProxyJump on selected hosts"
		} else if m.travelJump != "" {
			detail = "disable active travel jump (" + m.travelJump + ")"
		}
		opts = append(opts, jumpOption{
			value:    "",
			label:    "Direct (no jump)",
			detail:   detail,
			isDirect: true,
		})
	}

	exactMatch := false
	for _, h := range m.candidates {
		if strings.EqualFold(h.Name, query) {
			exactMatch = true
		}
		if query != "" && !matchesAllTerms(query, h.Name, h.Hostname, h.User, strings.Join(h.EffectiveTags(), " ")) {
			continue
		}
		detail := h.Hostname
		if h.User != "" && detail != "" {
			detail = h.User + "@" + detail
		}
		if h.Port != "" && h.Port != "22" && detail != "" {
			detail += ":" + h.Port
		}
		opts = append(opts, jumpOption{
			value:  h.Name,
			label:  h.Name,
			detail: detail,
			isJump: h.IsJumpHost(m.candidates),
		})
	}

	// Allow typing any arbitrary user@host:port jump spec.
	if query != "" && !exactMatch {
		opts = append(opts, jumpOption{
			value:    query,
			label:    query,
			detail:   "custom jump server (user@host:port)",
			isCustom: true,
		})
	}

	m.options = opts
	if m.cursor >= len(m.options) {
		m.cursor = max(len(m.options)-1, 0)
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *jumpFormModel) selectedOption() (jumpOption, bool) {
	if m.cursor < 0 || m.cursor >= len(m.options) {
		return jumpOption{}, false
	}
	return m.options[m.cursor], true
}

func (m *jumpFormModel) targetHostsForBulk() []string {
	if len(m.bulkHosts) > 0 {
		return m.bulkHosts
	}
	if m.targetHost != "" {
		return []string{m.targetHost}
	}
	return nil
}

func (m *jumpFormModel) Update(msg tea.Msg) (*jumpFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil

	case tea.KeyMsg:
		if m.filtering {
			switch msg.String() {
			case "esc":
				if m.filterInput.Value() != "" {
					m.filterInput.SetValue("")
					m.cursor = 0
					m.rebuildOptions()
					return m, nil
				}
				m.filtering = false
				m.filterInput.Blur()
				return m, nil
			case "ctrl+c":
				return m, func() tea.Msg { return jumpCancelMsg{} }
			case "tab":
				m.filtering = false
				m.filterInput.Blur()
				return m, nil
			case "up", "ctrl+p":
				m.moveCursor(-1)
				return m, nil
			case "down", "ctrl+n":
				m.moveCursor(1)
				return m, nil
			case "enter":
				return m.handlePrimaryAction()
			}
			oldVal := m.filterInput.Value()
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			if m.filterInput.Value() != oldVal {
				m.cursor = 0
				m.rebuildOptions()
			}
			return m, cmd
		}

		switch msg.String() {
		case "esc", "q", "ctrl+c":
			return m, func() tea.Msg { return jumpCancelMsg{} }
		case "/", "tab":
			m.filtering = true
			m.filterInput.Focus()
			return m, textinput.Blink
		case "up", "k", "ctrl+p":
			m.moveCursor(-1)
		case "down", "j", "ctrl+n":
			m.moveCursor(1)
		case "enter":
			return m.handlePrimaryAction()
		case "t", " ":
			opt, ok := m.selectedOption()
			if !ok {
				return m, nil
			}
			jumpVal := opt.value
			if !opt.isDirect && strings.EqualFold(m.travelJump, jumpVal) {
				jumpVal = "" // toggle off if pressing t/Space on already active travel jump
			}
			return m, func() tea.Msg { return jumpSetTravelMsg{jumpHost: jumpVal} }
		case "b":
			opt, ok := m.selectedOption()
			if !ok {
				return m, nil
			}
			targets := m.targetHostsForBulk()
			if len(targets) == 0 {
				m.err = "No target hosts selected."
				return m, nil
			}
			return m, func() tea.Msg {
				return jumpBulkApplyMsg{hosts: targets, jumpHost: opt.value}
			}
		case "c":
			targets := m.targetHostsForBulk()
			if len(targets) == 0 {
				m.err = "No target hosts selected."
				return m, nil
			}
			return m, func() tea.Msg {
				return jumpBulkApplyMsg{hosts: targets, jumpHost: ""}
			}
		}
	}
	return m, nil
}

func (m *jumpFormModel) handlePrimaryAction() (*jumpFormModel, tea.Cmd) {
	opt, ok := m.selectedOption()
	if !ok {
		return m, nil
	}
	if m.mode == jumpModeBulk {
		targets := m.targetHostsForBulk()
		if len(targets) == 0 {
			m.err = "No hosts marked or selected."
			return m, nil
		}
		return m, func() tea.Msg {
			return jumpBulkApplyMsg{hosts: targets, jumpHost: opt.value}
		}
	}
	if m.targetHost != "" {
		return m, func() tea.Msg {
			return jumpConnectMsg{targetHost: m.targetHost, jumpHost: opt.value}
		}
	}
	return m, func() tea.Msg { return jumpSetTravelMsg{jumpHost: opt.value} }
}

func (m *jumpFormModel) moveCursor(delta int) {
	if len(m.options) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = len(m.options) - 1
	}
	if m.cursor >= len(m.options) {
		m.cursor = 0
	}
}

func (m *jumpFormModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	title := "Jump Server & Travel Mode"
	crumbInfo := "connect via -J or set travel bastion"
	if m.mode == jumpModeBulk {
		title = "Assign ProxyJump"
		crumbInfo = plural(len(m.targetHostsForBulk()), "host")
	} else if m.targetHost != "" {
		crumbInfo = "target: " + m.targetHost
	}
	if m.travelJump != "" {
		crumbInfo += " · ✈ active: " + m.travelJump
	}
	top := renderTopBar(m.styles, width, "jump", "")
	crumb := renderBreadcrumb(m.styles, width, title, crumbInfo)

	lines := []string{
		renderPaneFilterBar(m.styles, width, m.filterInput, m.filtering, "filter jump servers or type user@host:port"),
	}
	if m.err != "" {
		for _, part := range wrapText("✖ "+m.err, max(width-3, 8)) {
			lines = append(lines, m.styles.ErrorText.Render(" "+part))
		}
	}

	bodyBudget := height - 4 // top bar, breadcrumb, status bar, filter bar
	if m.err != "" {
		bodyBudget--
	}
	if bodyBudget < 1 {
		bodyBudget = 1
	}

	start := 0
	if m.cursor >= bodyBudget {
		start = m.cursor - bodyBudget + 1
	}
	if start+bodyBudget > len(m.options) {
		start = max(len(m.options)-bodyBudget, 0)
	}
	end := min(start+bodyBudget, len(m.options))

	nameW := min(24, max(12, width/3))
	for i := start; i < end; i++ {
		opt := m.options[i]
		cursor := "  "
		if i == m.cursor {
			cursor = "▸ "
		}
		badge := "      "
		switch {
		case !opt.isDirect && m.travelJump != "" && strings.EqualFold(m.travelJump, opt.value):
			badge = "✈ ON  "
		case opt.isJump:
			badge = "★ jump"
		case opt.isCustom:
			badge = "+ spec"
		case opt.isDirect:
			badge = "• none"
		}
		detailW := max(width-nameW-14, 6)
		row := fmt.Sprintf("%s%-*s %s  %s", cursor,
			nameW, truncateText(opt.label, nameW),
			badge,
			truncateText(opt.detail, detailW))
		row = truncateText(row, width)
		if i == m.cursor {
			lines = append(lines, highlightRow(m.styles, width, row))
		} else {
			lines = append(lines, m.styles.HelpText.Render(row))
		}
	}

	var footerLeft string
	if m.mode == jumpModeBulk {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "apply ProxyJump"),
			keyHint(m.styles, "c", "clear ProxyJump"),
			keyHint(m.styles, "t", "set travel"),
			keyHint(m.styles, "/", "custom"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	} else {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "connect -J"),
			keyHint(m.styles, "t/SPACE", "travel mode"),
			keyHint(m.styles, "b", "save ProxyJump"),
			keyHint(m.styles, "/", "custom"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	}
	footerRight := m.styles.StatusCount.Render(fmt.Sprintf("%d/%d", m.cursor+1, max(len(m.options), 1)))
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	content := lipgloss.JoinVertical(lipgloss.Left, append([]string{top, crumb}, lines...)...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

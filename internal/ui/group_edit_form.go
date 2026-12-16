package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Messages emitted by the group create/edit form.
type (
	groupSaveMsg struct {
		previous string
		group    groups.Group
	}
	groupFormCancelMsg struct{}
)

// groupFormModel edits a group name and its host membership.
type groupFormModel struct {
	nameInput   textinput.Model
	nameFocused bool
	allHosts    []config.SSHHost
	selected    map[string]bool
	cursor      int
	offset      int
	previous    string
	styles      Styles
	width       int
	height      int
	invalid     string
}

// NewGroupForm creates the form. previous is the old group name when editing
// an existing group and empty when creating a new one.
func NewGroupForm(name string, allHosts []config.SSHHost, selected []string, previous string, styles Styles, width, height int) *groupFormModel {
	nameInput := textinput.New()
	nameInput.Placeholder = "group name"
	nameInput.CharLimit = 40
	nameInput.Width = 36
	nameInput.Prompt = ""
	if name != "" {
		nameInput.SetValue(name)
	}
	nameInput.Focus()

	sel := make(map[string]bool, len(selected))
	for _, host := range selected {
		if host != "" {
			sel[host] = true
		}
	}

	return &groupFormModel{
		nameInput:   nameInput,
		nameFocused: true,
		allHosts:    allHosts,
		selected:    sel,
		previous:    previous,
		styles:      styles,
		width:       width,
		height:      height,
	}
}

func (m *groupFormModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m *groupFormModel) Update(msg tea.Msg) (*groupFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return groupFormCancelMsg{} }
		case "tab", "shift+tab":
			m.setNameFocused(!m.nameFocused)
			return m, nil
		case "enter":
			return m.submit()
		case "up", "ctrl+p":
			m.moveCursor(-1)
			return m, nil
		case "down", "ctrl+n":
			m.moveCursor(1)
			return m, nil
		case "k":
			if !m.nameFocused {
				m.moveCursor(-1)
				return m, nil
			}
		case "j":
			if !m.nameFocused {
				m.moveCursor(1)
				return m, nil
			}
		case " ":
			if !m.nameFocused {
				m.toggleSelected()
				return m, nil
			}
		case "ctrl+a":
			if !m.nameFocused {
				for _, host := range m.allHosts {
					m.selected[host.Name] = true
				}
				return m, nil
			}
		case "ctrl+x":
			if !m.nameFocused {
				m.selected = make(map[string]bool)
				return m, nil
			}
		}
	}

	if m.nameFocused {
		var cmd tea.Cmd
		m.nameInput, cmd = m.nameInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *groupFormModel) submit() (*groupFormModel, tea.Cmd) {
	name := strings.TrimSpace(m.nameInput.Value())
	if name == "" {
		m.invalid = "Enter a group name."
		m.setNameFocused(true)
		return m, nil
	}
	hosts := m.selectedHosts()
	if len(hosts) == 0 {
		m.invalid = "Select at least one host (Space toggles a host)."
		return m, nil
	}
	m.invalid = ""
	previous := m.previous
	group := groups.Group{Name: name, Hosts: hosts}
	return m, func() tea.Msg {
		return groupSaveMsg{previous: previous, group: group}
	}
}

func (m *groupFormModel) setNameFocused(focused bool) {
	m.nameFocused = focused
	if focused {
		m.nameInput.Focus()
	} else {
		m.nameInput.Blur()
	}
}

func (m *groupFormModel) moveCursor(delta int) {
	if len(m.allHosts) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = len(m.allHosts) - 1
	}
	if m.cursor >= len(m.allHosts) {
		m.cursor = 0
	}
}

func (m *groupFormModel) toggleSelected() {
	if len(m.allHosts) == 0 {
		return
	}
	name := m.allHosts[m.cursor].Name
	if m.selected[name] {
		delete(m.selected, name)
		return
	}
	m.selected[name] = true
}

// selectedHosts returns selected aliases in table order, followed by any stored
// aliases that are no longer present in the current config.
func (m *groupFormModel) selectedHosts() []string {
	hosts := make([]string, 0, len(m.selected))
	seen := make(map[string]bool, len(m.selected))
	for _, host := range m.allHosts {
		if m.selected[host.Name] {
			hosts = append(hosts, host.Name)
			seen[host.Name] = true
		}
	}
	for _, host := range sortedSelected(m.selected) {
		if !seen[host] {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func sortedSelected(selected map[string]bool) []string {
	names := make([]string, 0, len(selected))
	for name, on := range selected {
		if on {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func (m *groupFormModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	title := "Groups › New group"
	if m.previous != "" {
		title = "Groups › Edit " + m.previous
	}
	top := renderTopBar(m.styles, width, "groups", "")
	crumb := renderBreadcrumb(m.styles, width, title, fmt.Sprintf("%d host(s) selected", len(m.selectedHosts())))

	nameLabel := m.styles.Label
	if m.nameFocused {
		nameLabel = m.styles.FocusedLabel
	}
	nameLine := lipgloss.JoinHorizontal(lipgloss.Left,
		nameLabel.Render("Name: "),
		m.nameInput.View(),
	)

	hostLabel := m.styles.Label
	if !m.nameFocused {
		hostLabel = m.styles.FocusedLabel
	}
	body := []string{
		"",
		nameLine,
		"",
		hostLabel.Render("Hosts (Tab to focus, Space to toggle):"),
		"",
	}

	maxRows := height - 12
	if maxRows < 3 {
		maxRows = 3
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+maxRows {
		m.offset = m.cursor - maxRows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
	end := m.offset + maxRows
	if end > len(m.allHosts) {
		end = len(m.allHosts)
	}
	if len(m.allHosts) == 0 {
		body = append(body, m.styles.HelpText.Render("  No hosts in the current config."))
	}
	for i := m.offset; i < end; i++ {
		host := m.allHosts[i]
		cursor := "  "
		nameStyle := m.styles.HelpText
		if i == m.cursor {
			cursor = "▸ "
			nameStyle = m.styles.FocusedLabel
		}
		body = append(body,
			lipgloss.JoinHorizontal(lipgloss.Left,
				cursor,
				m.styles.HelpText.Render(selectionMarker(m.selected[host.Name])+" "),
				nameStyle.Render(fmt.Sprintf("%-28s", truncateText(host.Name, 28))),
				m.styles.HelpText.Render(truncateText(host.Hostname, max(width-40, 10))),
			),
		)
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB", "name/list"),
		keyHint(m.styles, "SPACE", "toggle"),
		keyHint(m.styles, "ENTER", "save"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(fmt.Sprintf("%d selected", len(m.selectedHosts()))))

	var extra []string
	if m.invalid != "" {
		extra = append(extra, m.styles.ErrorText.Render("✖ "+m.invalid))
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		top,
		crumb,
		lipgloss.JoinVertical(lipgloss.Left, body...),
		lipgloss.JoinVertical(lipgloss.Left, extra...),
	)
	content = pinFooter(content, footer, height)

	return m.styles.App.Width(width).Height(height).Render(content)
}

package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/groups"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Messages emitted by the groups list.
type (
	groupsCloseMsg struct{}
	groupOpenMsg   struct{ group groups.Group }
	groupCreateMsg struct{}
	groupEditMsg   struct{ group groups.Group }
	groupDeleteMsg struct{ name string }
)

// groupsModel lists saved host groups.
type groupsModel struct {
	groups        []groups.Group
	cursor        int
	offset        int
	styles        Styles
	width         int
	height        int
	confirmDelete string
	message       string
}

// NewGroupsForm creates the groups list.
func NewGroupsForm(list []groups.Group, styles Styles, width, height int) *groupsModel {
	return &groupsModel{
		groups: list,
		styles: styles,
		width:  width,
		height: height,
	}
}

func (m *groupsModel) Init() tea.Cmd {
	return nil
}

func (m *groupsModel) Update(msg tea.Msg) (*groupsModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.confirmDelete != "" {
			switch msg.String() {
			case "y", "Y":
				name := m.confirmDelete
				m.confirmDelete = ""
				return m, func() tea.Msg { return groupDeleteMsg{name: name} }
			case "n", "N", "esc", "ctrl+c":
				m.confirmDelete = ""
			}
			return m, nil
		}

		switch msg.String() {
		case "esc", "ctrl+c", "g":
			return m, func() tea.Msg { return groupsCloseMsg{} }
		case "up", "k", "ctrl+p":
			m.moveCursor(-1)
		case "down", "j", "ctrl+n":
			m.moveCursor(1)
		case "enter":
			if len(m.groups) == 0 {
				return m, nil
			}
			group := m.groups[m.cursor]
			return m, func() tea.Msg { return groupOpenMsg{group: group} }
		case "a":
			return m, func() tea.Msg { return groupCreateMsg{} }
		case "e":
			if len(m.groups) == 0 {
				return m, nil
			}
			group := m.groups[m.cursor]
			return m, func() tea.Msg { return groupEditMsg{group: group} }
		case "d":
			if len(m.groups) > 0 {
				m.confirmDelete = m.groups[m.cursor].Name
			}
		}
	}
	return m, nil
}

func (m *groupsModel) moveCursor(delta int) {
	if len(m.groups) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = len(m.groups) - 1
	}
	if m.cursor >= len(m.groups) {
		m.cursor = 0
	}
}

// renderPanel draws the groups list as a dashboard pane. The cursor and
// scrolling window are computed from the available pane height so the same
// model works at every terminal size.
func (m groupsModel) renderPanel(width, height int) []string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	if len(m.groups) == 0 {
		lines := []string{m.styles.HelpText.Render(truncateText("  No groups yet.", width))}
		lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
			"Mark hosts in the host list and press G to create one.")...)
		return lines
	}

	nameWidth := min(26, max(10, width/2))
	showHeader := height >= 3
	maxRows := height / 2
	lines := []string{}
	if showHeader {
		header := fmt.Sprintf(" %-*s %-9s %s", nameWidth, "NAME", "HOSTS", "UPDATED")
		lines = append(lines,
			m.styles.HelpText.Render(truncateText(header, width)),
			m.styles.HelpText.Render(strings.Repeat("─", width)),
		)
		maxRows = (height - 2) / 2
	}
	if maxRows < 1 {
		maxRows = 1
	}

	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	if start+maxRows > len(m.groups) {
		start = max(len(m.groups)-maxRows, 0)
	}

	for i := start; i < start+maxRows && i < len(m.groups); i++ {
		group := m.groups[i]
		cursor := "  "
		if i == m.cursor {
			cursor = "▸ "
		}
		hostsLabel := plural(len(group.Hosts), "host")
		when := ""
		if !group.Updated.IsZero() {
			when = formatTimeAgo(group.Updated)
		}
		line := fmt.Sprintf("%s%-*s %-9s %s", cursor,
			nameWidth, truncateText(group.Name, nameWidth), hostsLabel, when)
		line = truncateText(line, width)
		if i == m.cursor {
			lines = append(lines, highlightRow(m.styles, width, line))
		} else {
			lines = append(lines, m.styles.HelpText.Render(line))
		}
		lines = append(lines, m.styles.HelpText.Render(
			"    "+truncateText(strings.Join(group.Hosts, ", "), max(width-6, 8))))
	}
	return lines
}

func (m *groupsModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	info := plural(len(m.groups), "group")
	if m.message != "" {
		info += "  ·  " + m.message
	}
	top := renderTopBar(m.styles, width, "groups", "")
	crumb := renderBreadcrumb(m.styles, width, "Groups", info)

	var body []string
	if len(m.groups) == 0 {
		body = append(body, "", m.styles.HelpText.Render("  No groups yet."))
		body = append(body, wrapStyled(m.styles.HelpText, width, "  ",
			"Mark hosts in the host list and press G to create one.")...)
	} else {
		maxRows := (height - 8) / 2
		if maxRows < 1 {
			maxRows = 1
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
		if end > len(m.groups) {
			end = len(m.groups)
		}
		body = append(body, "")
		for i := m.offset; i < end; i++ {
			group := m.groups[i]
			cursor := "  "
			if i == m.cursor {
				cursor = "▸ "
			}
			hostsLabel := fmt.Sprintf("%d hosts", len(group.Hosts))
			if len(group.Hosts) == 1 {
				hostsLabel = "1 host"
			}
			when := ""
			if !group.Updated.IsZero() {
				when = formatTimeAgo(group.Updated)
			}
			line := fmt.Sprintf("%s%-24s %-9s %s", cursor,
				truncateText(group.Name, 24), hostsLabel, when)
			line = truncateText(line, width-1)
			if i == m.cursor {
				body = append(body, highlightRow(m.styles, width, line))
			} else {
				body = append(body, m.styles.HelpText.Render(line))
			}
			body = append(body, m.styles.HelpText.Render(
				"    "+truncateText(strings.Join(group.Hosts, ", "), max(width-6, 8))))
		}
	}

	var footerLeft string
	if m.confirmDelete != "" {
		footerLeft = m.styles.ErrorText.Render(fmt.Sprintf("Delete group %q? y/N", m.confirmDelete))
	} else {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "tmux"),
			keyHint(m.styles, "e", "edit"),
			keyHint(m.styles, "a", "new"),
			keyHint(m.styles, "d", "del"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	}
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(plural(len(m.groups), "group")))

	content := lipgloss.JoinVertical(lipgloss.Left,
		top,
		crumb,
		lipgloss.JoinVertical(lipgloss.Left, body...),
	)
	content = pinFooter(content, footer, height)

	return m.styles.App.Width(width).Height(height).Render(content)
}

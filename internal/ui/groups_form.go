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

func (m *groupsModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	info := fmt.Sprintf("%d group(s)", len(m.groups))
	if m.message != "" {
		info += "  ·  " + m.message
	}
	top := renderTopBar(m.styles, width, "groups", "")
	crumb := renderBreadcrumb(m.styles, width, "Groups", info)

	var body []string
	if len(m.groups) == 0 {
		body = append(body,
			"",
			m.styles.HelpText.Render("  No groups yet."),
			m.styles.HelpText.Render("  Mark hosts in the host list and press G to create one."),
		)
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
			nameStyle := m.styles.HelpText
			if i == m.cursor {
				cursor = "▸ "
				nameStyle = m.styles.FocusedLabel
			}
			hostsLabel := fmt.Sprintf("%d hosts", len(group.Hosts))
			if len(group.Hosts) == 1 {
				hostsLabel = "1 host"
			}
			when := ""
			if !group.Updated.IsZero() {
				when = formatTimeAgo(group.Updated)
			}
			body = append(body,
				lipgloss.JoinHorizontal(lipgloss.Left,
					cursor,
					nameStyle.Render(fmt.Sprintf("%-24s", truncateText(group.Name, 24))),
					m.styles.HelpText.Render(fmt.Sprintf("%-9s %s", hostsLabel, when)),
				),
				m.styles.HelpText.Render("    "+truncateText(strings.Join(group.Hosts, ", "), width-8)),
			)
		}
	}

	var footerLeft string
	if m.confirmDelete != "" {
		footerLeft = m.styles.ErrorText.Render(fmt.Sprintf("Delete group %q? y/N", m.confirmDelete))
	} else {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "open in tmux"),
			keyHint(m.styles, "e", "edit"),
			keyHint(m.styles, "a", "new"),
			keyHint(m.styles, "d", "delete"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	}
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(fmt.Sprintf("%d groups", len(m.groups))))

	content := lipgloss.JoinVertical(lipgloss.Left,
		top,
		crumb,
		lipgloss.JoinVertical(lipgloss.Left, body...),
	)
	content = pinFooter(content, footer, height)

	return m.styles.App.Width(width).Height(height).Render(content)
}

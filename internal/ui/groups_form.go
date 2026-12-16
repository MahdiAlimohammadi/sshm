package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/groups"

	"github.com/charmbracelet/bubbles/textinput"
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

// groupsModel lists saved host groups. all keeps the complete store while
// groups holds the rows matching the live filter.
type groupsModel struct {
	all           []groups.Group
	groups        []groups.Group
	filterInput   textinput.Model
	filtering     bool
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
	m := &groupsModel{
		all:         list,
		groups:      append([]groups.Group(nil), list...),
		filterInput: newPaneFilterInput("filter groups (regex ok)"),
		styles:      styles,
		width:       width,
		height:      height,
	}
	m.clampCursor()
	return m
}

func (m *groupsModel) Init() tea.Cmd {
	return nil
}

// setGroups replaces the backing list while preserving the cursor and any
// active filter.
func (m *groupsModel) setGroups(list []groups.Group) {
	m.all = list
	m.applyFilter()
}

func (m *groupsModel) applyFilter() {
	query := strings.TrimSpace(m.filterInput.Value())
	if query == "" {
		m.groups = append([]groups.Group(nil), m.all...)
	} else {
		filtered := make([]groups.Group, 0, len(m.all))
		for _, group := range m.all {
			fields := make([]string, 0, 1+len(group.Hosts))
			fields = append(fields, group.Name)
			fields = append(fields, group.Hosts...)
			if matchesAllTerms(query, fields...) {
				filtered = append(filtered, group)
			}
		}
		m.groups = filtered
	}
	m.clampCursor()
}

func (m *groupsModel) clampCursor() {
	if len(m.groups) == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	if m.cursor >= len(m.groups) {
		m.cursor = len(m.groups) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *groupsModel) hasFilter() bool {
	return strings.TrimSpace(m.filterInput.Value()) != ""
}

func (m *groupsModel) isFiltering() bool {
	return m.filtering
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

		if m.filtering {
			switch msg.String() {
			case "esc":
				if m.filterInput.Value() != "" {
					m.filterInput.SetValue("")
					m.cursor, m.offset = 0, 0
					m.applyFilter()
					return m, nil
				}
				m.filtering = false
				m.filterInput.Blur()
				return m, nil
			case "ctrl+c":
				m.filtering = false
				m.filterInput.Blur()
				m.filterInput.SetValue("")
				m.cursor, m.offset = 0, 0
				m.applyFilter()
				return m, nil
			case "tab":
				m.filtering = false
				m.filterInput.Blur()
				return m, nil
			case "enter":
				if len(m.groups) == 0 {
					return m, nil
				}
				group := m.groups[m.cursor]
				return m, func() tea.Msg { return groupOpenMsg{group: group} }
			case "up", "ctrl+p":
				m.moveCursor(-1)
				return m, nil
			case "down", "ctrl+n":
				m.moveCursor(1)
				return m, nil
			}

			oldValue := m.filterInput.Value()
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			if m.filterInput.Value() != oldValue {
				m.cursor, m.offset = 0, 0
				m.applyFilter()
			}
			return m, cmd
		}

		switch msg.String() {
		case "esc", "ctrl+c", "g":
			return m, func() tea.Msg { return groupsCloseMsg{} }
		case "/", "ctrl+f":
			m.filtering = true
			m.filterInput.Focus()
			return m, textinput.Blink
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

	lines := []string{renderPaneFilterBar(m.styles, width, m.filterInput,
		m.filtering, "filter groups (regex ok)")}
	listHeight := height - 1
	if listHeight < 1 {
		listHeight = 1
	}

	if len(m.groups) == 0 {
		if listHeight >= 2 {
			lines = append(lines, "")
		}
		if len(m.all) == 0 {
			lines = append(lines, m.styles.HelpText.Render(truncateText("  No groups yet.", width)))
			lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
				"Mark hosts in the host list and press G to create one.")...)
		} else {
			lines = append(lines, m.styles.HelpText.Render(truncateText("  No groups match the filter.", width)))
			lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
				"Press / to edit the filter or Esc to clear it.")...)
		}
		return lines
	}

	nameWidth := min(26, max(10, width/2))
	showHeader := listHeight >= 3
	maxRows := listHeight / 2
	if showHeader {
		header := fmt.Sprintf(" %-*s %-9s %s", nameWidth, "NAME", "HOSTS", "UPDATED")
		lines = append(lines,
			m.styles.HelpText.Render(truncateText(header, width)),
			m.styles.HelpText.Render(strings.Repeat("─", width)),
		)
		maxRows = (listHeight - 2) / 2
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

	total := len(m.all)
	shown := len(m.groups)
	info := plural(total, "group")
	if m.hasFilter() && shown != total {
		info = fmt.Sprintf("%d/%d groups", shown, total)
	}
	if m.message != "" {
		info += "  ·  " + m.message
	}
	top := renderTopBar(m.styles, width, "groups", "")
	crumb := renderBreadcrumb(m.styles, width, "Groups", info)

	var body []string
	if len(m.groups) == 0 {
		body = append(body, "")
		if len(m.all) == 0 {
			body = append(body, m.styles.HelpText.Render("  No groups yet."))
			body = append(body, wrapStyled(m.styles.HelpText, width, "  ",
				"Mark hosts in the host list and press G to create one.")...)
		} else {
			body = append(body, m.styles.HelpText.Render("  No groups match the filter."))
			body = append(body, wrapStyled(m.styles.HelpText, width, "  ",
				"Press / to edit the filter or Esc to clear it.")...)
		}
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
			hostsLabel := plural(len(group.Hosts), "host")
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
	} else if m.filtering {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "tmux"),
			keyHint(m.styles, "TAB", "done"),
			keyHint(m.styles, "ESC", "clear"),
		}, "  ")
	} else {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "tmux"),
			keyHint(m.styles, "/", "filter"),
			keyHint(m.styles, "e", "edit"),
			keyHint(m.styles, "a", "new"),
			keyHint(m.styles, "d", "del"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	}
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(plural(shown, "group")))

	content := lipgloss.JoinVertical(lipgloss.Left,
		top,
		crumb,
		lipgloss.JoinVertical(lipgloss.Left, body...),
	)
	content = pinFooter(content, footer, height)

	return m.styles.App.Width(width).Height(height).Render(content)
}

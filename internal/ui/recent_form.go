package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/tmux"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// recentFormModel lists the remembered multi-host tmux sessions so one can be
// reopened with a single key. all keeps the complete store while sessions
// holds the rows matching the live filter.
type recentFormModel struct {
	all         []tmux.RecentSession
	sessions    []tmux.RecentSession
	filterInput textinput.Model
	filtering   bool
	cursor      int
	offset      int
	styles      Styles
	width       int
	height      int
}

// NewRecentForm creates the recent tmux sessions picker.
func NewRecentForm(sessions []tmux.RecentSession, styles Styles, width, height int) *recentFormModel {
	m := &recentFormModel{
		all:         sessions,
		sessions:    append([]tmux.RecentSession(nil), sessions...),
		filterInput: newPaneFilterInput("filter recent sessions (regex ok)"),
		styles:      styles,
		width:       width,
		height:      height,
	}
	m.clampCursor()
	return m
}

func (m *recentFormModel) Init() tea.Cmd {
	return nil
}

// setSessions replaces the backing list while preserving the cursor and any
// active filter.
func (m *recentFormModel) setSessions(list []tmux.RecentSession) {
	m.all = list
	m.applyFilter()
}

func (m *recentFormModel) applyFilter() {
	query := strings.TrimSpace(m.filterInput.Value())
	if query == "" {
		m.sessions = append([]tmux.RecentSession(nil), m.all...)
	} else {
		filtered := make([]tmux.RecentSession, 0, len(m.all))
		for _, session := range m.all {
			fields := make([]string, 0, 2+len(session.Hosts))
			fields = append(fields, session.Name, layoutDisplayName(session.Layout))
			fields = append(fields, session.Hosts...)
			if matchesAllTerms(query, fields...) {
				filtered = append(filtered, session)
			}
		}
		m.sessions = filtered
	}
	m.clampCursor()
}

func (m *recentFormModel) clampCursor() {
	if len(m.sessions) == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	if m.cursor >= len(m.sessions) {
		m.cursor = len(m.sessions) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *recentFormModel) hasFilter() bool {
	return strings.TrimSpace(m.filterInput.Value()) != ""
}

func (m *recentFormModel) isFiltering() bool {
	return m.filtering
}

func (m *recentFormModel) Update(msg tea.Msg) (*recentFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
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
				if len(m.sessions) == 0 {
					return m, nil
				}
				entry := m.sessions[m.cursor]
				if len(entry.Hosts) == 0 {
					return m, nil
				}
				return m, func() tea.Msg {
					return tmuxSubmitMsg{
						hosts:       append([]string(nil), entry.Hosts...),
						layout:      entry.Layout,
						sessionName: entry.Name,
					}
				}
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
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return tmuxCancelMsg{} }
		case "/", "ctrl+f":
			m.filtering = true
			m.filterInput.Focus()
			return m, textinput.Blink
		case "up", "k", "ctrl+p":
			m.moveCursor(-1)
		case "down", "j", "ctrl+n":
			m.moveCursor(1)
		case "enter":
			if len(m.sessions) == 0 {
				return m, nil
			}
			entry := m.sessions[m.cursor]
			if len(entry.Hosts) == 0 {
				return m, nil
			}
			return m, func() tea.Msg {
				return tmuxSubmitMsg{
					hosts:       append([]string(nil), entry.Hosts...),
					layout:      entry.Layout,
					sessionName: entry.Name,
				}
			}
		}
	}
	return m, nil
}

func (m *recentFormModel) moveCursor(delta int) {
	if len(m.sessions) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = len(m.sessions) - 1
	}
	if m.cursor >= len(m.sessions) {
		m.cursor = 0
	}
}

// renderPanel draws the remembered sessions as a dashboard pane.
func (m recentFormModel) renderPanel(width, height int) []string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	lines := []string{renderPaneFilterBar(m.styles, width, m.filterInput,
		m.filtering, "filter recent sessions (regex ok)")}
	listHeight := height - 1
	if listHeight < 1 {
		listHeight = 1
	}

	if len(m.sessions) == 0 {
		if listHeight >= 2 {
			lines = append(lines, "")
		}
		if len(m.all) == 0 {
			lines = append(lines, m.styles.HelpText.Render(truncateText("  No recent tmux sessions yet.", width)))
			lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
				"Mark hosts and press t (or Ctrl+T) to create one.")...)
		} else {
			lines = append(lines, m.styles.HelpText.Render(truncateText("  No sessions match the filter.", width)))
			lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
				"Press / to edit the filter or Esc to clear it.")...)
		}
		return lines
	}

	nameWidth := min(24, max(10, width/3))
	layoutWidth := min(16, max(8, width/4))
	showHeader := listHeight >= 3
	maxRows := listHeight / 2
	if showHeader {
		header := fmt.Sprintf(" %-*s %-*s %-7s %s", nameWidth, "SESSION",
			layoutWidth, "LAYOUT", "HOSTS", "WHEN")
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
	if start+maxRows > len(m.sessions) {
		start = max(len(m.sessions)-maxRows, 0)
	}

	for i := start; i < start+maxRows && i < len(m.sessions); i++ {
		session := m.sessions[i]
		cursor := "  "
		if i == m.cursor {
			cursor = "▸ "
		}
		when := ""
		if !session.Created.IsZero() {
			when = formatTimeAgo(session.Created)
		}
		hostsLabel := plural(len(session.Hosts), "host")
		line := fmt.Sprintf("%s%-*s %-*s %-7s %s", cursor,
			nameWidth, truncateText(session.Name, nameWidth),
			layoutWidth, truncateText(layoutDisplayName(session.Layout), layoutWidth),
			hostsLabel, when)
		line = truncateText(line, width)
		if i == m.cursor {
			lines = append(lines, highlightRow(m.styles, width, line))
		} else {
			lines = append(lines, m.styles.HelpText.Render(line))
		}
		lines = append(lines, m.styles.HelpText.Render(
			"    "+truncateText(strings.Join(session.Hosts, ", "), max(width-6, 8))))
	}
	return lines
}

func (m *recentFormModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	total := len(m.all)
	shown := len(m.sessions)
	info := plural(total, "session") + " saved"
	if m.hasFilter() && shown != total {
		info = fmt.Sprintf("%d/%d sessions", shown, total)
	}
	top := renderTopBar(m.styles, width, "recent", "")
	crumb := renderBreadcrumb(m.styles, width, "Recent tmux sessions", info)

	var lines []string
	if len(m.sessions) == 0 {
		lines = append(lines, "")
		if len(m.all) == 0 {
			lines = append(lines, m.styles.HelpText.Render("  No recent tmux sessions yet."))
			lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
				"Mark hosts and press t (or Ctrl+T) to create one.")...)
		} else {
			lines = append(lines, m.styles.HelpText.Render("  No sessions match the filter."))
			lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
				"Press / to edit the filter or Esc to clear it.")...)
		}
	} else {
		maxRows := (height - 5) / 2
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
		if end > len(m.sessions) {
			end = len(m.sessions)
		}
		lines = append(lines, "")
		nameWidth := min(22, max(8, width/3))
		layoutWidth := min(16, max(8, width/4))
		for i := m.offset; i < end; i++ {
			session := m.sessions[i]
			cursor := "  "
			if i == m.cursor {
				cursor = "▸ "
			}
			when := ""
			if !session.Created.IsZero() {
				when = formatTimeAgo(session.Created)
			}
			hostsLabel := plural(len(session.Hosts), "host")
			line := fmt.Sprintf("%s%-*s %-*s %-8s %s", cursor,
				nameWidth, truncateText(session.Name, nameWidth),
				layoutWidth, truncateText(layoutDisplayName(session.Layout), layoutWidth),
				hostsLabel, when)
			line = truncateText(line, width-1)
			if i == m.cursor {
				lines = append(lines, highlightRow(m.styles, width, line))
			} else {
				lines = append(lines, m.styles.HelpText.Render(line))
			}
			lines = append(lines, m.styles.HelpText.Render(
				"    "+truncateText(strings.Join(session.Hosts, ", "), max(width-6, 8))))
		}
	}

	var footerLeft string
	if m.filtering {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "reopen"),
			keyHint(m.styles, "TAB", "done"),
			keyHint(m.styles, "ESC", "clear"),
		}, "  ")
	} else {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "ENTER", "reopen"),
			keyHint(m.styles, "/", "filter"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	}
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(plural(shown, "session")))

	content := lipgloss.JoinVertical(lipgloss.Left,
		top,
		crumb,
		lipgloss.JoinVertical(lipgloss.Left, lines...),
	)
	content = pinFooter(content, footer, height)

	return m.styles.App.Width(width).Height(height).Render(content)
}

func layoutDisplayName(layout tmux.Layout) string {
	for _, info := range tmux.Layouts {
		if info.Layout == layout {
			return info.Name
		}
	}
	return string(layout)
}

package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/tmux"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// recentFormModel lists the remembered multi-host tmux sessions so one can be
// reopened with a single key.
type recentFormModel struct {
	sessions []tmux.RecentSession
	cursor   int
	offset   int
	styles   Styles
	width    int
	height   int
}

// NewRecentForm creates the recent tmux sessions picker.
func NewRecentForm(sessions []tmux.RecentSession, styles Styles, width, height int) *recentFormModel {
	return &recentFormModel{
		sessions: sessions,
		styles:   styles,
		width:    width,
		height:   height,
	}
}

func (m *recentFormModel) Init() tea.Cmd {
	return nil
}

func (m *recentFormModel) Update(msg tea.Msg) (*recentFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return tmuxCancelMsg{} }
		case "up", "k", "ctrl+p":
			if len(m.sessions) > 0 {
				m.cursor--
				if m.cursor < 0 {
					m.cursor = len(m.sessions) - 1
				}
			}
		case "down", "j", "ctrl+n":
			if len(m.sessions) > 0 {
				m.cursor++
				if m.cursor >= len(m.sessions) {
					m.cursor = 0
				}
			}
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

// renderPanel draws the remembered sessions as a dashboard pane.
func (m recentFormModel) renderPanel(width, height int) []string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	if len(m.sessions) == 0 {
		lines := []string{m.styles.HelpText.Render(truncateText("  No recent tmux sessions yet.", width))}
		lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
			"Mark hosts and press t (or Ctrl+T) to create one.")...)
		return lines
	}

	nameWidth := min(24, max(10, width/3))
	layoutWidth := min(16, max(8, width/4))
	showHeader := height >= 3
	maxRows := height / 2
	lines := []string{}
	if showHeader {
		header := fmt.Sprintf(" %-*s %-*s %-7s %s", nameWidth, "SESSION",
			layoutWidth, "LAYOUT", "HOSTS", "WHEN")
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

	top := renderTopBar(m.styles, width, "recent", "")
	crumb := renderBreadcrumb(m.styles, width, "Recent tmux sessions",
		plural(len(m.sessions), "session")+" saved")

	var lines []string
	if len(m.sessions) == 0 {
		lines = append(lines, "", m.styles.HelpText.Render("  No recent tmux sessions yet."))
		lines = append(lines, wrapStyled(m.styles.HelpText, width, "  ",
			"Mark hosts and press t (or Ctrl+T) to create one.")...)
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

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "ENTER", "reopen"),
		keyHint(m.styles, "ESC", "back"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(plural(len(m.sessions), "session")))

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

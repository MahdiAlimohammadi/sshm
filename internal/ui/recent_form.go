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
		fmt.Sprintf("%d saved", len(m.sessions)))

	var lines []string
	if len(m.sessions) == 0 {
		lines = append(lines,
			"",
			m.styles.HelpText.Render("  No recent tmux sessions yet."),
			m.styles.HelpText.Render("  Mark hosts and press t (or Ctrl+T) to create one."),
		)
	} else {
		lines = append(lines, "")
		for i, session := range m.sessions {
			cursor := "  "
			nameStyle := m.styles.HelpText
			if i == m.cursor {
				cursor = "▸ "
				nameStyle = m.styles.FocusedLabel
			}
			when := ""
			if !session.Created.IsZero() {
				when = formatTimeAgo(session.Created)
			}
			hostsLabel := fmt.Sprintf("%d hosts", len(session.Hosts))
			if len(session.Hosts) == 1 {
				hostsLabel = "1 host"
			}
			lines = append(lines,
				lipgloss.JoinHorizontal(lipgloss.Left,
					cursor,
					nameStyle.Render(fmt.Sprintf("%-22s", session.Name)),
					m.styles.HelpText.Render(fmt.Sprintf("%-16s %-8s %s",
						layoutDisplayName(session.Layout), hostsLabel, when)),
				),
				m.styles.HelpText.Render("    "+truncateText(strings.Join(session.Hosts, ", "), width-8)),
			)
		}
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "ENTER", "reopen"),
		keyHint(m.styles, "ESC", "back"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(fmt.Sprintf("%d sessions", len(m.sessions))))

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

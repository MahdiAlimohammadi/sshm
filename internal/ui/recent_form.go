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
	title := m.styles.Header.Render("🧰 RECENT TMUX SESSIONS")

	var lines []string
	if len(m.sessions) == 0 {
		lines = append(lines,
			m.styles.HelpText.Render("No recent tmux sessions yet."),
			"",
			m.styles.HelpText.Render("Mark hosts and press t (or Ctrl+T) to create one."),
		)
	} else {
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
				m.styles.HelpText.Render("    "+strings.Join(session.Hosts, ", ")),
			)
		}
	}

	help := []string{
		"",
		m.styles.HelpText.Render("↑/↓: select • Enter: reopen session • Esc: cancel"),
	}

	content := lipgloss.JoinVertical(lipgloss.Center,
		title,
		"",
		lipgloss.JoinVertical(lipgloss.Left, lines...),
		"",
		lipgloss.JoinVertical(lipgloss.Left, help...),
	)

	return lipgloss.Place(
		m.width,
		m.height,
		lipgloss.Center,
		lipgloss.Center,
		m.styles.FormContainer.Render(content),
	)
}

func layoutDisplayName(layout tmux.Layout) string {
	for _, info := range tmux.Layouts {
		if info.Layout == layout {
			return info.Name
		}
	}
	return string(layout)
}

package ui

import (
	"fmt"

	"github.com/Gu1llaum-3/sshm/internal/tmux"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// tmuxFormModel is the layout picker shown before opening several hosts in
// one tmux window.
type tmuxFormModel struct {
	hosts   []string
	layouts []tmux.LayoutInfo
	cursor  int
	styles  Styles
	width   int
	height  int
	session string
	invalid string
}

// tmuxSubmitMsg is sent when the user confirms the tmux layout.
type tmuxSubmitMsg struct {
	hosts  []string
	layout tmux.Layout
}

// tmuxCancelMsg is sent when the layout picker is cancelled.
type tmuxCancelMsg struct{}

// NewTmuxForm creates the layout picker for the given hosts.
func NewTmuxForm(hosts []string, styles Styles, width, height int) *tmuxFormModel {
	return &tmuxFormModel{
		hosts:   hosts,
		layouts: tmux.Layouts,
		cursor:  0,
		styles:  styles,
		width:   width,
		height:  height,
		session: tmux.BaseSessionName(hosts),
	}
}

func (m *tmuxFormModel) Init() tea.Cmd {
	return nil
}

func (m *tmuxFormModel) Update(msg tea.Msg) (*tmuxFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return tmuxCancelMsg{} }
		case "up", "k", "ctrl+p":
			m.cursor--
			if m.cursor < 0 {
				m.cursor = len(m.layouts) - 1
			}
		case "down", "j", "ctrl+n":
			m.cursor++
			if m.cursor >= len(m.layouts) {
				m.cursor = 0
			}
		case "enter":
			if len(m.hosts) == 0 {
				m.invalid = "Select at least one host first (Space to mark hosts)."
				return m, nil
			}
			return m, func() tea.Msg {
				return tmuxSubmitMsg{
					hosts:  m.hosts,
					layout: m.layouts[m.cursor].Layout,
				}
			}
		}
	}
	return m, nil
}

func (m *tmuxFormModel) View() string {
	title := m.styles.Header.Render("🧰 TMUX SESSION")

	hostLines := []string{
		m.styles.FocusedLabel.Render(fmt.Sprintf("Connect %d host(s) in one tmux window:", len(m.hosts))),
		"",
	}
	for i, host := range m.hosts {
		hostLines = append(hostLines,
			m.styles.HelpText.Render(fmt.Sprintf("  %d. %s", i+1, host)))
	}

	layoutLines := []string{
		"",
		m.styles.FocusedLabel.Render("Layout (↑/↓ to choose):"),
		"",
	}
	for i, info := range m.layouts {
		cursor := "  "
		nameStyle := m.styles.HelpText
		if i == m.cursor {
			cursor = "▸ "
			nameStyle = m.styles.FocusedLabel
		}
		layoutLines = append(layoutLines, lipgloss.JoinHorizontal(lipgloss.Left,
			cursor,
			nameStyle.Render(fmt.Sprintf("%-18s", info.Name)),
			m.styles.HelpText.Render(info.Description),
		))
	}

	selected := m.layouts[m.cursor]
	preview := []string{"", m.styles.Label.Render("Preview:"), ""}
	preview = append(preview, renderLayoutPreview(selected.Layout)...)

	help := []string{"", m.styles.HelpText.Render("Enter: create session • Esc: cancel")}
	if m.invalid != "" {
		help = append(help, m.styles.ErrorText.Render("❌ "+m.invalid))
	}
	if m.session != "" {
		help = append(help, m.styles.SortInfo.Render("Session: "+m.session+" (suffixed if it already exists)"))
	}

	left := lipgloss.JoinVertical(lipgloss.Left, hostLines...)
	right := lipgloss.JoinVertical(lipgloss.Left, layoutLines...)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)

	content := lipgloss.JoinVertical(lipgloss.Center,
		title,
		"",
		body,
		"",
		lipgloss.JoinVertical(lipgloss.Left, preview...),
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

// renderLayoutPreview draws a small diagram of the chosen tmux layout.
func renderLayoutPreview(layout tmux.Layout) []string {
	var lines []string
	switch layout {
	case tmux.LayoutEvenHorizontal:
		lines = []string{
			"┌────┬────┬────┐",
			"│    │    │    │",
			"│    │    │    │",
			"└────┴────┴────┘",
		}
	case tmux.LayoutEvenVertical:
		lines = []string{
			"┌──────────────┐",
			"├──────────────┤",
			"├──────────────┤",
			"└──────────────┘",
		}
	case tmux.LayoutMainHorizontal:
		lines = []string{
			"┌──────────────┐",
			"│              │",
			"├──────┬───────┤",
			"│      │       │",
			"└──────┴───────┘",
		}
	case tmux.LayoutMainVertical:
		lines = []string{
			"┌──────┬───────┐",
			"│      │       │",
			"│      ├───────┤",
			"│      │       │",
			"└──────┴───────┘",
		}
	default: // tiled
		lines = []string{
			"┌──────┬───────┐",
			"│      │       │",
			"├──────┼───────┤",
			"│      │       │",
			"└──────┴───────┘",
		}
	}
	return lines
}

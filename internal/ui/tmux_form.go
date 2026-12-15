package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/tmux"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// tmuxFormModel is the layout picker shown before opening several hosts in
// one tmux window.
type tmuxFormModel struct {
	hosts       []string
	layouts     []tmux.LayoutInfo
	nameInput   textinput.Model
	nameFocused bool
	cursor      int
	styles      Styles
	width       int
	height      int
	invalid     string
}

// tmuxSubmitMsg is sent when the user confirms the tmux layout. sessionName is
// the optional name typed by the user; an empty value means "derive it from the
// hosts".
type tmuxSubmitMsg struct {
	hosts       []string
	layout      tmux.Layout
	sessionName string
}

// tmuxCancelMsg is sent when the layout picker is cancelled.
type tmuxCancelMsg struct{}

// NewTmuxForm creates the layout picker for the given hosts.
func NewTmuxForm(hosts []string, styles Styles, width, height int) *tmuxFormModel {
	nameInput := textinput.New()
	nameInput.Placeholder = tmux.BaseSessionName(hosts)
	nameInput.CharLimit = 60
	nameInput.Width = 40
	nameInput.Prompt = ""
	nameInput.Focus()

	return &tmuxFormModel{
		hosts:       hosts,
		layouts:     tmux.Layouts,
		nameInput:   nameInput,
		nameFocused: true,
		cursor:      0,
		styles:      styles,
		width:       width,
		height:      height,
	}
}

func (m *tmuxFormModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m *tmuxFormModel) Update(msg tea.Msg) (*tmuxFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return tmuxCancelMsg{} }
		case "tab", "shift+tab":
			m.setNameFocused(!m.nameFocused)
			return m, nil
		case "enter":
			if len(m.hosts) == 0 {
				m.invalid = "Select at least one host first (Space to mark hosts)."
				return m, nil
			}
			return m, func() tea.Msg {
				return tmuxSubmitMsg{
					hosts:       m.hosts,
					layout:      m.layouts[m.cursor].Layout,
					sessionName: strings.TrimSpace(m.nameInput.Value()),
				}
			}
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
		}
	}

	if m.nameFocused {
		var cmd tea.Cmd
		m.nameInput, cmd = m.nameInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *tmuxFormModel) moveCursor(delta int) {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = len(m.layouts) - 1
	}
	if m.cursor >= len(m.layouts) {
		m.cursor = 0
	}
}

func (m *tmuxFormModel) setNameFocused(focused bool) {
	m.nameFocused = focused
	if focused {
		m.nameInput.Focus()
	} else {
		m.nameInput.Blur()
	}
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

	nameLabelStyle := m.styles.Label
	if m.nameFocused {
		nameLabelStyle = m.styles.FocusedLabel
	}
	nameLines := []string{
		"",
		nameLabelStyle.Render("Session name (optional):"),
		"",
		"  " + m.nameInput.View(),
	}

	layoutLabelStyle := m.styles.Label
	if !m.nameFocused {
		layoutLabelStyle = m.styles.FocusedLabel
	}
	layoutLines := []string{
		"",
		layoutLabelStyle.Render("Layout (↑/↓ to choose):"),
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

	help := []string{"", m.styles.HelpText.Render("Tab: name/layout • Enter: create session • Esc: cancel")}
	if m.invalid != "" {
		help = append(help, m.styles.ErrorText.Render("❌ "+m.invalid))
	}
	if len(m.hosts) > 0 {
		requested := strings.TrimSpace(m.nameInput.Value())
		session := tmux.SessionName(m.hosts, requested)
		note := "suffixed if it already exists"
		if requested == "" {
			note = "automatic name, " + note
		}
		help = append(help, m.styles.SortInfo.Render("Session: "+session+" ("+note+")"))
	}

	left := lipgloss.JoinVertical(lipgloss.Left, hostLines...)
	right := lipgloss.JoinVertical(lipgloss.Left, append(nameLines, layoutLines...)...)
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

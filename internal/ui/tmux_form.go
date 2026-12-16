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
	return NewTmuxFormFor(hosts, "", styles, width, height)
}

// NewTmuxFormFor creates the layout picker with sessionName prefilled. It is
// used when a saved group gives the session its name.
func NewTmuxFormFor(hosts []string, sessionName string, styles Styles, width, height int) *tmuxFormModel {
	nameInput := textinput.New()
	nameInput.Placeholder = tmux.BaseSessionName(hosts)
	nameInput.CharLimit = 60
	nameInput.Width = 40
	nameInput.Prompt = ""
	if sessionName != "" {
		nameInput.SetValue(sessionName)
	}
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
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	context := fmt.Sprintf("%d host(s)", len(m.hosts))
	top := renderTopBar(m.styles, width, "tmux", "")
	crumb := renderBreadcrumb(m.styles, width, "New tmux session", context)

	showPreview := height >= 28
	previewRows := 0
	if showPreview {
		previewRows = len(renderLayoutPreview(m.layouts[m.cursor].Layout)) + 3
	}
	notesRows := 1
	if m.invalid != "" {
		notesRows++
	}
	bodyRows := height - 2 - 1 - 1 - previewRows - notesRows
	if bodyRows < 4 {
		bodyRows = 4
	}
	stacked := width < 90
	maxHosts := bodyRows - 2
	if stacked {
		maxHosts = bodyRows - 2 - 11
	}
	if len(m.hosts) > maxHosts {
		maxHosts-- // room for the "and N more" line
	}
	if maxHosts < 1 {
		maxHosts = 1
	}

	hostNameWidth := width/2 - 10
	if hostNameWidth < 12 {
		hostNameWidth = 12
	}
	descWidth := width - (hostNameWidth + 5) - 24
	if descWidth < 10 {
		descWidth = 10
	}

	hostLines := []string{
		m.styles.FocusedLabel.Render(fmt.Sprintf("Connect %d host(s) in one tmux window:", len(m.hosts))),
		"",
	}
	shown := len(m.hosts)
	if shown > maxHosts {
		shown = maxHosts
	}
	for i := 0; i < shown; i++ {
		hostLines = append(hostLines,
			m.styles.HelpText.Render(fmt.Sprintf("  %d. %s", i+1, truncateText(m.hosts[i], hostNameWidth))))
	}
	if shown < len(m.hosts) {
		hostLines = append(hostLines,
			m.styles.HelpText.Render(fmt.Sprintf("  … and %d more", len(m.hosts)-shown)))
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
			m.styles.HelpText.Render(truncateText(info.Description, descWidth)),
		))
	}

	selected := m.layouts[m.cursor]
	notes := []string{}
	if m.invalid != "" {
		notes = append(notes, m.styles.ErrorText.Render("✖ "+m.invalid))
	}
	if len(m.hosts) > 0 {
		requested := strings.TrimSpace(m.nameInput.Value())
		session := tmux.SessionName(m.hosts, requested)
		note := "suffixed if it already exists"
		if requested == "" {
			note = "automatic name, " + note
		}
		notes = append(notes, m.styles.SortInfo.Render(
			truncateText("Session: "+session+" ("+note+")", width-2)))
	}

	left := lipgloss.JoinVertical(lipgloss.Left, hostLines...)
	right := lipgloss.JoinVertical(lipgloss.Left, append(nameLines, layoutLines...)...)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, "    ", right)
	if stacked {
		body = lipgloss.JoinVertical(lipgloss.Left, left, "", right)
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB", "name/layout"),
		keyHint(m.styles, "ENTER", "create"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(layoutDisplayName(selected.Layout)))

	parts := []string{top, crumb, "", body, ""}
	if showPreview {
		preview := []string{m.styles.Label.Render("Preview:"), ""}
		preview = append(preview, renderLayoutPreview(selected.Layout)...)
		parts = append(parts, lipgloss.JoinVertical(lipgloss.Left, preview...), "")
	}
	parts = append(parts, lipgloss.JoinVertical(lipgloss.Left, notes...))

	content := lipgloss.JoinVertical(lipgloss.Left, parts...)
	content = pinFooter(content, footer, height)

	return m.styles.App.Width(width).Height(height).Render(content)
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

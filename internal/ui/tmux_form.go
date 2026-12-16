package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/tmux"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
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

	context := plural(len(m.hosts), "host")
	top := renderTopBar(m.styles, width, "tmux", "")
	crumb := renderBreadcrumb(m.styles, width, "New tmux session", context)

	stacked := width < 90 || height < 11
	showPreview := !stacked && height >= 30
	previewRows := 0
	if showPreview {
		previewRows = len(renderLayoutPreview(m.layouts[m.cursor].Layout)) + 1
	}
	notesRows := 1
	if m.invalid != "" {
		notesRows++
	}
	// Body area = terminal height minus top bar, breadcrumb, status bar,
	// notes and optional preview.
	bodyAvailable := height - 3 - notesRows - previewRows
	if bodyAvailable < 1 {
		bodyAvailable = 1
	}

	notes := []string{}
	if m.invalid != "" {
		notes = append(notes, m.styles.ErrorText.Render(
			" "+truncateText("✖ "+m.invalid, max(width-2, 8))))
	}
	if len(m.hosts) > 0 {
		requested := strings.TrimSpace(m.nameInput.Value())
		session := tmux.SessionName(m.hosts, requested)
		note := "suffixed if it exists"
		if requested == "" {
			note = "auto name, " + note
		}
		notes = append(notes, m.styles.SortInfo.Render(
			" "+truncateText("Creates "+session+" ("+note+")", max(width-2, 8))))
	}

	hostHeader := m.styles.FocusedLabel.Render(
		truncateText(fmt.Sprintf("Connect %s in one window:", plural(len(m.hosts), "host")), width-2))
	layoutLabelStyle := m.styles.Label
	if !m.nameFocused {
		layoutLabelStyle = m.styles.FocusedLabel
	}

	layoutLine := func(info tmux.LayoutInfo, selected bool, descWidth, rowWidth int) string {
		cursor := "  "
		if selected {
			cursor = "▸ "
		}
		line := fmt.Sprintf("%s%-18s %s", cursor,
			truncateText(info.Name, 18), truncateText(info.Description, descWidth))
		if selected && rowWidth > 0 {
			return highlightRow(m.styles, rowWidth, line)
		}
		return m.styles.HelpText.Render(truncateText(line, max(rowWidth, 1)))
	}

	hostLines := func(maxHosts, maxLines, rowWidth int) []string {
		if maxLines <= 0 || len(m.hosts) == 0 {
			return nil
		}
		if maxLines == 1 {
			summary := "Hosts: " + strings.Join(m.hosts, ", ")
			return []string{m.styles.HelpText.Render(truncateText(summary, rowWidth))}
		}
		if maxHosts < 1 {
			maxHosts = 1
		}
		shown := len(m.hosts)
		if shown > maxHosts {
			shown = maxHosts
		}
		if shown > maxLines-1 {
			shown = maxLines - 1
		}
		lines := []string{hostHeader}
		for i := 0; i < shown; i++ {
			lines = append(lines, m.styles.HelpText.Render(
				truncateText(fmt.Sprintf("  %d. %s", i+1, m.hosts[i]), rowWidth)))
		}
		if shown < len(m.hosts) {
			more := m.styles.HelpText.Render(
				truncateText(fmt.Sprintf("  … and %d more", len(m.hosts)-shown), rowWidth))
			if len(lines)+1 <= maxLines {
				lines = append(lines, more)
			} else if len(lines) > 1 {
				lines[len(lines)-1] = more
			}
		}
		return lines
	}
	layoutLabel := func() string {
		return ansi.Truncate(" "+layoutLabelStyle.Render("Layout (↑/↓):"), width, "…")
	}

	var body string
	if stacked {
		// Stacked layout for narrow or short terminals: host list, session
		// name row, then the layout list. Very short terminals scroll the
		// layout list around the cursor and drop the host list first.
		layoutRows := min(len(m.layouts), max(bodyAvailable-2, 1))
		startLayout := 0
		if m.cursor >= layoutRows {
			startLayout = m.cursor - layoutRows + 1
		}
		if startLayout+layoutRows > len(m.layouts) {
			startLayout = max(len(m.layouts)-layoutRows, 0)
		}
		hostBudget := bodyAvailable - 2 - layoutRows
		m.nameInput.Width = max(8, width-13)
		left := hostLines(hostBudget, hostBudget, max(width-8, 8))
		sessionRow := inlineFormRow(m.styles, width, 9, "Session:", m.nameFocused, m.nameInput.View())
		lines := append([]string{}, left...)
		lines = append(lines, sessionRow, layoutLabel())
		descWidth := max(width-24, 10)
		for i := startLayout; i < startLayout+layoutRows; i++ {
			lines = append(lines, layoutLine(m.layouts[i], i == m.cursor, descWidth, width))
		}
		body = lipgloss.JoinVertical(lipgloss.Left, lines...)
	} else {
		// Side-by-side layout for wide terminals.
		leftWidth := max(22, width/3)
		rightWidth := width - leftWidth - 4
		if rightWidth < 24 {
			rightWidth = 24
		}
		maxHosts := bodyAvailable - 1 // minus the header line
		if maxHosts < 1 {
			maxHosts = 1
		}
		if len(m.hosts) > maxHosts && maxHosts > 1 {
			maxHosts--
		}
		left := hostLines(maxHosts, bodyAvailable, max(leftWidth-4, 8))
		m.nameInput.Width = max(8, rightWidth-13)
		right := []string{
			inlineFormRow(m.styles, rightWidth, 9, "Session:", m.nameFocused, m.nameInput.View()),
			layoutLabel(),
		}
		descWidth := max(rightWidth-24, 10)
		for i, info := range m.layouts {
			right = append(right, layoutLine(info, i == m.cursor, descWidth, rightWidth))
		}
		var rows []string
		count := max(len(left), len(right))
		for i := 0; i < count; i++ {
			leftLine := ""
			if i < len(left) {
				leftLine = left[i]
			}
			rightLine := ""
			if i < len(right) {
				rightLine = right[i]
			}
			rows = append(rows, padANSI(leftLine, leftWidth)+"    "+rightLine)
		}
		body = lipgloss.JoinVertical(lipgloss.Left, rows...)
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB", "name/layout"),
		keyHint(m.styles, "ENTER", "create"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.StatusCount.Render(layoutDisplayName(m.layouts[m.cursor].Layout)))

	parts := []string{top, crumb, body}
	if showPreview {
		preview := []string{" " + m.styles.Label.Render("Preview:")}
		preview = append(preview, renderLayoutPreview(m.layouts[m.cursor].Layout)...)
		parts = append(parts, lipgloss.JoinVertical(lipgloss.Left, preview...))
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

package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type helpModel struct {
	styles Styles
	width  int
	height int
	offset int
}

// helpCloseMsg is sent when the help window is closed
type helpCloseMsg struct{}

type helpEntry struct {
	key  string
	desc string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

var helpSections = []helpSection{
	{
		title: "NAVIGATION & CONNECTION",
		entries: []helpEntry{
			{"1/2/3", "switch between hosts, groups and recent"},
			{"←/→", "cycle through the three views"},
			{"Enter", "connect to the selected host"},
			{"↑/↓", "move selection (Ctrl+P/N in search)"},
			{"PgUp/Dn", "scroll host table by page"},
			{"i", "show host information"},
			{"/", "filter the current list (regex, space-separated)"},
			{"Tab", "switch between filter and table"},
			{"Space", "mark host for a tmux session"},
			{"t", "open marked hosts in tmux"},
			{"Ctrl+T", "open the tmux picker from search too"},
			{"R", "reopen a recent tmux session"},
			{"g", "open saved host groups"},
			{"G", "create a group from marked hosts"},
			{"Ctrl+A", "mark all listed hosts"},
			{"Ctrl+X", "clear all marks"},
		},
	},
	{
		title: "JUMP & GITHUB SYNC",
		entries: []helpEntry{
			{"J", "jump server / travel mode (-J)"},
			{"B", "bulk assign or clear ProxyJump"},
			{"S", "GitHub repo config sync (pull/push)"},
		},
	},
	{
		title: "HOST MANAGEMENT",
		entries: []helpEntry{
			{"a", "add new host (Ctrl+B jump tag, Ctrl+P/N jump)"},
			{"e", "edit selected host"},
			{"m", "move host to another config"},
			{"d", "delete selected host"},
		},
	},
	{
		title: "ADVANCED",
		entries: []helpEntry{
			{"p", "ping all hosts"},
			{"H", "toggle hidden hosts visibility"},
			{"f", "set up port forwarding"},
			{"s", "cycle sort modes"},
			{"n", "sort by name"},
			{"r", "sort by recent connection"},
		},
	},
	{
		title: "SYSTEM",
		entries: []helpEntry{
			{"h/?", "show this help"},
			{"q", "quit application"},
			{"Esc", "clear search / go back"},
		},
	},
}

// NewHelpForm creates a new help form model
func NewHelpForm(styles Styles, width, height int) *helpModel {
	return &helpModel{
		styles: styles,
		width:  width,
		height: height,
	}
}

func (m *helpModel) Init() tea.Cmd {
	return nil
}

func (m *helpModel) pageSize() int {
	height := m.height
	if height <= 0 {
		height = 24
	}
	page := height - 3
	if page < 1 {
		page = 1
	}
	return page
}

func (m *helpModel) Update(msg tea.Msg) (*helpModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "q", "h", "enter", "ctrl+c":
			return m, func() tea.Msg { return helpCloseMsg{} }
		case "up", "k", "ctrl+p":
			if m.offset > 0 {
				m.offset--
			}
		case "down", "j", "ctrl+n":
			m.offset++
		case "pgup", "b":
			m.offset -= m.pageSize()
			if m.offset < 0 {
				m.offset = 0
			}
		case "pgdown", "f", " ":
			m.offset += m.pageSize()
		case "home", "g":
			m.offset = 0
		case "end", "G":
			m.offset = 1 << 20
		}
	}
	return m, nil
}

// padRight pads an ANSI string to exactly width cells, truncating if needed.
func padRight(text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = ansi.Truncate(text, width, "…")
	return lipgloss.NewStyle().Width(width).Render(text)
}

func (m *helpModel) sectionColumn(sections []helpSection) []string {
	var lines []string
	for i, section := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, m.styles.FocusedLabel.Render(section.title))
		for _, entry := range section.entries {
			key := m.styles.StatusKey.Render(fmt.Sprintf("%-6s", entry.key))
			lines = append(lines, key+" "+m.styles.HelpText.Render(entry.desc))
		}
	}
	return lines
}

// helpRows renders the help text into aligned rows for the current width.
func (m *helpModel) helpRows(width int) []string {
	var columns [][]helpSection
	switch {
	case width >= 110:
		columns = [][]helpSection{
			{helpSections[0]},
			{helpSections[1], helpSections[2]},
			{helpSections[3], helpSections[4]},
		}
	case width >= 68:
		columns = [][]helpSection{
			{helpSections[0], helpSections[1]},
			{helpSections[2], helpSections[3], helpSections[4]},
		}
	default:
		columns = [][]helpSection{{helpSections[0], helpSections[1], helpSections[2], helpSections[3], helpSections[4]}}
	}

	const gap = 2
	colWidth := (width - gap*(len(columns)-1)) / len(columns)
	if colWidth < 10 {
		colWidth = 10
	}

	rendered := make([][]string, len(columns))
	maxLines := 0
	for i, sections := range columns {
		rendered[i] = m.sectionColumn(sections)
		if len(rendered[i]) > maxLines {
			maxLines = len(rendered[i])
		}
	}

	rows := make([]string, maxLines)
	for i := 0; i < maxLines; i++ {
		parts := make([]string, len(columns))
		for j := range columns {
			line := ""
			if i < len(rendered[j]) {
				line = rendered[j][i]
			}
			parts[j] = padRight(line, colWidth)
		}
		rows[i] = strings.TrimRight(strings.Join(parts, strings.Repeat(" ", gap)), " ")
	}
	return rows
}

func (m *helpModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	top := renderTopBar(m.styles, width, "help", "")
	crumb := renderBreadcrumb(m.styles, width, "Help", "keyboard shortcuts")

	rows := m.helpRows(width)
	page := m.pageSize()
	maxOffset := max(len(rows)-page, 0)
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
	end := m.offset + page
	if end > len(rows) {
		end = len(rows)
	}

	body := strings.Join(rows[m.offset:end], "\n")

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "↑/↓", "scroll"),
		keyHint(m.styles, "ESC", "close"),
	}, "  ")
	footerRight := m.styles.StatusCount.Render(fmt.Sprintf("%d lines", len(rows)))
	if maxOffset > 0 {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "↑/↓", "scroll"),
			keyHint(m.styles, "PGUP/PGDN", "page"),
			keyHint(m.styles, "ESC", "close"),
		}, "  ")
		footerRight = m.styles.StatusCount.Render(fmt.Sprintf("%d-%d of %d", m.offset+1, end, len(rows)))
	}
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	content := lipgloss.JoinVertical(lipgloss.Left, top, crumb, body)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

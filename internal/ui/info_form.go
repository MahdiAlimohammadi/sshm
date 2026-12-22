package ui

import (
	"fmt"
	"github.com/Gu1llaum-3/sshm/internal/config"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type infoFormModel struct {
	host       *config.SSHHost
	styles     Styles
	width      int
	height     int
	configFile string
	hostName   string
	offset     int
}

// Messages for communication with parent model
type infoFormEditMsg struct {
	hostName string
}

type infoFormCancelMsg struct{}

// NewInfoForm creates a new info form model for displaying host details in read-only mode
func NewInfoForm(hostName string, styles Styles, width, height int, configFile string) (*infoFormModel, error) {
	// Get the existing host configuration
	var host *config.SSHHost
	var err error

	if configFile != "" {
		host, err = config.GetSSHHostFromFile(hostName, configFile)
	} else {
		host, err = config.GetSSHHost(hostName)
	}

	if err != nil {
		return nil, err
	}

	return &infoFormModel{
		host:       host,
		hostName:   hostName,
		configFile: configFile,
		styles:     styles,
		width:      width,
		height:     height,
	}, nil
}

func (m *infoFormModel) Init() tea.Cmd {
	return nil
}

func (m *infoFormModel) Update(msg tea.Msg) (*infoFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			return m, func() tea.Msg { return infoFormCancelMsg{} }

		case "e", "enter":
			// Switch to edit mode
			return m, func() tea.Msg { return infoFormEditMsg{hostName: m.hostName} }

		case "up", "k":
			if m.offset > 0 {
				m.offset--
			}
		case "down", "j":
			m.offset++
		case "pgup":
			m.offset = max(m.offset-5, 0)
		case "pgdown":
			m.offset += 5
		case "home", "g":
			m.offset = 0
		}
	}

	return m, nil
}

func (m *infoFormModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	configLabel := m.configFile
	if configLabel == "" {
		configLabel = m.host.SourceFile
	}
	if configLabel == "" {
		configLabel = "~/.ssh/config"
	} else {
		configLabel = formatConfigFile(configLabel)
	}

	top := renderTopBar(m.styles, width, "host", configLabel)
	crumb := renderBreadcrumb(m.styles, width, m.host.Name, "host details")

	labelWidth := min(16, max(14, width/4))
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(K9sBlue)).Bold(true)
	valueStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(K9sText))
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(K9sMuted))

	sections := []struct {
		label string
		value string
	}{
		{"Host Name", m.host.Name},
		{"Config File", formatConfigFile(m.host.SourceFile)},
		{"Hostname/IP", m.host.Hostname},
		{"User", formatOptionalValue(m.host.User)},
		{"Port", formatOptionalValue(m.host.Port)},
		{"Identity File", formatIdentities(m.host.Identity, m.host.ExtraIdentities)},
		{"ProxyJump", formatOptionalValue(m.host.ProxyJump)},
		{"ProxyCommand", formatOptionalValue(m.host.ProxyCommand)},
		{"SSH Options", formatSSHOptions(m.host.Options)},
		{"Tags", formatTags(m.host.EffectiveTags())},
	}

	var lines []string
	for _, section := range sections {
		valueWidth := max(width-labelWidth-4, 8)
		parts := wrapText(section.value, valueWidth)
		for i, part := range parts {
			label := ""
			if i == 0 {
				label = labelStyle.Render(padRightText(section.label+":", labelWidth))
			} else {
				label = strings.Repeat(" ", labelWidth)
			}
			style := valueStyle
			if part == "Not set" {
				style = mutedStyle
			}
			lines = append(lines, " "+label+" "+style.Render(part))
		}
	}

	visible := height - 4 // top bar, breadcrumb, status bar, margin
	if visible < 1 {
		visible = 1
	}
	maxOffset := max(len(lines)-visible, 0)
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
	end := m.offset + visible
	if end > len(lines) {
		end = len(lines)
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "e/ENTER", "edit"),
		keyHint(m.styles, "ESC", "back"),
	}, "  ")
	if maxOffset > 0 {
		footerLeft = strings.Join([]string{
			keyHint(m.styles, "↑/↓", "scroll"),
			keyHint(m.styles, "e", "edit"),
			keyHint(m.styles, "ESC", "back"),
		}, "  ")
	}
	footerRight := m.styles.StatusCount.Render(fmt.Sprintf("%d/%d", m.offset+1, len(lines)))
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	content := lipgloss.JoinVertical(lipgloss.Left, append([]string{top, crumb}, lines[m.offset:end]...)...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

// padRightText pads plain text with spaces to width cells.
func padRightText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = truncateText(text, width)
	if pad := width - lipgloss.Width(text); pad > 0 {
		text += strings.Repeat(" ", pad)
	}
	return text
}

// Helper functions for formatting values

func formatOptionalValue(value string) string {
	if value == "" {
		return "Not set"
	}
	return value
}

// formatIdentities lists the main key then the extra ones, one per line
func formatIdentities(identity string, extra []string) string {
	if len(extra) == 0 {
		return formatOptionalValue(identity)
	}
	return strings.Join(append([]string{formatOptionalValue(identity)}, extra...), "\n")
}

func formatSSHOptions(options string) string {
	if options == "" {
		return "Not set"
	}
	return options
}

func formatTags(tags []string) string {
	if len(tags) == 0 {
		return "Not set"
	}
	return strings.Join(tags, ", ")
}

// Standalone wrapper for info form (for testing or standalone use)
type standaloneInfoForm struct {
	*infoFormModel
}

func (m standaloneInfoForm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case infoFormCancelMsg:
		return m, tea.Quit
	case infoFormEditMsg:
		// For standalone mode, just quit - parent should handle edit transition
		return m, tea.Quit
	}

	newForm, cmd := m.infoFormModel.Update(msg)
	m.infoFormModel = newForm
	return m, cmd
}

// RunInfoForm provides a standalone info form for testing
func RunInfoForm(hostName string, configFile string) error {
	styles := NewStyles(80)
	infoForm, err := NewInfoForm(hostName, styles, 80, 24, configFile)
	if err != nil {
		return err
	}
	m := standaloneInfoForm{infoForm}

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

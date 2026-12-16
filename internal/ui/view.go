package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// View renders the complete user interface
func (m Model) View() string {
	if !m.ready {
		return "Loading..."
	}

	// Handle different view modes
	switch m.viewMode {
	case ViewAdd:
		if m.addForm != nil {
			return m.addForm.View()
		}
	case ViewEdit:
		if m.editForm != nil {
			return m.editForm.View()
		}
	case ViewMove:
		if m.moveForm != nil {
			return m.moveForm.View()
		}
	case ViewInfo:
		if m.infoForm != nil {
			return m.infoForm.View()
		}
	case ViewPortForward:
		if m.portForwardForm != nil {
			return m.portForwardForm.View()
		}
	case ViewHelp:
		if m.helpForm != nil {
			return m.helpForm.View()
		}
	case ViewFileSelector:
		if m.fileSelectorForm != nil {
			return m.fileSelectorForm.View()
		}
	case ViewTmux:
		if m.tmuxForm != nil {
			return m.tmuxForm.View()
		}
	case ViewRecent:
		if m.recentForm != nil {
			return m.recentForm.View()
		}
	case ViewGroups:
		if m.groupsForm != nil {
			return m.groupsForm.View()
		}
	case ViewGroupForm:
		if m.groupForm != nil {
			return m.groupForm.View()
		}
	case ViewList:
		return m.renderListView()
	}

	return m.renderListView()
}

// renderListView renders the main k9s-style dashboard.
func (m Model) renderListView() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	hosts := m.filteredHosts
	if hosts == nil {
		hosts = m.hosts
	}

	top := renderTopBar(m.styles, width, m.contextLabel(), m.versionLabel())

	info := []string{fmt.Sprintf("%d/%d hosts", len(hosts), len(m.hosts))}
	if m.showHidden {
		info = append(info, "hidden shown")
	}
	if len(m.selectedHosts) > 0 {
		info = append(info, fmt.Sprintf("%d marked", len(m.selectedHosts)))
	}
	crumb := renderBreadcrumb(m.styles, width, "Hosts", strings.Join(info, " · "))

	extra := []string{}
	if m.updateInfo != nil && m.updateInfo.Available {
		extra = append(extra, m.styles.SortInfo.Render(fmt.Sprintf(
			"  🚀 update available: %s → %s", m.updateInfo.CurrentVer, m.updateInfo.LatestVer)))
	}
	if m.showingError && m.errorMessage != "" {
		extra = append(extra, m.styles.ErrorText.Render("  ✖ "+m.errorMessage))
	}

	filter := m.renderFilterBar(width)

	table := m.table.View()
	if m.searchMode {
		table = m.styles.TableUnfocused.Render(table)
	} else {
		table = m.styles.TableFocused.Render(table)
	}

	footerLeft := m.listFooterKeys()
	footerRight := m.styles.StatusCount.Render(fmt.Sprintf("%d hosts", len(hosts)))
	if len(hosts) > 0 {
		footerRight = m.styles.StatusCount.Render(fmt.Sprintf("%d/%d", m.table.Cursor()+1, len(hosts)))
		if len(m.selectedHosts) > 0 {
			footerRight += m.styles.StatusHint.Render(fmt.Sprintf("  %d marked", len(m.selectedHosts)))
		}
	}
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	parts := []string{top, crumb, filter}
	parts = append(parts, extra...)
	parts = append(parts, table)
	content := lipgloss.JoinVertical(lipgloss.Left, parts...)
	content = pinFooter(content, footer, height)

	view := m.styles.App.Width(width).Height(height).Render(content)
	if m.deleteMode {
		return m.renderDeleteOverlay(width, height)
	}
	return view
}

func (m Model) contextLabel() string {
	if m.configFile != "" {
		return formatConfigFile(m.configFile)
	}
	return "~/.ssh/config"
}

func (m Model) versionLabel() string {
	label := m.currentVersion
	if m.updateInfo != nil && m.updateInfo.Available {
		label = fmt.Sprintf("%s → %s", m.updateInfo.CurrentVer, m.updateInfo.LatestVer)
	}
	return label
}

func (m Model) renderFilterBar(width int) string {
	prompt := "/ "
	style := m.styles.SearchUnfocused
	if m.searchMode {
		prompt = "> "
		style = m.styles.SearchFocused
	}
	content := prompt + m.searchInput.View()
	if !m.searchMode && m.searchInput.Value() == "" {
		content = prompt + m.styles.HelpText.Render("filter hosts (regex ok)")
	}
	return renderBar(style, width, content, "")
}

func (m Model) listFooterKeys() string {
	if m.deleteMode {
		return m.styles.ErrorText.Render("DELETE MODE") + "  " +
			keyHint(m.styles, "ENTER", "confirm") + "  " + keyHint(m.styles, "ESC", "cancel")
	}
	if m.searchMode {
		return strings.Join([]string{
			keyHint(m.styles, "ENTER", "connect"),
			keyHint(m.styles, "CTRL+T", "tmux"),
			keyHint(m.styles, "TAB", "table"),
			keyHint(m.styles, "ESC", "clear/quit"),
		}, "  ")
	}
	return strings.Join([]string{
		keyHint(m.styles, "SPACE", "mark"),
		keyHint(m.styles, "ENTER", "connect"),
		keyHint(m.styles, "t", "tmux"),
		keyHint(m.styles, "g", "groups"),
		keyHint(m.styles, "R", "recent"),
		keyHint(m.styles, "?", "help"),
	}, "  ")
}

// renderDeleteOverlay draws the delete confirmation over the dashboard frame.
func (m Model) renderDeleteOverlay(width, height int) string {
	top := renderTopBar(m.styles, width, m.contextLabel(), m.versionLabel())
	crumb := renderBreadcrumb(m.styles, width, "Hosts › Delete host", "confirmation required")

	bodyHeight := height - 3
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	centered := lipgloss.Place(width, bodyHeight, lipgloss.Center, lipgloss.Center, m.renderDeleteConfirmation(width, bodyHeight))

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "ENTER", "confirm"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft,
		m.styles.ErrorText.Render("DELETE MODE"))

	content := lipgloss.JoinVertical(lipgloss.Left, top, crumb, centered)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

// renderDeleteConfirmation renders a clean delete confirmation dialog. It is
// capped to the terminal width and wraps long host names so it never overflows.
// On short terminals it drops the decorative blank lines and vertical padding
// so the confirmation still fits above the footer.
func (m Model) renderDeleteConfirmation(termWidth, maxHeight int) string {
	// Remove emojis (uncertain width depending on terminal) to stabilize the frame
	title := "DELETE SSH HOST"
	hostName := ""
	if m.deleteHost != nil {
		hostName = m.deleteHost.Name
	}
	question := fmt.Sprintf("Are you sure you want to delete host '%s'?", hostName)
	action := "This action cannot be undone."
	help := "Enter: confirm • Esc: cancel"

	compact := maxHeight > 0 && maxHeight < 12

	// Individual styles (do not affect width via internal centering)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(K9sRed))
	questionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(K9sText))
	actionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(K9sYellow))
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(K9sMuted))

	// Content width = total width - border (2) - horizontal padding (4) - margin.
	maxw := 40
	for _, text := range []string{title, question, action, help} {
		if w := lipgloss.Width(text); w > maxw {
			maxw = w
		}
	}
	if termWidth > 0 {
		limit := termWidth - 8
		if limit < 1 {
			limit = 1
		}
		if maxw > limit {
			maxw = limit
		}
	}
	if maxw < 1 {
		maxw = 1
	}

	padLine := lipgloss.NewStyle().Width(maxw)

	type dialogLine struct {
		style lipgloss.Style
		text  string
	}
	makeSection := func(style lipgloss.Style, text string) []dialogLine {
		parts := wrapText(text, maxw)
		lines := make([]dialogLine, len(parts))
		for i, part := range parts {
			lines[i] = dialogLine{style: style, text: part}
		}
		return lines
	}

	sections := [][]dialogLine{
		makeSection(titleStyle, title),
		makeSection(questionStyle, question),
		makeSection(actionStyle, action),
		makeSection(helpStyle, help),
	}

	// Fit the dialog into the available height: first drop decorative blank
	// lines, then less important sections, then clamp the question itself.
	if maxHeight > 0 {
		overhead := 2 // rounded border
		if !compact {
			overhead += 2 // vertical padding
		}
		budget := maxHeight - overhead
		if budget < 1 {
			budget = 1
		}
		includeBlanks := !compact
		for {
			total := 0
			for _, section := range sections {
				total += len(section)
			}
			if includeBlanks && len(sections) > 1 {
				total += len(sections) - 1
			}
			if total <= budget {
				break
			}
			if includeBlanks {
				includeBlanks = false
				continue
			}
			if len(sections) > 1 {
				sections = sections[:len(sections)-1]
				continue
			}
			if len(sections) == 1 && len(sections[0]) > budget {
				sections[0] = sections[0][:budget]
				last := &sections[0][len(sections[0])-1]
				last.text = truncateText(last.text, maxw)
			}
			break
		}

		var flat []dialogLine
		for i, section := range sections {
			if i > 0 && includeBlanks {
				flat = append(flat, dialogLine{})
			}
			flat = append(flat, section...)
		}
		out := make([]string, len(flat))
		for i, line := range flat {
			if line.style.Value() == "" && line.text == "" {
				out[i] = strings.Repeat(" ", maxw)
				continue
			}
			out[i] = line.style.Render(padLine.Render(line.text))
		}
		return buildDeleteBox(strings.Join(out, "\n"), compact)
	}

	var out []string
	add := func(style lipgloss.Style, text string) {
		for _, part := range wrapText(text, maxw) {
			out = append(out, style.Render(padLine.Render(part)))
		}
	}
	add(titleStyle, title)
	out = append(out, strings.Repeat(" ", maxw))
	add(questionStyle, question)
	out = append(out, strings.Repeat(" ", maxw))
	add(actionStyle, action)
	out = append(out, strings.Repeat(" ", maxw))
	add(helpStyle, help)
	return buildDeleteBox(strings.Join(out, "\n"), compact)
}

// buildDeleteBox wraps the confirmation text in the red k9s-styled box.
func buildDeleteBox(raw string, compact bool) string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(K9sRed)).
		Background(lipgloss.Color(K9sPanel))
	if compact {
		box = box.Padding(0, 2)
	} else {
		box = box.Padding(1, 2)
	}
	return box.Render(raw)
}

// renderUpdateNotification renders the update notification banner
func (m Model) renderUpdateNotification() string {
	if m.updateInfo == nil || !m.updateInfo.Available {
		return ""
	}

	// Create the notification message
	message := fmt.Sprintf("🚀 Update available: %s → %s",
		m.updateInfo.CurrentVer,
		m.updateInfo.LatestVer)

	// Add release URL if available
	if m.updateInfo.ReleaseURL != "" {
		message += fmt.Sprintf(" • View release: %s", m.updateInfo.ReleaseURL)
	}

	// Style the notification with a bright color to make it stand out
	notificationStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00FF00")). // Bright green
		Bold(true).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#00AA00")) // Darker green border

	return notificationStyle.Render(message)
}

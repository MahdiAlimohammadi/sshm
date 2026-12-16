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
	return renderBar(style, width, prompt+m.searchInput.View(), "")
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

// renderDeleteOverlay draws the delete confirmation over the dashboard.
func (m Model) renderDeleteOverlay(width, height int) string {
	confirmation := m.renderDeleteConfirmation()
	centered := lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, confirmation)
	return m.styles.App.Width(width).Height(height).Render(centered)
}

// renderDeleteConfirmation renders a clean delete confirmation dialog
func (m Model) renderDeleteConfirmation() string {
	// Remove emojis (uncertain width depending on terminal) to stabilize the frame
	title := "DELETE SSH HOST"
	hostName := ""
	if m.deleteHost != nil {
		hostName = m.deleteHost.Name
	}
	question := fmt.Sprintf("Are you sure you want to delete host '%s'?", hostName)
	action := "This action cannot be undone."
	help := "Enter: confirm • Esc: cancel"

	// Individual styles (do not affect width via internal centering)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	questionStyle := lipgloss.NewStyle()
	actionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	lines := []string{
		titleStyle.Render(title),
		"",
		questionStyle.Render(question),
		"",
		actionStyle.Render(action),
		"",
		helpStyle.Render(help),
	}

	// Compute the real maximum width (ANSI-safe via lipgloss.Width)
	maxw := 0
	for _, ln := range lines {
		w := lipgloss.Width(ln)
		if w > maxw {
			maxw = w
		}
	}
	// Minimal width for aesthetics
	if maxw < 40 {
		maxw = 40
	}

	// Build the raw text block (without centering) then apply the container style
	raw := strings.Join(lines, "\n")

	// Container style: wider horizontal padding, stable border
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("196")).
		PaddingTop(1).PaddingBottom(1).PaddingLeft(2).PaddingRight(2).
		Width(maxw + 4) // +4 = internal margin (2 spaces of left/right padding)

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

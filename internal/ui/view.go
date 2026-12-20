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
	case ViewRecent, ViewGroups:
		// The saved groups and recent sessions live inside the dashboard shell
		// so the section rail stays visible while switching pillars.
		return m.renderListView()
	case ViewGroupForm:
		if m.groupForm != nil {
			return m.groupForm.View()
		}
	case ViewJump:
		if m.jumpForm != nil {
			return m.jumpForm.View()
		}
	case ViewSync:
		if m.syncForm != nil {
			return m.syncForm.View()
		}
	case ViewList:
		return m.renderListView()
	}

	return m.renderListView()
}

// renderListView renders the top-level dashboard: a section rail on wide
// terminals (Hosts / Groups / Recent) and a compact tab bar on narrow ones.
func (m Model) renderListView() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	top := renderTopBar(m.styles, width, m.contextLabel(), m.versionLabel())
	title, info := m.dashboardBreadcrumb()
	crumb := renderBreadcrumb(m.styles, width, title, info)
	footer := m.dashboardFooter(width)

	// On normal-height terminals frame the body with subtle horizontal rules
	// so the header, workspace and status bar read as distinct spaces. Short
	// terminals spend every row on content instead.
	showRules := height >= 18
	reserved := 3 // top bar, breadcrumb, status bar
	if showRules {
		reserved += 2 // rules above and below the body
	}
	bodyHeight := height - reserved
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	var body string
	if width >= 74 {
		sidebarWidth := min(24, max(18, width/5))
		contentWidth := width - sidebarWidth - 1
		if contentWidth >= 20 {
			left := m.renderSidebar(sidebarWidth, bodyHeight)
			right := m.renderDashboardPane(contentWidth, bodyHeight)
			rows := make([]string, bodyHeight)
			sep := m.styles.HelpText.Render("│")
			for i := 0; i < bodyHeight; i++ {
				rows[i] = left[i] + sep + right[i]
			}
			body = strings.Join(rows, "\n")
		}
	}
	if body == "" {
		tabs := m.renderSectionTabs(width)
		paneHeight := bodyHeight - 1
		if paneHeight < 1 {
			paneHeight = 1
		}
		pane := m.renderDashboardPane(width, paneHeight)
		body = lipgloss.JoinVertical(lipgloss.Left, append([]string{tabs}, pane...)...)
	}

	var content string
	if showRules {
		rule := renderRule(width)
		content = lipgloss.JoinVertical(lipgloss.Left, top, crumb, rule, body, rule)
	} else {
		content = lipgloss.JoinVertical(lipgloss.Left, top, crumb, body)
	}
	content = pinFooter(content, footer, height)
	view := m.styles.App.Width(width).Height(height).Render(content)
	if m.deleteMode {
		return m.renderDeleteOverlay(width, height)
	}
	return view
}

// dashboardBreadcrumb returns the title and contextual counters for the active
// dashboard section.
func (m Model) dashboardBreadcrumb() (string, string) {
	switch m.viewMode {
	case ViewGroups:
		total, shown, filtering, message := 0, 0, false, ""
		if m.groupsForm != nil {
			total = len(m.groupsForm.all)
			shown = len(m.groupsForm.groups)
			filtering = m.groupsForm.hasFilter()
			message = m.groupsForm.message
		} else if m.groupStore != nil {
			total = len(m.groupStore.List())
			shown = total
		}
		info := plural(total, "group")
		if filtering && shown != total {
			info = fmt.Sprintf("%d/%d groups", shown, total)
		}
		if message != "" {
			info += " · " + message
		}
		return "Groups", info
	case ViewRecent:
		total, shown, filtering := 0, 0, false
		if m.recentForm != nil {
			total = len(m.recentForm.all)
			shown = len(m.recentForm.sessions)
			filtering = m.recentForm.hasFilter()
		} else if m.recentStore != nil {
			total = len(m.recentStore.List())
			shown = total
		}
		info := plural(total, "session") + " saved"
		if filtering && shown != total {
			info = fmt.Sprintf("%d/%d sessions", shown, total)
		}
		return "Recent tmux sessions", info
	default:
		hosts := m.filteredHosts
		if hosts == nil {
			hosts = m.hosts
		}
		info := []string{fmt.Sprintf("%d/%d hosts", len(hosts), len(m.hosts))}
		if m.pingManager != nil && len(hosts) > 0 {
			names := make([]string, len(hosts))
			for i, h := range hosts {
				names[i] = h.Name
			}
			online, offline, connecting := m.pingManager.SummaryCounts(names)
			if connecting > 0 {
				info = append(info, fmt.Sprintf("%d up · checking %d", online, connecting))
			} else if online > 0 || offline > 0 {
				info = append(info, fmt.Sprintf("%d up · %d down", online, offline))
			}
		}
		if m.travelJump != "" {
			info = append(info, "✈ via "+m.travelJump)
		}
		if m.showHidden {
			info = append(info, "hidden shown")
		}
		if len(m.selectedHosts) > 0 {
			info = append(info, fmt.Sprintf("%d marked", len(m.selectedHosts)))
		}
		return "Hosts", strings.Join(info, " · ")
	}
}

// dashboardFooter renders the status bar for the active dashboard section.
func (m Model) dashboardFooter(width int) string {
	var left, right string
	switch m.viewMode {
	case ViewGroups:
		total, shown := 0, 0
		if m.groupsForm != nil {
			total = len(m.groupsForm.all)
			shown = len(m.groupsForm.groups)
		} else if m.groupStore != nil {
			total = len(m.groupStore.List())
			shown = total
		}
		countLabel := plural(shown, "group")
		if m.groupsForm != nil && m.groupsForm.hasFilter() && shown != total {
			countLabel = fmt.Sprintf("%d/%d groups", shown, total)
		}
		right = m.styles.StatusCount.Render(countLabel)
		if m.groupsForm != nil && m.groupsForm.confirmDelete != "" {
			left = m.styles.ErrorText.Render(fmt.Sprintf("Delete group %q? y/N", m.groupsForm.confirmDelete))
			right = m.styles.ErrorText.Render("DELETE MODE")
		} else if m.groupsForm != nil && m.groupsForm.filtering {
			left = strings.Join([]string{
				keyHint(m.styles, "ENTER", "tmux"),
				keyHint(m.styles, "TAB", "done"),
				keyHint(m.styles, "ESC", "clear"),
			}, "  ")
		} else {
			left = strings.Join([]string{
				keyHint(m.styles, "ENTER", "tmux"),
				keyHint(m.styles, "/", "filter"),
				keyHint(m.styles, "e", "edit"),
				keyHint(m.styles, "a", "new"),
				keyHint(m.styles, "d", "del"),
				keyHint(m.styles, "1", "hosts"),
				keyHint(m.styles, "3", "recent"),
			}, "  ")
		}
	case ViewRecent:
		total, shown := 0, 0
		if m.recentForm != nil {
			total = len(m.recentForm.all)
			shown = len(m.recentForm.sessions)
		} else if m.recentStore != nil {
			total = len(m.recentStore.List())
			shown = total
		}
		countLabel := plural(shown, "session")
		if m.recentForm != nil && m.recentForm.hasFilter() && shown != total {
			countLabel = fmt.Sprintf("%d/%d sessions", shown, total)
		}
		if m.recentForm != nil && m.recentForm.filtering {
			left = strings.Join([]string{
				keyHint(m.styles, "ENTER", "reopen"),
				keyHint(m.styles, "TAB", "done"),
				keyHint(m.styles, "ESC", "clear"),
			}, "  ")
		} else {
			left = strings.Join([]string{
				keyHint(m.styles, "ENTER", "reopen"),
				keyHint(m.styles, "/", "filter"),
				keyHint(m.styles, "1", "hosts"),
				keyHint(m.styles, "2", "groups"),
			}, "  ")
		}
		right = m.styles.StatusCount.Render(countLabel)
	default:
		left = m.listFooterKeys()
		hosts := m.filteredHosts
		if hosts == nil {
			hosts = m.hosts
		}
		right = m.styles.StatusCount.Render(fmt.Sprintf("%d hosts", len(hosts)))
		if len(hosts) > 0 {
			pos := max(m.table.Cursor(), 0) + 1
			right = m.styles.StatusCount.Render(fmt.Sprintf("%d/%d", pos, len(hosts)))
			if len(m.selectedHosts) > 0 {
				right += m.styles.StatusHint.Render(fmt.Sprintf("  %d marked", len(m.selectedHosts)))
			}
		}
	}
	return renderStatusBar(m.styles, width, left, right)
}

// renderDashboardPane renders the main content pane for the active section.
func (m Model) renderDashboardPane(width, height int) []string {
	var lines []string
	switch m.viewMode {
	case ViewGroups:
		lines = m.renderGroupsPane(width, height)
	case ViewRecent:
		lines = m.renderRecentPane(width, height)
	default:
		lines = m.renderHostsPane(width, height)
	}
	return fitPaneLines(lines, width, height)
}

func (m Model) renderHostsPane(width, height int) []string {
	lines := []string{m.renderFilterBar(width)}
	if m.updateInfo != nil && m.updateInfo.Available {
		lines = append(lines, truncateANSI(m.styles.SortInfo.Render(fmt.Sprintf(
			"  🚀 update available: %s → %s", m.updateInfo.CurrentVer, m.updateInfo.LatestVer)), width))
	}
	if m.showingError && m.errorMessage != "" {
		lines = append(lines, truncateANSI(m.styles.ErrorText.Render("  ✖ "+m.errorMessage), width))
	}

	available := height - len(lines)
	if available < 2 {
		available = 2
	}
	rows := m.table.Rows()
	tableHeight := available
	if len(rows)+2 < tableHeight {
		tableHeight = len(rows) + 2
	}
	if tableHeight < 2 {
		tableHeight = 2
	}

	var tableView string
	if m.tablePaneW == width && m.tablePaneH == tableHeight {
		// Fast path: table columns, height, and width were already computed on update.
		tableView = m.table.View()
	} else {
		// Fallback for callers/tests that change dimensions directly without WindowSizeMsg.
		table := m
		table.updateTableColumnsForWidth(width)
		table.table.SetHeight(tableHeight)
		table.table.SetWidth(width)
		tableView = table.table.View()
	}
	if m.searchMode {
		tableView = m.styles.TableUnfocused.Render(tableView)
	} else {
		tableView = m.styles.TableFocused.Render(tableView)
	}
	lines = append(lines, strings.Split(tableView, "\n")...)
	return lines
}

func (m Model) renderGroupsPane(width, height int) []string {
	if m.groupsForm != nil {
		return m.groupsForm.renderPanel(width, height)
	}
	if m.groupStore == nil {
		return []string{m.styles.HelpText.Render("  Groups are not available.")}
	}
	form := NewGroupsForm(m.groupStore.List(), m.styles, width, height)
	return form.renderPanel(width, height)
}

func (m Model) renderRecentPane(width, height int) []string {
	if m.recentForm != nil {
		return m.recentForm.renderPanel(width, height)
	}
	if m.recentStore == nil {
		return []string{m.styles.HelpText.Render("  Recent tmux sessions are not available.")}
	}
	form := NewRecentForm(m.recentStore.List(), m.styles, width, height)
	return form.renderPanel(width, height)
}

// renderSidebar draws the three top-level sections as a left rail.
func (m Model) renderSidebar(width, height int) []string {
	panel := lipgloss.NewStyle().
		Background(lipgloss.Color(K9sPanel)).
		Foreground(lipgloss.Color(K9sText)).
		Width(width)
	titleStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(K9sPanel)).
		Foreground(lipgloss.Color(K9sMuted)).
		Bold(true).
		Width(width)

	hostCount, groupCount, recentCount := m.sectionCounts()
	entries := []struct {
		key   string
		label string
		count int
		mode  ViewMode
	}{
		{"1", "HOSTS", hostCount, ViewList},
		{"2", "GROUPS", groupCount, ViewGroups},
		{"3", "RECENT", recentCount, ViewRecent},
	}

	ruleStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(K9sPanel)).
		Foreground(lipgloss.Color(K9sBorder)).
		Width(width)

	lines := []string{
		titleStyle.Render(" VIEWS"),
		ruleStyle.Render(strings.Repeat("─", max(width, 1))),
	}
	for _, entry := range entries {
		marker := " "
		if m.viewMode == entry.mode {
			marker = "▸"
		}
		text := fmt.Sprintf("%s%s  %-9s %3d", marker, entry.key, entry.label, entry.count)
		text = truncateText(text, width)
		if m.viewMode == entry.mode {
			lines = append(lines, m.styles.Selected.Width(width).Render(text))
		} else {
			lines = append(lines, panel.Render(text))
		}
	}
	lines = append(lines,
		ruleStyle.Render(strings.Repeat("─", max(width, 1))),
		panel.Render(truncateText(" 1/2/3 switch", width)),
		panel.Render(truncateText(" ←/→ cycle", width)),
		panel.Render(truncateText(" / filter", width)),
		panel.Render(truncateText(" J jump / travel", width)),
		panel.Render(truncateText(" S github sync", width)),
		panel.Render(truncateText(" a add · ? help", width)),
	)
	if m.travelJump != "" {
		travelBadge := lipgloss.NewStyle().
			Background(lipgloss.Color(K9sPanel)).
			Foreground(lipgloss.Color(K9sYellow)).
			Bold(true).
			Width(width)
		lines = append(lines,
			ruleStyle.Render(strings.Repeat("─", max(width, 1))),
			travelBadge.Render(truncateText(" ✈ "+m.travelJump, width)),
		)
	}

	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, panel.Render(""))
	}
	return lines
}

// renderSectionTabs is the compact navigation used on narrow terminals.
func (m Model) renderSectionTabs(width int) string {
	hostCount, groupCount, recentCount := m.sectionCounts()
	entries := []struct {
		key   string
		label string
		count int
		mode  ViewMode
	}{
		{"1", "HOSTS", hostCount, ViewList},
		{"2", "GROUPS", groupCount, ViewGroups},
		{"3", "RECENT", recentCount, ViewRecent},
	}
	parts := make([]string, 0, len(entries))
	for _, entry := range entries {
		text := fmt.Sprintf("%s %s %d", entry.key, entry.label, entry.count)
		if m.viewMode == entry.mode {
			text = "▸ " + text
			parts = append(parts, m.styles.Selected.Render(text))
		} else {
			parts = append(parts, m.styles.HelpText.Render(text))
		}
	}
	return padANSI(truncateANSI(" "+strings.Join(parts, " "), width), width)
}

func (m Model) sectionCounts() (hosts, groups, recent int) {
	hosts = len(m.hosts)
	if m.groupStore != nil {
		groups = len(m.groupStore.List())
	} else if m.groupsForm != nil {
		groups = len(m.groupsForm.all)
	}
	if m.recentStore != nil {
		recent = len(m.recentStore.List())
	} else if m.recentForm != nil {
		recent = len(m.recentForm.all)
	}
	return hosts, groups, recent
}

// renderRule draws a full-width horizontal separator between dashboard areas.
func renderRule(width int) string {
	if width <= 0 {
		return ""
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(K9sBackground)).
		Foreground(lipgloss.Color(K9sBorder)).
		Render(strings.Repeat("─", width))
}

// fitPaneLines pads or clips a pane to exactly width x height.
func fitPaneLines(lines []string, width, height int) []string {
	if height < 0 {
		height = 0
	}
	out := make([]string, 0, height)
	for _, line := range lines {
		if len(out) >= height {
			break
		}
		out = append(out, padANSI(line, width))
	}
	for len(out) < height {
		out = append(out, strings.Repeat(" ", max(width, 0)))
	}
	return out
}

func (m Model) contextLabel() string {
	base := "~/.ssh/config"
	if m.configFile != "" {
		base = formatConfigFile(m.configFile)
	}
	if m.travelJump != "" {
		return base + "  ✈ jump:" + m.travelJump
	}
	return base
}

func (m Model) versionLabel() string {
	label := m.currentVersion
	if m.updateInfo != nil && m.updateInfo.Available {
		label = fmt.Sprintf("%s → %s", m.updateInfo.CurrentVer, m.updateInfo.LatestVer)
	}
	return label
}

func (m Model) renderFilterBar(width int) string {
	return renderPaneFilterBar(m.styles, width, m.searchInput, m.searchMode,
		"filter hosts (regex ok)")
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
		keyHint(m.styles, "J", "jump"),
		keyHint(m.styles, "S", "sync"),
		keyHint(m.styles, "g", "groups"),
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

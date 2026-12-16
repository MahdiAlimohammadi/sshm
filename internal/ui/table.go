package ui

import (
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/history"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

// calculateDynamicColumnWidths calculates column widths in terminal cells.
// The widths passed to the table component are content widths; each cell also
// gets two cells of horizontal padding, so the budget subtracts 2 per column.
// Leftover space is given to the hostname column so the header rule and the
// selected row span the whole table.
func (m *Model) calculateDynamicColumnWidths(hosts []config.SSHHost) (int, int, int, int, int) {
	const columnCount = 5
	markerWidth := 4 // "▸[x]"

	nameWidth := lipgloss.Width("NAME ↓") + 1
	hostnameWidth := lipgloss.Width("HOSTNAME") + 1
	tagsWidth := lipgloss.Width("TAGS") + 1
	lastLoginWidth := lipgloss.Width("LAST LOGIN") + 1

	for _, host := range hosts {
		// Name column includes status indicator (2 cells) + space (1 cell).
		if w := 3 + lipgloss.Width(host.Name); w > nameWidth {
			nameWidth = w
		}
		if w := lipgloss.Width(host.Hostname); w > hostnameWidth {
			hostnameWidth = w
		}
		if len(host.Tags) > 0 {
			formatted := make([]string, len(host.Tags))
			for i, tag := range host.Tags {
				formatted[i] = "#" + tag
			}
			if w := lipgloss.Width(strings.Join(formatted, " ")); w > tagsWidth {
				tagsWidth = w
			}
		}
		if m.historyManager != nil {
			if lastConnect, exists := m.historyManager.GetLastConnectionTime(host.Name); exists {
				if w := lipgloss.Width(formatTimeAgo(lastConnect)); w > lastLoginWidth {
					lastLoginWidth = w
				}
			}
		}
	}

	minName, minHost, minTags, minLogin := 10, 8, 4, 8
	nameWidth = max(nameWidth, minName)
	hostnameWidth = max(hostnameWidth, minHost)
	tagsWidth = max(tagsWidth, minTags)
	lastLoginWidth = max(lastLoginWidth, minLogin)

	if m.width <= 0 {
		return markerWidth, nameWidth, max(hostnameWidth, 25), tagsWidth, lastLoginWidth
	}

	budget := m.width - columnCount*2 // cell padding
	if budget < markerWidth+4 {
		budget = markerWidth + 4
	}
	avail := budget - markerWidth

	desired := nameWidth + hostnameWidth + tagsWidth + lastLoginWidth
	if desired <= avail {
		hostnameWidth += avail - desired
		return markerWidth, nameWidth, hostnameWidth, tagsWidth, lastLoginWidth
	}

	mins := [4]int{minName, minHost, minTags, minLogin}
	wants := [4]int{
		nameWidth - minName,
		hostnameWidth - minHost,
		tagsWidth - minTags,
		lastLoginWidth - minLogin,
	}
	totalMin := mins[0] + mins[1] + mins[2] + mins[3]
	if totalMin >= avail {
		widths := shrinkColumns(mins, avail)
		return markerWidth, widths[0], widths[1], widths[2], widths[3]
	}

	leftover := avail - totalMin
	totalWant := wants[0] + wants[1] + wants[2] + wants[3]
	if totalWant <= 0 {
		return markerWidth, mins[0], mins[1] + leftover, mins[2], mins[3]
	}

	extras := [4]int{}
	used := 0
	for i := range extras {
		extras[i] = wants[i] * leftover / totalWant
		used += extras[i]
	}
	extras[1] += leftover - used // rounding remainder goes to hostname

	return markerWidth,
		mins[0] + extras[0],
		mins[1] + extras[1],
		mins[2] + extras[2],
		mins[3] + extras[3]
}

// shrinkColumns scales the minimum widths down so that they fit in avail
// cells, keeping every column at least one cell wide.
func shrinkColumns(mins [4]int, avail int) [4]int {
	if avail < 4 {
		avail = 4
	}
	total := mins[0] + mins[1] + mins[2] + mins[3]
	widths := [4]int{}
	used := 0
	for i, w := range mins {
		scaled := w * avail / total
		if scaled < 1 {
			scaled = 1
		}
		widths[i] = scaled
		used += scaled
	}
	for used > avail {
		// Take from the widest column that can still shrink.
		idx := -1
		for i, w := range widths {
			if w > 1 && (idx == -1 || w > widths[idx]) {
				idx = i
			}
		}
		if idx == -1 {
			break
		}
		widths[idx]--
		used--
	}
	for used < avail {
		widths[1]++ // grow hostname first
		used++
	}
	return widths
}

// updateTableRows updates the table with filtered hosts
func (m *Model) updateTableRows() {
	var rows []table.Row
	hostsToShow := m.filteredHosts
	if hostsToShow == nil {
		hostsToShow = m.hosts
	}

	cursor := m.table.Cursor()
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(hostsToShow) {
		cursor = len(hostsToShow) - 1
	}

	for i, host := range hostsToShow {
		// Get ping status indicator
		statusIndicator := m.getPingStatusIndicator(host.Name)

		// Format tags for display
		var tagsStr string
		if len(host.Tags) > 0 {
			// Add the # prefix to each tag and join them with spaces
			var formattedTags []string
			for _, tag := range host.Tags {
				formattedTags = append(formattedTags, "#"+tag)
			}
			tagsStr = strings.Join(formattedTags, " ")
		}

		// Format last login information
		var lastLoginStr string
		if m.historyManager != nil {
			if lastConnect, exists := m.historyManager.GetLastConnectionTime(host.Name); exists {
				lastLoginStr = formatTimeAgo(lastConnect)
			}
		}

		rows = append(rows, table.Row{
			rowMarker(m.isHostSelected(host.Name), i == cursor),
			statusIndicator + " " + host.Name,
			host.Hostname,
			// host.User,      // Commented to save space
			// host.Port,      // Commented to save space
			tagsStr,
			lastLoginStr,
		})
	}

	m.table.SetRows(rows)
	if len(rows) == 0 {
		m.table.SetCursor(-1)
	} else {
		m.table.SetCursor(cursor)
	}

	// Update table height and columns based on current terminal size
	m.updateTableHeight()
	m.updateTableColumns()
}

// updateTableHeight dynamically adjusts table height based on terminal size
func (m *Model) updateTableHeight() {
	if !m.ready {
		return
	}

	// Calculate dynamic table height based on terminal size
	// Layout breakdown:
	// - top bar: 1 line
	// - breadcrumb: 1 line
	// - filter line: 1 line
	// - status bar: 1 line
	// The table component counts its header/border inside its height, so the
	// rows above plus the footer leave height-4 lines for the table itself.
	reservedHeight := 4
	if m.updateInfo != nil && m.updateInfo.Available {
		reservedHeight++
	}
	if m.showingError && m.errorMessage != "" {
		reservedHeight++
	}
	availableHeight := m.height - reservedHeight
	hostCount := len(m.table.Rows())

	// Minimum height should be at least 3 rows for basic usability
	// Even in very small terminals, we want to show at least header + 2 hosts
	minTableHeight := 4 // 1 header + 3 data rows minimum
	maxTableHeight := availableHeight
	if maxTableHeight < minTableHeight {
		maxTableHeight = minTableHeight
	}

	tableHeight := 1 // header
	dataRowsNeeded := hostCount
	maxDataRows := maxTableHeight - 1 // subtract 1 for header

	if dataRowsNeeded <= maxDataRows {
		// We have enough space for all hosts
		tableHeight += dataRowsNeeded
	} else {
		// We need to limit to available space
		tableHeight += maxDataRows
	}

	// Add one extra line to prevent the last host from being hidden
	// This compensates for table rendering quirks in bubble tea
	tableHeight += 1

	// Update table height
	m.table.SetHeight(tableHeight)
}

// updateTableColumns dynamically adjusts table column widths based on terminal size.
func (m *Model) updateTableColumns() {
	m.updateTableColumnsForWidth(m.width)
}

// updateTableColumnsForWidth lays the table out for a content pane of the given
// width. The dashboard renders the table inside the main pane, which is
// narrower than the terminal when the section sidebar is visible.
func (m *Model) updateTableColumnsForWidth(width int) {
	if !m.ready {
		return
	}

	hostsToShow := m.filteredHosts
	if hostsToShow == nil {
		hostsToShow = m.hosts
	}

	// calculateDynamicColumnWidths reads m.width, so use a shallow copy with
	// the pane width instead of mutating the live model.
	pane := *m
	pane.width = width
	markerWidth, nameWidth, hostnameWidth, tagsWidth, lastLoginWidth := pane.calculateDynamicColumnWidths(hostsToShow)

	// Create new columns with updated widths and sort indicators
	nameTitle := "NAME"
	lastLoginTitle := "LAST LOGIN"

	// Add sort indicators based on current sort mode
	switch m.sortMode {
	case SortByName:
		nameTitle += " ↓"
	case SortByLastUsed:
		lastLoginTitle += " ↓"
	}

	columns := []table.Column{
		{Title: "", Width: markerWidth},
		{Title: nameTitle, Width: nameWidth},
		{Title: "HOSTNAME", Width: hostnameWidth},
		// {Title: "User", Width: userWidth},      // Commented to save space
		// {Title: "Port", Width: portWidth},      // Commented to save space
		{Title: "TAGS", Width: tagsWidth},
		{Title: lastLoginTitle, Width: lastLoginWidth},
	}

	m.table.SetColumns(columns)
	if width > 0 {
		m.table.SetWidth(width)
	}
}

// max returns the maximum of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Legacy functions for compatibility

// calculateNameColumnWidth calculates the optimal width for the Name column
// based on the longest hostname, with a minimum of 8 and maximum of 40 characters
func calculateNameColumnWidth(hosts []config.SSHHost) int {
	maxLength := 8 // Minimum width to accommodate the "Name" header

	for _, host := range hosts {
		if len(host.Name) > maxLength {
			maxLength = len(host.Name)
		}
	}

	// Add some padding (2 characters) for better visual spacing
	maxLength += 2

	// Limit the maximum width to avoid extremely large columns
	if maxLength > 40 {
		maxLength = 40
	}

	return maxLength
}

// calculateTagsColumnWidth calculates the optimal width for the Tags column
// based on the longest tag string, with a minimum of 8 and maximum of 40 characters
func calculateTagsColumnWidth(hosts []config.SSHHost) int {
	maxLength := 8 // Minimum width to accommodate the "Tags" header

	for _, host := range hosts {
		// Format tags exactly as they appear in the table
		var tagsStr string
		if len(host.Tags) > 0 {
			// Add the # prefix to each tag and join them with spaces
			var formattedTags []string
			for _, tag := range host.Tags {
				formattedTags = append(formattedTags, "#"+tag)
			}
			tagsStr = strings.Join(formattedTags, " ")
		}

		if len(tagsStr) > maxLength {
			maxLength = len(tagsStr)
		}
	}

	// Add some padding (2 characters) for better visual spacing
	maxLength += 2

	// Limit the maximum width to avoid extremely large columns
	if maxLength > 40 {
		maxLength = 40
	}

	return maxLength
}

// calculateLastLoginColumnWidth calculates the optimal width for the Last Login column
// based on the longest time format, with a minimum of 12 and maximum of 20 characters
func calculateLastLoginColumnWidth(hosts []config.SSHHost, historyManager *history.HistoryManager) int {
	maxLength := 12 // Minimum width to accommodate the "Last Login" header

	if historyManager != nil {
		for _, host := range hosts {
			if lastConnect, exists := historyManager.GetLastConnectionTime(host.Name); exists {
				timeStr := formatTimeAgo(lastConnect)
				if len(timeStr) > maxLength {
					maxLength = len(timeStr)
				}
			}
		}
	}

	// Add some padding (2 characters) for better visual spacing
	maxLength += 2

	// Limit the maximum width to avoid extremely large columns
	if maxLength > 20 {
		maxLength = 20
	}

	return maxLength
}

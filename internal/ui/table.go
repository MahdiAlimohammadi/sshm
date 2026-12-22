package ui

import (
	"strings"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/history"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) knownHosts() []config.SSHHost {
	if len(m.allHosts) > 0 {
		return m.allHosts
	}
	return m.hosts
}

func (m Model) listedHosts() []config.SSHHost {
	if m.filteredHosts != nil {
		return m.filteredHosts
	}
	return m.hosts
}

// hostsPaneDimensions returns the exact content pane (width, height) used by
// renderHostsPane so table state stays synchronized with View().
func (m Model) hostsPaneDimensions() (int, int) {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	reserved := 3 // top bar, breadcrumb, status bar
	if height >= 18 {
		reserved += 2 // top & bottom rules
	}
	bodyHeight := max(height-reserved, 1)
	if width >= 74 {
		sidebarWidth := min(24, max(18, width/5))
		contentWidth := width - sidebarWidth - 1
		if contentWidth >= 20 {
			return contentWidth, bodyHeight
		}
	}
	return width, max(bodyHeight-1, 1)
}

func (m Model) hostsPaneTableHeight(paneHeight, rowCount int) int {
	headerLines := 1 // filter bar
	if m.updateInfo != nil && m.updateInfo.Available {
		headerLines++
	}
	if m.showingError && m.errorMessage != "" {
		headerLines++
	}
	available := max(paneHeight-headerLines, 2)
	tableHeight := available
	if rowCount+2 < tableHeight {
		tableHeight = rowCount + 2
	}
	if tableHeight < 2 {
		tableHeight = 2
	}
	return tableHeight
}

func (m Model) shouldShowJumpColumn(hosts []config.SSHHost, paneWidth int) bool {
	if paneWidth < 68 {
		return false
	}
	if m.travelJump != "" {
		return true
	}
	all := m.knownHosts()
	for _, host := range hosts {
		if host.ProxyJump != "" || host.ProxyCommand != "" || host.IsJumpHost(all) {
			return true
		}
	}
	return false
}

// calculateDynamicColumnWidths calculates column widths in terminal cells for the
// 5-column layout. Leftover space goes to the hostname column.
func (m *Model) calculateDynamicColumnWidths(hosts []config.SSHHost) (int, int, int, int, int) {
	markerW, nameW, hostW, _, tagsW, loginW := m.calculateDynamicColumnWidthsWithJump(hosts, false)
	return markerW, nameW, hostW, tagsW, loginW
}

func (m *Model) calculateDynamicColumnWidthsWithJump(hosts []config.SSHHost, includeJump bool) (int, int, int, int, int, int) {
	columnCount := 5
	if includeJump {
		columnCount = 6
	}
	markerWidth := 4 // "▸[x]"

	nameWidth := lipgloss.Width("NAME ↓") + 1
	hostnameWidth := lipgloss.Width("HOSTNAME") + 1
	jumpWidth := 0
	if includeJump {
		jumpWidth = lipgloss.Width("JUMP") + 1
	}
	tagsWidth := lipgloss.Width("TAGS") + 1
	lastLoginWidth := lipgloss.Width("LAST LOGIN") + 1

	now := time.Now()
	allHosts := m.knownHosts()
	var loginTimes map[string]time.Time
	if m.historyManager != nil {
		loginTimes = make(map[string]time.Time, len(hosts))
		for _, host := range hosts {
			if lastConnect, exists := m.historyManager.GetLastConnectionTime(host.Name); exists {
				loginTimes[host.Name] = lastConnect
			}
		}
	}

	for _, host := range hosts {
		// Name column includes status indicator + space.
		if w := 3 + lipgloss.Width(host.Name); w > nameWidth {
			nameWidth = w
		}
		if w := lipgloss.Width(host.Hostname); w > hostnameWidth {
			hostnameWidth = w
		}
		if includeJump {
			if jc := formatJumpCell(host, allHosts); jc != "" {
				if w := lipgloss.Width(jc); w > jumpWidth {
					jumpWidth = w
				}
			}
		}
		if tags := host.EffectiveTags(); len(tags) > 0 {
			if w := lipgloss.Width(formatTagsInline(tags)); w > tagsWidth {
				tagsWidth = w
			}
		}
		if loginTimes != nil {
			if lastConnect, exists := loginTimes[host.Name]; exists {
				if w := lipgloss.Width(formatTimeAgoAt(now, lastConnect)); w > lastLoginWidth {
					lastLoginWidth = w
				}
			}
		}
	}

	minName, minHost, minJump, minTags, minLogin := 10, 8, 6, 4, 8
	nameWidth = max(nameWidth, minName)
	hostnameWidth = max(hostnameWidth, minHost)
	tagsWidth = max(tagsWidth, minTags)
	lastLoginWidth = max(lastLoginWidth, minLogin)
	if includeJump {
		jumpWidth = max(min(jumpWidth, 24), minJump)
	}

	if m.width <= 0 {
		return markerWidth, nameWidth, max(hostnameWidth, 25), jumpWidth, tagsWidth, lastLoginWidth
	}

	budget := m.width - columnCount*2 // cell padding
	if budget < markerWidth+4 {
		budget = markerWidth + 4
	}
	avail := budget - markerWidth

	desired := nameWidth + hostnameWidth + jumpWidth + tagsWidth + lastLoginWidth
	if desired <= avail {
		hostnameWidth += avail - desired
		return markerWidth, nameWidth, hostnameWidth, jumpWidth, tagsWidth, lastLoginWidth
	}

	var mins, wants []int
	if includeJump {
		mins = []int{minName, minHost, minJump, minTags, minLogin}
		wants = []int{
			nameWidth - minName,
			hostnameWidth - minHost,
			jumpWidth - minJump,
			tagsWidth - minTags,
			lastLoginWidth - minLogin,
		}
	} else {
		mins = []int{minName, minHost, minTags, minLogin}
		wants = []int{
			nameWidth - minName,
			hostnameWidth - minHost,
			tagsWidth - minTags,
			lastLoginWidth - minLogin,
		}
	}

	totalMin := 0
	for _, v := range mins {
		totalMin += v
	}
	if totalMin >= avail {
		widths := shrinkColumnSlice(mins, avail)
		if includeJump {
			return markerWidth, widths[0], widths[1], widths[2], widths[3], widths[4]
		}
		return markerWidth, widths[0], widths[1], 0, widths[2], widths[3]
	}

	leftover := avail - totalMin
	totalWant := 0
	for _, v := range wants {
		totalWant += v
	}
	if totalWant <= 0 {
		if includeJump {
			return markerWidth, mins[0], mins[1] + leftover, mins[2], mins[3], mins[4]
		}
		return markerWidth, mins[0], mins[1] + leftover, 0, mins[2], mins[3]
	}

	extras := make([]int, len(mins))
	used := 0
	for i := range extras {
		extras[i] = wants[i] * leftover / totalWant
		used += extras[i]
	}
	extras[1] += leftover - used // rounding remainder goes to hostname

	if includeJump {
		return markerWidth,
			mins[0] + extras[0],
			mins[1] + extras[1],
			mins[2] + extras[2],
			mins[3] + extras[3],
			mins[4] + extras[4]
	}
	return markerWidth,
		mins[0] + extras[0],
		mins[1] + extras[1],
		0,
		mins[2] + extras[2],
		mins[3] + extras[3]
}

// shrinkColumnSlice scales minimum widths down so that they fit in avail cells.
func shrinkColumnSlice(mins []int, avail int) []int {
	if avail < len(mins) {
		avail = len(mins)
	}
	total := 0
	for _, w := range mins {
		total += w
	}
	widths := make([]int, len(mins))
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

// updateTableRows updates the table with filtered hosts keeping current cursor clamped.
func (m *Model) updateTableRows() {
	hostsToShow := m.listedHosts()
	cursor := m.table.Cursor()
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(hostsToShow) {
		cursor = len(hostsToShow) - 1
	}
	m.updateTableRowsWithCursor(cursor)
}

// updateTableRowsWithCursor rebuilds table rows, columns, and pane height in a single pass.
func (m *Model) updateTableRowsWithCursor(cursor int) {
	hostsToShow := m.listedHosts()
	if len(hostsToShow) == 0 {
		cursor = -1
	} else {
		if cursor < 0 {
			cursor = 0
		}
		if cursor >= len(hostsToShow) {
			cursor = len(hostsToShow) - 1
		}
	}

	paneW, paneH := m.hostsPaneDimensions()
	if !m.ready {
		paneW = max(m.width, 80)
	}
	includeJump := m.shouldShowJumpColumn(hostsToShow, paneW)

	selectedSet := make(map[string]bool, len(m.selectedHosts))
	for _, s := range m.selectedHosts {
		selectedSet[s] = true
	}

	now := time.Now()
	allHosts := m.knownHosts()
	rows := make([]table.Row, 0, len(hostsToShow))

	for i, host := range hostsToShow {
		statusIndicator := m.getPingStatusIndicator(host.Name)
		tagsStr := formatTagsInline(host.EffectiveTags())

		var lastLoginStr string
		if m.historyManager != nil {
			if lastConnect, exists := m.historyManager.GetLastConnectionTime(host.Name); exists {
				lastLoginStr = formatTimeAgoAt(now, lastConnect)
			}
		}

		marker := rowMarker(selectedSet[host.Name], i == cursor)
		nameCell := statusIndicator + " " + host.Name
		if includeJump {
			rows = append(rows, table.Row{
				marker,
				nameCell,
				host.Hostname,
				formatJumpCell(host, allHosts),
				tagsStr,
				lastLoginStr,
			})
		} else {
			rows = append(rows, table.Row{
				marker,
				nameCell,
				host.Hostname,
				tagsStr,
				lastLoginStr,
			})
		}
	}

	columns := m.buildTableColumns(hostsToShow, paneW, includeJump)
	if len(m.table.Columns()) != len(columns) {
		// Clear rows before changing column count so bubbles/table never indexes
		// mismatched row/column slices inside UpdateViewport.
		m.table.SetRows(nil)
		m.table.SetColumns(columns)
		m.table.SetRows(rows)
	} else {
		m.table.SetColumns(columns)
		m.table.SetRows(rows)
	}

	if len(rows) == 0 {
		m.table.SetCursor(-1)
	} else {
		m.table.SetCursor(cursor)
	}

	tableH := m.hostsPaneTableHeight(paneH, len(rows))
	if m.ready {
		m.table.SetWidth(paneW)
		m.table.SetHeight(tableH)
		m.tablePaneW = paneW
		m.tablePaneH = tableH
	} else {
		m.updateTableHeight()
	}
	m.hasJumpCol = includeJump
}

// refreshCursorMarker updates only the marker cell for prevCursor and current cursor in O(1).
func (m *Model) refreshCursorMarker(prevCursor int) {
	hostsToShow := m.listedHosts()
	rows := m.table.Rows()
	if len(rows) != len(hostsToShow) {
		m.updateTableRows()
		return
	}
	newCursor := m.table.Cursor()
	if prevCursor == newCursor {
		return
	}
	if prevCursor >= 0 && prevCursor < len(rows) {
		rows[prevCursor][0] = rowMarker(m.isHostSelected(hostsToShow[prevCursor].Name), false)
	}
	if newCursor >= 0 && newCursor < len(rows) {
		rows[newCursor][0] = rowMarker(m.isHostSelected(hostsToShow[newCursor].Name), true)
	}
	m.table.SetRows(rows)
}

// refreshSelectionAtCursor updates only the selection marker for the currently focused row.
func (m *Model) refreshSelectionAtCursor() {
	hostsToShow := m.listedHosts()
	rows := m.table.Rows()
	cursor := m.table.Cursor()
	if len(rows) != len(hostsToShow) || cursor < 0 || cursor >= len(rows) {
		m.updateTableRows()
		return
	}
	rows[cursor][0] = rowMarker(m.isHostSelected(hostsToShow[cursor].Name), true)
	m.table.SetRows(rows)
}

// updatePingStatusRow updates only the status icon for hostName without rebuilding widths/timestamps.
func (m *Model) updatePingStatusRow(hostName string) {
	hostsToShow := m.listedHosts()
	rows := m.table.Rows()
	if len(rows) != len(hostsToShow) {
		m.updateTableRows()
		return
	}
	indicator := m.getPingStatusIndicator(hostName)
	changed := false
	for i, host := range hostsToShow {
		if host.Name == hostName {
			rows[i][1] = indicator + " " + host.Name
			changed = true
		}
	}
	if changed {
		m.table.SetRows(rows)
	}
}

// updateTableHeight dynamically adjusts table height based on terminal size
func (m *Model) updateTableHeight() {
	if !m.ready {
		return
	}
	_, paneH := m.hostsPaneDimensions()
	tableH := m.hostsPaneTableHeight(paneH, len(m.table.Rows()))
	m.table.SetHeight(tableH)
	m.tablePaneH = tableH
}

// updateTableColumns dynamically adjusts table column widths based on terminal size.
func (m *Model) updateTableColumns() {
	paneW, _ := m.hostsPaneDimensions()
	if !m.ready && m.width > 0 {
		paneW = m.width
	}
	m.updateTableColumnsForWidth(paneW)
}

func (m *Model) buildTableColumns(hosts []config.SSHHost, width int, includeJump bool) []table.Column {
	pane := *m
	pane.width = width
	markerWidth, nameWidth, hostnameWidth, jumpWidth, tagsWidth, lastLoginWidth := pane.calculateDynamicColumnWidthsWithJump(hosts, includeJump)

	nameTitle := "NAME"
	lastLoginTitle := "LAST LOGIN"

	switch m.sortMode {
	case SortByName:
		nameTitle += " ↓"
	case SortByLastUsed:
		lastLoginTitle += " ↓"
	}

	if includeJump {
		return []table.Column{
			{Title: "", Width: markerWidth},
			{Title: nameTitle, Width: nameWidth},
			{Title: "HOSTNAME", Width: hostnameWidth},
			{Title: "JUMP", Width: jumpWidth},
			{Title: "TAGS", Width: tagsWidth},
			{Title: lastLoginTitle, Width: lastLoginWidth},
		}
	}
	return []table.Column{
		{Title: "", Width: markerWidth},
		{Title: nameTitle, Width: nameWidth},
		{Title: "HOSTNAME", Width: hostnameWidth},
		{Title: "TAGS", Width: tagsWidth},
		{Title: lastLoginTitle, Width: lastLoginWidth},
	}
}

// updateTableColumnsForWidth lays the table out for a content pane of the given width.
func (m *Model) updateTableColumnsForWidth(width int) {
	if !m.ready {
		return
	}

	hostsToShow := m.listedHosts()
	includeJump := m.shouldShowJumpColumn(hostsToShow, width)
	columns := m.buildTableColumns(hostsToShow, width, includeJump)

	// Keep row cell lengths aligned with column count before updating columns.
	if includeJump != m.hasJumpCol || len(columns) != len(m.table.Columns()) {
		m.updateTableRows()
		return
	}
	m.table.SetColumns(columns)
	if width > 0 {
		m.table.SetWidth(width)
		m.tablePaneW = width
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
		if tags := host.EffectiveTags(); len(tags) > 0 {
			// Add the # prefix to each tag and join them with spaces
			var formattedTags []string
			for _, tag := range tags {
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

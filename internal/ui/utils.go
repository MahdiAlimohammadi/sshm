package ui

import (
	"fmt"
	"github.com/Gu1llaum-3/sshm/internal/connectivity"
	"strings"
	"time"
)

// formatTimeAgo formats a time into a readable "X time ago" string
func formatTimeAgo(t time.Time) string {
	now := time.Now()
	duration := now.Sub(t)

	switch {
	case duration < time.Minute:
		seconds := int(duration.Seconds())
		if seconds <= 1 {
			return "1 second ago"
		}
		return fmt.Sprintf("%d seconds ago", seconds)
	case duration < time.Hour:
		minutes := int(duration.Minutes())
		if minutes == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", minutes)
	case duration < 24*time.Hour:
		hours := int(duration.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	case duration < 7*24*time.Hour:
		days := int(duration.Hours() / 24)
		if days == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", days)
	case duration < 30*24*time.Hour:
		weeks := int(duration.Hours() / (24 * 7))
		if weeks == 1 {
			return "1 week ago"
		}
		return fmt.Sprintf("%d weeks ago", weeks)
	case duration < 365*24*time.Hour:
		months := int(duration.Hours() / (24 * 30))
		if months == 1 {
			return "1 month ago"
		}
		return fmt.Sprintf("%d months ago", months)
	default:
		years := int(duration.Hours() / (24 * 365))
		if years == 1 {
			return "1 year ago"
		}
		return fmt.Sprintf("%d years ago", years)
	}
}

// formatConfigFile formats a config file path for display
func formatConfigFile(filePath string) string {
	if filePath == "" {
		return "Unknown"
	}
	// Show just the filename and parent directory for readability
	parts := strings.Split(filePath, "/")
	if len(parts) >= 2 {
		return fmt.Sprintf(".../%s/%s", parts[len(parts)-2], parts[len(parts)-1])
	}
	return filePath
}

// getPingStatusIndicator returns a colored circle indicator based on ping status
func (m *Model) getPingStatusIndicator(hostName string) string {
	if m.pingManager == nil {
		return "⚫" // Gray circle for unknown
	}

	status := m.pingManager.GetStatus(hostName)
	switch status {
	case connectivity.StatusOnline:
		return "🟢" // Green circle for online
	case connectivity.StatusOffline:
		return "🔴" // Red circle for offline
	case connectivity.StatusConnecting:
		return "🟡" // Yellow circle for connecting
	default:
		return "⚫" // Gray circle for unknown
	}
}

// currentHostName returns the name of the host under the table cursor.
func (m Model) currentHostName() (string, bool) {
	hosts := m.filteredHosts
	if hosts == nil {
		hosts = m.hosts
	}
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(hosts) {
		return "", false
	}
	return hosts[cursor].Name, true
}

// isHostSelected reports whether the host is marked for a tmux session.
func (m *Model) isHostSelected(name string) bool {
	for _, selected := range m.selectedHosts {
		if selected == name {
			return true
		}
	}
	return false
}

// toggleHostSelection marks or unmarks a host, preserving selection order.
func (m *Model) toggleHostSelection(name string) {
	for i, selected := range m.selectedHosts {
		if selected == name {
			m.selectedHosts = append(m.selectedHosts[:i], m.selectedHosts[i+1:]...)
			return
		}
	}
	m.selectedHosts = append(m.selectedHosts, name)
}

// selectAllFilteredHosts marks every host currently listed.
func (m *Model) selectAllFilteredHosts() {
	hosts := m.filteredHosts
	if hosts == nil {
		hosts = m.hosts
	}
	for _, host := range hosts {
		if !m.isHostSelected(host.Name) {
			m.selectedHosts = append(m.selectedHosts, host.Name)
		}
	}
}

// selectionMarker is the checkbox shown in the first table column.
func selectionMarker(selected bool) string {
	if selected {
		return "[x]"
	}
	return "[ ]"
}

// rowMarker combines the cursor arrow with the tmux mark checkbox. Every row
// gets the same four-cell layout so columns stay aligned.
func rowMarker(selected, cursor bool) string {
	if cursor {
		return "▸" + selectionMarker(selected)
	}
	return " " + selectionMarker(selected)
}

// removeSelectedHost drops a host from the tmux marks, if present.
func (m *Model) removeSelectedHost(name string) {
	kept := m.selectedHosts[:0]
	for _, selected := range m.selectedHosts {
		if selected != name {
			kept = append(kept, selected)
		}
	}
	m.selectedHosts = kept
}

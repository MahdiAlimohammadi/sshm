package ui

import (
	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/connectivity"
	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/history"
	"github.com/Gu1llaum-3/sshm/internal/tmux"
	"github.com/Gu1llaum-3/sshm/internal/version"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

// SortMode defines the available sorting modes
type SortMode int

const (
	SortByName SortMode = iota
	SortByLastUsed
)

func (s SortMode) String() string {
	switch s {
	case SortByName:
		return "Name (A-Z)"
	case SortByLastUsed:
		return "Last Login"
	default:
		return "Name (A-Z)"
	}
}

// ViewMode defines the current view state
type ViewMode int

const (
	ViewList ViewMode = iota
	ViewAdd
	ViewEdit
	ViewMove
	ViewInfo
	ViewPortForward
	ViewHelp
	ViewFileSelector
	ViewTmux
	ViewRecent
	ViewGroups
	ViewGroupForm
	ViewJump
	ViewSync
)

// PortForwardType defines the type of port forwarding
type PortForwardType int

const (
	LocalForward PortForwardType = iota
	RemoteForward
	DynamicForward
)

func (p PortForwardType) String() string {
	switch p {
	case LocalForward:
		return "Local (-L)"
	case RemoteForward:
		return "Remote (-R)"
	case DynamicForward:
		return "Dynamic (-D)"
	default:
		return "Local (-L)"
	}
}

// Model represents the state of the user interface
type Model struct {
	table          table.Model
	searchInput    textinput.Model
	allHosts       []config.SSHHost // all parsed hosts, including hidden ones
	hosts          []config.SSHHost // visible hosts (filtered by showHidden)
	filteredHosts  []config.SSHHost
	showHidden     bool // when true, hidden-tagged hosts are shown
	searchMode     bool
	deleteMode     bool
	deleteHost     *config.SSHHost // Host to be deleted (with line number for precise targeting)
	historyManager *history.HistoryManager
	pingManager    *connectivity.PingManager
	sortMode       SortMode
	configFile     string            // Path to the SSH config file
	selectedHosts  []string          // hosts marked for a multi-host tmux session, in selection order
	recentStore    *tmux.RecentStore // remembered multi-host tmux sessions
	groupStore     *groups.Store     // saved named host groups

	// Application configuration
	appConfig *config.AppConfig

	// Version update information
	updateInfo     *version.UpdateInfo
	currentVersion string

	// View management
	viewMode         ViewMode
	addForm          *addFormModel
	editForm         *editFormModel
	moveForm         *moveFormModel
	infoForm         *infoFormModel
	portForwardForm  *portForwardModel
	helpForm         *helpModel
	fileSelectorForm *fileSelectorModel
	tmuxForm         *tmuxFormModel
	recentForm       *recentFormModel
	groupsForm       *groupsModel
	groupForm        *groupFormModel
	jumpForm         *jumpFormModel
	syncForm         *syncFormModel
	groupFormOrigin  ViewMode
	tmuxOrigin       ViewMode

	// Travel / Jump & Ping / Layout caches
	travelJump string
	pingRunID  int
	tablePaneW int
	tablePaneH int
	hasJumpCol bool

	// Terminal size and styles
	width  int
	height int
	styles Styles
	ready  bool

	// Error handling
	errorMessage string
	showingError bool
	errorSeq     int
}

// applyVisibilityFilter returns hosts filtered according to the showHidden flag.
func (m Model) applyVisibilityFilter(hosts []config.SSHHost) []config.SSHHost {
	if m.showHidden {
		return hosts
	}
	return config.FilterVisibleHosts(hosts)
}

// updateTableStyles updates the table header border color based on focus state
func (m *Model) updateTableStyles() {
	s := table.DefaultStyles()
	s.Selected = m.styles.Selected

	headerColor := lipgloss.Color(K9sBlue)
	if m.searchMode {
		headerColor = lipgloss.Color(K9sMuted)
	}
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(K9sBorder)).
		BorderBottom(true).
		Foreground(headerColor).
		Background(lipgloss.Color(K9sPanel)).
		Bold(true)
	// Cells must not set foreground, background or any other style: the table
	// component highlights the selected row by applying Selected around the
	// already-rendered cells, and any ANSI reset inside a cell would cancel
	// that highlight. The app-level background and foreground apply instead.
	m.table.SetStyles(s)
}

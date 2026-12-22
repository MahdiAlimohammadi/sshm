package ui

import (
	"fmt"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/connectivity"
	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/history"
	"github.com/Gu1llaum-3/sshm/internal/tmux"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// NewModel creates a new TUI model with the given SSH hosts
func NewModel(hosts []config.SSHHost, configFile string, searchMode bool, currentVersion string, noUpdateCheck bool) Model {
	// Load application configuration
	appConfig, err := config.LoadAppConfig()
	if err != nil {
		// Log the error but continue with default configuration
		fmt.Printf("Warning: Could not load application config: %v, using defaults\n", err)
		defaultConfig := config.GetDefaultAppConfig()
		appConfig = &defaultConfig
	}

	// CLI flag overrides config file setting
	if noUpdateCheck {
		f := false
		appConfig.CheckForUpdates = &f
	}

	// The search has the focus at startup unless the config turns it off;
	// the -s flag forces it anyway
	searchMode = searchMode || appConfig.IsFocusSearchOnStart()

	// Initialize the history manager
	historyManager, err := history.NewHistoryManager()
	if err != nil {
		// Log the error but continue without the history functionality
		fmt.Printf("Warning: Could not initialize history manager: %v\n", err)
		historyManager = nil
	}

	// Initialize the recent tmux sessions store
	recentStore, err := tmux.NewRecentStore(appConfig.RecentTmuxSessionLimit())
	if err != nil {
		fmt.Printf("Warning: Could not load recent tmux sessions: %v\n", err)
		recentStore = nil
	}

	// Initialize the named host groups store
	groupStore, err := groups.NewStore()
	if err != nil {
		fmt.Printf("Warning: Could not load host groups: %v\n", err)
		groupStore = nil
	}

	// Create initial styles (will be updated on first WindowSizeMsg)
	styles := NewStyles(80) // Default width

	// Initialize ping manager with 3 second timeout for snappy feedback
	pingManager := connectivity.NewPingManager(3*time.Second, configFile)

	// Create the model with default sorting by name
	m := Model{
		allHosts:       hosts,
		historyManager: historyManager,
		pingManager:    pingManager,
		sortMode:       SortByName,
		configFile:     configFile,
		recentStore:    recentStore,
		groupStore:     groupStore,
		currentVersion: currentVersion,
		appConfig:      appConfig,
		travelJump:     appConfig.EffectiveTravelJumpHost(),
		styles:         styles,
		width:          80,
		height:         24,
		ready:          false,
		viewMode:       ViewList,
		searchMode:     searchMode,
	}

	// Apply visibility filter (showHidden is false by default)
	visibleHosts := m.applyVisibilityFilter(hosts)
	m.hosts = visibleHosts

	// Sort hosts according to the default sort mode
	sortedHosts := m.sortHosts(visibleHosts)

	// Create the search input. The filter bar draws its own prompt.
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "filter hosts (regex ok)"
	ti.CharLimit = 80
	ti.Width = 80
	if searchMode {
		ti.Focus()
	}

	// Create the table with initial dimensions (will be updated on first WindowSizeMsg)
	paneW, _ := m.hostsPaneDimensions()
	includeJump := m.shouldShowJumpColumn(sortedHosts, paneW)
	columns := m.buildTableColumns(sortedHosts, paneW, includeJump)
	m.hasJumpCol = includeJump

	now := time.Now()
	allKnown := m.knownHosts()
	rows := make([]table.Row, 0, len(sortedHosts))
	for i, host := range sortedHosts {
		statusIndicator := m.getPingStatusIndicator(host.Name)
		tagsStr := formatTagsInline(host.EffectiveTags())

		var lastLoginStr string
		if historyManager != nil {
			if lastConnect, exists := historyManager.GetLastConnectionTime(host.Name); exists {
				lastLoginStr = formatTimeAgoAt(now, lastConnect)
			}
		}

		marker := rowMarker(false, i == 0)
		nameCell := statusIndicator + " " + host.Name
		if includeJump {
			rows = append(rows, table.Row{
				marker,
				nameCell,
				host.Hostname,
				formatJumpCell(host, allKnown),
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

	// Create the table with initial height (will be updated on first WindowSizeMsg)
	t := table.New(
		table.WithColumns(columns),
		table.WithRows(rows),
		table.WithFocused(!searchMode),
		table.WithHeight(10),
	)

	// Style the table
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(SecondaryColor)).
		BorderBottom(true).
		Bold(false)
	s.Selected = m.styles.Selected

	t.SetStyles(s)

	// Update the model with the table and other properties
	m.table = t
	m.searchInput = ti
	m.filteredHosts = sortedHosts

	// Initialize table styles based on initial focus state
	m.updateTableStyles()

	// The table height will be properly set on the first WindowSizeMsg
	// when m.ready becomes true and actual terminal dimensions are known

	return m
}

// RunInteractiveMode starts the interactive TUI interface
func RunInteractiveMode(hosts []config.SSHHost, configFile string, searchMode bool, currentVersion string, noUpdateCheck bool) error {
	m := NewModel(hosts, configFile, searchMode, currentVersion, noUpdateCheck)

	// Start the application in alt screen mode for clean output
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	if err != nil {
		return fmt.Errorf("error running TUI: %w", err)
	}

	return nil
}

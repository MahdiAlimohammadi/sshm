package ui

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/connectivity"
	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/tmux"
	"github.com/Gu1llaum-3/sshm/internal/version"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Messages for SSH ping functionality, version checking, and error clearing
type (
	pingResultMsg   *connectivity.HostPingResult
	versionCheckMsg *version.UpdateInfo
	versionErrorMsg error
	errorMsg        string
	clearErrorMsg   struct{ seq int }
	tmuxDoneMsg     struct{ err error }
)

// startPingAllCmd creates a command to ping all hosts with bounded worker-pool concurrency.
func (m *Model) startPingAllCmd() tea.Cmd {
	if m.pingManager == nil || len(m.hosts) == 0 {
		return nil
	}
	m.pingRunID++
	m.pingManager.MarkConnecting(m.hosts)
	if m.ready {
		m.updateTableRows()
	}

	cmds := make([]tea.Cmd, 0, len(m.hosts))
	for _, host := range m.hosts {
		cmds = append(cmds, pingSingleHostCmd(m.pingManager, host))
	}
	return tea.Batch(cmds...)
}

// pingSingleHostCmd creates a command to ping a single host
func pingSingleHostCmd(pingManager *connectivity.PingManager, host config.SSHHost) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()

		result := pingManager.PingHost(ctx, host)
		return pingResultMsg(result)
	}
}

// checkVersionCmd creates a command to check for version updates
func checkVersionCmd(currentVersion string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		updateInfo, err := version.CheckForUpdates(ctx, currentVersion)
		if err != nil {
			return versionErrorMsg(err)
		}
		return versionCheckMsg(updateInfo)
	}
}

// Init initializes the model
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd

	// Basic initialization commands
	cmds = append(cmds, textinput.Blink)

	// Check for version updates if we have a current version and updates are enabled
	if m.currentVersion != "" && m.appConfig.IsUpdateCheckEnabled() {
		cmds = append(cmds, checkVersionCmd(m.currentVersion))
	}

	// Show the host status right away unless the config turns it off
	if m.appConfig.IsPingOnStart() {
		cmds = append(cmds, m.startPingAllCmd())
	}

	return tea.Batch(cmds...)
}

// Update handles model updates
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// Handle different message types
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// Update terminal size and recalculate styles
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		m.ready = true

		// Update table height and columns based on new window size
		m.searchInput.Width = max(m.width-8, 12)
		m.updateTableStyles()
		m.updateTableRows()

		// Update sub-forms if they exist
		if m.addForm != nil {
			m.addForm.width = m.width
			m.addForm.height = m.height
			m.addForm.styles = m.styles
		}
		if m.editForm != nil {
			m.editForm.width = m.width
			m.editForm.height = m.height
			m.editForm.styles = m.styles
		}
		if m.moveForm != nil {
			m.moveForm.width = m.width
			m.moveForm.height = m.height
			m.moveForm.styles = m.styles
			if m.moveForm.fileSelector != nil {
				m.moveForm.fileSelector.width = m.width
				m.moveForm.fileSelector.height = m.height
				m.moveForm.fileSelector.styles = m.styles
			}
		}
		if m.infoForm != nil {
			m.infoForm.width = m.width
			m.infoForm.height = m.height
			m.infoForm.styles = m.styles
		}
		if m.portForwardForm != nil {
			m.portForwardForm.width = m.width
			m.portForwardForm.height = m.height
			m.portForwardForm.styles = m.styles
		}
		if m.helpForm != nil {
			m.helpForm.width = m.width
			m.helpForm.height = m.height
			m.helpForm.styles = m.styles
		}
		if m.fileSelectorForm != nil {
			m.fileSelectorForm.width = m.width
			m.fileSelectorForm.height = m.height
			m.fileSelectorForm.styles = m.styles
		}
		if m.tmuxForm != nil {
			m.tmuxForm.width = m.width
			m.tmuxForm.height = m.height
			m.tmuxForm.styles = m.styles
		}
		if m.recentForm != nil {
			m.recentForm.width = m.width
			m.recentForm.height = m.height
			m.recentForm.styles = m.styles
		}
		if m.groupsForm != nil {
			m.groupsForm.width = m.width
			m.groupsForm.height = m.height
			m.groupsForm.styles = m.styles
		}
		if m.groupForm != nil {
			m.groupForm.width = m.width
			m.groupForm.height = m.height
			m.groupForm.styles = m.styles
		}
		if m.jumpForm != nil {
			m.jumpForm.width = m.width
			m.jumpForm.height = m.height
			m.jumpForm.styles = m.styles
		}
		if m.syncForm != nil {
			m.syncForm.width = m.width
			m.syncForm.height = m.height
			m.syncForm.styles = m.styles
		}
		return m, nil

	case pingResultMsg:
		if msg != nil {
			m.updatePingStatusRow(msg.HostName)
		}
		return m, nil

	case versionCheckMsg:
		if msg != nil {
			m.updateInfo = msg
			if m.ready {
				m.updateTableHeight()
			}
		}
		return m, nil

	case versionErrorMsg:
		return m, nil

	case errorMsg:
		if string(msg) == "clear" {
			m.showingError = false
			m.errorMessage = ""
			if m.ready {
				m.updateTableHeight()
			}
		}
		return m, nil

	case clearErrorMsg:
		if msg.seq == m.errorSeq {
			m.showingError = false
			m.errorMessage = ""
			if m.ready {
				m.updateTableHeight()
			}
		}
		return m, nil

	case addFormSubmitMsg:
		if msg.err != nil {
			if m.addForm != nil {
				m.addForm.err = msg.err.Error()
			}
			return m, nil
		}
		if err := m.reloadHostsFromConfig(); err != nil {
			m.viewMode = ViewList
			m.addForm = nil
			m.table.Focus()
			return m, m.flashError(fmt.Sprintf("Could not reload SSH config: %v", err))
		}
		m.viewMode = ViewList
		m.addForm = nil
		m.table.Focus()
		return m, nil

	case addFormCancelMsg:
		m.viewMode = ViewList
		m.addForm = nil
		m.table.Focus()
		return m, nil

	case editFormSubmitMsg:
		if msg.err != nil {
			if m.editForm != nil {
				m.editForm.err = msg.err.Error()
			}
			return m, nil
		}
		if err := m.reloadHostsFromConfig(); err != nil {
			m.viewMode = ViewList
			m.editForm = nil
			m.table.Focus()
			return m, m.flashError(fmt.Sprintf("Could not reload SSH config: %v", err))
		}
		m.viewMode = ViewList
		m.editForm = nil
		m.table.Focus()
		return m, nil

	case editFormCancelMsg:
		m.viewMode = ViewList
		m.editForm = nil
		m.table.Focus()
		return m, nil

	case moveFormSubmitMsg:
		m.viewMode = ViewList
		m.moveForm = nil
		m.table.Focus()
		if msg.err != nil {
			return m, m.flashError(fmt.Sprintf("Move failed: %v", msg.err))
		}
		if err := m.reloadHostsFromConfig(); err != nil {
			return m, m.flashError(fmt.Sprintf("Could not reload SSH config: %v", err))
		}
		return m, nil

	case moveFormCancelMsg:
		m.viewMode = ViewList
		m.moveForm = nil
		m.table.Focus()
		return m, nil

	case infoFormCancelMsg:
		m.viewMode = ViewList
		m.infoForm = nil
		m.table.Focus()
		return m, nil

	case fileSelectorMsg:
		if msg.cancelled {
			m.viewMode = ViewList
			m.fileSelectorForm = nil
			m.table.Focus()
			return m, nil
		}
		m.addForm = NewAddForm("", m.styles, m.width, m.height, msg.selectedFile)
		m.addForm.SetJumpCandidates(m.knownHosts())
		m.viewMode = ViewAdd
		m.fileSelectorForm = nil
		return m, textinput.Blink

	case infoFormEditMsg:
		editForm, err := NewEditForm(msg.hostName, m.styles, m.width, m.height, m.configFile)
		if err != nil {
			m.viewMode = ViewList
			m.infoForm = nil
			m.table.Focus()
			return m, m.flashError(fmt.Sprintf("Could not open editor: %v", err))
		}
		editForm.SetJumpCandidates(m.knownHosts())
		m.editForm = editForm
		m.infoForm = nil
		m.viewMode = ViewEdit
		return m, textinput.Blink

	case portForwardSubmitMsg:
		if msg.err != nil {
			if m.portForwardForm != nil {
				m.portForwardForm.err = msg.err.Error()
			}
			return m, nil
		}
		if len(msg.sshArgs) > 0 {
			sshCmd := exec.Command("ssh", msg.sshArgs...)
			if m.historyManager != nil && m.portForwardForm != nil {
				_ = m.historyManager.RecordConnection(m.portForwardForm.hostName)
			}
			return m, tea.ExecProcess(sshCmd, func(err error) tea.Msg {
				return tea.Quit()
			})
		}
		m.viewMode = ViewList
		m.portForwardForm = nil
		m.table.Focus()
		return m, nil

	case portForwardCancelMsg:
		m.viewMode = ViewList
		m.portForwardForm = nil
		m.table.Focus()
		return m, nil

	case helpCloseMsg:
		m.viewMode = ViewList
		m.helpForm = nil
		m.focusTable()
		return m, nil

	case jumpCancelMsg:
		m.viewMode = ViewList
		m.jumpForm = nil
		m.focusTable()
		return m, nil

	case jumpConnectMsg:
		m.viewMode = ViewList
		m.jumpForm = nil
		m.focusTable()
		return m, m.connectToHostWithJump(msg.targetHost, msg.jumpHost, true)

	case jumpSetTravelMsg:
		if m.appConfig == nil {
			def := config.GetDefaultAppConfig()
			m.appConfig = &def
		}
		m.appConfig.TravelJumpHost = msg.jumpHost
		if err := config.SaveAppConfig(m.appConfig); err != nil {
			if m.jumpForm != nil {
				m.jumpForm.err = fmt.Sprintf("Could not save travel jump: %v", err)
				return m, nil
			}
			return m, m.flashError(fmt.Sprintf("Could not save travel jump: %v", err))
		}
		m.travelJump = msg.jumpHost
		m.jumpForm = nil
		m.viewMode = ViewList
		m.updateTableRows()
		m.focusTable()
		return m, nil

	case jumpBulkApplyMsg:
		if _, err := config.BulkUpdateProxyJump(msg.hosts, msg.jumpHost, m.configFile); err != nil {
			if m.jumpForm != nil {
				m.jumpForm.err = err.Error()
				return m, nil
			}
			return m, m.flashError(err.Error())
		}
		m.jumpForm = nil
		m.viewMode = ViewList
		if err := m.reloadHostsFromConfig(); err != nil {
			return m, m.flashError(fmt.Sprintf("Updated ProxyJump, but reload failed: %v", err))
		}
		m.focusTable()
		return m, nil

	case syncCloseMsg:
		m.viewMode = ViewList
		m.syncForm = nil
		m.focusTable()
		return m, nil

	case syncStatusMsg, syncActionDoneMsg:
		if doneMsg, ok := msg.(syncActionDoneMsg); ok && doneMsg.err == nil && doneMsg.appCfg != nil {
			m.appConfig = doneMsg.appCfg
			if doneMsg.result != nil && doneMsg.result.Action == "pull" {
				if err := m.reloadHostsFromConfig(); err != nil {
					return m, m.flashError(fmt.Sprintf("Pulled, but reload failed: %v", err))
				}
				if m.groupStore != nil {
					_ = m.groupStore.Reload()
				}
			}
		}
		if m.syncForm != nil {
			var newForm *syncFormModel
			newForm, cmd = m.syncForm.Update(msg)
			m.syncForm = newForm
			return m, cmd
		}
		return m, nil

	case tmuxSubmitMsg:
		if len(msg.hosts) == 0 {
			m.viewMode = ViewList
			m.tmuxForm = nil
			m.recentForm = nil
			if m.searchMode {
				m.searchInput.Focus()
			} else {
				m.table.Focus()
			}
			return m, nil
		}

		// Record the connections in history before attaching.
		if m.historyManager != nil {
			for _, host := range msg.hosts {
				if err := m.historyManager.RecordConnection(host); err != nil {
					fmt.Printf("Warning: Could not record connection history for %s: %v\n", host, err)
				}
			}
		}

		baseName := tmux.SessionName(msg.hosts, msg.sessionName)
		session := tmux.UniqueSessionName(baseName)
		if m.recentStore != nil {
			// Save the base name so reopening reuses the same name and gets a
			// fresh suffix only when the previous tmux session is still alive.
			if err := m.recentStore.Add(tmux.RecentSession{
				Name:   baseName,
				Hosts:  msg.hosts,
				Layout: msg.layout,
			}); err != nil {
				fmt.Printf("Warning: Could not remember tmux session: %v\n", err)
			}
		}
		tmuxCmd := tmux.CommandWithJump(msg.hosts, msg.layout, session, m.configFile, func(hostName string) string {
			return m.effectiveJumpForHost(hostName)
		})

		m.tmuxForm = nil
		m.recentForm = nil
		m.viewMode = ViewList
		m.focusTable()

		return m, tea.ExecProcess(tmuxCmd, func(err error) tea.Msg {
			return tmuxDoneMsg{err: err}
		})

	case tmuxDoneMsg:
		// Back from tmux: keep the marks when it failed so the user can retry.
		if msg.err != nil {
			return m, m.flashError(fmt.Sprintf("tmux: %v", msg.err))
		}
		m.selectedHosts = nil
		m.updateTableRows()
		return m, nil

	case tmuxCancelMsg:
		// Cancel: return to where the tmux picker was opened from
		m.viewMode = ViewList
		m.tmuxForm = nil
		m.recentForm = nil
		if m.tmuxOrigin == ViewGroups && m.groupStore != nil {
			m.tmuxOrigin = ViewList
			m.refreshGroups("")
			m.viewMode = ViewGroups
			return m, nil
		}
		m.tmuxOrigin = ViewList
		if m.searchMode {
			m.searchInput.Focus()
		} else {
			m.table.Focus()
		}
		return m, nil

	case groupsCloseMsg:
		m.viewMode = ViewList
		m.groupsForm = nil
		m.focusTable()
		return m, nil

	case groupOpenMsg:
		return m.openGroupInTmux(msg.group)

	case groupCreateMsg:
		return m.openGroupForm("", nil, "", ViewGroups)

	case groupEditMsg:
		return m.openGroupForm(msg.group.Name, msg.group.Hosts, msg.group.Name, ViewGroups)

	case groupDeleteMsg:
		if m.groupStore == nil {
			return m, m.flashError("Groups are not available.")
		}
		if err := m.groupStore.Delete(msg.name); err != nil {
			return m, m.flashError(fmt.Sprintf("Could not delete group: %v", err))
		}
		m.refreshGroups(fmt.Sprintf("Deleted %q", msg.name))
		m.viewMode = ViewGroups
		return m, nil

	case groupFormCancelMsg:
		m.groupForm = nil
		if m.groupFormOrigin == ViewGroups {
			m.refreshGroups("")
			m.viewMode = ViewGroups
			return m, nil
		}
		m.viewMode = ViewList
		m.focusTable()
		return m, nil

	case groupSaveMsg:
		if m.groupStore == nil {
			if m.groupForm != nil {
				m.groupForm.invalid = "Groups are not available."
			}
			return m, nil
		}
		if err := m.groupStore.Update(msg.previous, msg.group); err != nil {
			if m.groupForm != nil {
				m.groupForm.invalid = err.Error()
			}
			return m, nil
		}
		m.groupForm = nil
		m.refreshGroups(fmt.Sprintf("Saved %q", msg.group.Name))
		m.viewMode = ViewGroups
		return m, nil

	case tea.KeyMsg:
		// Top-level pillars share one navigation model: 1/2/3 jump straight
		// to hosts, groups or recent, and left/right cycle between them.
		if updated, navCmd, handled := m.handleSectionNavigation(msg); handled {
			return updated, navCmd
		}

		// Handle view-specific key presses
		switch m.viewMode {
		case ViewAdd:
			if m.addForm != nil {
				var newForm *addFormModel
				newForm, cmd = m.addForm.Update(msg)
				m.addForm = newForm
				return m, cmd
			}
		case ViewEdit:
			if m.editForm != nil {
				var updatedModel tea.Model
				updatedModel, cmd = m.editForm.Update(msg)
				m.editForm = updatedModel.(*editFormModel)
				return m, cmd
			}
		case ViewMove:
			if m.moveForm != nil {
				var newForm *moveFormModel
				newForm, cmd = m.moveForm.Update(msg)
				m.moveForm = newForm
				return m, cmd
			}
		case ViewInfo:
			if m.infoForm != nil {
				var newForm *infoFormModel
				newForm, cmd = m.infoForm.Update(msg)
				m.infoForm = newForm
				return m, cmd
			}
		case ViewPortForward:
			if m.portForwardForm != nil {
				var newForm *portForwardModel
				newForm, cmd = m.portForwardForm.Update(msg)
				m.portForwardForm = newForm
				return m, cmd
			}
		case ViewHelp:
			if m.helpForm != nil {
				var newForm *helpModel
				newForm, cmd = m.helpForm.Update(msg)
				m.helpForm = newForm
				return m, cmd
			}
		case ViewFileSelector:
			if m.fileSelectorForm != nil {
				var newForm *fileSelectorModel
				newForm, cmd = m.fileSelectorForm.Update(msg)
				m.fileSelectorForm = newForm
				return m, cmd
			}
		case ViewTmux:
			if m.tmuxForm != nil {
				var newForm *tmuxFormModel
				newForm, cmd = m.tmuxForm.Update(msg)
				m.tmuxForm = newForm
				return m, cmd
			}
		case ViewRecent:
			if m.recentForm != nil {
				var newForm *recentFormModel
				newForm, cmd = m.recentForm.Update(msg)
				m.recentForm = newForm
				return m, cmd
			}
		case ViewGroups:
			if m.groupsForm != nil {
				var newForm *groupsModel
				newForm, cmd = m.groupsForm.Update(msg)
				m.groupsForm = newForm
				return m, cmd
			}
		case ViewGroupForm:
			if m.groupForm != nil {
				var newForm *groupFormModel
				newForm, cmd = m.groupForm.Update(msg)
				m.groupForm = newForm
				return m, cmd
			}
		case ViewJump:
			if m.jumpForm != nil {
				var newForm *jumpFormModel
				newForm, cmd = m.jumpForm.Update(msg)
				m.jumpForm = newForm
				return m, cmd
			}
		case ViewSync:
			if m.syncForm != nil {
				var newForm *syncFormModel
				newForm, cmd = m.syncForm.Update(msg)
				m.syncForm = newForm
				return m, cmd
			}
		case ViewList:
			// Handle list view keys
			return m.handleListViewKeys(msg)
		}

	default:
		// Forward non-key messages (like cursor.BlinkMsg) only to the active view.
		switch m.viewMode {
		case ViewAdd:
			if m.addForm != nil {
				m.addForm, cmd = m.addForm.Update(msg)
				return m, cmd
			}
		case ViewEdit:
			if m.editForm != nil {
				updatedModel, editCmd := m.editForm.Update(msg)
				m.editForm = updatedModel.(*editFormModel)
				return m, editCmd
			}
		case ViewPortForward:
			if m.portForwardForm != nil {
				m.portForwardForm, cmd = m.portForwardForm.Update(msg)
				return m, cmd
			}
		case ViewTmux:
			if m.tmuxForm != nil {
				m.tmuxForm, cmd = m.tmuxForm.Update(msg)
				return m, cmd
			}
		case ViewGroupForm:
			if m.groupForm != nil {
				m.groupForm, cmd = m.groupForm.Update(msg)
				return m, cmd
			}
		case ViewGroups:
			if m.groupsForm != nil && m.groupsForm.filtering {
				m.groupsForm, cmd = m.groupsForm.Update(msg)
				return m, cmd
			}
		case ViewRecent:
			if m.recentForm != nil && m.recentForm.filtering {
				m.recentForm, cmd = m.recentForm.Update(msg)
				return m, cmd
			}
		case ViewJump:
			if m.jumpForm != nil {
				m.jumpForm, cmd = m.jumpForm.Update(msg)
				return m, cmd
			}
		case ViewSync:
			if m.syncForm != nil {
				m.syncForm, cmd = m.syncForm.Update(msg)
				return m, cmd
			}
		case ViewList:
			if m.searchMode {
				m.searchInput, cmd = m.searchInput.Update(msg)
				return m, cmd
			}
		}
	}

	return m, cmd
}

// dashboardSections is the left-to-right order of the top-level pillars.
var dashboardSections = []ViewMode{ViewList, ViewGroups, ViewRecent}

// handleSectionNavigation routes the global pillar keys. It returns handled
// false whenever the key belongs to the active view instead, so the normal
// key handling (search input, forms, dialogs) keeps working.
func (m Model) handleSectionNavigation(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	if m.deleteMode {
		return m, nil, false
	}
	switch m.viewMode {
	case ViewList:
		// Digits are part of a search query while the filter has focus.
		if m.searchMode {
			return m, nil, false
		}
	case ViewGroups:
		if m.groupsForm != nil &&
			(m.groupsForm.confirmDelete != "" || m.groupsForm.isFiltering()) {
			return m, nil, false
		}
	case ViewRecent:
		if m.recentForm != nil && m.recentForm.isFiltering() {
			return m, nil, false
		}
	default:
		return m, nil, false
	}

	key := msg.String()
	target := m.viewMode
	switch key {
	case "1":
		target = ViewList
	case "2":
		target = ViewGroups
	case "3":
		target = ViewRecent
	case "left":
		target = m.adjacentSection(-1)
	case "right":
		target = m.adjacentSection(1)
	default:
		return m, nil, false
	}

	updated, cmd := m.switchSection(target)
	return updated, cmd, true
}

// adjacentSection returns the pillar before or after the active one, wrapping
// around so left/right always move somewhere.
func (m Model) adjacentSection(delta int) ViewMode {
	current := 0
	for i, section := range dashboardSections {
		if section == m.viewMode {
			current = i
			break
		}
	}
	next := (current + delta + len(dashboardSections)) % len(dashboardSections)
	return dashboardSections[next]
}

// switchSection activates one of the three pillars, reloading its data while
// keeping the cursor position the user had in that section.
func (m Model) switchSection(target ViewMode) (tea.Model, tea.Cmd) {
	if target == m.viewMode {
		return m, nil
	}
	switch target {
	case ViewGroups:
		if m.groupStore == nil {
			return m, m.flashError("Groups are not available.")
		}
		m.refreshGroups("")
		m.viewMode = ViewGroups
		return m, nil
	case ViewRecent:
		if m.recentStore == nil {
			return m, m.flashError("Recent tmux sessions are not available.")
		}
		m.refreshRecent()
		m.viewMode = ViewRecent
		return m, nil
	case ViewList:
		m.viewMode = ViewList
		m.focusTable()
		return m, nil
	}
	return m, nil
}

// refreshRecent reloads remembered sessions into the recent pillar.
func (m *Model) refreshRecent() {
	if m.recentStore == nil {
		return
	}
	if m.recentForm == nil {
		m.recentForm = NewRecentForm(nil, m.styles, m.width, m.height)
	}
	m.recentForm.setSessions(m.recentStore.List())
}

func (m Model) handleListViewKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	key := msg.String()

	switch key {
	case "esc", "ctrl+c":
		if m.deleteMode {
			// Exit delete mode
			m.deleteMode = false
			m.deleteHost = nil
			m.table.Focus()
			return m, nil
		}
		// In the search, Esc clears the text before it can quit
		if key == "esc" && m.searchMode && m.searchInput.Value() != "" {
			m.searchInput.SetValue("")
			m.applySearchFilter()
			return m, nil
		}
		// Use configurable key bindings for quit
		if m.appConfig != nil && m.appConfig.KeyBindings.ShouldQuitOnKey(key) {
			return m, tea.Quit
		}
	case "q":
		if !m.searchMode && !m.deleteMode {
			// Use configurable key bindings for quit
			if m.appConfig != nil && m.appConfig.KeyBindings.ShouldQuitOnKey(key) {
				return m, tea.Quit
			}
		}
	case "/", "ctrl+f":
		if !m.searchMode && !m.deleteMode {
			// Don't trigger filtering when entering search mode - wait for user input
			return m, m.focusSearch()
		}
	case "up", "ctrl+p":
		if m.searchMode {
			before := m.table.Cursor()
			m.table.MoveUp(1)
			m.refreshCursorMarker(before)
			return m, nil
		}
	case "down", "ctrl+n":
		if m.searchMode {
			before := m.table.Cursor()
			m.table.MoveDown(1)
			m.refreshCursorMarker(before)
			return m, nil
		}
	case "tab":
		if !m.deleteMode {
			// Switch focus between search input and table
			if m.searchMode {
				m.focusTable()
				return m, nil
			}
			// Don't trigger filtering when switching to search mode
			return m, m.focusSearch()
		}
	case "enter":
		if m.searchMode {
			// Connect to the selected result; without result, stay in the search
			return m, m.connectToSelectedHost()
		} else if m.deleteMode {
			// Confirm deletion
			var err error
			if m.deleteHost != nil {
				err = config.DeleteSSHHostWithLine(*m.deleteHost)
			}
			if err != nil {
				m.deleteMode = false
				m.deleteHost = nil
				m.table.Focus()
				return m, m.flashError(fmt.Sprintf("Delete failed: %v", err))
			}
			if m.deleteHost != nil {
				m.removeSelectedHost(m.deleteHost.Name)
			}
			m.deleteMode = false
			m.deleteHost = nil
			m.table.Focus()
			if err := m.reloadHostsFromConfig(); err != nil {
				return m, m.flashError(fmt.Sprintf("Deleted host, but reload failed: %v", err))
			}
			return m, nil
		} else if cmd := m.connectToSelectedHost(); cmd != nil {
			return m, cmd
		}
	case " ":
		if !m.searchMode && !m.deleteMode {
			// Mark/unmark the selected host for a tmux session
			if name, ok := m.currentHostName(); ok {
				m.toggleHostSelection(name)
				m.refreshSelectionAtCursor()
			}
			return m, nil
		}
	case "ctrl+a":
		if !m.searchMode && !m.deleteMode {
			// Mark every listed host
			m.selectAllFilteredHosts()
			m.updateTableRows()
			return m, nil
		}
	case "ctrl+x":
		if !m.searchMode && !m.deleteMode {
			// Clear all marks
			m.selectedHosts = nil
			m.updateTableRows()
			return m, nil
		}
	case "t":
		if !m.searchMode && !m.deleteMode {
			return m.openTmuxForm()
		}
	case "J":
		if !m.searchMode && !m.deleteMode {
			return m.openJumpForm(jumpModeConnect)
		}
	case "B":
		if !m.searchMode && !m.deleteMode {
			return m.openJumpForm(jumpModeBulk)
		}
	case "S":
		if !m.searchMode && !m.deleteMode {
			return m.openSyncForm()
		}
	case "R":
		if !m.searchMode && !m.deleteMode {
			return m.openRecentSessions()
		}
	case "g":
		if !m.searchMode && !m.deleteMode {
			return m.openGroups()
		}
	case "G":
		if !m.searchMode && !m.deleteMode {
			if m.groupStore == nil {
				return m, m.flashError("Groups are not available.")
			}
			if len(m.selectedHosts) == 0 {
				return m, m.flashError("Mark hosts with Space first (Ctrl+A marks all).")
			}
			return m.openGroupForm("", append([]string(nil), m.selectedHosts...), "", ViewList)
		}
	case "ctrl+t":
		// Also reachable while typing a search
		return m.openTmuxForm()
	case "e":
		if !m.searchMode && !m.deleteMode {
			// Edit the selected host
			if hostName, ok := m.currentHostName(); ok {
				editForm, err := NewEditForm(hostName, m.styles, m.width, m.height, m.configFile)
				if err != nil {
					return m, m.flashError(fmt.Sprintf("Could not open editor: %v", err))
				}
				editForm.SetJumpCandidates(m.knownHosts())
				m.editForm = editForm
				m.viewMode = ViewEdit
				return m, textinput.Blink
			}
		}
	case "m":
		if !m.searchMode && !m.deleteMode {
			// Move the selected host to another config file
			if hostName, ok := m.currentHostName(); ok {
				moveForm, err := NewMoveForm(hostName, m.styles, m.width, m.height, m.configFile)
				if err != nil {
					return m, m.flashError(err.Error())
				}
				m.moveForm = moveForm
				m.viewMode = ViewMove
				return m, textinput.Blink
			}
		}
	case "i":
		if !m.searchMode && !m.deleteMode {
			// Show info for the selected host
			if hostName, ok := m.currentHostName(); ok {
				infoForm, err := NewInfoForm(hostName, m.styles, m.width, m.height, m.configFile)
				if err != nil {
					return m, m.flashError(fmt.Sprintf("Could not load host info: %v", err))
				}
				m.infoForm = infoForm
				m.viewMode = ViewInfo
				return m, nil
			}
		}
	case "a":
		if !m.searchMode && !m.deleteMode {
			// Check if there are multiple config files starting from the current base config
			var configFiles []string
			var err error

			if m.configFile != "" {
				// Use the specified config file as base
				configFiles, err = config.GetAllConfigFilesFromBase(m.configFile)
			} else {
				// Use the default config file as base
				configFiles, err = config.GetAllConfigFiles()
			}

			if err != nil || len(configFiles) <= 1 {
				// Only one config file (or error), go directly to add form
				var targetConfig string
				if len(configFiles) == 1 {
					targetConfig = configFiles[0]
				} else {
					targetConfig = m.configFile
				}
				m.addForm = NewAddForm("", m.styles, m.width, m.height, targetConfig)
				m.addForm.SetJumpCandidates(m.knownHosts())
				m.viewMode = ViewAdd
			} else {
				// Multiple config files, show file selector
				fileSelectorForm, err := NewFileSelectorFromBase("Select config file to add host to:", m.styles, m.width, m.height, m.configFile)
				if err != nil {
					// Fallback to default behavior if file selector fails
					m.addForm = NewAddForm("", m.styles, m.width, m.height, m.configFile)
					m.addForm.SetJumpCandidates(m.knownHosts())
					m.viewMode = ViewAdd
				} else {
					m.fileSelectorForm = fileSelectorForm
					m.viewMode = ViewFileSelector
				}
			}
			return m, textinput.Blink
		}
	case "d":
		if !m.searchMode && !m.deleteMode {
			// Delete the selected host
			hosts := m.listedHosts()
			cursor := m.table.Cursor()
			if cursor >= 0 && cursor < len(hosts) {
				targetHost := hosts[cursor]
				m.deleteMode = true
				m.deleteHost = &targetHost
				m.table.Blur()
				return m, nil
			}
		}
	case "p":
		if !m.searchMode && !m.deleteMode {
			// Ping all hosts
			return m, m.startPingAllCmd()
		}
	case "f":
		if !m.searchMode && !m.deleteMode {
			// Port forwarding for the selected host
			if hostName, ok := m.currentHostName(); ok {
				m.portForwardForm = NewPortForwardForm(hostName, m.styles, m.width, m.height, m.configFile, m.historyManager)
				m.portForwardForm.travelJump = m.travelJump
				m.viewMode = ViewPortForward
				return m, textinput.Blink
			}
		}
	case "pgup", "ctrl+u":
		if !m.searchMode && !m.deleteMode {
			before := m.table.Cursor()
			m.table.MoveUp(10)
			m.refreshCursorMarker(before)
			return m, nil
		}
	case "pgdown", "ctrl+d":
		if !m.searchMode && !m.deleteMode {
			before := m.table.Cursor()
			m.table.MoveDown(10)
			m.refreshCursorMarker(before)
			return m, nil
		}
	case "home":
		if !m.searchMode && !m.deleteMode {
			before := m.table.Cursor()
			m.table.GotoTop()
			m.refreshCursorMarker(before)
			return m, nil
		}
	case "end":
		if !m.searchMode && !m.deleteMode {
			before := m.table.Cursor()
			m.table.GotoBottom()
			m.refreshCursorMarker(before)
			return m, nil
		}
	case "h", "?":
		if !m.searchMode && !m.deleteMode {
			// Show help
			m.helpForm = NewHelpForm(m.styles, m.width, m.height)
			m.viewMode = ViewHelp
			return m, nil
		}
	case "H":
		if !m.searchMode && !m.deleteMode {
			// Toggle visibility of hidden hosts
			m.showHidden = !m.showHidden
			m.hosts = m.sortHosts(m.applyVisibilityFilter(m.allHosts))
			if m.searchInput.Value() != "" {
				m.filteredHosts = m.filterHosts(m.searchInput.Value())
			} else {
				m.filteredHosts = m.hosts
			}
			m.updateTableRows()
			return m, nil
		}
	case "s":
		if !m.searchMode && !m.deleteMode {
			// Cycle through sort modes (only 2 modes now)
			m.sortMode = (m.sortMode + 1) % 2
			// Re-apply the current filter with the new sort mode
			if m.searchInput.Value() != "" {
				m.filteredHosts = m.filterHosts(m.searchInput.Value())
			} else {
				m.filteredHosts = m.sortHosts(m.hosts)
			}
			m.updateTableRows()
			return m, nil
		}
	case "r":
		if !m.searchMode && !m.deleteMode {
			// Switch to sort by recent (last used)
			m.sortMode = SortByLastUsed
			// Re-apply the current filter with the new sort mode
			if m.searchInput.Value() != "" {
				m.filteredHosts = m.filterHosts(m.searchInput.Value())
			} else {
				m.filteredHosts = m.sortHosts(m.hosts)
			}
			m.updateTableRows()
			return m, nil
		}
	case "n":
		if !m.searchMode && !m.deleteMode {
			// Switch to sort by name
			m.sortMode = SortByName
			// Re-apply the current filter with the new sort mode
			if m.searchInput.Value() != "" {
				m.filteredHosts = m.filterHosts(m.searchInput.Value())
			} else {
				m.filteredHosts = m.sortHosts(m.hosts)
			}
			m.updateTableRows()
			return m, nil
		}
	}

	// Update the appropriate component based on mode
	if m.searchMode {
		oldValue := m.searchInput.Value()
		m.searchInput, cmd = m.searchInput.Update(msg)
		// Update filtered hosts only if the search value has changed
		if m.searchInput.Value() != oldValue {
			m.applySearchFilter()
		}
	} else {
		before := m.table.Cursor()
		m.table, cmd = m.table.Update(msg)
		if m.table.Cursor() != before {
			// Fast O(1) cursor arrow redraw without rebuilding all rows/widths.
			m.refreshCursorMarker(before)
		}
	}

	return m, cmd
}

// reloadHostsFromConfig re-parses the active SSH config and refreshes filtered rows.
func (m *Model) reloadHostsFromConfig() error {
	var parsedHosts []config.SSHHost
	var err error
	if m.configFile != "" {
		parsedHosts, err = config.ParseSSHConfigFile(m.configFile)
	} else {
		parsedHosts, err = config.ParseSSHConfig()
	}
	if err != nil {
		return err
	}
	m.allHosts = parsedHosts
	m.hosts = m.sortHosts(m.applyVisibilityFilter(parsedHosts))
	if m.searchInput.Value() != "" {
		m.filteredHosts = m.filterHosts(m.searchInput.Value())
	} else {
		m.filteredHosts = m.sortHosts(m.hosts)
	}
	m.updateTableRows()
	return nil
}

// focusSearch gives the keyboard focus to the search input
func (m *Model) focusSearch() tea.Cmd {
	m.searchMode = true
	m.updateTableStyles()
	m.table.Blur()
	m.searchInput.Focus()
	return textinput.Blink
}

// applySearchFilter lists the hosts matching the search text and selects the
// first one, so that Enter connects to the best match
func (m *Model) applySearchFilter() {
	if m.searchInput.Value() != "" {
		m.filteredHosts = m.filterHosts(m.searchInput.Value())
	} else {
		m.filteredHosts = m.sortHosts(m.hosts)
	}
	targetCursor := -1
	if len(m.filteredHosts) > 0 {
		targetCursor = 0
	}
	m.updateTableRowsWithCursor(targetCursor)
}

// focusTable gives the keyboard focus back to the host table
func (m *Model) focusTable() {
	m.searchMode = false
	m.updateTableStyles()
	m.searchInput.Blur()
	m.table.Focus()
}

// flashError shows a temporary error banner in the list view.
func (m *Model) flashError(message string) tea.Cmd {
	m.errorSeq++
	seq := m.errorSeq
	m.errorMessage = message
	m.showingError = true
	if m.ready {
		m.updateTableHeight()
	}
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return clearErrorMsg{seq: seq}
	})
}

func (m Model) openJumpForm(mode jumpFormMode) (tea.Model, tea.Cmd) {
	if m.deleteMode {
		return m, nil
	}
	targetHost, _ := m.currentHostName()
	m.jumpForm = NewJumpForm(mode, targetHost, m.selectedHosts, m.knownHosts(), m.travelJump, m.styles, m.width, m.height)
	m.viewMode = ViewJump
	return m, m.jumpForm.Init()
}

func (m Model) openSyncForm() (tea.Model, tea.Cmd) {
	if m.deleteMode {
		return m, nil
	}
	m.syncForm = NewSyncForm(m.appConfig, m.configFile, m.styles, m.width, m.height)
	m.viewMode = ViewSync
	return m, m.syncForm.Init()
}

func (m Model) findHostByName(name string) (config.SSHHost, bool) {
	for _, h := range m.knownHosts() {
		if h.Name == name {
			return h, true
		}
	}
	return config.SSHHost{Name: name}, false
}

func (m Model) effectiveJumpForHost(hostName string) string {
	if m.travelJump == "" {
		return ""
	}
	h, _ := m.findHostByName(hostName)
	return config.ResolveJumpArg(h, m.travelJump)
}

// openTmuxForm opens the layout picker for the marked hosts, falling back to
// the host under the cursor when nothing is marked.
func (m Model) openTmuxForm() (tea.Model, tea.Cmd) {
	if m.deleteMode {
		return m, nil
	}
	if !tmux.Available() {
		return m, m.flashError("tmux was not found in PATH; install tmux to use multi-host sessions.")
	}
	hosts := append([]string(nil), m.selectedHosts...)
	if len(hosts) == 0 {
		if name, ok := m.currentHostName(); ok {
			hosts = []string{name}
		}
	}
	if len(hosts) == 0 {
		return m, m.flashError("No host to open in tmux.")
	}
	m.tmuxOrigin = ViewList
	m.tmuxForm = NewTmuxForm(hosts, m.styles, m.width, m.height)
	m.viewMode = ViewTmux
	return m, m.tmuxForm.Init()
}

// openRecentSessions opens the picker of remembered multi-host tmux sessions.
func (m Model) openRecentSessions() (tea.Model, tea.Cmd) {
	if !tmux.Available() {
		return m, m.flashError("tmux was not found in PATH; install tmux to use multi-host sessions.")
	}
	if m.recentStore == nil {
		return m, m.flashError("Recent tmux sessions are not available.")
	}
	m.recentForm = NewRecentForm(m.recentStore.List(), m.styles, m.width, m.height)
	m.viewMode = ViewRecent
	return m, nil
}

// openGroups opens the saved host groups list.
func (m Model) openGroups() (tea.Model, tea.Cmd) {
	if m.groupStore == nil {
		return m, m.flashError("Groups are not available.")
	}
	m.groupsForm = NewGroupsForm(m.groupStore.List(), m.styles, m.width, m.height)
	m.viewMode = ViewGroups
	return m, nil
}

// openGroupForm opens the create/edit form for a group.
func (m Model) openGroupForm(name string, selected []string, previous string, origin ViewMode) (tea.Model, tea.Cmd) {
	if m.groupStore == nil {
		return m, m.flashError("Groups are not available.")
	}
	m.groupForm = NewGroupForm(name, m.hosts, selected, previous, m.styles, m.width, m.height)
	m.groupFormOrigin = origin
	m.viewMode = ViewGroupForm
	return m, m.groupForm.Init()
}

// openGroupInTmux opens the layout picker for every host in a group.
func (m Model) openGroupInTmux(group groups.Group) (tea.Model, tea.Cmd) {
	if !tmux.Available() {
		return m, m.flashError("tmux was not found in PATH; install tmux to use multi-host sessions.")
	}
	if len(group.Hosts) == 0 {
		return m, m.flashError(fmt.Sprintf("Group %q has no hosts.", group.Name))
	}
	m.tmuxOrigin = ViewGroups
	m.tmuxForm = NewTmuxFormFor(group.Hosts, group.Name, m.styles, m.width, m.height)
	m.viewMode = ViewTmux
	return m, m.tmuxForm.Init()
}

// refreshGroups reloads the groups list after a save or delete.
func (m *Model) refreshGroups(message string) {
	if m.groupStore == nil {
		return
	}
	if m.groupsForm == nil {
		m.groupsForm = NewGroupsForm(nil, m.styles, m.width, m.height)
	}
	m.groupsForm.setGroups(m.groupStore.List())
	m.groupsForm.message = message
	m.groupsForm.confirmDelete = ""
}

// connectToSelectedHost records the selected host in the history and returns
// the command that runs ssh on it, or nil when no host is selected
func (m Model) connectToSelectedHost() tea.Cmd {
	hostName, ok := m.currentHostName()
	if !ok {
		return nil
	}
	return m.connectToHostWithJump(hostName, "", false)
}

func (m Model) connectToHostWithJump(hostName, explicitJump string, bypassTravel bool) tea.Cmd {
	// Record the connection in history
	if m.historyManager != nil {
		err := m.historyManager.RecordConnection(hostName)
		if err != nil {
			// Log the error but don't prevent the connection
			fmt.Printf("Warning: Could not record connection history: %v\n", err)
		}
	}

	var args []string
	if m.configFile != "" {
		args = append(args, "-F", m.configFile)
	}

	h, _ := m.findHostByName(hostName)
	jump := explicitJump
	if jump == "" && !bypassTravel {
		jump = m.travelJump
	}
	if jump != "" {
		if resolved := config.ResolveJumpArg(h, jump); resolved != "" {
			args = append(args, "-J", resolved)
		}
	}
	args = append(args, hostName)

	sshCmd := exec.Command("ssh", args...)
	return tea.ExecProcess(sshCmd, func(err error) tea.Msg {
		return tea.Quit()
	})
}

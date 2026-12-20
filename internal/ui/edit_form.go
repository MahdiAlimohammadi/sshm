package ui

import (
	"fmt"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/validation"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	focusAreaHosts = iota
	focusAreaProperties
)

type editFormSubmitMsg struct {
	hostname string
	err      error
}

type editFormCancelMsg struct{}

type editFormModel struct {
	hostInputs       []textinput.Model // Support for multiple hosts
	inputs           []textinput.Model
	focusArea        int // 0=hosts, 1=properties
	focused          int
	currentTab       int // 0=General, 1=Advanced (only applies when focusArea == focusAreaProperties)
	err              string
	styles           Styles
	originalName     string
	originalHosts    []string        // Store original host names for multi-host detection
	host             *config.SSHHost // Store the original host with SourceFile
	configFile       string          // Configuration file path passed by user
	actualConfigFile string          // Actual config file to use (either configFile or host.SourceFile)
	jumpCandidates   []string
	width            int
	height           int
}

// SetJumpCandidates sets available jump host candidates for ProxyJump cycling.
func (m *editFormModel) SetJumpCandidates(hosts []config.SSHHost) {
	m.jumpCandidates = jumpCandidateNames(hosts, m.originalName)
}

// NewEditForm creates a new edit form model that supports both single and multi-host editing
func NewEditForm(hostName string, styles Styles, width, height int, configFile string) (*editFormModel, error) {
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

	// Check if this host is part of a multi-host declaration
	var actualConfigFile string
	var hostNames []string
	var isMulti bool

	if configFile != "" {
		actualConfigFile = configFile
	} else {
		actualConfigFile = host.SourceFile
	}

	if actualConfigFile != "" {
		isMulti, hostNames, err = config.IsPartOfMultiHostDeclaration(hostName, actualConfigFile)
		if err != nil {
			// If we can't determine multi-host status, treat as single host
			isMulti = false
			hostNames = []string{hostName}
		}
	}

	if !isMulti {
		hostNames = []string{hostName}
	}

	// Create host inputs
	hostInputs := make([]textinput.Model, len(hostNames))
	for i, name := range hostNames {
		hostInputs[i] = textinput.New()
		hostInputs[i].Placeholder = "host-name"
		hostInputs[i].SetValue(name)
		if i == 0 {
			hostInputs[i].Focus()
		}
	}

	inputs := make([]textinput.Model, 10)

	// Hostname input
	inputs[0] = textinput.New()
	inputs[0].Placeholder = "192.168.1.100 or example.com"
	inputs[0].CharLimit = 253
	inputs[0].Width = 30
	inputs[0].SetValue(host.Hostname)

	// User input
	inputs[1] = textinput.New()
	inputs[1].Placeholder = "root"
	inputs[1].CharLimit = 100
	inputs[1].Width = 30
	inputs[1].SetValue(host.User)

	// Port input
	inputs[2] = textinput.New()
	inputs[2].Placeholder = "22"
	inputs[2].CharLimit = 5
	inputs[2].Width = 30
	inputs[2].SetValue(host.Port)

	// Identity input
	inputs[3] = textinput.New()
	inputs[3].Placeholder = "~/.ssh/id_rsa"
	inputs[3].CharLimit = 500
	inputs[3].Width = 50
	inputs[3].SetValue(host.Identity)

	// ProxyJump input
	inputs[4] = textinput.New()
	inputs[4].Placeholder = "jump-server or Ctrl+P/N to pick"
	inputs[4].CharLimit = 500
	inputs[4].Width = 30
	inputs[4].SetValue(host.ProxyJump)

	// ProxyCommand input
	inputs[5] = textinput.New()
	inputs[5].Placeholder = "ssh -W %h:%p Jumphost"
	inputs[5].CharLimit = 1000
	inputs[5].Width = 50
	inputs[5].SetValue(host.ProxyCommand)

	// Options input
	inputs[6] = textinput.New()
	inputs[6].Placeholder = "-o StrictHostKeyChecking=no"
	inputs[6].CharLimit = 1000
	inputs[6].Width = 50
	if host.Options != "" {
		inputs[6].SetValue(config.FormatSSHOptionsForCommand(host.Options))
	}

	// Tags input
	inputs[7] = textinput.New()
	inputs[7].Placeholder = "production, web, jump"
	inputs[7].CharLimit = 500
	inputs[7].Width = 50
	if len(host.Tags) > 0 {
		inputs[7].SetValue(strings.Join(host.Tags, ", "))
	}

	// Remote Command input
	inputs[8] = textinput.New()
	inputs[8].Placeholder = "ls -la, htop, bash"
	inputs[8].CharLimit = 1000
	inputs[8].Width = 70
	inputs[8].SetValue(host.RemoteCommand)

	// RequestTTY input
	inputs[9] = textinput.New()
	inputs[9].Placeholder = "yes, no, force, auto"
	inputs[9].CharLimit = 10
	inputs[9].Width = 30
	inputs[9].SetValue(host.RequestTTY)

	return &editFormModel{
		hostInputs:       hostInputs,
		inputs:           inputs,
		focusArea:        focusAreaHosts, // Start with hosts focused for multi-host editing
		focused:          0,
		currentTab:       0, // Start on General tab
		originalName:     hostName,
		originalHosts:    hostNames,
		host:             host,
		configFile:       configFile,
		actualConfigFile: actualConfigFile,
		styles:           styles,
		width:            width,
		height:           height,
	}, nil
}

func (m *editFormModel) Init() tea.Cmd {
	return textinput.Blink
}

// addHostInput adds a new empty host input
func (m *editFormModel) addHostInput() tea.Cmd {
	newInput := textinput.New()
	newInput.Placeholder = "host-name"
	newInput.Focus()

	// Unfocus current input regardless of which area we're in
	if m.focusArea == focusAreaHosts && m.focused < len(m.hostInputs) {
		m.hostInputs[m.focused].Blur()
	} else if m.focusArea == focusAreaProperties && m.focused < len(m.inputs) {
		m.inputs[m.focused].Blur()
	}

	m.hostInputs = append(m.hostInputs, newInput)

	// Move focus to the new host input
	m.focusArea = focusAreaHosts
	m.focused = len(m.hostInputs) - 1

	return textinput.Blink
}

// deleteHostInput removes the currently focused host input
func (m *editFormModel) deleteHostInput() tea.Cmd {
	if len(m.hostInputs) <= 1 || m.focusArea != focusAreaHosts {
		return nil // Can't delete if only one host or not in host area
	}

	// Remove the focused host input
	m.hostInputs = append(m.hostInputs[:m.focused], m.hostInputs[m.focused+1:]...)

	// Adjust focus
	if m.focused >= len(m.hostInputs) {
		m.focused = len(m.hostInputs) - 1
	}

	// Focus the new current input
	if len(m.hostInputs) > 0 {
		m.hostInputs[m.focused].Focus()
	}

	return nil
}

// updateFocus updates the focus state based on current area and index
func (m *editFormModel) updateFocus() tea.Cmd {
	// Blur all inputs first
	for i := range m.hostInputs {
		m.hostInputs[i].Blur()
	}
	for i := range m.inputs {
		m.inputs[i].Blur()
	}

	// Focus the appropriate input
	if m.focusArea == focusAreaHosts {
		if m.focused < len(m.hostInputs) {
			m.hostInputs[m.focused].Focus()
		}
	} else {
		if m.focused < len(m.inputs) {
			m.inputs[m.focused].Focus()
		}
	}

	return textinput.Blink
}

// getPropertiesForCurrentTab returns the property input indices for the current tab
func (m *editFormModel) getPropertiesForCurrentTab() []int {
	switch m.currentTab {
	case 0: // General
		return []int{0, 1, 2, 3, 4, 5, 7} // hostname, user, port, identity, proxyjump, proxycommand, tags
	case 1: // Advanced
		return []int{6, 8, 9} // options, remotecommand, requesttty
	default:
		return []int{0, 1, 2, 3, 4, 5, 7}
	}
}

// getFirstPropertyForTab returns the first property index for a given tab
func (m *editFormModel) getFirstPropertyForTab(tab int) int {
	properties := []int{0, 1, 2, 3, 4, 5, 7} // General tab
	if tab == 1 {
		properties = []int{6, 8, 9} // Advanced tab
	}
	if len(properties) > 0 {
		return properties[0]
	}
	return 0
}

// handleEditNavigation handles navigation in the edit form with tab support
func (m *editFormModel) handleEditNavigation(key string) tea.Cmd {
	if m.focusArea == focusAreaHosts {
		// Navigate in hosts area
		if key == "up" || key == "shift+tab" {
			m.focused--
		} else {
			m.focused++
		}

		if m.focused >= len(m.hostInputs) {
			// Move to properties area, keep current tab
			m.focusArea = focusAreaProperties
			// Keep the current tab instead of forcing it to 0
			m.focused = m.getFirstPropertyForTab(m.currentTab)
		} else if m.focused < 0 {
			m.focused = len(m.hostInputs) - 1
		}
	} else {
		// Navigate in properties area within current tab
		currentTabProperties := m.getPropertiesForCurrentTab()

		// Find current position within the tab
		currentPos := 0
		for i, prop := range currentTabProperties {
			if prop == m.focused {
				currentPos = i
				break
			}
		}

		// Handle form submission on last field of Advanced tab
		if key == "enter" && m.currentTab == 1 && currentPos == len(currentTabProperties)-1 {
			return m.submitEditForm()
		}

		// Navigate within current tab
		if key == "up" || key == "shift+tab" {
			currentPos--
		} else {
			currentPos++
		}

		// Handle transitions between areas and tabs
		if currentPos >= len(currentTabProperties) {
			// Move to next area/tab
			if m.currentTab == 0 {
				// Move to advanced tab
				m.currentTab = 1
				m.focused = m.getFirstPropertyForTab(1)
			} else {
				// Move back to hosts area
				m.focusArea = focusAreaHosts
				m.focused = 0
			}
		} else if currentPos < 0 {
			// Move to previous area/tab
			if m.currentTab == 1 {
				// Move to general tab
				m.currentTab = 0
				properties := m.getPropertiesForCurrentTab()
				m.focused = properties[len(properties)-1]
			} else {
				// Move to hosts area
				m.focusArea = focusAreaHosts
				m.focused = len(m.hostInputs) - 1
			}
		} else {
			m.focused = currentTabProperties[currentPos]
		}
	}

	return m.updateFocus()
}

func (m *editFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.err = ""
			return m, func() tea.Msg { return editFormCancelMsg{} }

		case "ctrl+s":
			// Allow submission from any field with Ctrl+S (Save)
			return m, m.submitEditForm()

		case "ctrl+b":
			m.inputs[7].SetValue(toggleTagCSV(m.inputs[7].Value(), "jump"))
			return m, nil

		case "ctrl+p":
			if m.focusArea == focusAreaProperties && m.focused == 4 && len(m.jumpCandidates) > 0 {
				m.inputs[4].SetValue(cycleJumpValue(m.inputs[4].Value(), m.jumpCandidates, -1))
				return m, nil
			}

		case "ctrl+n":
			if m.focusArea == focusAreaProperties && m.focused == 4 && len(m.jumpCandidates) > 0 {
				m.inputs[4].SetValue(cycleJumpValue(m.inputs[4].Value(), m.jumpCandidates, 1))
				return m, nil
			}

		case "ctrl+j":
			// Switch to next tab
			m.currentTab = (m.currentTab + 1) % 2
			// If we're in hosts area, stay there. If in properties, go to the first field of the new tab
			if m.focusArea == focusAreaProperties {
				m.focused = m.getFirstPropertyForTab(m.currentTab)
			}
			return m, m.updateFocus()

		case "ctrl+k":
			// Switch to previous tab
			m.currentTab = (m.currentTab - 1 + 2) % 2
			// If we're in hosts area, stay there. If in properties, go to the first field of the new tab
			if m.focusArea == focusAreaProperties {
				m.focused = m.getFirstPropertyForTab(m.currentTab)
			}
			return m, m.updateFocus()

		case "tab", "shift+tab", "enter", "up", "down":
			return m, m.handleEditNavigation(msg.String())

		case "ctrl+a":
			// Add a new host input
			return m, m.addHostInput()

		case "ctrl+d":
			// Delete the currently focused host (if more than one exists)
			if m.focusArea == focusAreaHosts && len(m.hostInputs) > 1 {
				return m, m.deleteHostInput()
			}
		}

		if m.focusArea == focusAreaHosts && m.focused >= 0 && m.focused < len(m.hostInputs) {
			var hostCmd tea.Cmd
			m.hostInputs[m.focused], hostCmd = m.hostInputs[m.focused].Update(msg)
			return m, hostCmd
		}
		if m.focusArea == focusAreaProperties && m.focused >= 0 && m.focused < len(m.inputs) {
			var propCmd tea.Cmd
			m.inputs[m.focused], propCmd = m.inputs[m.focused].Update(msg)
			return m, propCmd
		}
		return m, nil

	case editFormSubmitMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
		} else {
			// Success: let the wrapper handle this
			// In TUI mode, this will be handled by the parent
			// In standalone mode, the wrapper will quit
		}
		return m, nil
	}

	// Non-key messages (e.g. cursor blink): update focused input only
	if m.focusArea == focusAreaHosts && m.focused >= 0 && m.focused < len(m.hostInputs) {
		var hostCmd tea.Cmd
		m.hostInputs[m.focused], hostCmd = m.hostInputs[m.focused].Update(msg)
		cmds = append(cmds, hostCmd)
	} else if m.focusArea == focusAreaProperties && m.focused >= 0 && m.focused < len(m.inputs) {
		var propCmd tea.Cmd
		m.inputs[m.focused], propCmd = m.inputs[m.focused].Update(msg)
		cmds = append(cmds, propCmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *editFormModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	labelWidth := min(16, max(14, width/4))
	inputWidth := max(8, width-labelWidth-6)
	for i := range m.hostInputs {
		m.hostInputs[i].Width = inputWidth
	}
	for i := range m.inputs {
		m.inputs[i].Width = inputWidth
	}

	configLabel := m.actualConfigFile
	if configLabel == "" {
		configLabel = m.configFile
	}
	if configLabel == "" {
		configLabel = "~/.ssh/config"
	} else {
		configLabel = formatConfigFile(configLabel)
	}
	top := renderTopBar(m.styles, width, "edit", configLabel)
	crumbInfo := m.originalName
	if hasTagCSV(m.inputs[7].Value(), "jump") || hasTagCSV(m.inputs[7].Value(), "bastion") {
		crumbInfo += " · ★ jump"
	}
	if m.err != "" {
		crumbInfo = "✖ error"
	}
	crumb := renderBreadcrumb(m.styles, width, "Edit host", crumbInfo)
	tabs := " " + m.renderEditTabs()

	var errLines []string
	if m.err != "" {
		for _, part := range wrapText("✖ "+m.err, max(width-3, 8)) {
			errLines = append(errLines, m.styles.ErrorText.Render(" "+part))
		}
	}

	propLabels := map[int]string{
		0: "Hostname/IP *",
		1: "User",
		2: "Port",
		3: "Identity File",
		4: "Proxy Jump",
		5: "Proxy Command",
		6: "SSH Options",
		7: "Tags",
		8: "Remote Command",
		9: "Request TTY",
	}

	var lines []string
	focusStart, focusEnd := 0, 0
	focusRecorded := false
	markFocus := func(start, end int) {
		if !focusRecorded {
			focusStart, focusEnd = start, end
			focusRecorded = true
		}
	}

	// Host names section.
	lines = append(lines, truncateANSI(" "+m.styles.FocusedLabel.Render("HOST NAMES")+
		m.styles.HelpText.Render("  ctrl+a add · ctrl+d delete"), width))
	for i := range m.hostInputs {
		focused := m.focusArea == focusAreaHosts && m.focused == i
		label := "Host Name *"
		if len(m.hostInputs) > 1 {
			label = fmt.Sprintf("Host Name %d *", i+1)
		}
		start := len(lines)
		lines = append(lines, inlineFormRow(m.styles, width, labelWidth, label, focused, m.hostInputs[i].View()))
		if focused {
			markFocus(start, len(lines)-1)
		}
	}

	// Properties section.
	lines = append(lines, " "+m.styles.FocusedLabel.Render("PROPERTIES"))
	for _, idx := range m.getPropertiesForCurrentTab() {
		focused := m.focusArea == focusAreaProperties && m.focused == idx
		start := len(lines)
		lines = append(lines, inlineFormRow(m.styles, width, labelWidth, propLabels[idx], focused, m.inputs[idx].View()))
		if idx == 3 && m.host != nil {
			for _, identity := range m.host.ExtraIdentities {
				lines = append(lines, m.styles.HelpText.Render(
					"  "+truncateText("also: "+identity+" (read-only, kept on save)", max(width-3, 8))))
			}
		}
		if idx == 4 && focused {
			tip := `tip: Ctrl+B marks as jump server · or enter user@jump:port`
			if len(m.jumpCandidates) > 0 {
				preview := strings.Join(m.jumpCandidates[:min(3, len(m.jumpCandidates))], ", ")
				tip = fmt.Sprintf("tip: Ctrl+P/N cycle (%s) · type user@host:port", preview)
			}
			lines = append(lines, m.styles.HelpText.Render(
				"  "+truncateText(tip, max(width-3, 8))))
		}
		if idx == 7 && focused {
			lines = append(lines, m.styles.HelpText.Render(
				"  "+truncateText(`tip: "hidden" hides host · "jump" marks jump server (Ctrl+B)`, max(width-3, 8))))
		}
		if focused {
			markFocus(start, len(lines)-1)
		}
	}
	if !focusRecorded && len(lines) > 0 {
		focusStart, focusEnd = 0, 0
	}

	visible := height - 4 - len(errLines) // top bar, breadcrumb, tabs, errors, status bar
	if visible < 1 {
		visible = 1
	}
	start := 0
	if focusEnd >= visible {
		start = focusEnd - visible + 1
	}
	if start > focusStart {
		start = focusStart
	}
	if start < 0 {
		start = 0
	}
	end := start + visible
	if end > len(lines) {
		end = len(lines)
	}

	statusInfo := ""
	if m.focusArea == focusAreaHosts {
		statusInfo = fmt.Sprintf("host %d/%d", m.focused+1, len(m.hostInputs))
	} else {
		props := m.getPropertiesForCurrentTab()
		pos := 1
		for i, idx := range props {
			if idx == m.focused {
				pos = i + 1
				break
			}
		}
		tabName := "general"
		if m.currentTab == 1 {
			tabName = "advanced"
		}
		statusInfo = fmt.Sprintf("%s %d/%d", tabName, pos, len(props))
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB/↑↓", "navigate"),
		keyHint(m.styles, "CTRL+J/K", "tabs"),
		keyHint(m.styles, "CTRL+B", "jump tag"),
		keyHint(m.styles, "CTRL+S", "save"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footer := renderStatusBar(m.styles, width, footerLeft, m.styles.StatusCount.Render(statusInfo))

	parts := []string{top, crumb, tabs}
	parts = append(parts, errLines...)
	parts = append(parts, lines[start:end]...)
	content := lipgloss.JoinVertical(lipgloss.Left, parts...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

// renderEditTabs renders the tab headers for properties
func (m *editFormModel) renderEditTabs() string {
	var generalTab, advancedTab string

	if m.currentTab == 0 {
		generalTab = m.styles.FocusedLabel.Render("[ General ]")
		advancedTab = m.styles.FormField.Render("  Advanced  ")
	} else {
		generalTab = m.styles.FormField.Render("  General  ")
		advancedTab = m.styles.FocusedLabel.Render("[ Advanced ]")
	}

	return generalTab + "  " + advancedTab
}

// Standalone wrapper for edit form
type standaloneEditForm struct {
	*editFormModel
}

func (m standaloneEditForm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case editFormSubmitMsg:
		if msg.err != nil {
			m.editFormModel.err = msg.err.Error()
			return m, nil
		} else {
			// Success: quit the program
			return m, tea.Quit
		}
	case editFormCancelMsg:
		return m, tea.Quit
	}

	newForm, cmd := m.editFormModel.Update(msg)
	m.editFormModel = newForm.(*editFormModel)
	return m, cmd
}

// RunEditForm runs the edit form as a standalone program
func RunEditForm(hostName string, configFile string) error {
	styles := NewStyles(80) // Default width
	editForm, err := NewEditForm(hostName, styles, 80, 24, configFile)
	if err != nil {
		return err
	}
	if configFile != "" {
		if hosts, parseErr := config.ParseSSHConfigFile(configFile); parseErr == nil {
			editForm.SetJumpCandidates(hosts)
		}
	} else if hosts, parseErr := config.ParseSSHConfig(); parseErr == nil {
		editForm.SetJumpCandidates(hosts)
	}

	m := standaloneEditForm{editForm}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

func (m *editFormModel) submitEditForm() tea.Cmd {
	return func() tea.Msg {
		// Collect host names
		var hostNames []string
		for _, input := range m.hostInputs {
			name := strings.TrimSpace(input.Value())
			if name != "" {
				hostNames = append(hostNames, name)
			}
		}

		if len(hostNames) == 0 {
			return editFormSubmitMsg{err: fmt.Errorf("at least one host name is required")}
		}

		// Get property values using direct indices
		hostname := strings.TrimSpace(m.inputs[0].Value())                                   // hostnameInput
		user := strings.TrimSpace(m.inputs[1].Value())                                       // userInput
		port := strings.TrimSpace(m.inputs[2].Value())                                       // portInput
		identity := strings.TrimSpace(m.inputs[3].Value())                                   // identityInput
		proxyJump := strings.TrimSpace(m.inputs[4].Value())                                  // proxyJumpInput
		proxyCommand := strings.TrimSpace(m.inputs[5].Value())                               // proxyCommandInput
		options := config.ParseSSHOptionsFromCommand(strings.TrimSpace(m.inputs[6].Value())) // optionsInput
		remoteCommand := strings.TrimSpace(m.inputs[8].Value())                              // remoteCommandInput
		requestTTY := strings.TrimSpace(m.inputs[9].Value())                                 // requestTTYInput

		// Set defaults
		if port == "" {
			port = "22"
		}

		// Validate hostname
		if hostname == "" {
			return editFormSubmitMsg{err: fmt.Errorf("hostname is required")}
		}

		// Validate all host names
		for _, hostName := range hostNames {
			if err := validation.ValidateHost(hostName, hostname, port, identity); err != nil {
				return editFormSubmitMsg{err: err}
			}
		}

		// Parse tags
		tagsStr := strings.TrimSpace(m.inputs[7].Value()) // tagsInput
		var tags []string
		if tagsStr != "" {
			for _, tag := range strings.Split(tagsStr, ",") {
				tag = strings.TrimSpace(tag)
				if tag != "" {
					tags = append(tags, tag)
				}
			}
		}

		// Create the common host configuration
		commonHost := config.SSHHost{
			Hostname:      hostname,
			User:          user,
			Port:          port,
			Identity:      identity,
			ProxyJump:     proxyJump,
			ProxyCommand:  proxyCommand,
			Options:       options,
			RemoteCommand: remoteCommand,
			RequestTTY:    requestTTY,
			Tags:          tags,
		}

		// The form only edits the main key: the extra ones are kept as they are
		if m.host != nil {
			commonHost.ExtraIdentities = m.host.ExtraIdentities
		}

		var err error
		if len(hostNames) == 1 && len(m.originalHosts) == 1 {
			// Single host editing
			commonHost.Name = hostNames[0]
			if m.actualConfigFile != "" {
				lineNum := 0
				if m.host != nil {
					lineNum = m.host.LineNumber
				}
				err = config.UpdateSSHHostInFileWithLine(m.originalName, lineNum, commonHost, m.actualConfigFile)
			} else {
				err = config.UpdateSSHHost(m.originalName, commonHost)
			}
		} else {
			// Multi-host editing or conversion from single to multi
			err = config.UpdateMultiHostBlock(m.originalHosts, hostNames, commonHost, m.actualConfigFile)
		}

		return editFormSubmitMsg{hostname: hostNames[0], err: err}
	}
}

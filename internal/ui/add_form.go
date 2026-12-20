package ui

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/validation"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type addFormModel struct {
	inputs         []textinput.Model
	focused        int
	currentTab     int // 0 = General, 1 = Advanced
	err            string
	styles         Styles
	success        bool
	width          int
	height         int
	configFile     string
	jumpCandidates []string
}

// SetJumpCandidates sets available jump host candidates for ProxyJump cycling.
func (m *addFormModel) SetJumpCandidates(hosts []config.SSHHost) {
	m.jumpCandidates = jumpCandidateNames(hosts, "")
}

// NewAddForm creates a new add form model
func NewAddForm(hostname string, styles Styles, width, height int, configFile string) *addFormModel {
	// Get current user for default
	currentUser, _ := user.Current()
	defaultUser := "root"
	if currentUser != nil {
		defaultUser = currentUser.Username
	}

	// Find default identity file
	homeDir, _ := os.UserHomeDir()
	defaultIdentity := filepath.Join(homeDir, ".ssh", "id_rsa")

	// Check for other common key types
	keyTypes := []string{"id_ed25519", "id_ecdsa", "id_rsa"}
	for _, keyType := range keyTypes {
		keyPath := filepath.Join(homeDir, ".ssh", keyType)
		if _, err := os.Stat(keyPath); err == nil {
			defaultIdentity = keyPath
			break
		}
	}

	inputs := make([]textinput.Model, 11)

	// Name input
	inputs[nameInput] = textinput.New()
	inputs[nameInput].Placeholder = "server-name"
	inputs[nameInput].Focus()
	inputs[nameInput].CharLimit = 50
	inputs[nameInput].Width = 30
	if hostname != "" {
		inputs[nameInput].SetValue(hostname)
	}

	// Hostname input
	inputs[hostnameInput] = textinput.New()
	inputs[hostnameInput].Placeholder = "192.168.1.100 or example.com"
	inputs[hostnameInput].CharLimit = 253
	inputs[hostnameInput].Width = 30

	// User input
	inputs[userInput] = textinput.New()
	inputs[userInput].Placeholder = defaultUser
	inputs[userInput].CharLimit = 100
	inputs[userInput].Width = 30

	// Port input
	inputs[portInput] = textinput.New()
	inputs[portInput].Placeholder = "22"
	inputs[portInput].CharLimit = 5
	inputs[portInput].Width = 30

	// Identity input
	inputs[identityInput] = textinput.New()
	inputs[identityInput].Placeholder = defaultIdentity
	inputs[identityInput].CharLimit = 500
	inputs[identityInput].Width = 50

	// ProxyJump input
	inputs[proxyJumpInput] = textinput.New()
	inputs[proxyJumpInput].Placeholder = "user@jump-host:port or Ctrl+P/N to pick"
	inputs[proxyJumpInput].CharLimit = 500
	inputs[proxyJumpInput].Width = 50

	// ProxyCommand input
	inputs[proxyCommandInput] = textinput.New()
	inputs[proxyCommandInput].Placeholder = "ssh -W %h:%p Jumphost"
	inputs[proxyCommandInput].CharLimit = 1000
	inputs[proxyCommandInput].Width = 50

	// SSH Options input
	inputs[optionsInput] = textinput.New()
	inputs[optionsInput].Placeholder = "-o Compression=yes -o ServerAliveInterval=60"
	inputs[optionsInput].CharLimit = 1000
	inputs[optionsInput].Width = 70

	// Tags input
	inputs[tagsInput] = textinput.New()
	inputs[tagsInput].Placeholder = "production, web, jump"
	inputs[tagsInput].CharLimit = 500
	inputs[tagsInput].Width = 50

	// Remote Command input
	inputs[remoteCommandInput] = textinput.New()
	inputs[remoteCommandInput].Placeholder = "ls -la, htop, bash"
	inputs[remoteCommandInput].CharLimit = 1000
	inputs[remoteCommandInput].Width = 70

	// RequestTTY input
	inputs[requestTTYInput] = textinput.New()
	inputs[requestTTYInput].Placeholder = "yes, no, force, auto"
	inputs[requestTTYInput].CharLimit = 10
	inputs[requestTTYInput].Width = 30

	return &addFormModel{
		inputs:     inputs,
		focused:    nameInput,
		currentTab: tabGeneral, // Start on General tab
		styles:     styles,
		width:      width,
		height:     height,
		configFile: configFile,
	}
}

const (
	tabGeneral = iota
	tabAdvanced
)

const (
	nameInput = iota
	hostnameInput
	userInput
	portInput
	identityInput
	proxyJumpInput
	proxyCommandInput
	optionsInput
	tagsInput
	// Advanced tab inputs
	remoteCommandInput
	requestTTYInput
)

// Messages for communication with parent model
type addFormSubmitMsg struct {
	hostname string
	err      error
}

type addFormCancelMsg struct{}

func (m *addFormModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m *addFormModel) Update(msg tea.Msg) (*addFormModel, tea.Cmd) {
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
			return m, func() tea.Msg { return addFormCancelMsg{} }

		case "ctrl+s":
			// Allow submission from any field with Ctrl+S (Save)
			return m, m.submitForm()

		case "ctrl+b":
			// Toggle "jump" tag to mark/unmark this host as a jump/bastion server
			m.inputs[tagsInput].SetValue(toggleTagCSV(m.inputs[tagsInput].Value(), "jump"))
			return m, nil

		case "ctrl+p":
			if m.focused == proxyJumpInput && len(m.jumpCandidates) > 0 {
				m.inputs[proxyJumpInput].SetValue(cycleJumpValue(m.inputs[proxyJumpInput].Value(), m.jumpCandidates, -1))
				return m, nil
			}

		case "ctrl+n":
			if m.focused == proxyJumpInput && len(m.jumpCandidates) > 0 {
				m.inputs[proxyJumpInput].SetValue(cycleJumpValue(m.inputs[proxyJumpInput].Value(), m.jumpCandidates, 1))
				return m, nil
			}

		case "ctrl+j":
			// Switch to next tab
			m.currentTab = (m.currentTab + 1) % 2
			m.focused = m.getFirstInputForTab(m.currentTab)
			return m, m.updateFocus()

		case "ctrl+k":
			// Switch to previous tab
			m.currentTab = (m.currentTab - 1 + 2) % 2
			m.focused = m.getFirstInputForTab(m.currentTab)
			return m, m.updateFocus()

		case "tab", "shift+tab", "enter", "up", "down":
			return m, m.handleNavigation(msg.String())
		}

		// Forward key events only to the focused input
		if m.focused >= 0 && m.focused < len(m.inputs) {
			var inputCmd tea.Cmd
			m.inputs[m.focused], inputCmd = m.inputs[m.focused].Update(msg)
			return m, inputCmd
		}
		return m, nil

	case addFormSubmitMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
		} else {
			m.success = true
			m.err = ""
			// Don't quit here, let parent handle the success
		}
		return m, nil
	}

	// Non-key messages (e.g. cursor blink): update focused input only
	if m.focused >= 0 && m.focused < len(m.inputs) {
		var inputCmd tea.Cmd
		m.inputs[m.focused], inputCmd = m.inputs[m.focused].Update(msg)
		cmds = append(cmds, inputCmd)
	}

	return m, tea.Batch(cmds...)
}

// getFirstInputForTab returns the first input index for a given tab
func (m *addFormModel) getFirstInputForTab(tab int) int {
	switch tab {
	case tabGeneral:
		return nameInput
	case tabAdvanced:
		return optionsInput
	default:
		return nameInput
	}
}

// getInputsForCurrentTab returns the input indices for the current tab
func (m *addFormModel) getInputsForCurrentTab() []int {
	switch m.currentTab {
	case tabGeneral:
		return []int{nameInput, hostnameInput, userInput, portInput, identityInput, proxyJumpInput, proxyCommandInput, tagsInput}
	case tabAdvanced:
		return []int{optionsInput, remoteCommandInput, requestTTYInput}
	default:
		return []int{nameInput, hostnameInput, userInput, portInput, identityInput, proxyJumpInput, proxyCommandInput, tagsInput}
	}
}

// updateFocus updates focus for inputs
func (m *addFormModel) updateFocus() tea.Cmd {
	var cmds []tea.Cmd
	for i := range m.inputs {
		if i == m.focused {
			cmds = append(cmds, m.inputs[i].Focus())
		} else {
			m.inputs[i].Blur()
		}
	}
	return tea.Batch(cmds...)
}

// handleNavigation handles tab/arrow navigation within the current tab
func (m *addFormModel) handleNavigation(key string) tea.Cmd {
	currentTabInputs := m.getInputsForCurrentTab()

	// Find current position within the tab
	currentPos := 0
	for i, input := range currentTabInputs {
		if input == m.focused {
			currentPos = i
			break
		}
	}

	// Handle form submission on last field of Advanced tab
	if key == "enter" && m.currentTab == tabAdvanced && currentPos == len(currentTabInputs)-1 {
		return m.submitForm()
	}

	// Navigate within current tab
	if key == "up" || key == "shift+tab" {
		currentPos--
	} else {
		currentPos++
	}

	// Handle transitions between tabs
	if currentPos >= len(currentTabInputs) {
		// Move to next tab
		if m.currentTab == tabGeneral {
			// Move to advanced tab
			m.currentTab = tabAdvanced
			m.focused = m.getFirstInputForTab(tabAdvanced)
			return m.updateFocus()
		} else {
			// Wrap around to first field of current tab
			currentPos = 0
		}
	} else if currentPos < 0 {
		// Move to previous tab
		if m.currentTab == tabAdvanced {
			// Move to general tab
			m.currentTab = tabGeneral
			currentTabInputs = m.getInputsForCurrentTab()
			currentPos = len(currentTabInputs) - 1
		} else {
			// Wrap around to last field of current tab
			currentPos = len(currentTabInputs) - 1
		}
	}

	m.focused = currentTabInputs[currentPos]
	return m.updateFocus()
}

func (m *addFormModel) View() string {
	if m.success {
		return ""
	}

	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	labelWidth := min(18, max(14, width/3))
	inputWidth := max(8, width-labelWidth-6)
	for i := range m.inputs {
		m.inputs[i].Width = inputWidth
	}

	configLabel := m.configFile
	if configLabel == "" {
		configLabel = "~/.ssh/config"
	} else {
		configLabel = formatConfigFile(configLabel)
	}
	top := renderTopBar(m.styles, width, "add", configLabel)
	crumbInfo := "new host"
	if hasTagCSV(m.inputs[tagsInput].Value(), "jump") || hasTagCSV(m.inputs[tagsInput].Value(), "bastion") {
		crumbInfo = "★ jump server"
	}
	if m.err != "" {
		crumbInfo = "✖ error"
	}
	crumb := renderBreadcrumb(m.styles, width, "Add host", crumbInfo)
	tabs := " " + m.renderTabs()

	var errLines []string
	if m.err != "" {
		for _, part := range wrapText("✖ "+m.err, max(width-3, 8)) {
			errLines = append(errLines, m.styles.ErrorText.Render(" "+part))
		}
	}

	// Build field rows first so we can scroll the focused field into view on
	// short terminals.
	fields := m.getInputsForCurrentTab()
	labels := addFieldLabels()
	var fieldLines []string
	focusStart, focusEnd := 0, 0
	focusPos := 1
	for pos, idx := range fields {
		focused := m.focused == idx
		row := inlineFormRow(m.styles, width, labelWidth, labels[idx], focused, m.inputs[idx].View())
		if focused {
			focusPos = pos + 1
			focusStart = len(fieldLines)
		}
		fieldLines = append(fieldLines, row)
		if focused && idx == proxyJumpInput {
			tip := `tip: Ctrl+B marks as jump server · or enter user@jump:port`
			if len(m.jumpCandidates) > 0 {
				preview := strings.Join(m.jumpCandidates[:min(3, len(m.jumpCandidates))], ", ")
				tip = fmt.Sprintf("tip: Ctrl+P/N cycle (%s) · type user@host:port", preview)
			}
			fieldLines = append(fieldLines, m.styles.HelpText.Render(
				"  "+truncateText(tip, max(width-3, 8))))
		}
		if focused && idx == tagsInput {
			fieldLines = append(fieldLines, m.styles.HelpText.Render(
				"  "+truncateText(`tip: "hidden" hides host · "jump" marks jump server (Ctrl+B)`, max(width-3, 8))))
		}
		if focused {
			focusEnd = len(fieldLines) - 1
		}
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
	if end > len(fieldLines) {
		end = len(fieldLines)
	}

	tabName := "general"
	if m.currentTab == tabAdvanced {
		tabName = "advanced"
	}
	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB/↑↓", "navigate"),
		keyHint(m.styles, "CTRL+J/K", "tabs"),
		keyHint(m.styles, "CTRL+B", "jump tag"),
		keyHint(m.styles, "CTRL+S", "save"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footerRight := m.styles.StatusCount.Render(fmt.Sprintf("%s %d/%d", tabName, focusPos, len(fields)))
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	logoParts := []string{top, crumb, tabs}
	logoParts = append(logoParts, errLines...)
	logoParts = append(logoParts, fieldLines[start:end]...)
	content := lipgloss.JoinVertical(lipgloss.Left, logoParts...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

// addFieldLabels maps add-form inputs to their display labels.
func addFieldLabels() map[int]string {
	return map[int]string{
		nameInput:          "Host Name *",
		hostnameInput:      "Hostname/IP *",
		userInput:          "User",
		portInput:          "Port",
		identityInput:      "Identity File",
		proxyJumpInput:     "ProxyJump",
		proxyCommandInput:  "ProxyCommand",
		optionsInput:       "SSH Options",
		tagsInput:          "Tags",
		remoteCommandInput: "Remote Command",
		requestTTYInput:    "Request TTY",
	}
}

// renderTabs renders the tab headers
func (m *addFormModel) renderTabs() string {
	var generalTab, advancedTab string

	if m.currentTab == tabGeneral {
		generalTab = m.styles.FocusedLabel.Render("[ General ]")
		advancedTab = m.styles.FormField.Render("  Advanced  ")
	} else {
		generalTab = m.styles.FormField.Render("  General  ")
		advancedTab = m.styles.FocusedLabel.Render("[ Advanced ]")
	}

	return generalTab + "  " + advancedTab
}

// Standalone wrapper for add form
type standaloneAddForm struct {
	*addFormModel
}

func (m standaloneAddForm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case addFormSubmitMsg:
		if msg.err != nil {
			m.addFormModel.err = msg.err.Error()
		} else {
			m.addFormModel.success = true
			return m, tea.Quit
		}
		return m, nil
	case addFormCancelMsg:
		return m, tea.Quit
	}

	newForm, cmd := m.addFormModel.Update(msg)
	m.addFormModel = newForm
	return m, cmd
}

// RunAddForm provides backward compatibility for standalone add form
func RunAddForm(hostname string, configFile string) error {
	styles := NewStyles(80)
	addForm := NewAddForm(hostname, styles, 80, 24, configFile)
	if configFile != "" {
		if hosts, err := config.ParseSSHConfigFile(configFile); err == nil {
			addForm.SetJumpCandidates(hosts)
		}
	} else if hosts, err := config.ParseSSHConfig(); err == nil {
		addForm.SetJumpCandidates(hosts)
	}
	m := standaloneAddForm{addForm}

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m *addFormModel) submitForm() tea.Cmd {
	return func() tea.Msg {
		// Get values
		name := strings.TrimSpace(m.inputs[nameInput].Value())
		hostname := strings.TrimSpace(m.inputs[hostnameInput].Value())
		user := strings.TrimSpace(m.inputs[userInput].Value())
		port := strings.TrimSpace(m.inputs[portInput].Value())
		identity := strings.TrimSpace(m.inputs[identityInput].Value())
		proxyJump := strings.TrimSpace(m.inputs[proxyJumpInput].Value())
		proxyCommand := strings.TrimSpace(m.inputs[proxyCommandInput].Value())
		options := strings.TrimSpace(m.inputs[optionsInput].Value())
		remoteCommand := strings.TrimSpace(m.inputs[remoteCommandInput].Value())
		requestTTY := strings.TrimSpace(m.inputs[requestTTYInput].Value())

		// Set defaults
		if user == "" {
			user = m.inputs[userInput].Placeholder
		}
		if port == "" {
			port = "22"
		}
		// Do not auto-fill identity with placeholder if left empty; keep it empty so it's optional

		// Validate all fields
		if err := validation.ValidateHost(name, hostname, port, identity); err != nil {
			return addFormSubmitMsg{err: err}
		}

		tagsStr := strings.TrimSpace(m.inputs[tagsInput].Value())
		var tags []string
		if tagsStr != "" {
			for _, tag := range strings.Split(tagsStr, ",") {
				tag = strings.TrimSpace(tag)
				if tag != "" {
					tags = append(tags, tag)
				}
			}
		}

		// Create host configuration
		host := config.SSHHost{
			Name:          name,
			Hostname:      hostname,
			User:          user,
			Port:          port,
			Identity:      identity,
			ProxyJump:     proxyJump,
			ProxyCommand:  proxyCommand,
			Options:       config.ParseSSHOptionsFromCommand(options),
			RemoteCommand: remoteCommand,
			RequestTTY:    requestTTY,
			Tags:          tags,
		}

		// Add to config
		var err error
		if m.configFile != "" {
			err = config.AddSSHHostToFile(host, m.configFile)
		} else {
			err = config.AddSSHHost(host)
		}
		return addFormSubmitMsg{hostname: name, err: err}
	}
}

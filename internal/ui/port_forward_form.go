package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/history"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Input field indices for port forward form
const (
	pfTypeInput = iota
	pfLocalPortInput
	pfRemoteHostInput
	pfRemotePortInput
	pfBindAddressInput
)

type portForwardModel struct {
	inputs         []textinput.Model
	focused        int
	forwardType    PortForwardType
	hostName       string
	err            string
	styles         Styles
	width          int
	height         int
	configFile     string
	travelJump     string
	historyManager *history.HistoryManager
}

// portForwardSubmitMsg is sent when the port forward form is submitted
type portForwardSubmitMsg struct {
	err     error
	sshArgs []string
}

// portForwardCancelMsg is sent when the port forward form is cancelled
type portForwardCancelMsg struct{}

// NewPortForwardForm creates a new port forward form model
func NewPortForwardForm(hostName string, styles Styles, width, height int, configFile string, historyManager *history.HistoryManager) *portForwardModel {
	inputs := make([]textinput.Model, 5)

	// Forward type input (display only, controlled by arrow keys)
	inputs[pfTypeInput] = textinput.New()
	inputs[pfTypeInput].Placeholder = "Use ←/→ to change forward type"
	inputs[pfTypeInput].Focus()
	inputs[pfTypeInput].Width = 40

	// Local port input
	inputs[pfLocalPortInput] = textinput.New()
	inputs[pfLocalPortInput].Placeholder = "8080"
	inputs[pfLocalPortInput].CharLimit = 5
	inputs[pfLocalPortInput].Width = 20

	// Remote host input
	inputs[pfRemoteHostInput] = textinput.New()
	inputs[pfRemoteHostInput].Placeholder = "localhost"
	inputs[pfRemoteHostInput].CharLimit = 100
	inputs[pfRemoteHostInput].Width = 30
	inputs[pfRemoteHostInput].SetValue("localhost")

	// Remote port input
	inputs[pfRemotePortInput] = textinput.New()
	inputs[pfRemotePortInput].Placeholder = "80"
	inputs[pfRemotePortInput].CharLimit = 5
	inputs[pfRemotePortInput].Width = 20

	// Bind address input (optional)
	inputs[pfBindAddressInput] = textinput.New()
	inputs[pfBindAddressInput].Placeholder = "127.0.0.1 (optional)"
	inputs[pfBindAddressInput].CharLimit = 50
	inputs[pfBindAddressInput].Width = 30

	pf := &portForwardModel{
		inputs:         inputs,
		focused:        0,
		forwardType:    LocalForward,
		hostName:       hostName,
		styles:         styles,
		width:          width,
		height:         height,
		configFile:     configFile,
		historyManager: historyManager,
	}

	// Load previous port forwarding configuration if available
	pf.loadPreviousConfig()

	// Initialize input visibility
	pf.updateInputVisibility()

	return pf
}

func (m *portForwardModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m *portForwardModel) Update(msg tea.Msg) (*portForwardModel, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			return m, func() tea.Msg { return portForwardCancelMsg{} }

		case "enter":
			nextField := m.getNextValidField(m.focused)
			if nextField != -1 {
				// Move to next valid input
				m.inputs[m.focused].Blur()
				m.focused = nextField
				m.inputs[m.focused].Focus()
				return m, textinput.Blink
			} else {
				// Submit form
				return m, m.submitForm()
			}

		case "shift+tab", "up":
			prevField := m.getPrevValidField(m.focused)
			if prevField != -1 {
				m.inputs[m.focused].Blur()
				m.focused = prevField
				m.inputs[m.focused].Focus()
				return m, textinput.Blink
			}

		case "tab", "down":
			nextField := m.getNextValidField(m.focused)
			if nextField != -1 {
				m.inputs[m.focused].Blur()
				m.focused = nextField
				m.inputs[m.focused].Focus()
				return m, textinput.Blink
			}

		case "left", "right":
			if m.focused == pfTypeInput {
				// Change forward type
				if msg.String() == "left" {
					if m.forwardType > 0 {
						m.forwardType--
					} else {
						m.forwardType = DynamicForward
					}
				} else {
					if m.forwardType < DynamicForward {
						m.forwardType++
					} else {
						m.forwardType = LocalForward
					}
				}
				m.inputs[pfTypeInput].SetValue(m.forwardType.String())
				m.updateInputVisibility()

				// Ensure focused field is valid for the new type
				validFields := m.getValidFields()
				validFocus := false
				for _, field := range validFields {
					if field == m.focused {
						validFocus = true
						break
					}
				}
				if !validFocus && len(validFields) > 0 {
					m.inputs[m.focused].Blur()
					m.focused = validFields[0]
					m.inputs[m.focused].Focus()
				}

				return m, nil
			}
		}
	}

	// Update the focused input. The forward type field is display-only and
	// changed with left/right, so typing must not edit it.
	if m.focused == pfTypeInput {
		return m, nil
	}
	m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	return m, cmd
}

func (m *portForwardModel) updateInputVisibility() {
	// Reset all inputs visibility
	for i := range m.inputs {
		if i != pfTypeInput {
			m.inputs[i].Placeholder = ""
		}
	}

	switch m.forwardType {
	case LocalForward:
		m.inputs[pfLocalPortInput].Placeholder = "Local port (e.g., 8080)"
		m.inputs[pfRemoteHostInput].Placeholder = "Remote host (e.g., localhost)"
		m.inputs[pfRemotePortInput].Placeholder = "Remote port (e.g., 80)"
		m.inputs[pfBindAddressInput].Placeholder = "Bind address (optional, default: 127.0.0.1)"
	case RemoteForward:
		m.inputs[pfLocalPortInput].Placeholder = "Remote port (e.g., 8080)"
		m.inputs[pfRemoteHostInput].Placeholder = "Local host (e.g., localhost)"
		m.inputs[pfRemotePortInput].Placeholder = "Local port (e.g., 80)"
		m.inputs[pfBindAddressInput].Placeholder = "Bind address (optional)"
	case DynamicForward:
		m.inputs[pfLocalPortInput].Placeholder = "SOCKS port (e.g., 1080)"
		m.inputs[pfRemoteHostInput].Placeholder = ""
		m.inputs[pfRemotePortInput].Placeholder = ""
		m.inputs[pfBindAddressInput].Placeholder = "Bind address (optional, default: 127.0.0.1)"
	}
}

func (m *portForwardModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	configLabel := m.configFile
	if configLabel == "" {
		configLabel = "~/.ssh/config"
	} else {
		configLabel = formatConfigFile(configLabel)
	}
	top := renderTopBar(m.styles, width, "forward", configLabel)
	crumb := renderBreadcrumb(m.styles, width, "Port forwarding", m.hostName)

	labelWidth := min(18, max(14, width/3))
	inputWidth := max(8, width-labelWidth-6)
	for i := range m.inputs {
		m.inputs[i].Width = inputWidth
	}

	var lines []string
	if m.err != "" {
		for _, part := range wrapText("✖ "+m.err, max(width-3, 8)) {
			lines = append(lines, m.styles.ErrorText.Render(" "+part))
		}
	}

	var description string
	switch m.forwardType {
	case LocalForward:
		description = "Local forwarding: ssh -L [bind_address:]local_port:remote_host:remote_port"
	case RemoteForward:
		description = "Remote forwarding: ssh -R [bind_address:]remote_port:local_host:local_port"
	case DynamicForward:
		description = "Dynamic forwarding (SOCKS proxy): ssh -D [bind_address:]port"
	}
	for _, part := range wrapText(description, max(width-4, 8)) {
		lines = append(lines, m.styles.HelpText.Render(" "+part))
	}

	type fieldSpec struct {
		index int
		label string
	}
	specs := []fieldSpec{{pfTypeInput, "Forward Type"}}
	switch m.forwardType {
	case LocalForward:
		specs = append(specs,
			fieldSpec{pfLocalPortInput, "Local Port"},
			fieldSpec{pfRemoteHostInput, "Remote Host"},
			fieldSpec{pfRemotePortInput, "Remote Port"})
	case RemoteForward:
		specs = append(specs,
			fieldSpec{pfLocalPortInput, "Remote Port"},
			fieldSpec{pfRemoteHostInput, "Local Host"},
			fieldSpec{pfRemotePortInput, "Local Port"})
	case DynamicForward:
		specs = append(specs, fieldSpec{pfLocalPortInput, "SOCKS Port"})
	}
	specs = append(specs, fieldSpec{pfBindAddressInput, "Bind Address"})

	focusStart, focusEnd := 0, 0
	for _, spec := range specs {
		focused := m.focused == spec.index
		start := len(lines)
		lines = append(lines,
			inlineFormRow(m.styles, width, labelWidth, spec.label, focused, m.inputs[spec.index].View()))
		if focused && spec.index == pfTypeInput {
			lines = append(lines, m.styles.HelpText.Render(
				"  "+truncateText("use ←/→ to change the forward type", max(width-3, 8))))
		}
		if focused {
			focusStart, focusEnd = start, len(lines)-1
		}
	}

	visible := height - 4 // top bar, breadcrumb, status bar, margin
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

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "TAB/↑↓", "next field"),
		keyHint(m.styles, "←/→", "type"),
		keyHint(m.styles, "ENTER", "connect"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footerRight := m.styles.StatusCount.Render(m.forwardType.String())
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	parts := []string{top, crumb}
	parts = append(parts, lines[start:end]...)
	content := lipgloss.JoinVertical(lipgloss.Left, parts...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

func (m *portForwardModel) submitForm() tea.Cmd {
	return func() tea.Msg {
		// Validate inputs
		localPort := strings.TrimSpace(m.inputs[pfLocalPortInput].Value())
		if localPort == "" {
			return portForwardSubmitMsg{err: fmt.Errorf("port is required"), sshArgs: nil}
		}

		// Validate port number
		if _, err := strconv.Atoi(localPort); err != nil {
			return portForwardSubmitMsg{err: fmt.Errorf("invalid port number"), sshArgs: nil}
		}

		// Get form values for saving to history
		remoteHost := strings.TrimSpace(m.inputs[pfRemoteHostInput].Value())
		remotePort := strings.TrimSpace(m.inputs[pfRemotePortInput].Value())
		bindAddress := strings.TrimSpace(m.inputs[pfBindAddressInput].Value())

		// Build SSH command with port forwarding
		var sshArgs []string

		// Add config file if specified
		if m.configFile != "" {
			sshArgs = append(sshArgs, "-F", m.configFile)
		}
		if m.travelJump != "" {
			var host *config.SSHHost
			if m.configFile != "" {
				host, _ = config.GetSSHHostFromFile(m.hostName, m.configFile)
			} else {
				host, _ = config.GetSSHHost(m.hostName)
			}
			var resolved string
			if host != nil {
				resolved = config.ResolveJumpArg(*host, m.travelJump)
			} else if m.hostName != m.travelJump {
				resolved = m.travelJump
			}
			if resolved != "" {
				sshArgs = append(sshArgs, "-J", resolved)
			}
		}

		// Add forwarding arguments
		var forwardTypeStr string
		switch m.forwardType {
		case LocalForward:
			forwardTypeStr = "local"
			if remoteHost == "" {
				remoteHost = "localhost"
			}
			if remotePort == "" {
				return portForwardSubmitMsg{err: fmt.Errorf("remote port is required for local forwarding"), sshArgs: nil}
			}

			// Validate remote port
			if _, err := strconv.Atoi(remotePort); err != nil {
				return portForwardSubmitMsg{err: fmt.Errorf("invalid remote port number"), sshArgs: nil}
			}

			// Build -L argument
			var forwardArg string
			if bindAddress != "" {
				forwardArg = fmt.Sprintf("%s:%s:%s:%s", bindAddress, localPort, remoteHost, remotePort)
			} else {
				forwardArg = fmt.Sprintf("%s:%s:%s", localPort, remoteHost, remotePort)
			}
			sshArgs = append(sshArgs, "-L", forwardArg)

		case RemoteForward:
			forwardTypeStr = "remote"
			if remoteHost == "" {
				remoteHost = "localhost"
			}
			if remotePort == "" {
				return portForwardSubmitMsg{err: fmt.Errorf("local port is required for remote forwarding"), sshArgs: nil}
			}

			// Validate local port
			if _, err := strconv.Atoi(remotePort); err != nil {
				return portForwardSubmitMsg{err: fmt.Errorf("invalid local port number"), sshArgs: nil}
			}

			// Build -R argument (note: localPort is actually the remote port in this context)
			var forwardArg string
			if bindAddress != "" {
				forwardArg = fmt.Sprintf("%s:%s:%s:%s", bindAddress, localPort, remoteHost, remotePort)
			} else {
				forwardArg = fmt.Sprintf("%s:%s:%s", localPort, remoteHost, remotePort)
			}
			sshArgs = append(sshArgs, "-R", forwardArg)

		case DynamicForward:
			forwardTypeStr = "dynamic"
			// Build -D argument
			var forwardArg string
			if bindAddress != "" {
				forwardArg = fmt.Sprintf("%s:%s", bindAddress, localPort)
			} else {
				forwardArg = localPort
			}
			sshArgs = append(sshArgs, "-D", forwardArg)
		}

		// Save port forwarding configuration to history
		if m.historyManager != nil {
			if err := m.historyManager.RecordPortForwarding(
				m.hostName,
				forwardTypeStr,
				localPort,
				remoteHost,
				remotePort,
				bindAddress,
			); err != nil {
				// Log the error but don't fail the connection
				// In a production environment, you might want to handle this differently
			}
		}

		// Add hostname
		sshArgs = append(sshArgs, m.hostName)

		// Return success with the SSH command to execute
		return portForwardSubmitMsg{err: nil, sshArgs: sshArgs}
	}
}

// getValidFields returns the list of valid field indices for the current forward type
func (m *portForwardModel) getValidFields() []int {
	switch m.forwardType {
	case LocalForward:
		return []int{pfTypeInput, pfLocalPortInput, pfRemoteHostInput, pfRemotePortInput, pfBindAddressInput}
	case RemoteForward:
		return []int{pfTypeInput, pfLocalPortInput, pfRemoteHostInput, pfRemotePortInput, pfBindAddressInput}
	case DynamicForward:
		return []int{pfTypeInput, pfLocalPortInput, pfBindAddressInput}
	default:
		return []int{pfTypeInput, pfLocalPortInput, pfRemoteHostInput, pfRemotePortInput, pfBindAddressInput}
	}
}

// getNextValidField returns the next valid field index, or -1 if none
func (m *portForwardModel) getNextValidField(currentField int) int {
	validFields := m.getValidFields()

	for i, field := range validFields {
		if field == currentField && i < len(validFields)-1 {
			return validFields[i+1]
		}
	}
	return -1
}

// getPrevValidField returns the previous valid field index, or -1 if none
func (m *portForwardModel) getPrevValidField(currentField int) int {
	validFields := m.getValidFields()

	for i, field := range validFields {
		if field == currentField && i > 0 {
			return validFields[i-1]
		}
	}
	return -1
}

// loadPreviousConfig loads the previous port forwarding configuration for this host
func (m *portForwardModel) loadPreviousConfig() {
	if m.historyManager == nil {
		m.inputs[pfTypeInput].SetValue("Local (-L)")
		return
	}

	config := m.historyManager.GetPortForwardingConfig(m.hostName)
	if config == nil {
		m.inputs[pfTypeInput].SetValue("Local (-L)")
		return
	}

	// Set forward type based on saved configuration
	switch config.Type {
	case "local":
		m.forwardType = LocalForward
	case "remote":
		m.forwardType = RemoteForward
	case "dynamic":
		m.forwardType = DynamicForward
	default:
		m.forwardType = LocalForward
	}
	m.inputs[pfTypeInput].SetValue(m.forwardType.String())

	// Set values from saved configuration
	if config.LocalPort != "" {
		m.inputs[pfLocalPortInput].SetValue(config.LocalPort)
	}
	if config.RemoteHost != "" {
		m.inputs[pfRemoteHostInput].SetValue(config.RemoteHost)
	} else if m.forwardType != DynamicForward {
		// Default to localhost for local and remote forwarding if not set
		m.inputs[pfRemoteHostInput].SetValue("localhost")
	}
	if config.RemotePort != "" {
		m.inputs[pfRemotePortInput].SetValue(config.RemotePort)
	}
	if config.BindAddress != "" {
		m.inputs[pfBindAddressInput].SetValue(config.BindAddress)
	}
}

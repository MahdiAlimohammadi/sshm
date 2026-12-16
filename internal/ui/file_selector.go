package ui

import (
	"fmt"
	"github.com/Gu1llaum-3/sshm/internal/config"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type fileSelectorModel struct {
	files        []string // Chemins absolus des fichiers
	displayNames []string // Noms d'affichage conviviaux
	selected     int
	styles       Styles
	width        int
	height       int
	title        string
}

type fileSelectorMsg struct {
	selectedFile string
	cancelled    bool
}

// NewFileSelector creates a new file selector for choosing config files
func NewFileSelector(title string, styles Styles, width, height int) (*fileSelectorModel, error) {
	files, err := config.GetAllConfigFiles()
	if err != nil {
		return nil, err
	}

	return newFileSelectorFromFiles(title, styles, width, height, files)
}

// NewFileSelectorFromBase creates a new file selector starting from a specific base config file
func NewFileSelectorFromBase(title string, styles Styles, width, height int, baseConfigFile string) (*fileSelectorModel, error) {
	var files []string
	var err error

	if baseConfigFile != "" {
		files, err = config.GetAllConfigFilesFromBase(baseConfigFile)
	} else {
		files, err = config.GetAllConfigFiles()
	}

	if err != nil {
		return nil, err
	}

	return newFileSelectorFromFiles(title, styles, width, height, files)
}

// newFileSelectorFromFiles creates a file selector from a list of files
func newFileSelectorFromFiles(title string, styles Styles, width, height int, files []string) (*fileSelectorModel, error) {

	// Convert absolute paths to more user-friendly names
	var displayNames []string
	homeDir, _ := config.GetSSHDirectory()

	for _, file := range files {
		// Check if it's the main config file
		mainConfig, _ := config.GetDefaultSSHConfigPath()
		if file == mainConfig {
			displayNames = append(displayNames, "Main SSH Config (~/.ssh/config)")
		} else {
			// Try to make path relative to home/.ssh/
			if strings.HasPrefix(file, homeDir) {
				relPath, err := filepath.Rel(homeDir, file)
				if err == nil {
					displayNames = append(displayNames, fmt.Sprintf("~/.ssh/%s", relPath))
				} else {
					displayNames = append(displayNames, file)
				}
			} else {
				displayNames = append(displayNames, file)
			}
		}
	}

	return &fileSelectorModel{
		files:        files,
		displayNames: displayNames,
		selected:     0,
		styles:       styles,
		width:        width,
		height:       height,
		title:        title,
	}, nil
}

func (m *fileSelectorModel) Init() tea.Cmd {
	return nil
}

func (m *fileSelectorModel) Update(msg tea.Msg) (*fileSelectorModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles = NewStyles(m.width)
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, func() tea.Msg {
				return fileSelectorMsg{cancelled: true}
			}

		case "enter":
			selectedFile := ""
			if m.selected < len(m.files) {
				selectedFile = m.files[m.selected]
			}
			return m, func() tea.Msg {
				return fileSelectorMsg{selectedFile: selectedFile}
			}

		case "up", "k":
			if m.selected > 0 {
				m.selected--
			}

		case "down", "j":
			if m.selected < len(m.files)-1 {
				m.selected++
			}
		}
	}

	return m, nil
}

func (m *fileSelectorModel) View() string {
	width := m.width
	height := m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	title := strings.TrimSpace(strings.TrimSuffix(m.title, ":"))
	if title == "" {
		title = "Select config file"
	}
	top := renderTopBar(m.styles, width, "config", "")
	crumb := renderBreadcrumb(m.styles, width, title, plural(len(m.files), "file"))

	var body []string
	if len(m.files) == 0 {
		body = append(body,
			"",
			m.styles.HelpText.Render("  No SSH config files found."),
		)
	} else {
		visible := height - 3 // top bar, breadcrumb, status bar
		if visible < 1 {
			visible = 1
		}
		start := 0
		if m.selected >= visible {
			start = m.selected - visible + 1
		}
		end := start + visible
		if end > len(m.displayNames) {
			end = len(m.displayNames)
		}
		for i := start; i < end; i++ {
			displayName := m.displayNames[i]
			if i == m.selected {
				body = append(body, highlightRow(m.styles, width,
					fmt.Sprintf(" ▸ %s", truncateText(displayName, width-6))))
			} else {
				body = append(body, m.styles.HelpText.Render("   "+truncateText(displayName, width-6)))
			}
		}
	}

	footerLeft := strings.Join([]string{
		keyHint(m.styles, "↑/↓", "navigate"),
		keyHint(m.styles, "ENTER", "select"),
		keyHint(m.styles, "ESC", "cancel"),
	}, "  ")
	footerRight := m.styles.StatusCount.Render(fmt.Sprintf("%d/%d", m.selected+1, len(m.files)))
	if len(m.files) == 0 {
		footerRight = ""
	}
	footer := renderStatusBar(m.styles, width, footerLeft, footerRight)

	content := lipgloss.JoinVertical(lipgloss.Left, append([]string{top, crumb}, body...)...)
	content = pinFooter(content, footer, height)
	return m.styles.App.Width(width).Height(height).Render(content)
}

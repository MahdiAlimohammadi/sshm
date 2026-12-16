package ui

import "github.com/charmbracelet/lipgloss"

// Theme colors. The palette follows the k9s terminal UI: a near-black
// background, a blue accent, muted gray labels and a highlighted selected row.
var (
	PrimaryColor   = "#7aa2f7"
	SecondaryColor = "#565f89"
	ErrorColor     = "#f7768e"
	SuccessColor   = "#9ece6a"

	K9sBackground = "#0b0e14"
	K9sPanel      = "#151a23"
	K9sPanelAlt   = "#1f2335"
	K9sBorder     = "#2a2e3f"
	K9sText       = "#c0caf5"
	K9sMuted      = "#565f89"
	K9sBlue       = "#7aa2f7"
	K9sCyan       = "#7dcfff"
	K9sGreen      = "#9ece6a"
	K9sYellow     = "#e0af68"
	K9sRed        = "#f7768e"
)

// Styles struct centralizes all lipgloss styles
type Styles struct {
	// Layout
	App    lipgloss.Style
	Header lipgloss.Style

	// k9s-style chrome
	TopBar          lipgloss.Style
	TopBarTitle     lipgloss.Style
	TopBarContext   lipgloss.Style
	TopBarRight     lipgloss.Style
	Breadcrumb      lipgloss.Style
	BreadcrumbTitle lipgloss.Style
	BreadcrumbInfo  lipgloss.Style
	StatusBar       lipgloss.Style
	StatusKey       lipgloss.Style
	StatusHint      lipgloss.Style
	StatusCount     lipgloss.Style

	// Search styles
	SearchFocused   lipgloss.Style
	SearchUnfocused lipgloss.Style

	// Table styles
	TableFocused   lipgloss.Style
	TableUnfocused lipgloss.Style
	Selected       lipgloss.Style

	// Info and help styles
	SortInfo lipgloss.Style
	HelpText lipgloss.Style

	// Error and confirmation styles
	Error     lipgloss.Style
	ErrorText lipgloss.Style

	// Form styles (for add/edit forms)
	FormTitle     lipgloss.Style
	FormField     lipgloss.Style
	FormHelp      lipgloss.Style
	FormContainer lipgloss.Style
	Label         lipgloss.Style
	FocusedLabel  lipgloss.Style
	HelpSection   lipgloss.Style
}

// NewStyles creates a new Styles struct with the given terminal width
func NewStyles(width int) Styles {
	return Styles{
		// Main app container. The background fills the terminal so the UI
		// reads like a full-screen dashboard.
		App: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sText)).
			Background(lipgloss.Color(K9sBackground)),

		// Section header used by forms
		Header: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sCyan)).
			Background(lipgloss.Color(K9sPanelAlt)).
			Bold(true).
			Padding(0, 1),

		// Full-width top bar
		TopBar: lipgloss.NewStyle().
			Background(lipgloss.Color(K9sPanelAlt)).
			Foreground(lipgloss.Color(K9sText)).
			Padding(0, 1),
		TopBarTitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sBlue)).
			Background(lipgloss.Color(K9sPanelAlt)).
			Bold(true),
		TopBarContext: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sPanelAlt)),
		TopBarRight: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sPanelAlt)),

		// Breadcrumb line under the top bar
		Breadcrumb: lipgloss.NewStyle().
			Background(lipgloss.Color(K9sBackground)).
			Padding(0, 1),
		BreadcrumbTitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sBlue)).
			Background(lipgloss.Color(K9sBackground)).
			Bold(true),
		BreadcrumbInfo: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sBackground)),

		// Bottom status bar
		StatusBar: lipgloss.NewStyle().
			Background(lipgloss.Color(K9sPanelAlt)).
			Foreground(lipgloss.Color(K9sMuted)).
			Padding(0, 1),
		StatusKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sCyan)).
			Background(lipgloss.Color(K9sPanelAlt)).
			Bold(true),
		StatusHint: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sPanelAlt)),
		StatusCount: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sYellow)).
			Background(lipgloss.Color(K9sPanelAlt)),

		// Filter / search line
		SearchFocused: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sCyan)).
			Background(lipgloss.Color(K9sPanel)).
			Padding(0, 1),
		SearchUnfocused: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sPanel)).
			Padding(0, 1),

		// Table styles
		TableFocused: lipgloss.NewStyle().
			Background(lipgloss.Color(K9sBackground)),
		TableUnfocused: lipgloss.NewStyle().
			Background(lipgloss.Color(K9sBackground)),

		// Selected row: blue highlight like k9s
		Selected: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sText)).
			Background(lipgloss.Color("#283457")).
			Bold(true),

		// Info styles
		SortInfo: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sBackground)),
		HelpText: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)).
			Background(lipgloss.Color(K9sBackground)),

		// Error style
		Error: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ErrorColor)).
			Background(lipgloss.Color(K9sPanel)).
			Padding(1, 2),

		// Error text style (no border, just red text)
		ErrorText: lipgloss.NewStyle().
			Foreground(lipgloss.Color(ErrorColor)).
			Bold(true),

		// Form styles
		FormTitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sText)).
			Background(lipgloss.Color(K9sBlue)).
			Padding(0, 1),

		FormField: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sCyan)),

		FormHelp: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)),

		FormContainer: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(K9sBorder)).
			Background(lipgloss.Color(K9sPanel)).
			Padding(1, 2),

		Label: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sMuted)),

		FocusedLabel: lipgloss.NewStyle().
			Foreground(lipgloss.Color(K9sBlue)),

		HelpSection: lipgloss.NewStyle().
			Padding(0, 2),
	}
}

// Application ASCII title (kept for compatibility with older rendering paths).
const asciiTitle = `SSHM`

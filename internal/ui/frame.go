package ui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderBar draws a full-width one-line bar. The style is expected to carry
// horizontal padding, so the content is padded to width-2. Overlong sides are
// truncated (ANSI-aware) so a long path or key list can never wrap the bar.
func renderBar(style lipgloss.Style, width int, left, right string) string {
	inner := width - 2
	if inner < 1 {
		inner = 1
	}

	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	needGap := 1
	if lw == 0 || rw == 0 {
		needGap = 0
	}
	if lw+rw+needGap > inner {
		// Keep the right side when possible, but never let it take more than
		// half of the bar while something is on the left.
		if lw > 0 && rw > inner/2 {
			right = ansi.Truncate(right, max(inner/2, 1), "…")
			rw = lipgloss.Width(right)
		}
		if rw > inner {
			right = ansi.Truncate(right, inner, "…")
			rw = lipgloss.Width(right)
		}
		needGap = 1
		if lw == 0 || rw == 0 {
			needGap = 0
		}
		maxLeft := inner - rw - needGap
		if maxLeft < 1 {
			maxLeft = 1
		}
		if lw > maxLeft {
			left = ansi.Truncate(left, maxLeft, "…")
			lw = lipgloss.Width(left)
		}
	}

	gap := inner - lw - rw
	if gap < 0 {
		gap = 0
	}
	return style.Render(left + strings.Repeat(" ", gap) + right)
}

// renderTopBar renders the k9s-style identity/context bar.
func renderTopBar(styles Styles, width int, context, right string) string {
	left := styles.TopBarTitle.Render("SSHM") + styles.TopBarContext.Render("  "+context)
	return renderBar(styles.TopBar, width, left, styles.TopBarRight.Render(right))
}

// renderBreadcrumb renders the resource line under the top bar.
func renderBreadcrumb(styles Styles, width int, title, info string) string {
	return renderBar(styles.Breadcrumb, width,
		styles.BreadcrumbTitle.Render(title),
		styles.BreadcrumbInfo.Render(info),
	)
}

// renderStatusBar renders the key hints and counters at the bottom.
func renderStatusBar(styles Styles, width int, left, right string) string {
	return renderBar(styles.StatusBar, width, left, right)
}

// keyHint formats one "KEY action" pair for the status bar.
func keyHint(styles Styles, key, action string) string {
	return styles.StatusKey.Render(key) + " " + styles.StatusHint.Render(action)
}

// pinFooter places footer on the last line of a screen that is height lines
// tall, padding or clipping the content above it when necessary.
func pinFooter(content, footer string, height int) string {
	target := height - 1
	if target < 0 {
		target = 0
	}
	lines := strings.Split(content, "\n")
	if len(lines) > target {
		lines = lines[:target]
	}
	content = strings.Join(lines, "\n")
	if pad := target - len(lines); pad > 0 {
		content += strings.Repeat("\n", pad)
	}
	if height <= 0 {
		return content
	}
	return content + "\n" + footer
}

// highlightRow renders content as a selected list row. The row is padded to
// the full terminal width so the selection background is unmistakable.
func highlightRow(styles Styles, width int, content string) string {
	if width <= 0 {
		return styles.Selected.Render(content)
	}
	content = ansi.Truncate(content, width, "…")
	return styles.Selected.Width(width).Render(content)
}

// splitByWidth splits a plain string into the longest prefix that fits in
// width cells and the remaining suffix.
func splitByWidth(text string, width int) (string, string) {
	runes := []rune(text)
	used := 0
	for i, r := range runes {
		w := lipgloss.Width(string(r))
		if i > 0 && used+w > width {
			return string(runes[:i]), string(runes[i:])
		}
		used += w
	}
	return text, ""
}

// wrapText word-wraps plain text to at most width cells per line. Words longer
// than width are hard-split so no line can overflow.
func wrapText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		current := ""
		for _, word := range words {
			for lipgloss.Width(word) > width {
				if current != "" {
					lines = append(lines, current)
					current = ""
				}
				part, rest := splitByWidth(word, width)
				lines = append(lines, part)
				word = rest
			}
			if word == "" {
				continue
			}
			switch {
			case current == "":
				current = word
			case lipgloss.Width(current)+1+lipgloss.Width(word) <= width:
				current += " " + word
			default:
				lines = append(lines, current)
				current = word
			}
		}
		if current != "" {
			lines = append(lines, current)
		}
	}
	return lines
}

// inlineFormRow renders a compact label + text input row for dense forms.
// The result is clipped to width so a long placeholder can never wrap the row.
func inlineFormRow(styles Styles, width, labelWidth int, label string, focused bool, inputView string) string {
	style := styles.Label
	if focused {
		style = styles.FocusedLabel
	}
	label = truncateText(label, labelWidth)
	if pad := labelWidth - lipgloss.Width(label); pad > 0 {
		label += strings.Repeat(" ", pad)
	}
	row := " " + style.Render(label) + " " + inputView
	if width > 0 {
		row = ansi.Truncate(row, width, "…")
	}
	return row
}

// truncateANSI clips an ANSI-styled line to maxWidth display cells.
func truncateANSI(text string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	return ansi.Truncate(text, maxWidth, "…")
}

// wrapStyled word-wraps plain text and styles each line with an indent. Every
// returned line fits in width cells, so wrapped hints can never push the top
// bar off screen.
func wrapStyled(style lipgloss.Style, width int, indent, text string) []string {
	col := max(width-lipgloss.Width(indent), 1)
	parts := wrapText(text, col)
	out := make([]string, len(parts))
	for i, part := range parts {
		out[i] = style.Render(indent + part)
	}
	return out
}

// padANSI pads an ANSI string with spaces to width display cells.
func padANSI(text string, width int) string {
	if width <= 0 {
		return text
	}
	text = ansi.Truncate(text, width, "…")
	if pad := width - lipgloss.Width(text); pad > 0 {
		text += strings.Repeat(" ", pad)
	}
	return text
}

// truncateText shortens plain text to max display cells, adding an ellipsis.
func truncateText(text string, max int) string {
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(text) <= max {
		return text
	}
	if max == 1 {
		return "…"
	}
	runes := []rune(text)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > max-1 {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

// plural formats a count with a naively pluralized English noun.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// newPaneFilterInput builds the empty filter input shared by the dashboard
// panes. The filter bar draws its own prompt.
func newPaneFilterInput(placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = placeholder
	ti.CharLimit = 120
	ti.Width = 40
	return ti
}

// renderPaneFilterBar draws a one-line filter bar inside a dashboard pane.
// The input is copied and sized to the pane so the sidebar never pushes the
// line past the terminal edge.
func renderPaneFilterBar(styles Styles, width int, input textinput.Model, focused bool, placeholder string) string {
	prompt := "/ "
	style := styles.SearchUnfocused
	if focused {
		prompt = "> "
		style = styles.SearchFocused
	}
	inner := max(width-2, 1)
	if !focused && input.Value() == "" {
		return renderBar(style, width, truncateText(prompt+placeholder, inner), "")
	}

	// textinput renders one extra cell for the cursor.
	input.Width = max(inner-lipgloss.Width(prompt)-1, 1)
	input.PlaceholderStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(K9sMuted)).
		Background(lipgloss.Color(K9sPanel))
	input.TextStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(K9sText)).
		Background(lipgloss.Color(K9sPanel))
	content := prompt + input.View()
	return renderBar(style, width, truncateANSI(content, inner), "")
}

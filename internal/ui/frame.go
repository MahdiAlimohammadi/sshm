package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// renderBar draws a full-width one-line bar. The style is expected to carry
// horizontal padding, so the content is padded to width-2.
func renderBar(style lipgloss.Style, width int, left, right string) string {
	inner := width - 2
	if inner < 1 {
		inner = 1
	}
	gap := inner - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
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
// tall, padding the content above it when necessary.
func pinFooter(content, footer string, height int) string {
	lines := strings.Count(content, "\n") + 1
	if target := height - 1; lines < target {
		content += strings.Repeat("\n", target-lines)
	}
	return content + "\n" + footer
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

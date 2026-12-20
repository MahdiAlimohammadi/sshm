// Package tmux builds the tmux commands used to open several SSH sessions in
// a single window. sshm only shells out to tmux; it never talks to the tmux
// server directly.
package tmux

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Layout is a tmux window layout name accepted by `select-layout`.
type Layout string

const (
	// LayoutTiled arranges the panes in an even grid.
	LayoutTiled Layout = "tiled"
	// LayoutEvenHorizontal arranges the panes in columns of equal width.
	LayoutEvenHorizontal Layout = "even-horizontal"
	// LayoutEvenVertical arranges the panes in rows of equal height.
	LayoutEvenVertical Layout = "even-vertical"
	// LayoutMainHorizontal gives the first pane the full width on top.
	LayoutMainHorizontal Layout = "main-horizontal"
	// LayoutMainVertical gives the first pane the full height on the left.
	LayoutMainVertical Layout = "main-vertical"
)

// LayoutInfo describes a layout in the layout picker.
type LayoutInfo struct {
	Layout      Layout
	Name        string
	Description string
}

// Layouts is the list offered by the interactive TUI, in display order.
var Layouts = []LayoutInfo{
	{LayoutTiled, "Tiled", "even grid, best for many hosts"},
	{LayoutEvenHorizontal, "Even horizontal", "side by side columns"},
	{LayoutEvenVertical, "Even vertical", "stacked rows"},
	{LayoutMainHorizontal, "Main horizontal", "first host on top, others below"},
	{LayoutMainVertical, "Main vertical", "first host on the left, others on the right"},
}

// Available reports whether the tmux binary can be found in PATH.
func Available() bool {
	_, err := exec.LookPath("tmux")
	return err == nil
}

// InsideTmux reports whether sshm itself runs inside a tmux pane. In that case
// the new session is reached with switch-client instead of a nested attach.
func InsideTmux() bool {
	return os.Getenv("TMUX") != ""
}

// BaseSessionName derives a readable session name from the hosts. The first
// host is kept so the session is easy to recognise in `tmux ls`.
func BaseSessionName(hosts []string) string {
	name := "sshm"
	if len(hosts) > 0 && hosts[0] != "" {
		if cleaned := sanitizeSessionName(hosts[0]); cleaned != "" {
			name += "-" + cleaned
		}
	}
	if len(name) > 60 {
		name = name[:60]
	}
	return name
}

// SessionName returns the base name to use: the user-provided name when it is
// not empty, otherwise the name derived from the hosts. Invalid characters are
// replaced with dashes by sanitizeSessionName.
func SessionName(hosts []string, requested string) string {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return BaseSessionName(hosts)
	}
	if cleaned := sanitizeSessionName(requested); cleaned != "" {
		if len(cleaned) > 60 {
			cleaned = cleaned[:60]
		}
		return cleaned
	}
	return BaseSessionName(hosts)
}

// sanitizeSessionName keeps the characters tmux accepts in a session name.
// tmux rejects ':' and '.', so they (and whitespace) become dashes.
func sanitizeSessionName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// UniqueSessionName returns base when no tmux session uses it, otherwise the
// first free "<base>-N" name.
func UniqueSessionName(base string) string {
	if !sessionExists(base) {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !sessionExists(candidate) {
			return candidate
		}
	}
}

func sessionExists(name string) bool {
	// The '=' prefix makes tmux match the session name exactly instead of
	// treating it as a prefix.
	cmd := exec.Command("tmux", "has-session", "-t", "="+name)
	return cmd.Run() == nil
}

// BuildArgs returns the tmux argument list that creates a detached session
// with one pane per host, arranges it with layout and attaches to it.
func BuildArgs(hosts []string, layout Layout, session, configFile string, insideTmux bool) []string {
	return BuildArgsWithJump(hosts, layout, session, configFile, insideTmux, nil)
}

// BuildArgsWithJump behaves like BuildArgs and optionally resolves a per-host
// JumpHost (-J) argument via jumpForHost.
func BuildArgsWithJump(hosts []string, layout Layout, session, configFile string, insideTmux bool, jumpForHost func(string) string) []string {
	if len(hosts) == 0 {
		return nil
	}

	paneCmd := func(host string) string {
		jump := ""
		if jumpForHost != nil {
			jump = jumpForHost(host)
		}
		return sshCommandWithJump(host, configFile, jump)
	}

	args := []string{
		"new-session", "-d", "-s", session, "-n", "sshm",
		paneCmd(hosts[0]),
	}

	for _, host := range hosts[1:] {
		args = append(args, ";", "split-window", "-t", session, paneCmd(host))
	}

	// Show the host name on each pane border, so a grid stays readable.
	args = append(args, ";", "set-option", "-w", "-t", session, "pane-border-status", "top")
	for i, host := range hosts {
		args = append(args,
			";", "select-pane", "-t", fmt.Sprintf("%s:0.%d", session, i), "-T", host,
		)
	}

	args = append(args,
		";", "select-layout", "-t", session+":0", string(layout),
		";", "select-pane", "-t", session+":0.0",
	)
	if insideTmux {
		args = append(args, ";", "switch-client", "-t", session)
	} else {
		args = append(args, ";", "attach-session", "-t", session)
	}

	return args
}

// Command returns the exec.Cmd that runs BuildArgs.
func Command(hosts []string, layout Layout, session, configFile string) *exec.Cmd {
	return exec.Command("tmux", BuildArgs(hosts, layout, session, configFile, InsideTmux())...)
}

// CommandWithJump returns the exec.Cmd that runs BuildArgsWithJump.
func CommandWithJump(hosts []string, layout Layout, session, configFile string, jumpForHost func(string) string) *exec.Cmd {
	return exec.Command("tmux", BuildArgsWithJump(hosts, layout, session, configFile, InsideTmux(), jumpForHost)...)
}

// sshCommand returns the shell command typed into a pane. tmux runs pane
// commands through the user's shell, so values are quoted.
func sshCommand(host, configFile string) string {
	return sshCommandWithJump(host, configFile, "")
}

func sshCommandWithJump(host, configFile, jump string) string {
	parts := []string{"ssh"}
	if configFile != "" {
		parts = append(parts, "-F", shellQuote(configFile))
	}
	if jump != "" {
		parts = append(parts, "-J", shellQuote(jump))
	}
	parts = append(parts, shellQuote(host))
	return strings.Join(parts, " ")
}

// shellQuote single-quotes a value for the POSIX shell used by tmux panes.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

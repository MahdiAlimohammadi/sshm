package tmux

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildArgs(t *testing.T) {
	hosts := []string{"web-1", "web-2", "db-1"}
	args := BuildArgs(hosts, LayoutTiled, "sshm-web-1", "/tmp/ssh config", false)

	if len(args) == 0 {
		t.Fatal("BuildArgs returned no arguments")
	}
	// A detached session is created with the first host.
	if got := args[:6]; !reflect.DeepEqual(got, []string{"new-session", "-d", "-s", "sshm-web-1", "-n", "sshm"}) {
		t.Fatalf("unexpected session start: %v", got)
	}
	if got := args[6]; got != "ssh -F '/tmp/ssh config' 'web-1'" {
		t.Errorf("first pane command = %q", got)
	}

	joined := strings.Join(args, "\x00")
	for _, want := range []string{
		"split-window",
		"ssh -F '/tmp/ssh config' 'web-2'",
		"ssh -F '/tmp/ssh config' 'db-1'",
		"select-layout",
		"tiled",
		"attach-session",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("arguments do not contain %q", want)
		}
	}

	// One command separator per tmux command after the first one.
	if got, want := strings.Count(joined, "\x00;\x00"), 9; got != want {
		t.Errorf("command separators = %d, want %d", got, want)
	}

	// The attach must be the very last command.
	if args[len(args)-3] != "attach-session" || args[len(args)-2] != "-t" || args[len(args)-1] != "sshm-web-1" {
		t.Errorf("session is not attached last: %v", args[len(args)-3:])
	}
}

func TestBuildArgsInsideTmuxSwitchesClient(t *testing.T) {
	args := BuildArgs([]string{"web-1", "web-2"}, LayoutTiled, "sshm-web-1", "", true)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "switch-client -t sshm-web-1") {
		t.Errorf("missing switch-client: %v", args)
	}
	if strings.Contains(joined, "attach-session") {
		t.Errorf("must not nest a client: %v", args)
	}
}

func TestBuildArgsWithoutHosts(t *testing.T) {
	if args := BuildArgs(nil, LayoutTiled, "sshm", "", false); args != nil {
		t.Errorf("BuildArgs(nil) = %v, want nil", args)
	}
}

func TestBuildArgsSingleHost(t *testing.T) {
	args := BuildArgs([]string{"prod"}, LayoutEvenVertical, "sshm-prod", "", false)
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "split-window") {
		t.Errorf("single host should not need a split: %v", args)
	}
	if !strings.Contains(joined, "select-layout -t sshm-prod:0 even-vertical") {
		t.Errorf("layout not applied: %v", args)
	}
	if strings.Count(joined, " -T prod ") != 1 {
		t.Errorf("pane title missing: %v", args)
	}
}

func TestBaseSessionName(t *testing.T) {
	cases := []struct {
		hosts []string
		want  string
	}{
		{nil, "sshm"},
		{[]string{""}, "sshm"},
		{[]string{"web-1"}, "sshm-web-1"},
		{[]string{"web.prod:1 x"}, "sshm-web-prod-1-x"},
		{[]string{"--weird--"}, "sshm-weird"},
	}
	for _, tc := range cases {
		if got := BaseSessionName(tc.hosts); got != tc.want {
			t.Errorf("BaseSessionName(%q) = %q, want %q", tc.hosts, got, tc.want)
		}
	}
}

func TestSessionName(t *testing.T) {
	cases := []struct {
		hosts     []string
		requested string
		want      string
	}{
		{[]string{"web-1"}, "", "sshm-web-1"},
		{[]string{"web-1"}, "   ", "sshm-web-1"},
		{[]string{"web-1"}, "prod cluster", "prod-cluster"},
		{[]string{"web-1"}, "a.b:c", "a-b-c"},
		{[]string{"web-1"}, "--prod--", "prod"},
		{[]string{"web-1"}, "!!!", "sshm-web-1"},
		{nil, "custom", "custom"},
	}
	for _, tc := range cases {
		if got := SessionName(tc.hosts, tc.requested); got != tc.want {
			t.Errorf("SessionName(%q, %q) = %q, want %q", tc.hosts, tc.requested, got, tc.want)
		}
	}
}

func TestSessionNameIsTruncated(t *testing.T) {
	got := SessionName([]string{"web-1"}, strings.Repeat("a", 100))
	if len(got) != 60 {
		t.Errorf("len(SessionName(long)) = %d, want 60", len(got))
	}
}

func TestLayoutsAreDistinct(t *testing.T) {
	seen := map[Layout]bool{}
	for _, info := range Layouts {
		if seen[info.Layout] {
			t.Errorf("duplicate layout %q", info.Layout)
		}
		seen[info.Layout] = true
		if info.Name == "" || info.Description == "" {
			t.Errorf("layout %q is missing its label", info.Layout)
		}
	}
}

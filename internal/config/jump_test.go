package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJumpHostCandidatesOrdering(t *testing.T) {
	hosts := []SSHHost{
		{Name: "web-1", Hostname: "10.0.0.1", ProxyJump: "relay"},
		{Name: "relay", Hostname: "10.0.0.2"},
		{Name: "bastion-eu", Hostname: "1.1.1.1", Tags: []string{"jump", "hidden"}},
		{Name: "bastion-us", Hostname: "2.2.2.2", Tags: []string{"Bastion"}},
		{Name: "db-1", Hostname: "10.0.0.3"},
	}

	candidates := JumpHostCandidates(hosts, "web-1")
	got := make([]string, len(candidates))
	for i, c := range candidates {
		got[i] = c.Name
	}

	// Expected order: explicit jump/bastion tagged (bastion-eu, bastion-us),
	// then hosts referenced by ProxyJump (relay), then remaining (db-1).
	// Target web-1 is excluded.
	want := []string{"bastion-eu", "bastion-us", "relay", "db-1"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("JumpHostCandidates() = %v, want %v", got, want)
	}
}

func TestResolveJumpArg(t *testing.T) {
	tests := []struct {
		name       string
		host       SSHHost
		travelJump string
		want       string
	}{
		{"no travel", SSHHost{Name: "web", Hostname: "10.0.0.1"}, "", ""},
		{"direct host", SSHHost{Name: "web", Hostname: "10.0.0.1"}, "bastion", "bastion"},
		{"self loop by name", SSHHost{Name: "bastion", Hostname: "1.2.3.4"}, "bastion", ""},
		{"self loop user@host", SSHHost{Name: "bastion", Hostname: "1.2.3.4"}, "ops@bastion:2222", ""},
		{"chains existing proxyjump", SSHHost{Name: "db", ProxyJump: "internal-jump"}, "bastion", "bastion,internal-jump"},
		{"does not duplicate existing jump", SSHHost{Name: "db", ProxyJump: "bastion"}, "bastion", "bastion"},
		{"skips when proxycommand set", SSHHost{Name: "tunnel", ProxyCommand: "nc %h %p"}, "bastion", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveJumpArg(tt.host, tt.travelJump); got != tt.want {
				t.Errorf("ResolveJumpArg() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBulkUpdateProxyJump(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	cfgPath := filepath.Join(t.TempDir(), "config")
	initial := `Host bastion
    HostName 1.2.3.4

Host web-1
    HostName 10.0.0.1

Host db-1
    HostName 10.0.0.2
    ProxyJump old-jump
`
	if err := os.WriteFile(cfgPath, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}

	// Assigning "bastion" to all three skips "bastion" itself to avoid self-loop.
	n, err := BulkUpdateProxyJump([]string{"bastion", "web-1", "db-1"}, "bastion", cfgPath)
	if err != nil {
		t.Fatalf("BulkUpdateProxyJump() error = %v", err)
	}
	if n != 2 {
		t.Fatalf("updated = %d, want 2", n)
	}

	hosts, err := ParseSSHConfigFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]SSHHost)
	for _, h := range hosts {
		byName[h.Name] = h
	}
	if byName["bastion"].ProxyJump != "" {
		t.Errorf("bastion ProxyJump = %q, want empty", byName["bastion"].ProxyJump)
	}
	if byName["web-1"].ProxyJump != "bastion" || byName["db-1"].ProxyJump != "bastion" {
		t.Errorf("expected web-1 and db-1 ProxyJump=bastion, got %+v / %+v", byName["web-1"], byName["db-1"])
	}

	// Clear ProxyJump
	n, err = BulkUpdateProxyJump([]string{"web-1", "db-1"}, "", cfgPath)
	if err != nil || n != 2 {
		t.Fatalf("BulkUpdateProxyJump clear = (%d, %v), want (2, nil)", n, err)
	}
	hosts, _ = ParseSSHConfigFile(cfgPath)
	for _, h := range hosts {
		if h.ProxyJump != "" {
			t.Errorf("host %s still has ProxyJump %q", h.Name, h.ProxyJump)
		}
	}
}

func TestEnsureIncludeDirective(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	cfgPath := filepath.Join(home, ".ssh", "config")
	if err := EnsureIncludeDirective(cfgPath, "sshm_github.conf"); err != nil {
		t.Fatalf("EnsureIncludeDirective() error = %v", err)
	}
	// Second call is idempotent
	if err := EnsureIncludeDirective(cfgPath, "sshm_github.conf"); err != nil {
		t.Fatalf("EnsureIncludeDirective() second call error = %v", err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "Include sshm_github.conf") != 1 {
		t.Fatalf("expected single Include line, got:\n%s", data)
	}
}

func TestUpdateSSHHostInFileWithLineTargetsExactBlock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	cfgPath := filepath.Join(t.TempDir(), "config")
	content := "Host dup\n    HostName first.example.com\n\nHost dup\n    HostName second.example.com\n"
	if err := os.WriteFile(cfgPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	hosts, err := ParseSSHConfigFile(cfgPath)
	if err != nil || len(hosts) != 2 {
		t.Fatalf("hosts = %+v, err=%v", hosts, err)
	}
	second := hosts[1]
	second.Hostname = "updated-second.example.com"
	if err := UpdateSSHHostInFileWithLine("dup", second.LineNumber, second, cfgPath); err != nil {
		t.Fatalf("UpdateSSHHostInFileWithLine() error = %v", err)
	}

	reloaded, err := ParseSSHConfigFile(cfgPath)
	if err != nil || len(reloaded) != 2 {
		t.Fatalf("reloaded = %+v, err=%v", reloaded, err)
	}
	if reloaded[0].Hostname != "first.example.com" {
		t.Errorf("first block modified: %+v", reloaded[0])
	}
	if reloaded[1].Hostname != "updated-second.example.com" {
		t.Errorf("second block not updated: %+v", reloaded[1])
	}
}

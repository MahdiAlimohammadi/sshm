package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustSubnetRule(t *testing.T, line string) SubnetRule {
	t.Helper()
	rule, ok := parseSubnetRule(line)
	if !ok {
		t.Fatalf("parseSubnetRule(%q) = false, want true", line)
	}
	return rule
}

func TestParseSubnetRule(t *testing.T) {
	tests := []struct {
		name string
		line string
		ok   bool
		cidr string
		tags []string
		bits int
	}{
		{
			name: "cidr with single tag",
			line: "# Subnet: 172.25.3.0/24 -> Afranet-DC",
			ok:   true,
			cidr: "172.25.3.0/24",
			tags: []string{"Afranet-DC"},
			bits: 24,
		},
		{
			name: "multiple tags",
			line: "# Subnet: 172.25.3.0/24 -> Afranet-DC, prod",
			ok:   true,
			cidr: "172.25.3.0/24",
			tags: []string{"Afranet-DC", "prod"},
			bits: 24,
		},
		{
			name: "extra whitespace",
			line: "  # Subnet:  10.0.0.0/8   ->   lan  ",
			ok:   true,
			cidr: "10.0.0.0/8",
			tags: []string{"lan"},
			bits: 8,
		},
		{
			name: "bare IPv4 becomes single-host range",
			line: "# Subnet: 172.25.3.5 -> edge",
			ok:   true,
			cidr: "172.25.3.5/32",
			tags: []string{"edge"},
			bits: 32,
		},
		{
			name: "bare IPv6 becomes single-host range",
			line: "# Subnet: 2001:db8::1 -> v6edge",
			ok:   true,
			cidr: "2001:db8::1/128",
			tags: []string{"v6edge"},
			bits: 128,
		},
		{
			name: "ipv6 cidr",
			line: "# Subnet: 2001:db8::/32 -> v6lab",
			ok:   true,
			cidr: "2001:db8::/32",
			tags: []string{"v6lab"},
			bits: 32,
		},
		{
			name: "no space after colon",
			line: "# Subnet:10.0.0.0/8 -> lan",
			ok:   true,
			cidr: "10.0.0.0/8",
			tags: []string{"lan"},
			bits: 8,
		},
		{
			name: "missing arrow",
			line: "# Subnet: 172.25.3.0/24",
			ok:   false,
		},
		{
			name: "empty cidr",
			line: "# Subnet: -> tag",
			ok:   false,
		},
		{
			name: "no tags",
			line: "# Subnet: 10.0.0.0/8 ->",
			ok:   false,
		},
		{
			name: "only separator tags",
			line: "# Subnet: 10.0.0.0/8 -> , ",
			ok:   false,
		},
		{
			name: "invalid prefix length",
			line: "# Subnet: 172.25.3.0/33 -> tag",
			ok:   false,
		},
		{
			name: "not a cidr",
			line: "# Subnet: example.com/24 -> tag",
			ok:   false,
		},
		{
			name: "bare garbage address",
			line: "# Subnet: not-an-ip -> tag",
			ok:   false,
		},
		{
			name: "different comment",
			line: "# Tags: prod",
			ok:   false,
		},
		{
			name: "subnet keyword misspelled",
			line: "# Subnets: 10.0.0.0/8 -> lan",
			ok:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule, ok := parseSubnetRule(tt.line)
			if ok != tt.ok {
				t.Fatalf("parseSubnetRule(%q) ok = %v, want %v", tt.line, ok, tt.ok)
			}
			if !tt.ok {
				return
			}
			if rule.CIDR != tt.cidr {
				t.Errorf("CIDR = %q, want %q", rule.CIDR, tt.cidr)
			}
			if len(rule.Tags) != len(tt.tags) {
				t.Fatalf("Tags = %v, want %v", rule.Tags, tt.tags)
			}
			for i, tag := range tt.tags {
				if rule.Tags[i] != tag {
					t.Errorf("Tags[%d] = %q, want %q", i, rule.Tags[i], tag)
				}
			}
			if rule.bits != tt.bits {
				t.Errorf("bits = %d, want %d", rule.bits, tt.bits)
			}
		})
	}
}

func TestApplySubnetTags(t *testing.T) {
	afranet := mustSubnetRule(t, "# Subnet: 172.25.3.0/24 -> Afranet-DC")
	region := mustSubnetRule(t, "# Subnet: 172.25.0.0/16 -> Iran")

	t.Run("host inside range gets the tag", func(t *testing.T) {
		hosts := []SSHHost{{Name: "web-1", Hostname: "172.25.3.11"}}
		applySubnetTags(hosts, []SubnetRule{afranet})
		if got := hosts[0].DerivedTags; len(got) != 1 || got[0] != "Afranet-DC" {
			t.Errorf("DerivedTags = %v, want [Afranet-DC]", got)
		}
	})

	t.Run("host outside range stays untagged", func(t *testing.T) {
		hosts := []SSHHost{{Name: "web-1", Hostname: "172.26.3.11"}}
		applySubnetTags(hosts, []SubnetRule{afranet})
		if got := hosts[0].DerivedTags; len(got) != 0 {
			t.Errorf("DerivedTags = %v, want none", got)
		}
	})

	t.Run("overlapping rules contribute multiple tags most specific first", func(t *testing.T) {
		hosts := []SSHHost{{Name: "web-1", Hostname: "172.25.3.11"}}
		// Least specific rule first on purpose: ordering must come from
		// prefix length, not declaration order.
		applySubnetTags(hosts, []SubnetRule{region, afranet})
		got := hosts[0].DerivedTags
		if len(got) != 2 || got[0] != "Afranet-DC" || got[1] != "Iran" {
			t.Errorf("DerivedTags = %v, want [Afranet-DC Iran]", got)
		}
	})

	t.Run("duplicate tag from several rules is kept once", func(t *testing.T) {
		hosts := []SSHHost{{Name: "web-1", Hostname: "172.25.3.11"}}
		applySubnetTags(hosts, []SubnetRule{afranet, mustSubnetRule(t, "# Subnet: 172.25.3.0/24 -> afranet-dc")})
		got := hosts[0].DerivedTags
		if len(got) != 1 || got[0] != "Afranet-DC" {
			t.Errorf("DerivedTags = %v, want a single Afranet-DC", got)
		}
	})

	t.Run("dns hostname is never resolved", func(t *testing.T) {
		hosts := []SSHHost{{Name: "web-1", Hostname: "web.example.com"}}
		applySubnetTags(hosts, []SubnetRule{afranet})
		if got := hosts[0].DerivedTags; len(got) != 0 {
			t.Errorf("DerivedTags = %v, want none for a DNS name", got)
		}
	})

	t.Run("host alias is used when HostName is missing", func(t *testing.T) {
		hosts := []SSHHost{{Name: "172.25.3.44"}}
		applySubnetTags(hosts, []SubnetRule{afranet})
		if got := hosts[0].DerivedTags; len(got) != 1 || got[0] != "Afranet-DC" {
			t.Errorf("DerivedTags = %v, want [Afranet-DC]", got)
		}
	})

	t.Run("HostName wins over an IP-like alias", func(t *testing.T) {
		hosts := []SSHHost{{Name: "172.25.3.44", Hostname: "web.example.com"}}
		applySubnetTags(hosts, []SubnetRule{afranet})
		if got := hosts[0].DerivedTags; len(got) != 0 {
			t.Errorf("DerivedTags = %v, want none: HostName is the real address", got)
		}
	})
}

func TestEffectiveTags(t *testing.T) {
	t.Run("explicit tags only", func(t *testing.T) {
		host := SSHHost{Tags: []string{"prod"}}
		got := host.EffectiveTags()
		if len(got) != 1 || got[0] != "prod" {
			t.Errorf("EffectiveTags() = %v, want [prod]", got)
		}
	})

	t.Run("derived tags follow the explicit ones", func(t *testing.T) {
		host := SSHHost{Tags: []string{"prod"}, DerivedTags: []string{"Afranet-DC"}}
		got := host.EffectiveTags()
		if len(got) != 2 || got[0] != "prod" || got[1] != "Afranet-DC" {
			t.Errorf("EffectiveTags() = %v, want [prod Afranet-DC]", got)
		}
	})

	t.Run("derived tag already explicit is not repeated", func(t *testing.T) {
		host := SSHHost{Tags: []string{"Afranet-DC"}, DerivedTags: []string{"afranet-dc"}}
		got := host.EffectiveTags()
		if len(got) != 1 || got[0] != "Afranet-DC" {
			t.Errorf("EffectiveTags() = %v, want a single Afranet-DC", got)
		}
	})

	t.Run("read path does not mutate explicit tags", func(t *testing.T) {
		host := SSHHost{Tags: []string{"prod"}, DerivedTags: []string{"Afranet-DC"}}
		_ = host.EffectiveTags()
		if len(host.Tags) != 1 || host.Tags[0] != "prod" {
			t.Errorf("Tags mutated to %v", host.Tags)
		}
	})
}

func TestHasTagSeesDerivedTags(t *testing.T) {
	host := SSHHost{DerivedTags: []string{"jump"}}
	if !host.HasTag("jump") {
		t.Error("HasTag(\"jump\") = false, want true for a derived tag")
	}
	if !host.IsExplicitJumpHost() {
		t.Error("IsExplicitJumpHost() = false, want true for a derived jump tag")
	}
}

func TestParseSSHConfigFileAppliesSubnetRules(t *testing.T) {
	tempDir := t.TempDir()

	mainConfig := filepath.Join(tempDir, "config")
	mainContent := `# Subnet: 172.25.3.0/24 -> Afranet-DC

Host main-afranet
    HostName 172.25.3.10

# Tags: prod
# Subnet: 172.25.3.30 -> Afranet-DC
Host tagged-host
    HostName 172.25.3.30

Include extra.conf
`
	if err := os.WriteFile(mainConfig, []byte(mainContent), 0600); err != nil {
		t.Fatal(err)
	}

	extraConfig := filepath.Join(tempDir, "extra.conf")
	extraContent := `# Subnet: 10.0.0.0/8 -> private

Host inc-private
    HostName 10.5.5.5

Host inc-afranet
    HostName 172.25.3.20
`
	if err := os.WriteFile(extraConfig, []byte(extraContent), 0600); err != nil {
		t.Fatal(err)
	}

	hosts, err := ParseSSHConfigFile(mainConfig)
	if err != nil {
		t.Fatalf("ParseSSHConfigFile() error = %v", err)
	}

	byName := map[string]SSHHost{}
	for _, host := range hosts {
		byName[host.Name] = host
	}

	tests := []struct {
		name    string
		tags    []string
		derived []string
	}{
		{name: "main-afranet", tags: nil, derived: []string{"Afranet-DC"}},
		// Rule declared in the main file applies to hosts of included files
		{name: "inc-afranet", tags: nil, derived: []string{"Afranet-DC"}},
		// Rule declared in an included file applies globally too
		{name: "inc-private", tags: nil, derived: []string{"private"}},
		// A rule between # Tags: and Host keeps both, and the more
		// specific /32 rule wins the position while the /24 adds nothing
		// new for the same tag.
		{name: "tagged-host", tags: []string{"prod"}, derived: []string{"Afranet-DC"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host, found := byName[tt.name]
			if !found {
				t.Fatalf("host %q not parsed, got %v", tt.name, byName)
			}
			if got := joinOrEmpty(host.Tags); got != joinOrEmpty(tt.tags) {
				t.Errorf("Tags = %v, want %v", host.Tags, tt.tags)
			}
			if got := joinOrEmpty(host.DerivedTags); got != joinOrEmpty(tt.derived) {
				t.Errorf("DerivedTags = %v, want %v", host.DerivedTags, tt.derived)
			}
		})
	}

	// The edit form reads Tags, so an edit of tagged-host must never see
	// (and therefore never persist) the derived tag.
	tagged := byName["tagged-host"]
	if got := joinOrEmpty(tagged.EffectiveTags()); got != "prod,Afranet-DC" {
		t.Errorf("EffectiveTags() = %q, want \"prod,Afranet-DC\"", got)
	}
}

func TestSubnetRuleSurvivesHostUpdate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	cfgPath := filepath.Join(t.TempDir(), "config")
	content := `# Subnet: 172.25.3.0/24 -> Afranet-DC

Host web-1
    HostName 172.25.3.11
    User deploy
`
	if err := os.WriteFile(cfgPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	hosts, err := ParseSSHConfigFile(cfgPath)
	if err != nil || len(hosts) != 1 {
		t.Fatalf("hosts = %+v, err = %v", hosts, err)
	}
	if got := joinOrEmpty(hosts[0].DerivedTags); got != "Afranet-DC" {
		t.Fatalf("DerivedTags = %q, want Afranet-DC", got)
	}

	updated := hosts[0]
	updated.User = "ubuntu"
	if err := UpdateSSHHostInFile("web-1", updated, cfgPath); err != nil {
		t.Fatalf("UpdateSSHHostInFile() error = %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "# Subnet: 172.25.3.0/24 -> Afranet-DC") {
		t.Errorf("subnet rule lost on update:\n%s", raw)
	}
	if strings.Contains(string(raw), "# Tags:") {
		t.Errorf("derived tag was persisted as # Tags:\n%s", raw)
	}

	reloaded, err := ParseSSHConfigFile(cfgPath)
	if err != nil || len(reloaded) != 1 {
		t.Fatalf("reloaded = %+v, err = %v", reloaded, err)
	}
	if reloaded[0].User != "ubuntu" {
		t.Errorf("User = %q, want ubuntu", reloaded[0].User)
	}
	if got := joinOrEmpty(reloaded[0].DerivedTags); got != "Afranet-DC" {
		t.Errorf("DerivedTags = %q, want Afranet-DC after update", got)
	}
	if len(reloaded[0].Tags) != 0 {
		t.Errorf("Tags = %v, want none: derived tags must not be written", reloaded[0].Tags)
	}
}

// Moving a host between files must keep the # Subnet: rules in place and must
// never write the derived tags into the moved host as # Tags:.
func TestMoveHostKeepsSubnetRulesWithoutPersistingDerivedTags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}

	source := filepath.Join(sshDir, "config")
	sourceContent := `# Subnet: 172.25.3.0/24 -> Afranet-DC

Include other.conf

Host web-1
    HostName 172.25.3.11
`
	if err := os.WriteFile(source, []byte(sourceContent), 0600); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(sshDir, "other.conf")
	targetContent := `# Subnet: 172.25.0.0/16 -> Iran
`
	if err := os.WriteFile(target, []byte(targetContent), 0600); err != nil {
		t.Fatal(err)
	}

	if err := MoveHostToFile("web-1", target); err != nil {
		t.Fatalf("MoveHostToFile() error = %v", err)
	}

	sourceRaw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sourceRaw), "# Subnet: 172.25.3.0/24 -> Afranet-DC") {
		t.Errorf("subnet rule lost from source file:\n%s", sourceRaw)
	}
	if strings.Contains(string(sourceRaw), "Host web-1") {
		t.Errorf("host not removed from source file:\n%s", sourceRaw)
	}

	targetRaw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(targetRaw), "Host web-1") {
		t.Errorf("host not added to target file:\n%s", targetRaw)
	}
	if strings.Contains(string(targetRaw), "# Tags:") {
		t.Errorf("derived tag persisted into target file:\n%s", targetRaw)
	}

	// The whole include tree is re-parsed: both rules still apply to the
	// moved host, from either side of the move.
	hosts, err := ParseSSHConfigFile(source)
	if err != nil {
		t.Fatalf("ParseSSHConfigFile() error = %v", err)
	}
	if len(hosts) != 1 {
		t.Fatalf("hosts = %+v, want exactly web-1", hosts)
	}
	moved := hosts[0]
	if moved.SourceFile != target {
		t.Errorf("SourceFile = %q, want %q", moved.SourceFile, target)
	}
	if got := joinOrEmpty(moved.DerivedTags); got != "Afranet-DC,Iran" {
		t.Errorf("DerivedTags = %q, want \"Afranet-DC,Iran\"", got)
	}
	if len(moved.Tags) != 0 {
		t.Errorf("Tags = %v, want none", moved.Tags)
	}
}

func TestFilterVisibleHostsHidesDerivedHiddenTag(t *testing.T) {
	tempDir := t.TempDir()
	cfgPath := filepath.Join(tempDir, "config")
	content := `# Subnet: 10.9.0.0/16 -> hidden

Host secret
    HostName 10.9.1.5

Host open
    HostName 10.8.1.5

# Tags: hidden
Host explicit-secret
    HostName 10.8.1.6
`
	if err := os.WriteFile(cfgPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	hosts, err := ParseSSHConfigFile(cfgPath)
	if err != nil {
		t.Fatalf("ParseSSHConfigFile() error = %v", err)
	}

	visible := FilterVisibleHosts(hosts)
	names := make([]string, 0, len(visible))
	for _, host := range visible {
		names = append(names, host.Name)
	}
	if got := strings.Join(names, ","); got != "open" {
		t.Errorf("visible hosts = %q, want \"open\"", got)
	}
}

func joinOrEmpty(tags []string) string {
	return strings.Join(tags, ",")
}

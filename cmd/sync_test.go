package cmd

import (
	"path/filepath"
	"testing"

	"github.com/Gu1llaum-3/sshm/internal/config"
)

func TestSyncAndTravelCommandsRegistered(t *testing.T) {
	cmds := make(map[string]bool)
	for _, c := range RootCmd.Commands() {
		cmds[c.Name()] = true
	}
	for _, want := range []string{"sync", "travel"} {
		if !cmds[want] {
			t.Errorf("expected subcommand %q to be registered on RootCmd", want)
		}
	}
	if RootCmd.Flags().Lookup("jump") == nil {
		t.Error("expected --jump/-J flag on RootCmd")
	}
	if RootCmd.Flags().Lookup("no-jump") == nil {
		t.Error("expected --no-jump flag on RootCmd")
	}
}

func TestTravelCommandSetsAndClearsJumpHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))

	travelOff = false
	if err := travelCmd.RunE(travelCmd, []string{"eu-bastion"}); err != nil {
		t.Fatalf("travel set error = %v", err)
	}
	cfg, err := config.LoadAppConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EffectiveTravelJumpHost() != "eu-bastion" {
		t.Fatalf("TravelJumpHost = %q, want eu-bastion", cfg.EffectiveTravelJumpHost())
	}

	travelOff = true
	t.Cleanup(func() { travelOff = false })
	if err := travelCmd.RunE(travelCmd, nil); err != nil {
		t.Fatalf("travel --off error = %v", err)
	}
	cfg, err = config.LoadAppConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EffectiveTravelJumpHost() != "" {
		t.Fatalf("TravelJumpHost after --off = %q, want empty", cfg.EffectiveTravelJumpHost())
	}
}

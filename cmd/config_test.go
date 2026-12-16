package cmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
)

func TestConfigCommand(t *testing.T) {
	if configWebCmd.Use != "config" {
		t.Errorf("Expected Use 'config', got '%s'", configWebCmd.Use)
	}
	if configWebCmd.Short != "Configure sshm and SSH hosts in your browser" {
		t.Errorf("Unexpected Short description: %q", configWebCmd.Short)
	}

	if err := configWebCmd.Args(configWebCmd, []string{}); err != nil {
		t.Errorf("Expected no error for no arguments, got %v", err)
	}
	if err := configWebCmd.Args(configWebCmd, []string{"extra"}); err == nil {
		t.Error("Expected error for unexpected argument")
	}
}

func TestConfigCommandRegistration(t *testing.T) {
	found := false
	for _, cmd := range RootCmd.Commands() {
		if cmd.Name() == "config" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Config command not found in root command")
	}
}

func TestConfigCommandFlags(t *testing.T) {
	portFlag := configWebCmd.Flags().Lookup("port")
	if portFlag == nil {
		t.Error("Expected --port flag to be defined")
	}
	noOpenFlag := configWebCmd.Flags().Lookup("no-open")
	if noOpenFlag == nil {
		t.Error("Expected --no-open flag to be defined")
	}
}

func TestConfigCommandHelp(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.AddCommand(configWebCmd)

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"config", "--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("config --help error = %v", err)
	}
	output := buf.String()
	if !contains(output, "fish_config") {
		t.Error("Help output should mention fish_config")
	}
	if !contains(output, "--port") || !contains(output, "--no-open") {
		t.Error("Help output should list the config command flags")
	}
}

func TestRunWebConfigRejectsInvalidPort(t *testing.T) {
	originalPort := configWebPort
	t.Cleanup(func() { configWebPort = originalPort })
	configWebPort = 70000

	if err := runWebConfig(new(bytes.Buffer)); err == nil {
		t.Error("Expected error for invalid port")
	}
}

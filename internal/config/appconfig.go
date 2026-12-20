package config

import (
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// KeyBindings represents configurable key bindings for the application
type KeyBindings struct {
	// Quit keys - keys that will quit the application
	QuitKeys []string `json:"quit_keys"`

	// DisableEscQuit - if true, ESC key won't quit the application (useful for vim users)
	DisableEscQuit bool `json:"disable_esc_quit"`
}

// GitHubSyncConfig configures syncing SSH config (and optional groups) with a GitHub repository.
type GitHubSyncConfig struct {
	Repo          string `json:"repo"`
	Branch        string `json:"branch,omitempty"`
	Path          string `json:"path,omitempty"`
	LocalTarget   string `json:"local_target,omitempty"` // "include" (default) or "main"
	SyncGroups    bool   `json:"sync_groups,omitempty"`
	GroupsPath    string `json:"groups_path,omitempty"`
	Token         string `json:"token,omitempty"`
	LastSyncedAt  string `json:"last_synced_at,omitempty"`
	LastRemoteSHA string `json:"last_remote_sha,omitempty"`
	LastGroupsSHA string `json:"last_groups_sha,omitempty"`
}

// IsConfigured reports whether a repository is configured for sync.
func (g *GitHubSyncConfig) IsConfigured() bool {
	return g != nil && strings.TrimSpace(g.Repo) != ""
}

// EffectiveBranch returns the configured branch, defaulting to "main".
func (g *GitHubSyncConfig) EffectiveBranch() string {
	if g == nil || strings.TrimSpace(g.Branch) == "" {
		return "main"
	}
	return strings.TrimSpace(g.Branch)
}

// EffectivePath returns the remote SSH config path in the repo, defaulting to "ssh/config".
func (g *GitHubSyncConfig) EffectivePath() string {
	if g == nil || strings.TrimSpace(g.Path) == "" {
		return "ssh/config"
	}
	return strings.TrimPrefix(strings.TrimSpace(g.Path), "/")
}

// EffectiveLocalTarget returns "include" (dedicated ~/.ssh/sshm_github.conf) or "main".
func (g *GitHubSyncConfig) EffectiveLocalTarget() string {
	if g == nil {
		return "include"
	}
	switch strings.ToLower(strings.TrimSpace(g.LocalTarget)) {
	case "main":
		return "main"
	default:
		return "include"
	}
}

// EffectiveGroupsPath returns the remote path used when syncing groups.json.
func (g *GitHubSyncConfig) EffectiveGroupsPath() string {
	if g != nil && strings.TrimSpace(g.GroupsPath) != "" {
		return strings.TrimPrefix(strings.TrimSpace(g.GroupsPath), "/")
	}
	dir := path.Dir(g.EffectivePath())
	if dir == "." || dir == "" {
		return "groups.json"
	}
	return path.Join(dir, "groups.json")
}

// EffectiveToken returns the GitHub personal access token and where it came from
// ("env" for SSHM_GITHUB_TOKEN / GITHUB_TOKEN, "config" for config.json, or "none").
func (g *GitHubSyncConfig) EffectiveToken() (token string, source string) {
	if v := strings.TrimSpace(os.Getenv("SSHM_GITHUB_TOKEN")); v != "" {
		return v, "env"
	}
	if v := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); v != "" {
		return v, "env"
	}
	if g != nil {
		if v := strings.TrimSpace(g.Token); v != "" {
			return v, "config"
		}
	}
	return "", "none"
}

// AppConfig represents the main application configuration
type AppConfig struct {
	CheckForUpdates *bool `json:"check_for_updates,omitempty"`
	// FocusSearchOnStart - if false, the host table has the focus at startup instead of the search
	FocusSearchOnStart *bool `json:"focus_search_on_start,omitempty"`
	// PingOnStart - if false, hosts are not pinged when the TUI starts (p still pings them)
	PingOnStart *bool `json:"ping_on_start,omitempty"`
	// RecentTmuxSessions - how many multi-host tmux sessions to remember (default 10, 0 disables)
	RecentTmuxSessions *int `json:"recent_tmux_sessions,omitempty"`
	// TravelJumpHost - optional active jump server used across connections when traveling
	TravelJumpHost string            `json:"travel_jump_host,omitempty"`
	GitHubSync     *GitHubSyncConfig `json:"github_sync,omitempty"`
	KeyBindings    KeyBindings       `json:"key_bindings"`
}

// EffectiveTravelJumpHost returns the trimmed active travel jump host, if set.
func (c *AppConfig) EffectiveTravelJumpHost() string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.TravelJumpHost)
}

// DefaultRecentTmuxSessions is the number of multi-host tmux sessions remembered
// when recent_tmux_sessions is not set in the configuration.
const DefaultRecentTmuxSessions = 10

// IsFocusSearchOnStart returns true if the search input has the focus at startup
func (c *AppConfig) IsFocusSearchOnStart() bool {
	if c == nil || c.FocusSearchOnStart == nil {
		return true
	}
	return *c.FocusSearchOnStart
}

// IsPingOnStart returns true if hosts are pinged when the TUI starts (default: true)
func (c *AppConfig) IsPingOnStart() bool {
	if c == nil || c.PingOnStart == nil {
		return true
	}
	return *c.PingOnStart
}

// RecentTmuxSessionLimit returns how many multi-host tmux sessions to remember.
// It defaults to 10; 0 disables remembering sessions.
func (c *AppConfig) RecentTmuxSessionLimit() int {
	if c == nil || c.RecentTmuxSessions == nil {
		return DefaultRecentTmuxSessions
	}
	if *c.RecentTmuxSessions < 0 {
		return 0
	}
	return *c.RecentTmuxSessions
}

// IsUpdateCheckEnabled returns true if the update check is enabled (default: true)
func (c *AppConfig) IsUpdateCheckEnabled() bool {
	if c == nil || c.CheckForUpdates == nil {
		return true
	}
	return *c.CheckForUpdates
}

// GetDefaultKeyBindings returns the default key bindings configuration
func GetDefaultKeyBindings() KeyBindings {
	return KeyBindings{
		QuitKeys:       []string{"q", "ctrl+c"}, // Default keeps current behavior minus ESC
		DisableEscQuit: false,                   // Default to false for backward compatibility
	}
}

// GetDefaultAppConfig returns the default application configuration
func GetDefaultAppConfig() AppConfig {
	return AppConfig{
		KeyBindings: GetDefaultKeyBindings(),
	}
}

// GetAppConfigPath returns the path to the application config file
func GetAppConfigPath() (string, error) {
	configDir, err := GetSSHMConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(configDir, "config.json"), nil
}

// LoadAppConfig loads the application configuration from file
// If the file doesn't exist, it returns the default configuration
func LoadAppConfig() (*AppConfig, error) {
	configPath, err := GetAppConfigPath()
	if err != nil {
		return nil, err
	}

	// If config file doesn't exist, return default config and create the file
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		defaultConfig := GetDefaultAppConfig()

		// Create config directory if it doesn't exist
		configDir := filepath.Dir(configPath)
		if err := os.MkdirAll(configDir, 0700); err != nil {
			return nil, err
		}

		// Save default config to file
		if err := SaveAppConfig(&defaultConfig); err != nil {
			// If we can't save, just return the default config without erroring
			// This allows the app to work even if config file can't be created
			return &defaultConfig, nil
		}

		return &defaultConfig, nil
	}

	// Read existing config file
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var config AppConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	// Validate and fill in missing fields with defaults
	config = mergeWithDefaults(config)

	return &config, nil
}

// WriteFileAtomic writes data to path via a temporary file in the same directory
// and renames it into place so partial writes cannot corrupt configs.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sshm-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// SaveAppConfig saves the application configuration to file
func SaveAppConfig(config *AppConfig) error {
	if config == nil {
		return errors.New("config cannot be nil")
	}

	configPath, err := GetAppConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return WriteFileAtomic(configPath, data, 0600)
}

// mergeWithDefaults ensures all required fields are set with defaults if missing
func mergeWithDefaults(config AppConfig) AppConfig {
	defaults := GetDefaultAppConfig()

	// If QuitKeys is empty, use defaults
	if len(config.KeyBindings.QuitKeys) == 0 {
		config.KeyBindings.QuitKeys = defaults.KeyBindings.QuitKeys
	}

	return config
}

// ShouldQuitOnKey checks if the given key should trigger quit based on configuration
func (kb *KeyBindings) ShouldQuitOnKey(key string) bool {
	// Special handling for ESC key
	if key == "esc" {
		return !kb.DisableEscQuit
	}

	// Check if key is in the quit keys list
	for _, quitKey := range kb.QuitKeys {
		if quitKey == key {
			return true
		}
	}

	return false
}

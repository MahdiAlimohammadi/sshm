package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/ghsync"

	"github.com/spf13/cobra"
)

var (
	syncForce       bool
	syncMessage     string
	syncSetupRepo   string
	syncSetupBranch string
	syncSetupPath   string
	syncSetupTarget string
	syncSetupToken  string
	syncSetupGroups bool
	travelOff       bool
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync SSH config with a GitHub repository",
	Long: `Synchronize your SSH config (and optional host groups) with a private or
public GitHub repository using a Personal Access Token (PAT).

You can provide the token via SSHM_GITHUB_TOKEN / GITHUB_TOKEN environment
variables or save it in ~/.config/sshm/config.json (stored with 0600 permissions).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSyncStatus()
	},
}

var syncStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show sync status between local SSH config and GitHub",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runSyncStatus()
	},
}

var syncPullCmd = &cobra.Command{
	Use:   "pull",
	Short: "Pull SSH config from GitHub",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		appCfg, err := config.LoadAppConfig()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		res, err := ghsync.NewClient(configFile).Pull(ctx, appCfg, syncForce)
		if err != nil {
			return err
		}
		fmt.Printf("%s (%s)\n", res.Message, res.LocalPath)
		if res.GroupsSynced {
			fmt.Printf("Groups synced: %d group(s)\n", res.GroupsCount)
		}
		return nil
	},
}

var syncPushCmd = &cobra.Command{
	Use:   "push",
	Short: "Push local SSH config to GitHub",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		appCfg, err := config.LoadAppConfig()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		res, err := ghsync.NewClient(configFile).Push(ctx, appCfg, syncMessage, syncForce)
		if err != nil {
			return err
		}
		fmt.Printf("%s (%s)\n", res.Message, res.RemotePath)
		if res.GroupsSynced {
			fmt.Printf("Groups synced: %d group(s)\n", res.GroupsCount)
		}
		return nil
	},
}

var syncSetupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Configure GitHub repository sync settings",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		appCfg, err := config.LoadAppConfig()
		if err != nil {
			return err
		}
		if appCfg.GitHubSync == nil {
			appCfg.GitHubSync = &config.GitHubSyncConfig{}
		}
		if syncSetupRepo != "" {
			norm, err := ghsync.NormalizeRepo(syncSetupRepo)
			if err != nil {
				return err
			}
			appCfg.GitHubSync.Repo = norm
		}
		if !appCfg.GitHubSync.IsConfigured() {
			return fmt.Errorf("--repo (owner/repo) is required")
		}
		if syncSetupBranch != "" {
			appCfg.GitHubSync.Branch = syncSetupBranch
		}
		if syncSetupPath != "" {
			appCfg.GitHubSync.Path = syncSetupPath
		}
		if syncSetupTarget != "" {
			switch strings.ToLower(strings.TrimSpace(syncSetupTarget)) {
			case "include", "main":
				appCfg.GitHubSync.LocalTarget = strings.ToLower(strings.TrimSpace(syncSetupTarget))
			default:
				return fmt.Errorf("--target must be 'include' or 'main'")
			}
		}
		if cmd.Flags().Changed("groups") {
			appCfg.GitHubSync.SyncGroups = syncSetupGroups
		}
		if syncSetupToken != "" {
			appCfg.GitHubSync.Token = syncSetupToken
		}
		if err := config.SaveAppConfig(appCfg); err != nil {
			return err
		}
		fmt.Printf("Saved GitHub sync settings for %s (branch %s, path %s, target %s).\n",
			appCfg.GitHubSync.Repo,
			appCfg.GitHubSync.EffectiveBranch(),
			appCfg.GitHubSync.EffectivePath(),
			appCfg.GitHubSync.EffectiveLocalTarget(),
		)
		return nil
	},
}

var travelCmd = &cobra.Command{
	Use:   "travel [jump-host]",
	Short: "Manage active travel jump server (-J) across devices",
	Long: `Set, show, or clear an active travel jump server in config.json.
When active, sshm automatically routes connections through the jump host
(chaining with existing ProxyJump entries and avoiding self-loops).`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		appCfg, err := config.LoadAppConfig()
		if err != nil {
			return err
		}
		if travelOff {
			appCfg.TravelJumpHost = ""
			if err := config.SaveAppConfig(appCfg); err != nil {
				return err
			}
			fmt.Println("Travel jump mode disabled (direct connections).")
			return nil
		}
		if len(args) == 0 {
			if cur := appCfg.EffectiveTravelJumpHost(); cur != "" {
				fmt.Printf("Active travel jump server: %s\n", cur)
			} else {
				fmt.Println("Travel jump mode is off (direct connections).")
			}
			return nil
		}
		appCfg.TravelJumpHost = strings.TrimSpace(args[0])
		if err := config.SaveAppConfig(appCfg); err != nil {
			return err
		}
		fmt.Printf("Active travel jump server set to: %s\n", appCfg.TravelJumpHost)
		return nil
	},
}

func runSyncStatus() error {
	appCfg, err := config.LoadAppConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	st, err := ghsync.NewClient(configFile).Status(ctx, appCfg)
	if err != nil {
		return err
	}
	if st.State == ghsync.StateNotConfigured {
		fmt.Println("GitHub sync is not configured.")
		fmt.Println("Run: sshm sync setup --repo owner/repo --token <PAT>")
		fmt.Println("Or press S inside the sshm TUI.")
		return nil
	}
	fmt.Printf("Repository:   %s (%s)\n", st.Repo, st.Branch)
	fmt.Printf("Remote path:  %s\n", st.RemotePath)
	fmt.Printf("Local path:   %s (%s)\n", st.LocalPath, st.LocalTarget)
	fmt.Printf("Token:        %s (present=%v)\n", st.TokenSource, st.TokenPresent)
	fmt.Printf("Status:       %s\n", st.State)
	if st.SyncGroups {
		fmt.Printf("Groups state: %s\n", st.GroupsState)
	}
	if st.LastSyncedAt != "" {
		fmt.Printf("Last synced:  %s\n", st.LastSyncedAt)
	}
	return nil
}

func init() {
	syncPullCmd.Flags().BoolVar(&syncForce, "force", false, "Overwrite local config even if diverged")
	syncPushCmd.Flags().BoolVar(&syncForce, "force", false, "Overwrite remote config even if diverged")
	syncPushCmd.Flags().StringVarP(&syncMessage, "message", "m", "", "Commit message")

	syncSetupCmd.Flags().StringVar(&syncSetupRepo, "repo", "", "GitHub repository (owner/repo)")
	syncSetupCmd.Flags().StringVar(&syncSetupBranch, "branch", "", "Branch name (default: main)")
	syncSetupCmd.Flags().StringVar(&syncSetupPath, "path", "", "Remote config path (default: ssh/config)")
	syncSetupCmd.Flags().StringVar(&syncSetupTarget, "target", "", "Local target: include or main (default: include)")
	syncSetupCmd.Flags().StringVar(&syncSetupToken, "token", "", "GitHub Personal Access Token (optional if SSHM_GITHUB_TOKEN env is set)")
	syncSetupCmd.Flags().BoolVar(&syncSetupGroups, "groups", false, "Also sync sshm host groups (groups.json)")

	syncCmd.AddCommand(syncStatusCmd, syncPullCmd, syncPushCmd, syncSetupCmd)
	RootCmd.AddCommand(syncCmd)

	travelCmd.Flags().BoolVar(&travelOff, "off", false, "Disable active travel jump server")
	RootCmd.AddCommand(travelCmd)
}

// Package ghsync synchronizes SSH config files and optional host groups with a
// GitHub repository using the GitHub Contents REST API and a personal access token.
package ghsync

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"
)

const (
	defaultAPIBaseURL    = "https://api.github.com"
	includeConfigName    = "sshm_github.conf"
	maxResponseBodyBytes = 8 << 20 // 8 MiB
)

// SyncState describes the relationship between the local file and GitHub remote.
type SyncState string

const (
	StateNotConfigured SyncState = "not_configured"
	StateInSync        SyncState = "in_sync"
	StateLocalAhead    SyncState = "local_ahead"
	StateRemoteAhead   SyncState = "remote_ahead"
	StateDiverged      SyncState = "diverged"
	StateLocalMissing  SyncState = "local_missing"
	StateRemoteMissing SyncState = "remote_missing"
	StateBothMissing   SyncState = "both_missing"
)

// SyncStatus summarizes the current sync state for SSH config (and optional groups).
type SyncStatus struct {
	State         SyncState `json:"state"`
	Repo          string    `json:"repo"`
	Branch        string    `json:"branch"`
	RemotePath    string    `json:"remote_path"`
	LocalPath     string    `json:"local_path"`
	LocalTarget   string    `json:"local_target"`
	LocalSHA      string    `json:"local_sha,omitempty"`
	RemoteSHA     string    `json:"remote_sha,omitempty"`
	LastRemoteSHA string    `json:"last_remote_sha,omitempty"`
	LastSyncedAt  string    `json:"last_synced_at,omitempty"`
	SyncGroups    bool      `json:"sync_groups"`
	GroupsState   SyncState `json:"groups_state,omitempty"`
	TokenSource   string    `json:"token_source"`
	TokenPresent  bool      `json:"token_present"`
	HostCount     int       `json:"host_count,omitempty"`
}

// SyncResult reports the outcome of a Pull or Push operation.
type SyncResult struct {
	Action       string `json:"action"`
	LocalPath    string `json:"local_path"`
	RemotePath   string `json:"remote_path"`
	RemoteSHA    string `json:"remote_sha"`
	HostCount    int    `json:"host_count,omitempty"`
	GroupsSynced bool   `json:"groups_synced"`
	GroupsCount  int    `json:"groups_count,omitempty"`
	Changed      bool   `json:"changed"`
	Message      string `json:"message"`
}

// Client performs pull, push, and status checks against a GitHub repository.
type Client struct {
	APIBaseURL string
	HTTPClient *http.Client
	UserAgent  string
	ConfigFile string // explicit -c config file when LocalTarget == "main"
}

// NewClient creates a GitHub sync client with sensible defaults.
func NewClient(configFile string) *Client {
	return &Client{
		APIBaseURL: defaultAPIBaseURL,
		HTTPClient: &http.Client{Timeout: 20 * time.Second},
		UserAgent:  "sshm-sync",
		ConfigFile: configFile,
	}
}

// NormalizeRepo converts inputs like "https://github.com/owner/repo.git" or
// "owner/repo" into canonical "owner/repo" form and validates it.
func NormalizeRepo(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")
	for _, prefix := range []string{"https://github.com/", "http://github.com/", "git@github.com:"} {
		if strings.HasPrefix(strings.ToLower(s), prefix) {
			s = s[len(prefix):]
			break
		}
	}
	s = strings.Trim(s, "/")
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("repository must be in owner/repo format (got %q)", raw)
	}
	if strings.ContainsAny(s, " \t\r\n?#") || strings.Contains(s, "..") {
		return "", fmt.Errorf("invalid repository name %q", raw)
	}
	return parts[0] + "/" + parts[1], nil
}

// LocalConfigPath resolves the local SSH config path that sync targets.
func (c *Client) LocalConfigPath(syncCfg *config.GitHubSyncConfig) (string, error) {
	if syncCfg.EffectiveLocalTarget() == "main" {
		if c.ConfigFile != "" {
			return filepath.Abs(c.ConfigFile)
		}
		return config.GetDefaultSSHConfigPath()
	}
	sshDir, err := config.GetSSHDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(sshDir, includeConfigName), nil
}

// Status compares local SSH config (and optional groups) against the GitHub repo.
func (c *Client) Status(ctx context.Context, appCfg *config.AppConfig) (*SyncStatus, error) {
	if appCfg == nil || !appCfg.GitHubSync.IsConfigured() {
		_, src := (*config.GitHubSyncConfig)(nil).EffectiveToken()
		return &SyncStatus{
			State:        StateNotConfigured,
			TokenSource:  src,
			TokenPresent: src != "none",
		}, nil
	}

	syncCfg := appCfg.GitHubSync
	repo, err := NormalizeRepo(syncCfg.Repo)
	if err != nil {
		return nil, err
	}
	token, tokenSrc := syncCfg.EffectiveToken()
	branch := syncCfg.EffectiveBranch()
	remotePath := syncCfg.EffectivePath()
	localPath, err := c.LocalConfigPath(syncCfg)
	if err != nil {
		return nil, err
	}

	localData, localErr := os.ReadFile(localPath)
	localExists := localErr == nil
	if localErr != nil && !os.IsNotExist(localErr) {
		return nil, fmt.Errorf("read local config %s: %w", localPath, localErr)
	}
	var localSHA string
	var hostCount int
	if localExists {
		localSHA = gitBlobSHA1(localData)
		if hosts, err := config.ParseSSHConfigFile(localPath); err == nil {
			hostCount = len(hosts)
		}
	}

	remoteFile, remoteExists, err := c.getFile(ctx, repo, branch, remotePath, token)
	if err != nil {
		return nil, err
	}

	status := &SyncStatus{
		State:         computeState(localExists, localSHA, remoteExists, remoteFile.SHA, syncCfg.LastRemoteSHA),
		Repo:          repo,
		Branch:        branch,
		RemotePath:    remotePath,
		LocalPath:     localPath,
		LocalTarget:   syncCfg.EffectiveLocalTarget(),
		LocalSHA:      localSHA,
		RemoteSHA:     remoteFile.SHA,
		LastRemoteSHA: syncCfg.LastRemoteSHA,
		LastSyncedAt:  syncCfg.LastSyncedAt,
		SyncGroups:    syncCfg.SyncGroups,
		TokenSource:   tokenSrc,
		TokenPresent:  token != "",
		HostCount:     hostCount,
	}

	if syncCfg.SyncGroups {
		gLocalPath, err := groupsFilePath()
		if err == nil {
			gData, gErr := os.ReadFile(gLocalPath)
			gLocalExists := gErr == nil
			gLocalSHA := ""
			if gLocalExists {
				gLocalSHA = gitBlobSHA1(gData)
			}
			gRemote, gRemoteExists, err := c.getFile(ctx, repo, branch, syncCfg.EffectiveGroupsPath(), token)
			if err != nil {
				return nil, err
			}
			status.GroupsState = computeState(gLocalExists, gLocalSHA, gRemoteExists, gRemote.SHA, syncCfg.LastGroupsSHA)
		}
	}

	return status, nil
}

// Pull downloads the SSH config (and optional groups.json) from GitHub and writes it locally.
// Unless force is true, Pull refuses to overwrite diverged local changes.
func (c *Client) Pull(ctx context.Context, appCfg *config.AppConfig, force bool) (*SyncResult, error) {
	if appCfg == nil || !appCfg.GitHubSync.IsConfigured() {
		return nil, errors.New("GitHub sync is not configured")
	}
	syncCfg := appCfg.GitHubSync
	repo, err := NormalizeRepo(syncCfg.Repo)
	if err != nil {
		return nil, err
	}
	token, _ := syncCfg.EffectiveToken()
	if token == "" {
		return nil, errors.New("GitHub token is required (set SSHM_GITHUB_TOKEN or save a token in sync config)")
	}
	branch := syncCfg.EffectiveBranch()
	remotePath := syncCfg.EffectivePath()
	localPath, err := c.LocalConfigPath(syncCfg)
	if err != nil {
		return nil, err
	}

	remoteFile, exists, err := c.getFile(ctx, repo, branch, remotePath, token)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("remote file %s not found on %s (%s)", remotePath, repo, branch)
	}

	localData, localErr := os.ReadFile(localPath)
	localExists := localErr == nil
	if localErr != nil && !os.IsNotExist(localErr) {
		return nil, fmt.Errorf("read local config: %w", localErr)
	}
	localSHA := ""
	if localExists {
		localSHA = gitBlobSHA1(localData)
	}

	state := computeState(localExists, localSHA, true, remoteFile.SHA, syncCfg.LastRemoteSHA)
	if state == StateDiverged && !force {
		return nil, errors.New("local and remote SSH configs have diverged; use force pull to overwrite local changes")
	}

	if looksLikePrivateKey(remoteFile.Content) {
		return nil, errors.New("refusing to pull: remote file appears to contain a private key")
	}

	// Validate downloaded SSH config can be parsed cleanly.
	tmpDir, err := os.MkdirTemp("", "sshm-sync-validate-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	tmpCfg := filepath.Join(tmpDir, "config")
	if err := os.WriteFile(tmpCfg, remoteFile.Content, 0600); err != nil {
		return nil, err
	}
	parsedHosts, err := config.ParseSSHConfigFile(tmpCfg)
	if err != nil {
		return nil, fmt.Errorf("downloaded SSH config could not be parsed: %w", err)
	}

	changed := !localExists || localSHA != remoteFile.SHA
	if changed {
		if localExists {
			if err := backupLocalFile(localPath); err != nil {
				return nil, fmt.Errorf("backup local config: %w", err)
			}
		}
		if err := config.WriteFileAtomic(localPath, remoteFile.Content, 0600); err != nil {
			return nil, fmt.Errorf("write local config: %w", err)
		}
	}

	// Ensure Include directive in ~/.ssh/config when using dedicated include target.
	if syncCfg.EffectiveLocalTarget() == "include" {
		mainCfg, err := c.mainConfigPath()
		if err != nil {
			return nil, err
		}
		if err := config.EnsureIncludeDirective(mainCfg, includeConfigName); err != nil {
			return nil, fmt.Errorf("add Include directive to %s: %w", mainCfg, err)
		}
	}

	result := &SyncResult{
		Action:     "pull",
		LocalPath:  localPath,
		RemotePath: remotePath,
		RemoteSHA:  remoteFile.SHA,
		HostCount:  len(parsedHosts),
		Changed:    changed,
	}

	syncCfg.LastRemoteSHA = remoteFile.SHA
	syncCfg.LastSyncedAt = time.Now().UTC().Format(time.RFC3339)

	if syncCfg.SyncGroups {
		gRemote, gExists, err := c.getFile(ctx, repo, branch, syncCfg.EffectiveGroupsPath(), token)
		if err != nil {
			return nil, err
		}
		if gExists {
			var parsedGroups []groups.Group
			if err := json.Unmarshal(gRemote.Content, &parsedGroups); err != nil {
				return nil, fmt.Errorf("remote groups file %s is invalid JSON: %w", syncCfg.EffectiveGroupsPath(), err)
			}
			gPath, err := groupsFilePath()
			if err != nil {
				return nil, err
			}
			if existing, err := os.ReadFile(gPath); err == nil {
				if gitBlobSHA1(existing) != gRemote.SHA {
					_ = backupLocalFile(gPath)
					if err := config.WriteFileAtomic(gPath, gRemote.Content, 0600); err != nil {
						return nil, fmt.Errorf("write groups file: %w", err)
					}
					result.Changed = true
				}
			} else if os.IsNotExist(err) {
				if err := config.WriteFileAtomic(gPath, gRemote.Content, 0600); err != nil {
					return nil, fmt.Errorf("write groups file: %w", err)
				}
				result.Changed = true
			} else {
				return nil, err
			}
			syncCfg.LastGroupsSHA = gRemote.SHA
			result.GroupsSynced = true
			result.GroupsCount = len(parsedGroups)
		}
	}

	if err := config.SaveAppConfig(appCfg); err != nil {
		return nil, fmt.Errorf("save sync metadata: %w", err)
	}

	if result.Changed {
		result.Message = fmt.Sprintf("Pulled %d hosts from %s", result.HostCount, repo)
	} else {
		result.Message = "Already up to date"
	}
	return result, nil
}

// Push uploads the local SSH config (and optional groups.json) to GitHub.
// Unless force is true, Push refuses when the remote changed since last sync.
func (c *Client) Push(ctx context.Context, appCfg *config.AppConfig, commitMsg string, force bool) (*SyncResult, error) {
	if appCfg == nil || !appCfg.GitHubSync.IsConfigured() {
		return nil, errors.New("GitHub sync is not configured")
	}
	syncCfg := appCfg.GitHubSync
	repo, err := NormalizeRepo(syncCfg.Repo)
	if err != nil {
		return nil, err
	}
	token, _ := syncCfg.EffectiveToken()
	if token == "" {
		return nil, errors.New("GitHub token is required (set SSHM_GITHUB_TOKEN or save a token in sync config)")
	}
	branch := syncCfg.EffectiveBranch()
	remotePath := syncCfg.EffectivePath()
	localPath, err := c.LocalConfigPath(syncCfg)
	if err != nil {
		return nil, err
	}

	localData, err := os.ReadFile(localPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("local config %s does not exist yet", localPath)
		}
		return nil, fmt.Errorf("read local config: %w", err)
	}
	if looksLikePrivateKey(localData) {
		return nil, errors.New("refusing to push: local config appears to contain a private key; only SSH configs should be synced")
	}

	localSHA := gitBlobSHA1(localData)
	parsedHosts, _ := config.ParseSSHConfigFile(localPath)

	remoteFile, remoteExists, err := c.getFile(ctx, repo, branch, remotePath, token)
	if err != nil {
		return nil, err
	}

	if remoteExists && !force {
		state := computeState(true, localSHA, true, remoteFile.SHA, syncCfg.LastRemoteSHA)
		if state == StateRemoteAhead || state == StateDiverged {
			return nil, errors.New("remote file changed on GitHub since last sync; pull first or use force push")
		}
	}

	if strings.TrimSpace(commitMsg) == "" {
		hostName, _ := os.Hostname()
		if hostName != "" {
			commitMsg = fmt.Sprintf("sshm sync from %s", hostName)
		} else {
			commitMsg = "sshm sync SSH config"
		}
	}

	changed := !remoteExists || remoteFile.SHA != localSHA
	newSHA := remoteFile.SHA
	if changed {
		existingSHA := ""
		if remoteExists {
			existingSHA = remoteFile.SHA
		}
		newSHA, err = c.putFile(ctx, repo, branch, remotePath, token, commitMsg, localData, existingSHA)
		if err != nil {
			return nil, err
		}
	}

	result := &SyncResult{
		Action:     "push",
		LocalPath:  localPath,
		RemotePath: remotePath,
		RemoteSHA:  newSHA,
		HostCount:  len(parsedHosts),
		Changed:    changed,
	}

	syncCfg.LastRemoteSHA = newSHA
	syncCfg.LastSyncedAt = time.Now().UTC().Format(time.RFC3339)

	if syncCfg.SyncGroups {
		gPath, err := groupsFilePath()
		if err == nil {
			if gData, gErr := os.ReadFile(gPath); gErr == nil {
				gLocalSHA := gitBlobSHA1(gData)
				gRemotePath := syncCfg.EffectiveGroupsPath()
				gRemote, gExists, err := c.getFile(ctx, repo, branch, gRemotePath, token)
				if err != nil {
					return nil, err
				}
				if !gExists || gRemote.SHA != gLocalSHA {
					existingGSHA := ""
					if gExists {
						existingGSHA = gRemote.SHA
					}
					gNewSHA, err := c.putFile(ctx, repo, branch, gRemotePath, token, commitMsg+" (groups)", gData, existingGSHA)
					if err != nil {
						return nil, err
					}
					syncCfg.LastGroupsSHA = gNewSHA
					result.Changed = true
				} else {
					syncCfg.LastGroupsSHA = gRemote.SHA
				}
				var parsedGroups []groups.Group
				if json.Unmarshal(gData, &parsedGroups) == nil {
					result.GroupsCount = len(parsedGroups)
				}
				result.GroupsSynced = true
			}
		}
	}

	if err := config.SaveAppConfig(appCfg); err != nil {
		return nil, fmt.Errorf("save sync metadata: %w", err)
	}

	if result.Changed {
		result.Message = fmt.Sprintf("Pushed %d hosts to %s", result.HostCount, repo)
	} else {
		result.Message = "Remote already up to date"
	}
	return result, nil
}

func (c *Client) mainConfigPath() (string, error) {
	if c.ConfigFile != "" {
		return filepath.Abs(c.ConfigFile)
	}
	return config.GetDefaultSSHConfigPath()
}

type remoteFileData struct {
	SHA     string
	Content []byte
}

type contentsAPIResponse struct {
	Type     string `json:"type"`
	Encoding string `json:"encoding"`
	SHA      string `json:"sha"`
	Content  string `json:"content"`
	Message  string `json:"message"`
}

func (c *Client) apiBase() string {
	if strings.TrimSpace(c.APIBaseURL) != "" {
		return strings.TrimRight(c.APIBaseURL, "/")
	}
	return defaultAPIBaseURL
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (c *Client) contentsURL(repo, remotePath, branch string) string {
	segments := strings.Split(strings.TrimPrefix(remotePath, "/"), "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	endpoint := fmt.Sprintf("%s/repos/%s/contents/%s", c.apiBase(), repo, strings.Join(segments, "/"))
	if branch != "" {
		endpoint += "?ref=" + url.QueryEscape(branch)
	}
	return endpoint
}

func (c *Client) newRequest(ctx context.Context, method, endpoint, token string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	ua := c.UserAgent
	if ua == "" {
		ua = "sshm-sync"
	}
	req.Header.Set("User-Agent", ua)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func (c *Client) getFile(ctx context.Context, repo, branch, remotePath, token string) (remoteFileData, bool, error) {
	endpoint := c.contentsURL(repo, remotePath, branch)
	req, err := c.newRequest(ctx, http.MethodGet, endpoint, token, nil)
	if err != nil {
		return remoteFileData{}, false, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return remoteFileData{}, false, fmt.Errorf("request GitHub: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return remoteFileData{}, false, fmt.Errorf("read GitHub response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return remoteFileData{}, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return remoteFileData{}, false, formatGitHubError(resp.StatusCode, body)
	}

	var parsed contentsAPIResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return remoteFileData{}, false, fmt.Errorf("decode GitHub response: %w", err)
	}
	if parsed.Type != "" && parsed.Type != "file" {
		return remoteFileData{}, false, fmt.Errorf("remote path %s is a %s, expected a file", remotePath, parsed.Type)
	}

	var decoded []byte
	if parsed.Encoding == "base64" && parsed.Content != "" {
		cleanB64 := strings.ReplaceAll(strings.ReplaceAll(parsed.Content, "\n", ""), "\r", "")
		decoded, err = base64.StdEncoding.DecodeString(cleanB64)
		if err != nil {
			return remoteFileData{}, false, fmt.Errorf("decode base64 content from GitHub: %w", err)
		}
	} else {
		// Fallback for files >1MB where GitHub omits inline base64 content.
		rawReq, err := c.newRequest(ctx, http.MethodGet, endpoint, token, nil)
		if err != nil {
			return remoteFileData{}, false, err
		}
		rawReq.Header.Set("Accept", "application/vnd.github.raw+json")
		rawResp, err := c.httpClient().Do(rawReq)
		if err != nil {
			return remoteFileData{}, false, fmt.Errorf("fetch raw file from GitHub: %w", err)
		}
		defer rawResp.Body.Close()
		if rawResp.StatusCode != http.StatusOK {
			errBody, _ := io.ReadAll(io.LimitReader(rawResp.Body, 4096))
			return remoteFileData{}, false, formatGitHubError(rawResp.StatusCode, errBody)
		}
		decoded, err = io.ReadAll(io.LimitReader(rawResp.Body, maxResponseBodyBytes))
		if err != nil {
			return remoteFileData{}, false, fmt.Errorf("read raw file from GitHub: %w", err)
		}
	}

	return remoteFileData{
		SHA:     parsed.SHA,
		Content: decoded,
	}, true, nil
}

func (c *Client) putFile(ctx context.Context, repo, branch, remotePath, token, message string, content []byte, existingSHA string) (string, error) {
	endpoint := c.contentsURL(repo, remotePath, "")
	payload := struct {
		Message string `json:"message"`
		Content string `json:"content"`
		Branch  string `json:"branch,omitempty"`
		SHA     string `json:"sha,omitempty"`
	}{
		Message: message,
		Content: base64.StdEncoding.EncodeToString(content),
		Branch:  branch,
		SHA:     existingSHA,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := c.newRequest(ctx, http.MethodPut, endpoint, token, bytes.NewReader(encoded))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("push to GitHub: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return "", fmt.Errorf("read GitHub response: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", formatGitHubError(resp.StatusCode, body)
	}

	var result struct {
		Content struct {
			SHA string `json:"sha"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("decode GitHub push response: %w", err)
	}
	if result.Content.SHA == "" {
		return gitBlobSHA1(content), nil
	}
	return result.Content.SHA, nil
}

func formatGitHubError(status int, body []byte) error {
	var msg struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &msg)
	detail := strings.TrimSpace(msg.Message)
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("GitHub authentication failed (401): check your personal access token (%s)", detail)
	case http.StatusForbidden:
		return fmt.Errorf("GitHub access denied (403): verify token repository permissions (%s)", detail)
	case http.StatusConflict:
		return fmt.Errorf("GitHub conflict (409): remote file changed concurrently (%s)", detail)
	default:
		if detail != "" {
			return fmt.Errorf("GitHub API error (%d): %s", status, detail)
		}
		return fmt.Errorf("GitHub API error (%d)", status)
	}
}

func computeState(localExists bool, localSHA string, remoteExists bool, remoteSHA string, lastRemoteSHA string) SyncState {
	switch {
	case !localExists && !remoteExists:
		return StateBothMissing
	case !localExists && remoteExists:
		return StateLocalMissing
	case localExists && !remoteExists:
		return StateRemoteMissing
	case localSHA == remoteSHA:
		return StateInSync
	case lastRemoteSHA == "":
		return StateDiverged
	case lastRemoteSHA == remoteSHA:
		return StateLocalAhead
	case lastRemoteSHA == localSHA:
		return StateRemoteAhead
	default:
		return StateDiverged
	}
}

// gitBlobSHA1 computes the exact Git blob object SHA-1 used by GitHub's Contents API.
func gitBlobSHA1(data []byte) string {
	header := fmt.Sprintf("blob %d\x00", len(data))
	h := sha1.New()
	_, _ = h.Write([]byte(header))
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

var privateKeyPattern = regexp.MustCompile(`(?i)-----BEGIN\s+[A-Z0-9\s]*PRIVATE KEY-----`)

func looksLikePrivateKey(data []byte) bool {
	return privateKeyPattern.Match(data)
}

func backupLocalFile(path string) error {
	backupDir, err := config.GetSSHMBackupDir()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	backupPath := filepath.Join(backupDir, filepath.Base(path)+".sync.backup")
	return config.WriteFileAtomic(backupPath, data, 0600)
}

func groupsFilePath() (string, error) {
	dir, err := config.GetSSHMConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "groups.json"), nil
}

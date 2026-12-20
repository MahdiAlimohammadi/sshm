package ghsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"
)

type fakeGitHubRepo struct {
	mu       sync.Mutex
	files    map[string]fakeFile
	wantAuth string
}

type fakeFile struct {
	content []byte
	sha     string
}

func newFakeGitHub(t *testing.T, token string) (*fakeGitHubRepo, *httptest.Server) {
	t.Helper()
	repo := &fakeGitHubRepo{
		files:    make(map[string]fakeFile),
		wantAuth: "Bearer " + token,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if repo.wantAuth != "" && r.Header.Get("Authorization") != repo.wantAuth {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
			return
		}
		const prefix = "/repos/alice/ssh-configs/contents/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			return
		}
		path := strings.TrimPrefix(r.URL.Path, prefix)

		repo.mu.Lock()
		defer repo.mu.Unlock()

		switch r.Method {
		case http.MethodGet:
			f, ok := repo.files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Not Found"}`))
				return
			}
			if strings.Contains(r.Header.Get("Accept"), "application/vnd.github.raw+json") {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(f.content)
				return
			}
			resp := map[string]any{
				"type":     "file",
				"encoding": "base64",
				"sha":      f.sha,
				"content":  base64.StdEncoding.EncodeToString(f.content),
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)

		case http.MethodPut:
			var req struct {
				Message string `json:"message"`
				Content string `json:"content"`
				Branch  string `json:"branch"`
				SHA     string `json:"sha"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			existing, exists := repo.files[path]
			if exists && req.SHA != existing.sha {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"message":"does not match"}`))
				return
			}
			raw, err := base64.StdEncoding.DecodeString(req.Content)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			sha := gitBlobSHA1(raw)
			repo.files[path] = fakeFile{content: raw, sha: sha}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"content": map[string]any{"sha": sha},
			})

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return repo, srv
}

func setupSyncTestEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv("SSHM_GITHUB_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	return home
}

func TestNormalizeRepo(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"alice/ssh-configs", "alice/ssh-configs", false},
		{"https://github.com/alice/ssh-configs.git", "alice/ssh-configs", false},
		{"git@github.com:alice/ssh-configs.git", "alice/ssh-configs", false},
		{"alice", "", true},
		{"alice/repo/extra", "", true},
		{"alice/../evil", "", true},
	}
	for _, tt := range tests {
		got, err := NormalizeRepo(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("NormalizeRepo(%q) err=%v, wantErr=%v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("NormalizeRepo(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestGitHubSyncPullPushAndConflict(t *testing.T) {
	home := setupSyncTestEnv(t)
	repo, srv := newFakeGitHub(t, "secret-token")

	remoteSSH := []byte("Host bastion\n    HostName 1.2.3.4\n    User ops\n")
	remoteGroups, _ := json.Marshal([]groups.Group{{Name: "core", Hosts: []string{"bastion"}}})
	repo.files["ssh/config"] = fakeFile{content: remoteSSH, sha: gitBlobSHA1(remoteSSH)}
	repo.files["ssh/groups.json"] = fakeFile{content: remoteGroups, sha: gitBlobSHA1(remoteGroups)}

	appCfg := &config.AppConfig{
		GitHubSync: &config.GitHubSyncConfig{
			Repo:        "alice/ssh-configs",
			Branch:      "main",
			Path:        "ssh/config",
			LocalTarget: "include",
			SyncGroups:  true,
			Token:       "secret-token",
		},
	}

	client := NewClient("")
	client.APIBaseURL = srv.URL

	// Initial status: local missing.
	st, err := client.Status(context.Background(), appCfg)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if st.State != StateLocalMissing {
		t.Fatalf("initial status = %s, want %s", st.State, StateLocalMissing)
	}

	// Pull into ~/.ssh/sshm_github.conf + ensure Include in ~/.ssh/config + groups.json.
	res, err := client.Pull(context.Background(), appCfg, false)
	if err != nil {
		t.Fatalf("Pull() error = %v", err)
	}
	if !res.Changed || res.HostCount != 1 || !res.GroupsSynced || res.GroupsCount != 1 {
		t.Fatalf("unexpected Pull result: %+v", res)
	}

	mainCfgData, err := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if err != nil {
		t.Fatalf("read main config: %v", err)
	}
	if !strings.Contains(string(mainCfgData), "Include sshm_github.conf") {
		t.Fatalf("main config missing Include directive:\n%s", mainCfgData)
	}

	hosts, err := config.ParseSSHConfig()
	if err != nil || len(hosts) != 1 || hosts[0].Name != "bastion" {
		t.Fatalf("ParseSSHConfig after pull = %+v, err=%v", hosts, err)
	}

	st, err = client.Status(context.Background(), appCfg)
	if err != nil {
		t.Fatalf("Status after pull error = %v", err)
	}
	if st.State != StateInSync {
		t.Fatalf("status after pull = %s, want %s", st.State, StateInSync)
	}

	// Modify locally -> LocalAhead -> Push.
	localUpdated := append(remoteSSH, []byte("\nHost app-1\n    HostName 10.0.0.5\n    ProxyJump bastion\n")...)
	if err := os.WriteFile(res.LocalPath, localUpdated, 0600); err != nil {
		t.Fatal(err)
	}
	st, _ = client.Status(context.Background(), appCfg)
	if st.State != StateLocalAhead {
		t.Fatalf("status after local edit = %s, want %s", st.State, StateLocalAhead)
	}

	pushRes, err := client.Push(context.Background(), appCfg, "add app-1", false)
	if err != nil {
		t.Fatalf("Push() error = %v", err)
	}
	if !pushRes.Changed || pushRes.HostCount != 2 {
		t.Fatalf("unexpected Push result: %+v", pushRes)
	}

	// Simulate remote change AND local change -> Diverged blocks Pull/Push unless forced.
	remoteConflict := []byte("Host other\n    HostName 9.9.9.9\n")
	repo.mu.Lock()
	repo.files["ssh/config"] = fakeFile{content: remoteConflict, sha: gitBlobSHA1(remoteConflict)}
	repo.mu.Unlock()
	if err := os.WriteFile(res.LocalPath, []byte("Host local-only\n    HostName 8.8.8.8\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := client.Pull(context.Background(), appCfg, false); err == nil {
		t.Fatal("Pull without force should fail when diverged")
	}
	if _, err := client.Push(context.Background(), appCfg, "overwrite", false); err == nil {
		t.Fatal("Push without force should fail when diverged")
	}
	if _, err := client.Pull(context.Background(), appCfg, true); err != nil {
		t.Fatalf("Force Pull failed: %v", err)
	}
	gotLocal, _ := os.ReadFile(res.LocalPath)
	if string(gotLocal) != string(remoteConflict) {
		t.Fatalf("after force pull got %q, want %q", gotLocal, remoteConflict)
	}
}

func TestGitHubSyncBlocksPrivateKeys(t *testing.T) {
	home := setupSyncTestEnv(t)
	_, srv := newFakeGitHub(t, "tok")
	cfgPath := filepath.Join(home, ".ssh", "sshm_github.conf")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n"), 0600); err != nil {
		t.Fatal(err)
	}

	appCfg := &config.AppConfig{
		GitHubSync: &config.GitHubSyncConfig{
			Repo:        "alice/ssh-configs",
			LocalTarget: "include",
			Token:       "tok",
		},
	}
	client := NewClient("")
	client.APIBaseURL = srv.URL

	if _, err := client.Push(context.Background(), appCfg, "oops", false); err == nil || !strings.Contains(err.Error(), "private key") {
		t.Fatalf("expected private key refusal on Push, got %v", err)
	}
}

func TestGitHubTokenEnvPrecedence(t *testing.T) {
	setupSyncTestEnv(t)
	cfg := &config.GitHubSyncConfig{Repo: "alice/ssh-configs", Token: "cfg-tok"}
	tok, src := cfg.EffectiveToken()
	if tok != "cfg-tok" || src != "config" {
		t.Fatalf("got (%q, %q), want (cfg-tok, config)", tok, src)
	}
	t.Setenv("SSHM_GITHUB_TOKEN", "env-tok")
	tok, src = cfg.EffectiveToken()
	if tok != "env-tok" || src != "env" {
		t.Fatalf("got (%q, %q), want (env-tok, env)", tok, src)
	}
}

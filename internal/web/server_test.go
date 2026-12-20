package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"
)

const testSSHConfig = `Host web-1
    HostName 10.0.0.1
    User deploy

Host db-1
    HostName 10.0.0.2
    User deploy
`

type testEnv struct {
	server     *Server
	httpServer *httptest.Server
	configPath string
	home       string
}

func newTestEnv(t *testing.T, initialConfig string) *testEnv {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatalf("mkdir .ssh: %v", err)
	}
	configPath := filepath.Join(sshDir, "config")
	if err := os.WriteFile(configPath, []byte(initialConfig), 0600); err != nil {
		t.Fatalf("write SSH config: %v", err)
	}

	srv, err := NewServer(Options{ConfigFile: configPath})
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	httpServer := httptest.NewServer(srv.Handler())
	t.Cleanup(httpServer.Close)
	return &testEnv{
		server:     srv,
		httpServer: httpServer,
		configPath: configPath,
		home:       home,
	}
}

type apiResponse struct {
	OK    bool          `json:"ok"`
	Error string        `json:"error"`
	State stateResponse `json:"state"`
}

func (e *testEnv) request(t *testing.T, method, path string, body any, headers map[string]string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		switch value := body.(type) {
		case []byte:
			reader = bytes.NewReader(value)
		case string:
			reader = strings.NewReader(value)
		default:
			data, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			reader = bytes.NewReader(data)
		}
	}
	req, err := http.NewRequest(method, e.httpServer.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		if strings.EqualFold(key, "Host") {
			req.Host = value
		} else {
			req.Header.Set(key, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, data
}

func (e *testEnv) api(t *testing.T, method, path string, body any) (int, apiResponse) {
	t.Helper()
	status, data := e.request(t, method, path, body, nil)
	var resp apiResponse
	if len(data) > 0 {
		if err := json.Unmarshal(data, &resp); err != nil {
			t.Fatalf("decode response (%d %s): %v; body=%s", status, path, err, data)
		}
	}
	return status, resp
}

func findStateHost(state stateResponse, name string) *hostDTO {
	for i := range state.Hosts {
		if state.Hosts[i].Name == name {
			return &state.Hosts[i]
		}
	}
	return nil
}

func TestServerServesEmbeddedUIAndRejectsUnsafeRequests(t *testing.T) {
	env := newTestEnv(t, testSSHConfig)

	status, body := env.request(t, http.MethodGet, "/", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", status)
	}
	page := string(body)
	for _, snippet := range []string{"sshm", "panel-hosts", "panel-groups", "panel-settings", "/static/app.js", "/static/app.css"} {
		if !strings.Contains(page, snippet) {
			t.Errorf("index page missing %q", snippet)
		}
	}

	resp, err := http.Get(env.httpServer.URL + "/")
	if err != nil {
		t.Fatalf("GET / error = %v", err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}

	status, body = env.request(t, http.MethodGet, "/static/app.js", nil, nil)
	if status != http.StatusOK || !strings.Contains(string(body), "loadState") {
		t.Errorf("GET /static/app.js = %d, body length %d", status, len(body))
	}

	status, body = env.request(t, http.MethodGet, "/static/app.css", nil, nil)
	if status != http.StatusOK || !strings.Contains(string(body), ".split") {
		t.Errorf("GET /static/app.css = %d, body length %d", status, len(body))
	}

	status, _ = env.request(t, http.MethodGet, "/missing", nil, nil)
	if status != http.StatusNotFound {
		t.Errorf("GET /missing status = %d, want 404", status)
	}

	// Non-loopback Host header is rejected.
	status, _ = env.request(t, http.MethodGet, "/api/state", nil, map[string]string{"Host": "evil.example"})
	if status != http.StatusForbidden {
		t.Errorf("GET /api/state with evil Host status = %d, want 403", status)
	}

	// Mutating API calls require JSON and a same-origin request.
	status, _ = env.request(t, http.MethodPost, "/api/hosts", map[string]any{"name": "x"}, map[string]string{"Content-Type": "text/plain"})
	if status != http.StatusUnsupportedMediaType {
		t.Errorf("POST with text/plain status = %d, want 415", status)
	}
	status, _ = env.request(t, http.MethodPost, "/api/hosts", map[string]any{"name": "x"}, map[string]string{"Origin": "http://evil.example"})
	if status != http.StatusForbidden {
		t.Errorf("POST with cross origin status = %d, want 403", status)
	}
}

func TestServerHostLifecycle(t *testing.T) {
	env := newTestEnv(t, testSSHConfig)

	status, resp := env.api(t, http.MethodGet, "/api/state", nil)
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("GET state = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if len(resp.State.Hosts) != 2 {
		t.Fatalf("hosts = %d, want 2", len(resp.State.Hosts))
	}
	if resp.State.BaseConfig != env.configPath {
		t.Errorf("base_config = %q, want %q", resp.State.BaseConfig, env.configPath)
	}
	if len(resp.State.ConfigFiles) == 0 || resp.State.ConfigFiles[0] != env.configPath {
		t.Errorf("config_files = %v, want base config first", resp.State.ConfigFiles)
	}
	if !resp.State.Settings.CheckForUpdates || !resp.State.Settings.FocusSearchOnStart || !resp.State.Settings.PingOnStart {
		t.Errorf("default settings = %+v, want updates/focus/ping enabled", resp.State.Settings)
	}
	if resp.State.Settings.RecentTmuxSessions != 10 {
		t.Errorf("default recent sessions = %d, want 10", resp.State.Settings.RecentTmuxSessions)
	}

	createPayload := map[string]any{
		"name":             "cache-1",
		"hostname":         "10.0.0.5",
		"user":             "ops",
		"port":             "2222",
		"identity":         "",
		"extra_identities": []string{},
		"proxy_jump":       "web-1",
		"proxy_command":    "",
		"options":          "Compression yes\nServerAliveInterval 60",
		"remote_command":   "",
		"request_tty":      "yes",
		"tags":             []string{"prod", "cache"},
		"file":             env.configPath,
	}
	status, resp = env.api(t, http.MethodPost, "/api/hosts", createPayload)
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("POST host = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	created := findStateHost(resp.State, "cache-1")
	if created == nil {
		t.Fatalf("created host missing from state: %+v", resp.State.Hosts)
	}
	if created.Port != "2222" || created.Options != "Compression yes\nServerAliveInterval 60" || created.ProxyJump != "web-1" {
		t.Errorf("created host = %+v", created)
	}
	if len(created.Tags) != 2 || created.Tags[0] != "prod" || created.Tags[1] != "cache" {
		t.Errorf("created tags = %v", created.Tags)
	}
	if created.SourceFile != env.configPath || created.LineNumber == 0 {
		t.Errorf("created source = %s:%d", created.SourceFile, created.LineNumber)
	}

	configData, err := os.ReadFile(env.configPath)
	if err != nil {
		t.Fatalf("read SSH config: %v", err)
	}
	configText := string(configData)
	for _, want := range []string{
		"# Tags: prod, cache",
		"Host cache-1",
		"HostName 10.0.0.5",
		"User ops",
		"Port 2222",
		"ProxyJump web-1",
		"RequestTTY yes",
		"Compression yes",
		"ServerAliveInterval 60",
	} {
		if !strings.Contains(configText, want) {
			t.Errorf("SSH config missing %q:\n%s", want, configText)
		}
	}

	status, resp = env.api(t, http.MethodPost, "/api/hosts", createPayload)
	if status != http.StatusConflict {
		t.Errorf("duplicate host status = %d, want 409 (err=%q)", status, resp.Error)
	}

	status, resp = env.api(t, http.MethodPost, "/api/hosts", map[string]any{
		"name":     "bad host",
		"hostname": "10.0.0.6",
	})
	if status != http.StatusBadRequest {
		t.Errorf("invalid host status = %d, want 400 (err=%q)", status, resp.Error)
	}

	// The duplicate create attempt must not have changed the original host.
	status, resp = env.api(t, http.MethodGet, "/api/state", nil)
	if status != http.StatusOK {
		t.Fatalf("GET state after create = %d", status)
	}
	original := findStateHost(resp.State, "cache-1")
	if original == nil {
		t.Fatal("cache-1 disappeared after conflict")
	}

	updatePayload := map[string]any{
		"old_name":         "cache-1",
		"source_file":      original.SourceFile,
		"line_number":      original.LineNumber,
		"name":             "cache-eu",
		"hostname":         "10.0.0.7",
		"user":             "ops",
		"port":             "2223",
		"extra_identities": []string{},
		"options":          "Compression yes",
		"tags":             []string{"prod"},
		"file":             env.configPath,
	}
	status, resp = env.api(t, http.MethodPut, "/api/hosts", updatePayload)
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("PUT host = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if findStateHost(resp.State, "cache-1") != nil {
		t.Error("old host name still present after rename")
	}
	renamed := findStateHost(resp.State, "cache-eu")
	if renamed == nil || renamed.Hostname != "10.0.0.7" || renamed.Port != "2223" {
		t.Fatalf("renamed host = %+v", renamed)
	}
	configData, _ = os.ReadFile(env.configPath)
	if strings.Contains(string(configData), "Host cache-1") {
		t.Errorf("SSH config still contains old host:\n%s", configData)
	}
	if !strings.Contains(string(configData), "Host cache-eu") || !strings.Contains(string(configData), "Port 2223") {
		t.Errorf("SSH config missing updated host:\n%s", configData)
	}

	status, resp = env.api(t, http.MethodDelete, "/api/hosts", map[string]any{
		"name":        renamed.Name,
		"source_file": renamed.SourceFile,
		"line_number": renamed.LineNumber,
	})
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("DELETE host = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if findStateHost(resp.State, "cache-eu") != nil {
		t.Error("deleted host still present in state")
	}
	configData, _ = os.ReadFile(env.configPath)
	if strings.Contains(string(configData), "Host cache-eu") {
		t.Errorf("SSH config still contains deleted host:\n%s", configData)
	}
	if !strings.Contains(string(configData), "Host web-1") || !strings.Contains(string(configData), "Host db-1") {
		t.Errorf("delete removed unrelated hosts:\n%s", configData)
	}

	status, resp = env.api(t, http.MethodDelete, "/api/hosts", map[string]any{"name": "missing-host"})
	if status != http.StatusNotFound {
		t.Errorf("DELETE missing host status = %d, want 404 (err=%q)", status, resp.Error)
	}
}

func TestServerGroupsLifecycle(t *testing.T) {
	env := newTestEnv(t, testSSHConfig)

	status, resp := env.api(t, http.MethodPost, "/api/groups", map[string]any{
		"name":  "prod",
		"hosts": []string{"web-1", "db-1", " web-1 "},
	})
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("POST group = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if len(resp.State.Groups) != 1 || resp.State.Groups[0].Name != "prod" {
		t.Fatalf("groups = %+v", resp.State.Groups)
	}
	if len(resp.State.Groups[0].Hosts) != 2 {
		t.Errorf("group hosts = %v, want [web-1 db-1]", resp.State.Groups[0].Hosts)
	}

	status, resp = env.api(t, http.MethodPost, "/api/groups", map[string]any{
		"name":  "staging",
		"hosts": []string{"does-not-exist"},
	})
	if status != http.StatusBadRequest {
		t.Errorf("unknown host group status = %d, want 400 (err=%q)", status, resp.Error)
	}

	status, resp = env.api(t, http.MethodPost, "/api/groups", map[string]any{
		"previous": "prod",
		"name":     "production",
		"hosts":    []string{"web-1"},
	})
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("rename group = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if len(resp.State.Groups) != 1 || resp.State.Groups[0].Name != "production" {
		t.Fatalf("renamed groups = %+v", resp.State.Groups)
	}
	if len(resp.State.Groups[0].Hosts) != 1 || resp.State.Groups[0].Hosts[0] != "web-1" {
		t.Errorf("renamed hosts = %v", resp.State.Groups[0].Hosts)
	}

	store, err := groups.NewStore()
	if err != nil {
		t.Fatalf("reload groups: %v", err)
	}
	reloaded := store.List()
	if len(reloaded) != 1 || reloaded[0].Name != "production" {
		t.Errorf("persisted groups = %+v", reloaded)
	}

	status, resp = env.api(t, http.MethodDelete, "/api/groups", map[string]any{"name": "production"})
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("DELETE group = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if len(resp.State.Groups) != 0 {
		t.Errorf("groups after delete = %+v", resp.State.Groups)
	}

	status, _ = env.api(t, http.MethodPost, "/api/groups", map[string]any{"name": " ", "hosts": []string{"web-1"}})
	if status != http.StatusBadRequest {
		t.Errorf("empty group name status = %d, want 400", status)
	}
	status, _ = env.api(t, http.MethodPost, "/api/groups", map[string]any{"name": "empty", "hosts": []string{}})
	if status != http.StatusBadRequest {
		t.Errorf("empty group hosts status = %d, want 400", status)
	}
}

func TestServerSettingsRoundTripAndValidation(t *testing.T) {
	env := newTestEnv(t, testSSHConfig)

	status, resp := env.api(t, http.MethodPut, "/api/settings", settingsDTO{
		CheckForUpdates:    false,
		FocusSearchOnStart: false,
		PingOnStart:        false,
		RecentTmuxSessions: 25,
		QuitKeys:           []string{"q", "ctrl+c", "q", " "},
		DisableEscQuit:     true,
	})
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("PUT settings = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	got := resp.State.Settings
	if got.CheckForUpdates || got.FocusSearchOnStart || got.PingOnStart || !got.DisableEscQuit {
		t.Errorf("settings booleans = %+v", got)
	}
	if got.RecentTmuxSessions != 25 {
		t.Errorf("recent sessions = %d, want 25", got.RecentTmuxSessions)
	}
	if len(got.QuitKeys) != 2 || got.QuitKeys[0] != "q" || got.QuitKeys[1] != "ctrl+c" {
		t.Errorf("quit keys = %v", got.QuitKeys)
	}

	cfg, err := config.LoadAppConfig()
	if err != nil {
		t.Fatalf("LoadAppConfig() error = %v", err)
	}
	if cfg.IsUpdateCheckEnabled() || cfg.IsFocusSearchOnStart() || cfg.IsPingOnStart() {
		t.Errorf("persisted booleans did not round-trip: %+v", cfg)
	}
	if cfg.RecentTmuxSessionLimit() != 25 {
		t.Errorf("persisted recent limit = %d, want 25", cfg.RecentTmuxSessionLimit())
	}
	if !cfg.KeyBindings.DisableEscQuit || len(cfg.KeyBindings.QuitKeys) != 2 {
		t.Errorf("persisted key bindings = %+v", cfg.KeyBindings)
	}

	for _, invalid := range []settingsDTO{
		{RecentTmuxSessions: -1, QuitKeys: []string{"q"}},
		{RecentTmuxSessions: 1001, QuitKeys: []string{"q"}},
		{RecentTmuxSessions: 10, QuitKeys: []string{""}},
		{RecentTmuxSessions: 10, QuitKeys: nil},
	} {
		status, _ := env.api(t, http.MethodPut, "/api/settings", invalid)
		if status != http.StatusBadRequest {
			t.Errorf("PUT invalid settings %+v status = %d, want 400", invalid, status)
		}
	}

	// Zero recent sessions is valid and disables remembering sessions.
	status, resp = env.api(t, http.MethodPut, "/api/settings", settingsDTO{
		CheckForUpdates:    true,
		FocusSearchOnStart: true,
		PingOnStart:        true,
		RecentTmuxSessions: 0,
		QuitKeys:           []string{"q"},
	})
	if status != http.StatusOK || !resp.OK {
		t.Fatalf("PUT zero recent = %d, ok=%v, err=%q", status, resp.OK, resp.Error)
	}
	if resp.State.Settings.RecentTmuxSessions != 0 {
		t.Errorf("recent sessions = %d, want 0", resp.State.Settings.RecentTmuxSessions)
	}
}

func TestServerRejectsMalformedJSON(t *testing.T) {
	env := newTestEnv(t, testSSHConfig)

	status, _ := env.request(t, http.MethodPost, "/api/hosts", []byte("{not-json"), nil)
	if status != http.StatusBadRequest {
		t.Errorf("malformed JSON status = %d, want 400", status)
	}
	status, _ = env.request(t, http.MethodPost, "/api/hosts", map[string]any{"name": "x", "unknown": true}, nil)
	if status != http.StatusBadRequest {
		t.Errorf("unknown field status = %d, want 400", status)
	}
	status, _ = env.request(t, http.MethodPost, "/api/hosts", nil, map[string]string{"Content-Type": "application/json"})
	if status != http.StatusBadRequest {
		t.Errorf("missing body status = %d, want 400", status)
	}
}

func TestServerTravelJumpAndGitHubSync(t *testing.T) {
	remoteContent := "Host synced-1\n    HostName 10.10.0.5\n    User ubuntu\n"
	fakeGH := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer pat-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/contents/ssh/config") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type":     "file",
				"encoding": "base64",
				"sha":      "deadbeef",
				"content":  base64.StdEncoding.EncodeToString([]byte(remoteContent)),
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(fakeGH.Close)

	env := newTestEnv(t, testSSHConfig)
	srv, err := NewServer(Options{ConfigFile: env.configPath, SyncAPIBaseURL: fakeGH.URL})
	if err != nil {
		t.Fatal(err)
	}
	env.httpServer.Config.Handler = srv.Handler()

	// Save travel jump host in settings
	status, resp := env.api(t, http.MethodPut, "/api/settings", settingsDTO{
		CheckForUpdates:    true,
		FocusSearchOnStart: true,
		PingOnStart:        true,
		RecentTmuxSessions: 10,
		TravelJumpHost:     "web-1",
		QuitKeys:           []string{"q"},
	})
	if status != http.StatusOK || resp.State.Settings.TravelJumpHost != "web-1" {
		t.Fatalf("settings travel_jump_host = %q, status=%d err=%q", resp.State.Settings.TravelJumpHost, status, resp.Error)
	}

	// Configure GitHub sync and verify token is masked (never returned raw)
	status, data := env.request(t, http.MethodPut, "/api/sync/config", map[string]any{
		"repo":         "alice/ssh-configs",
		"branch":       "main",
		"path":         "ssh/config",
		"local_target": "include",
		"token":        "pat-secret",
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("PUT /api/sync/config status=%d body=%s", status, data)
	}
	if strings.Contains(string(data), "pat-secret") {
		t.Fatalf("API leaked raw token in state response: %s", data)
	}

	// Pull via web API
	status, data = env.request(t, http.MethodPost, "/api/sync/pull", map[string]any{"force": false}, nil)
	if status != http.StatusOK {
		t.Fatalf("POST /api/sync/pull status=%d body=%s", status, data)
	}
	if !strings.Contains(string(data), "synced-1") {
		t.Fatalf("expected pulled host synced-1 in state response: %s", data)
	}
}

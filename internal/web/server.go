// Package web provides the local web-based configuration UI for sshm.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/Gu1llaum-3/sshm/internal/config"
	"github.com/Gu1llaum-3/sshm/internal/groups"
	"github.com/Gu1llaum-3/sshm/internal/validation"
)

//go:embed static/*
var staticFiles embed.FS

// Options configures the web configuration server.
type Options struct {
	// ConfigFile is the base SSH config file. Empty means ~/.ssh/config.
	ConfigFile string
}

// Server serves the web configuration UI and its JSON API.
type Server struct {
	configFile string
	mu         sync.Mutex
	mux        *http.ServeMux
	index      []byte
}

// NewServer creates a web configuration server.
func NewServer(opts Options) (*Server, error) {
	index, err := staticFiles.ReadFile("static/index.html")
	if err != nil {
		return nil, fmt.Errorf("read embedded web UI: %w", err)
	}
	s := &Server{
		configFile: opts.ConfigFile,
		mux:        http.NewServeMux(),
		index:      index,
	}
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/hosts", s.handleCreateHost)
	s.mux.HandleFunc("PUT /api/hosts", s.handleUpdateHost)
	s.mux.HandleFunc("DELETE /api/hosts", s.handleDeleteHost)
	s.mux.HandleFunc("POST /api/groups", s.handleSaveGroup)
	s.mux.HandleFunc("DELETE /api/groups", s.handleDeleteGroup)
	s.mux.HandleFunc("PUT /api/settings", s.handleSaveSettings)

	s.mux.HandleFunc("GET /", s.handleIndex)
}

// Handler returns the HTTP handler for the web UI and API.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")

		if !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
					writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
					return
				}
				if !sameOrigin(r) {
					writeError(w, http.StatusForbidden, "cross-origin request rejected")
					return
				}
			}
		}
		s.mux.ServeHTTP(w, r)
	})
}

func isLoopbackHost(host string) bool {
	hostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostname = h
	}
	hostname = strings.Trim(hostname, "[]")
	return hostname == "127.0.0.1" || hostname == "localhost" || hostname == "::1"
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host == r.Host
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.index)
}

// JSON response types. These are deliberately explicit so the API shape stays
// stable for the browser UI.

type hostDTO struct {
	Name            string   `json:"name"`
	Hostname        string   `json:"hostname"`
	User            string   `json:"user"`
	Port            string   `json:"port"`
	Identity        string   `json:"identity"`
	ExtraIdentities []string `json:"extra_identities"`
	ProxyJump       string   `json:"proxy_jump"`
	ProxyCommand    string   `json:"proxy_command"`
	Options         string   `json:"options"`
	RemoteCommand   string   `json:"remote_command"`
	RequestTTY      string   `json:"request_tty"`
	Tags            []string `json:"tags"`
	SourceFile      string   `json:"source_file"`
	LineNumber      int      `json:"line_number"`
}

type settingsDTO struct {
	CheckForUpdates    bool     `json:"check_for_updates"`
	FocusSearchOnStart bool     `json:"focus_search_on_start"`
	PingOnStart        bool     `json:"ping_on_start"`
	RecentTmuxSessions int      `json:"recent_tmux_sessions"`
	QuitKeys           []string `json:"quit_keys"`
	DisableEscQuit     bool     `json:"disable_esc_quit"`
}

type stateResponse struct {
	BaseConfig    string         `json:"base_config"`
	ConfigFiles   []string       `json:"config_files"`
	AppConfigPath string         `json:"app_config_path"`
	Hosts         []hostDTO      `json:"hosts"`
	Groups        []groups.Group `json:"groups"`
	Settings      settingsDTO    `json:"settings"`
}

type hostPayload struct {
	OldName         string   `json:"old_name,omitempty"`
	Name            string   `json:"name"`
	Hostname        string   `json:"hostname"`
	User            string   `json:"user"`
	Port            string   `json:"port"`
	Identity        string   `json:"identity"`
	ExtraIdentities []string `json:"extra_identities"`
	ProxyJump       string   `json:"proxy_jump"`
	ProxyCommand    string   `json:"proxy_command"`
	Options         string   `json:"options"`
	RemoteCommand   string   `json:"remote_command"`
	RequestTTY      string   `json:"request_tty"`
	Tags            []string `json:"tags"`
	File            string   `json:"file,omitempty"`
	SourceFile      string   `json:"source_file,omitempty"`
	LineNumber      int      `json:"line_number,omitempty"`
}

type hostRef struct {
	Name       string `json:"name"`
	SourceFile string `json:"source_file,omitempty"`
	LineNumber int    `json:"line_number,omitempty"`
}

type groupPayload struct {
	Previous string   `json:"previous,omitempty"`
	Name     string   `json:"name"`
	Hosts    []string `json:"hosts"`
}

type groupRef struct {
	Name string `json:"name"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": message,
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(value); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("request body is required")
		}
		return fmt.Errorf("invalid JSON: %v", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("invalid JSON: unexpected trailing data")
	}
	return nil
}

func (s *Server) baseConfigPath() (string, error) {
	if s.configFile != "" {
		return filepath.Abs(s.configFile)
	}
	return config.GetDefaultSSHConfigPath()
}

func (s *Server) parseHosts() ([]config.SSHHost, error) {
	if s.configFile != "" {
		return config.ParseSSHConfigFile(s.configFile)
	}
	return config.ParseSSHConfig()
}

// configFilesList returns the base config followed by every included config
// file in a stable order.
func (s *Server) configFilesList() ([]string, error) {
	base, err := s.baseConfigPath()
	if err != nil {
		return nil, err
	}
	base, _ = filepath.Abs(base)
	seen := map[string]bool{base: true}
	files := []string{base}

	var included []string
	if s.configFile != "" {
		included, err = config.GetAllConfigFilesFromBase(s.configFile)
	} else {
		included, err = config.GetAllConfigFiles()
	}
	if err != nil {
		return files, nil
	}
	for _, file := range included {
		abs, err := filepath.Abs(file)
		if err != nil {
			abs = file
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		files = append(files, abs)
	}
	if len(included) > 0 {
		sort.Strings(files[1:])
	}
	return files, nil
}

func settingsFromConfig(cfg *config.AppConfig) settingsDTO {
	keys := append([]string(nil), cfg.KeyBindings.QuitKeys...)
	if keys == nil {
		keys = []string{}
	}
	return settingsDTO{
		CheckForUpdates:    cfg.IsUpdateCheckEnabled(),
		FocusSearchOnStart: cfg.IsFocusSearchOnStart(),
		PingOnStart:        cfg.IsPingOnStart(),
		RecentTmuxSessions: cfg.RecentTmuxSessionLimit(),
		QuitKeys:           keys,
		DisableEscQuit:     cfg.KeyBindings.DisableEscQuit,
	}
}

func hostToDTO(host config.SSHHost) hostDTO {
	extras := append([]string(nil), host.ExtraIdentities...)
	if extras == nil {
		extras = []string{}
	}
	tags := append([]string(nil), host.Tags...)
	if tags == nil {
		tags = []string{}
	}
	return hostDTO{
		Name:            host.Name,
		Hostname:        host.Hostname,
		User:            host.User,
		Port:            host.Port,
		Identity:        host.Identity,
		ExtraIdentities: extras,
		ProxyJump:       host.ProxyJump,
		ProxyCommand:    host.ProxyCommand,
		Options:         host.Options,
		RemoteCommand:   host.RemoteCommand,
		RequestTTY:      host.RequestTTY,
		Tags:            tags,
		SourceFile:      host.SourceFile,
		LineNumber:      host.LineNumber,
	}
}

func (s *Server) loadState() (stateResponse, error) {
	var state stateResponse
	base, err := s.baseConfigPath()
	if err != nil {
		return state, err
	}
	state.BaseConfig = base

	files, err := s.configFilesList()
	if err != nil {
		return state, err
	}
	state.ConfigFiles = files

	hosts, err := s.parseHosts()
	if err != nil {
		return state, fmt.Errorf("read SSH config: %w", err)
	}
	state.Hosts = make([]hostDTO, 0, len(hosts))
	for _, host := range hosts {
		state.Hosts = append(state.Hosts, hostToDTO(host))
	}

	groupStore, err := groups.NewStore()
	if err != nil {
		return state, fmt.Errorf("read groups: %w", err)
	}
	state.Groups = groupStore.List()
	if state.Groups == nil {
		state.Groups = []groups.Group{}
	}

	appConfig, err := config.LoadAppConfig()
	if err != nil {
		return state, fmt.Errorf("read app config: %w", err)
	}
	state.Settings = settingsFromConfig(appConfig)
	appPath, _ := config.GetAppConfigPath()
	state.AppConfigPath = appPath
	return state, nil
}

func (s *Server) writeState(w http.ResponseWriter) {
	state, err := s.loadState()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": state})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeState(w)
}

func defaultUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return ""
}

func cleanTags(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			tag := strings.TrimSpace(part)
			if tag == "" || seen[strings.ToLower(tag)] {
				continue
			}
			seen[strings.ToLower(tag)] = true
			out = append(out, tag)
		}
	}
	return out
}

func cleanLines(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range values {
		for _, part := range strings.Split(raw, "\n") {
			line := strings.TrimSpace(part)
			if line == "" || seen[line] {
				continue
			}
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}

func hostFromPayload(p hostPayload) (config.SSHHost, error) {
	name := strings.TrimSpace(p.Name)
	hostname := strings.TrimSpace(p.Hostname)
	userName := strings.TrimSpace(p.User)
	port := strings.TrimSpace(p.Port)
	identity := strings.TrimSpace(p.Identity)

	if err := validation.ValidateHost(name, hostname, port, identity); err != nil {
		return config.SSHHost{}, err
	}
	if port == "" {
		port = "22"
	}
	if userName == "" {
		userName = defaultUser()
	}

	tty := strings.TrimSpace(p.RequestTTY)
	switch strings.ToLower(tty) {
	case "", "yes", "no", "force", "auto":
	default:
		return config.SSHHost{}, fmt.Errorf("RequestTTY must be yes, no, force, auto or blank")
	}

	for _, identity := range cleanLines(p.ExtraIdentities) {
		if !validation.ValidateIdentityFile(identity) {
			return config.SSHHost{}, fmt.Errorf("identity file does not exist: %s", identity)
		}
	}

	return config.SSHHost{
		Name:            name,
		Hostname:        hostname,
		User:            userName,
		Port:            port,
		Identity:        identity,
		ExtraIdentities: cleanLines(p.ExtraIdentities),
		ProxyJump:       strings.TrimSpace(p.ProxyJump),
		ProxyCommand:    strings.TrimSpace(p.ProxyCommand),
		Options:         config.ParseSSHOptionsFromCommand(strings.TrimSpace(p.Options)),
		RemoteCommand:   strings.TrimSpace(p.RemoteCommand),
		RequestTTY:      tty,
		Tags:            cleanTags(p.Tags),
	}, nil
}

func findHost(hosts []config.SSHHost, name string) *config.SSHHost {
	for i := range hosts {
		if hosts[i].Name == name {
			return &hosts[i]
		}
	}
	return nil
}

func findHostRef(hosts []config.SSHHost, ref hostRef) *config.SSHHost {
	var byName *config.SSHHost
	for i := range hosts {
		host := &hosts[i]
		if host.Name != ref.Name {
			continue
		}
		if ref.SourceFile != "" && host.SourceFile != ref.SourceFile {
			continue
		}
		if ref.LineNumber > 0 && host.LineNumber != ref.LineNumber {
			continue
		}
		if byName == nil {
			byName = host
		}
	}
	return byName
}

func (s *Server) handleCreateHost(w http.ResponseWriter, r *http.Request) {
	var payload hostPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	host, err := hostFromPayload(payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hosts, err := s.parseHosts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if findHost(hosts, host.Name) != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("host %q already exists", host.Name))
		return
	}

	files, err := s.configFilesList()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	target := files[0]
	if strings.TrimSpace(payload.File) != "" {
		requested, err := filepath.Abs(payload.File)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid target config file")
			return
		}
		found := false
		for _, file := range files {
			if file == requested {
				target = file
				found = true
				break
			}
		}
		if !found {
			writeError(w, http.StatusBadRequest, "target config file is not part of the active SSH config")
			return
		}
	}

	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := config.AddSSHHostToFile(host, target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeState(w)
}

func (s *Server) handleUpdateHost(w http.ResponseWriter, r *http.Request) {
	var payload hostPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	oldName := strings.TrimSpace(payload.OldName)
	if oldName == "" {
		writeError(w, http.StatusBadRequest, "old_name is required")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	hosts, err := s.parseHosts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	existing := findHostRef(hosts, hostRef{
		Name:       oldName,
		SourceFile: strings.TrimSpace(payload.SourceFile),
		LineNumber: payload.LineNumber,
	})
	if existing == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("host %q not found", oldName))
		return
	}

	host, err := hostFromPayload(payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if host.Name != oldName && findHost(hosts, host.Name) != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("host %q already exists", host.Name))
		return
	}

	if err := config.UpdateSSHHostInFile(oldName, host, existing.SourceFile); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeState(w)
}

func (s *Server) handleDeleteHost(w http.ResponseWriter, r *http.Request) {
	var ref hostRef
	if err := decodeJSON(w, r, &ref); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ref.Name = strings.TrimSpace(ref.Name)
	if ref.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	hosts, err := s.parseHosts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	existing := findHostRef(hosts, ref)
	if existing == nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("host %q not found", ref.Name))
		return
	}
	if err := config.DeleteSSHHostFromFileWithLine(existing.Name, existing.SourceFile, existing.LineNumber); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeState(w)
}

func (s *Server) handleSaveGroup(w http.ResponseWriter, r *http.Request) {
	var payload groupPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	payload.Name = strings.TrimSpace(payload.Name)
	hosts := cleanLines(payload.Hosts)
	if payload.Name == "" {
		writeError(w, http.StatusBadRequest, "group name is required")
		return
	}
	if len(hosts) == 0 {
		writeError(w, http.StatusBadRequest, "select at least one host")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	configured, err := s.parseHosts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	known := make(map[string]bool, len(configured))
	for _, host := range configured {
		known[host.Name] = true
	}
	for _, host := range hosts {
		if !known[host] {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown host %q", host))
			return
		}
	}

	store, err := groups.NewStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := store.Update(strings.TrimSpace(payload.Previous), groups.Group{
		Name:  payload.Name,
		Hosts: hosts,
	}); err != nil {
		status := http.StatusBadRequest
		if !errors.Is(err, groups.ErrEmptyName) {
			status = http.StatusInternalServerError
		}
		writeError(w, status, err.Error())
		return
	}
	s.writeState(w)
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	var ref groupRef
	if err := decodeJSON(w, r, &ref); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ref.Name = strings.TrimSpace(ref.Name)
	if ref.Name == "" {
		writeError(w, http.StatusBadRequest, "group name is required")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	store, err := groups.NewStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := store.Delete(ref.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeState(w)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var payload settingsDTO
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if payload.RecentTmuxSessions < 0 || payload.RecentTmuxSessions > 1000 {
		writeError(w, http.StatusBadRequest, "recent_tmux_sessions must be between 0 and 1000")
		return
	}
	keys := make([]string, 0, len(payload.QuitKeys))
	seen := map[string]bool{}
	for _, key := range payload.QuitKeys {
		key = strings.TrimSpace(key)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		writeError(w, http.StatusBadRequest, "at least one quit key is required")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := config.LoadAppConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	check := payload.CheckForUpdates
	focus := payload.FocusSearchOnStart
	ping := payload.PingOnStart
	recent := payload.RecentTmuxSessions
	cfg.CheckForUpdates = &check
	cfg.FocusSearchOnStart = &focus
	cfg.PingOnStart = &ping
	cfg.RecentTmuxSessions = &recent
	cfg.KeyBindings = config.KeyBindings{
		QuitKeys:       keys,
		DisableEscQuit: payload.DisableEscQuit,
	}
	if err := config.SaveAppConfig(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeState(w)
}

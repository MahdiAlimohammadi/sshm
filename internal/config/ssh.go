package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

func getHomeDir() (string, error) {
	home := os.Getenv("HOME")
	if home != "" {
		return home, nil
	}
	home = os.Getenv("USERPROFILE")
	if home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

// SSHHost represents an SSH host configuration
type SSHHost struct {
	Name            string
	Hostname        string
	User            string
	Port            string
	Identity        string
	ExtraIdentities []string // IdentityFile lines after the first one, in file order
	ProxyJump       string
	ProxyCommand    string
	Options         string
	RemoteCommand   string // Command to execute after SSH connection
	RequestTTY      string // Request TTY (yes, no, force, auto)
	Tags            []string
	// DerivedTags are tags computed from # Subnet: rules while parsing. They
	// exist only in memory: read them through EffectiveTags, never write them.
	DerivedTags []string `json:"-"`
	SourceFile  string   // Path to the config file where this host is defined
	LineNumber  int      // Line number in the source file where this host block starts (1-indexed)

	// Temporary field to handle multiple aliases during parsing
	aliasNames []string `json:"-"` // Do not serialize this field
}

// GetDefaultSSHConfigPath returns the default SSH config path for the current platform
func GetDefaultSSHConfigPath() (string, error) {
	homeDir, err := getHomeDir()
	if err != nil {
		return "", err
	}

	switch runtime.GOOS {
	case "windows":
		return filepath.Join(homeDir, ".ssh", "config"), nil
	default:
		// Linux, macOS, etc.
		return filepath.Join(homeDir, ".ssh", "config"), nil
	}
}

// GetSSHMConfigDir returns the SSHM config directory
func GetSSHMConfigDir() (string, error) {
	homeDir, err := getHomeDir()
	if err != nil {
		return "", err
	}

	var configDir string
	switch runtime.GOOS {
	case "windows":
		// Use %APPDATA%/sshm on Windows
		appData := os.Getenv("APPDATA")
		if appData != "" {
			configDir = filepath.Join(appData, "sshm")
		} else {
			configDir = filepath.Join(homeDir, ".config", "sshm")
		}
	default:
		// Use XDG Base Directory specification
		xdgConfigDir := os.Getenv("XDG_CONFIG_HOME")
		if xdgConfigDir != "" {
			configDir = filepath.Join(xdgConfigDir, "sshm")
		} else {
			configDir = filepath.Join(homeDir, ".config", "sshm")
		}
	}

	return configDir, nil
}

// GetSSHMBackupDir returns the SSHM backup directory
func GetSSHMBackupDir() (string, error) {
	configDir, err := GetSSHMConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "backups"), nil
}

// GetSSHDirectory returns the .ssh directory path
func GetSSHDirectory() (string, error) {
	homeDir, err := getHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(homeDir, ".ssh"), nil
}

// ensureSSHDirectory creates the .ssh directory with appropriate permissions
func ensureSSHDirectory() error {
	sshDir, err := GetSSHDirectory()
	if err != nil {
		return err
	}

	if _, err := os.Stat(sshDir); os.IsNotExist(err) {
		// 0700 provides owner-only access across platforms
		return os.MkdirAll(sshDir, 0700)
	}
	return nil
}

// configMutex protects SSH config file operations from race conditions
var configMutex sync.Mutex

// backupConfig creates a backup of the SSH config file in ~/.config/sshm/backups/
func backupConfig(configPath string) error {
	// Get backup directory and ensure it exists
	backupDir, err := GetSSHMBackupDir()
	if err != nil {
		return fmt.Errorf("failed to get backup directory: %w", err)
	}

	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return fmt.Errorf("failed to create backup directory: %w", err)
	}

	// Create simple backup filename (overwrites previous backup)
	filename := filepath.Base(configPath)
	backupPath := filepath.Join(backupDir, filename+".backup")

	// Copy file
	src, err := os.Open(configPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(backupPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	if _, err = io.Copy(dst, src); err != nil {
		return err
	}

	// Set appropriate permissions
	return os.Chmod(backupPath, 0600)
}

// ParseSSHConfig parses the SSH config file and returns the list of hosts
func ParseSSHConfig() ([]SSHHost, error) {
	configPath, err := GetDefaultSSHConfigPath()
	if err != nil {
		return nil, err
	}
	return ParseSSHConfigFile(configPath)
}

// ParseSSHConfigFile parses a specific SSH config file and returns the list of hosts
func ParseSSHConfigFile(configPath string) ([]SSHHost, error) {
	var subnetRules []SubnetRule
	hosts, err := parseSSHConfigFileWithProcessedFiles(configPath, make(map[string]bool), &subnetRules)
	if err != nil {
		return nil, err
	}
	applySubnetTags(hosts, subnetRules)
	return hosts, nil
}

// parseSSHConfigFileWithProcessedFiles parses SSH config with include support.
// Subnet rules found anywhere in the tree are collected into subnetRules;
// they are applied to all hosts by ParseSSHConfigFile once the parse is done.
func parseSSHConfigFileWithProcessedFiles(configPath string, processedFiles map[string]bool, subnetRules *[]SubnetRule) ([]SSHHost, error) {
	// Resolve absolute path to prevent infinite recursion
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve absolute path for %s: %w", configPath, err)
	}

	// Check for circular includes
	if processedFiles[absPath] {
		return []SSHHost{}, nil // Skip already processed files silently
	}
	processedFiles[absPath] = true

	// Check if the file exists, otherwise create it (and the parent directory if needed)
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// Only create the main config file, not included files
		if absPath == getMainConfigPath() {
			// Ensure .ssh directory exists with proper permissions
			if err := ensureSSHDirectory(); err != nil {
				return nil, fmt.Errorf("failed to create .ssh directory: %w", err)
			}

			file, err := os.OpenFile(configPath, os.O_CREATE|os.O_WRONLY, 0600)
			if err != nil {
				return nil, fmt.Errorf("failed to create SSH config file: %w", err)
			}
			file.Close()

			// Set secure permissions on the config file
			if err := SetSecureFilePermissions(configPath); err != nil {
				return nil, fmt.Errorf("failed to set secure permissions: %w", err)
			}
		}

		// File doesn't exist, return empty host list
		return []SSHHost{}, nil
	}

	file, err := os.Open(configPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var hosts []SSHHost
	var currentHost *SSHHost
	var pendingTags []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNumber := 0

	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())

		// Ignore empty lines
		if line == "" {
			continue
		}

		// Check for tags comment
		if strings.HasPrefix(line, "# Tags:") {
			tagsStr := strings.TrimPrefix(line, "# Tags:")
			tagsStr = strings.TrimSpace(tagsStr)
			if tagsStr != "" {
				// Split tags by comma and trim whitespace
				for _, tag := range strings.Split(tagsStr, ",") {
					tag = strings.TrimSpace(tag)
					if tag != "" {
						pendingTags = append(pendingTags, tag)
					}
				}
			}
			continue
		}

		// Check for a subnet rule comment: a mapping from an IP range to
		// tags, collected across the whole config tree and applied to every
		// host after parsing. It does not touch pendingTags, so a rule can
		// sit between a # Tags: comment and its Host line.
		if strings.HasPrefix(line, "# Subnet:") {
			if rule, ok := parseSubnetRule(line); ok {
				*subnetRules = append(*subnetRules, rule)
			}
			continue
		}

		// Split the line the way OpenSSH does; this also skips other comments
		parsed, ok := splitConfigLine(line)
		if !ok || len(parsed.args) == 0 {
			continue
		}

		key := strings.ToLower(parsed.keyword)
		// Text after the keyword for directives OpenSSH does not tokenize
		raw := parsed.rawNoComment
		if isVerbatimKeyword(key) {
			raw = parsed.raw
		}
		// sshm stays lenient: a single-value keyword written with several
		// unquoted words (e.g. a path with spaces) keeps them all
		value := strings.Join(parsed.args, " ")

		switch key {
		case "include":
			pendingTags = nil
			// Handle Include directive, one glob pattern per argument
			for _, pattern := range parsed.args {
				includeHosts, err := processIncludeDirective(pattern, configPath, processedFiles, subnetRules)
				if err != nil {
					// Don't fail the entire parse if include fails, just skip it
					continue
				}
				hosts = append(hosts, includeHosts...)
			}
		case "match":
			// A Match block ends the current Host block; its directives
			// depend on conditions sshm does not evaluate, so they are skipped
			hosts = appendHostWithAliases(hosts, currentHost)
			currentHost = nil
			pendingTags = nil
		case "host":
			// New host, save previous one if it exists
			hosts = appendHostWithAliases(hosts, currentHost)

			// Skip patterns (wildcards and negations), which are not actual hosts
			var validHostNames []string
			for _, hostName := range parsed.args {
				if isConcreteHostName(hostName) {
					validHostNames = append(validHostNames, hostName)
				}
			}

			if len(validHostNames) == 0 {
				currentHost = nil
				pendingTags = nil
				continue
			}

			// For multiple hosts, we create the first one normally
			// and will duplicate it for others after parsing the block
			currentHost = &SSHHost{
				Name:       validHostNames[0], // First name as reference
				Port:       "22",              // Default port
				Tags:       pendingTags,       // Assign pending tags to this host
				SourceFile: absPath,           // Track which file this host comes from
				LineNumber: lineNumber,        // Track the line number where Host declaration starts
			}

			// Store additional host names for later processing
			if len(validHostNames) > 1 {
				currentHost.aliasNames = validHostNames[1:]
			}

			// Clear pending tags for next host
			pendingTags = nil
		case "hostname":
			if currentHost != nil {
				currentHost.Hostname = value
			}
		case "user":
			if currentHost != nil {
				currentHost.User = value
			}
		case "port":
			if currentHost != nil {
				currentHost.Port = value
			}
		case "identityfile":
			if currentHost != nil {
				// OpenSSH tries every key in order: the first one is the main key
				if currentHost.Identity == "" {
					currentHost.Identity = value
				} else {
					currentHost.ExtraIdentities = append(currentHost.ExtraIdentities, value)
				}
			}
		case "proxyjump":
			if currentHost != nil {
				// OpenSSH takes ProxyJump raw, quotes included, without its trailing comment
				currentHost.ProxyJump = raw
			}
		case "proxycommand":
			if currentHost != nil {
				// OpenSSH passes the rest of the line verbatim
				currentHost.ProxyCommand = raw
			}
		case "remotecommand":
			if currentHost != nil {
				currentHost.RemoteCommand = raw
			}
		case "requesttty":
			if currentHost != nil {
				currentHost.RequestTTY = value
			}
		default:
			// Handle other SSH options
			if currentHost != nil {
				// Store options in config format (key value), not command format,
				// with their arguments as written so they are written back unchanged
				if currentHost.Options == "" {
					currentHost.Options = parsed.keyword + " " + raw
				} else {
					currentHost.Options += "\n" + parsed.keyword + " " + raw
				}
			}
		}
	}

	// Add the last host if it exists
	hosts = appendHostWithAliases(hosts, currentHost)

	return hosts, scanner.Err()
}

// appendHostWithAliases appends a parsed host, if any, then a copy of it for
// each other name of its Host line
func appendHostWithAliases(hosts []SSHHost, host *SSHHost) []SSHHost {
	if host == nil {
		return hosts
	}
	hosts = append(hosts, *host)
	for _, aliasName := range host.aliasNames {
		aliasHost := *host // Copy the host
		aliasHost.Name = aliasName
		aliasHost.aliasNames = nil // Clear temporary field
		hosts = append(hosts, aliasHost)
	}
	return hosts
}

// processIncludeDirective processes an Include directive and returns hosts from included files
func processIncludeDirective(pattern string, baseConfigPath string, processedFiles map[string]bool, subnetRules *[]SubnetRule) ([]SSHHost, error) {
	// Expand tilde to home directory
	if strings.HasPrefix(pattern, "~") {
		homeDir, err := getHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		pattern = filepath.Join(homeDir, pattern[1:])
	}

	// If pattern is not absolute, make it relative to the base config directory
	if !filepath.IsAbs(pattern) {
		baseDir := filepath.Dir(baseConfigPath)
		pattern = filepath.Join(baseDir, pattern)
	}

	// Use glob to find matching files
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to glob pattern %s: %w", pattern, err)
	}

	var allHosts []SSHHost
	for _, match := range matches {
		// Skip directories
		if info, err := os.Stat(match); err == nil && info.IsDir() {
			continue
		}

		// Skip backup files created by sshm (*.backup)
		if strings.HasSuffix(match, ".backup") {
			continue
		}

		// Skip markdown files (*.md)
		if strings.HasSuffix(match, ".md") {
			continue
		}

		// Skip common non-SSH config file types
		if isNonSSHConfigFile(match) {
			continue
		}

		// Recursively parse the included file
		hosts, err := parseSSHConfigFileWithProcessedFiles(match, processedFiles, subnetRules)
		if err != nil {
			// Skip files that can't be parsed rather than failing completely
			continue
		}
		allHosts = append(allHosts, hosts...)
	}

	return allHosts, nil
}

// isNonSSHConfigFile checks if a file should be excluded from SSH config parsing
func isNonSSHConfigFile(filePath string) bool {
	fileName := strings.ToLower(filepath.Base(filePath))

	// Skip common documentation files
	if fileName == "readme" || fileName == "readme.txt" {
		return true
	}

	// Skip files with common non-config extensions
	excludedExtensions := []string{
		".txt", ".md", ".rst", ".doc", ".docx", ".pdf",
		".log", ".tmp", ".bak", ".old", ".orig",
		".json", ".xml", ".yaml", ".yml", ".toml",
		".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd",
		".py", ".pl", ".rb", ".js", ".php", ".go", ".c", ".cpp",
		".jpg", ".jpeg", ".png", ".gif", ".bmp", ".svg",
		".zip", ".tar", ".gz", ".bz2", ".xz",
	}

	for _, ext := range excludedExtensions {
		if strings.HasSuffix(fileName, ext) {
			return true
		}
	}

	// Skip hidden files (starting with .)
	if strings.HasPrefix(fileName, ".") {
		return true
	}

	// Additional check: if file contains common non-SSH content indicators
	// This is a more expensive check, so we do it last
	if hasNonSSHContent(filePath) {
		return true
	}

	return false
}

// hasNonSSHContent performs a quick content check to identify non-SSH files
func hasNonSSHContent(filePath string) bool {
	file, err := os.Open(filePath)
	if err != nil {
		return false // If we can't read it, don't exclude it
	}
	defer file.Close()

	// Read only the first few KB to check content
	buffer := make([]byte, 2048)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return false
	}

	content := strings.ToLower(string(buffer[:n]))

	// Check for common non-SSH file indicators
	nonSSHIndicators := []string{
		"<!doctype", "<html>", "<xml>", "<?xml",
		"#!/bin/", "#!/usr/bin/",
		"# readme", "# documentation", "# license",
		"package main", "function ", "class ", "def ",
		"import ", "require ", "#include",
		"select * from ", "insert into ", "create table ", "delete from ",
	}

	for _, indicator := range nonSSHIndicators {
		if strings.Contains(content, indicator) {
			return true
		}
	}

	return false
}

// getMainConfigPath returns the main SSH config path for comparison
func getMainConfigPath() string {
	configPath, _ := GetDefaultSSHConfigPath()
	absPath, _ := filepath.Abs(configPath)
	return absPath
}

// formatSSHConfigValue formats a value for SSH config file, adding quotes if necessary
func formatSSHConfigValue(value string) string {
	if value == "" || !needsQuoting(value) {
		return value
	}

	// Inside double quotes the tokenizer still resolves \", \' and \\, so
	// escape a quote, and a backslash that would be read as an escape
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c == '"':
			b.WriteString(`\"`)
		case c == '\\' && (i+1 == len(value) || strings.IndexByte(`"'\`, value[i+1]) >= 0):
			b.WriteString(`\\`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// needsQuoting reports whether the tokenizer would split or transform the
// value if it were written as it is.
func needsQuoting(value string) bool {
	if strings.ContainsAny(value, " \t\"'") || value[0] == '#' || value[0] == '=' {
		return true
	}
	for i := 0; i+1 < len(value); i++ {
		if value[i] == '\\' && value[i+1] == '\\' {
			return true
		}
	}
	return false
}

// formatHostNames writes the patterns of a Host line, quoted where needed.
func formatHostNames(names ...string) string {
	formatted := make([]string, len(names))
	for i, name := range names {
		formatted[i] = formatSSHConfigValue(name)
	}
	return strings.Join(formatted, " ")
}

// hostDirectiveLines returns the indented directive lines of a host block,
// everything after the Host line, in the order sshm writes them.
func hostDirectiveLines(host SSHHost) []string {
	lines := []string{"    HostName " + formatSSHConfigValue(host.Hostname)}
	if host.User != "" {
		lines = append(lines, "    User "+formatSSHConfigValue(host.User))
	}
	if host.Port != "" && host.Port != "22" {
		lines = append(lines, "    Port "+host.Port)
	}
	if host.Identity != "" {
		lines = append(lines, "    IdentityFile "+formatSSHConfigValue(host.Identity))
	}
	for _, identity := range host.ExtraIdentities {
		lines = append(lines, "    IdentityFile "+formatSSHConfigValue(identity))
	}
	if host.ProxyJump != "" {
		lines = append(lines, "    ProxyJump "+host.ProxyJump)
	}
	if host.ProxyCommand != "" {
		lines = append(lines, "    ProxyCommand="+host.ProxyCommand)
	}
	if host.RemoteCommand != "" {
		lines = append(lines, "    RemoteCommand "+host.RemoteCommand)
	}
	if host.RequestTTY != "" {
		lines = append(lines, "    RequestTTY "+host.RequestTTY)
	}
	for _, option := range strings.Split(host.Options, "\n") {
		option = strings.TrimSpace(option)
		if option != "" {
			lines = append(lines, "    "+option)
		}
	}
	return lines
}

// AddSSHHost adds a new SSH host to the config file
func AddSSHHost(host SSHHost) error {
	configPath, err := GetDefaultSSHConfigPath()
	if err != nil {
		return err
	}
	return AddSSHHostToFile(host, configPath)
}

// AddSSHHostToFile adds a new SSH host to a specific config file
func AddSSHHostToFile(host SSHHost, configPath string) error {
	configMutex.Lock()
	defer configMutex.Unlock()

	// Create backup before modification if file exists
	if _, err := os.Stat(configPath); err == nil {
		if err := backupConfig(configPath); err != nil {
			return fmt.Errorf("failed to create backup: %w", err)
		}
	}

	// Check if host already exists in the specified config file
	exists, err := HostExistsInFile(host.Name, configPath)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("host '%s' already exists", host.Name)
	}

	// Open file in append mode
	file, err := os.OpenFile(configPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()

	// Write the configuration
	_, err = file.WriteString("\n")
	if err != nil {
		return err
	}

	// Write tags if present
	if len(host.Tags) > 0 {
		_, err = file.WriteString("# Tags: " + strings.Join(host.Tags, ", ") + "\n")
		if err != nil {
			return err
		}
	}

	// Write host configuration
	_, err = file.WriteString("Host " + formatHostNames(host.Name) + "\n")
	if err != nil {
		return err
	}

	for _, line := range hostDirectiveLines(host) {
		if _, err = file.WriteString(line + "\n"); err != nil {
			return err
		}
	}

	return nil
}

// ParseSSHOptionsFromCommand converts SSH command line options to config format
// Input: "-o Compression=yes -o ServerAliveInterval=60" or "ForwardX11 true" or "Compression yes"
// Output: "Compression yes\nServerAliveInterval 60"
//
// The text is split the way OpenSSH splits a config line, so a value quoted
// by FormatSSHOptionsForCommand comes back unchanged. "-o" is recognised as a
// word, and only the first "=" separates the option from its value.
func ParseSSHOptionsFromCommand(options string) string {
	options = strings.TrimSpace(options)
	if options == "" {
		return ""
	}

	parsed, _ := splitConfigLine("options " + options)
	words := parsed.args

	// Without any -o, assume it's already in config format
	if !slices.ContainsFunc(words, isSSHOptionFlag) {
		// Just normalize spaces and ensure newlines between options
		lines := strings.Split(options, "\n")
		var result []string
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			// Normalize spacing (replace multiple spaces with single space)
			parts := strings.Fields(line)
			if len(parts) > 0 {
				result = append(result, strings.Join(parts, " "))
			}
		}
		return strings.Join(result, "\n")
	}

	var result []string
	for i := 0; i < len(words); i++ {
		word := words[i]
		var option string
		switch {
		case word == "-o" && i+1 < len(words):
			i++
			option = words[i]
		case isSSHOptionFlag(word) && word != "-o":
			option = word[2:] // -oKey=value
		case len(result) > 0:
			// A stray word belongs to the previous option
			result[len(result)-1] += " " + word
			continue
		default:
			// Words before the first -o are an option in config format
			option = word
		}
		// Only the first "=" separates the option from its value
		if key, value, found := strings.Cut(option, "="); found {
			option = key + " " + value
		}
		result = append(result, option)
	}

	return strings.Join(result, "\n")
}

// isSSHOptionFlag reports whether a word introduces an option: "-o" alone, or
// "-oKey=value" (unlike a value such as "-opt")
func isSSHOptionFlag(word string) bool {
	return word == "-o" || (strings.HasPrefix(word, "-o") && strings.Contains(word, "="))
}

// FormatSSHOptionsForCommand converts SSH config options to command line format
// Input: "Compression yes\nServerAliveInterval 60"
// Output: "-o Compression=yes -o ServerAliveInterval=60"
//
// An option whose value would be split or changed when read back (spaces,
// quotes...) is quoted, so that ParseSSHOptionsFromCommand returns it unchanged.
func FormatSSHOptionsForCommand(options string) string {
	if options == "" {
		return ""
	}

	// If already in command format (starts with -o), return as is
	trimmed := strings.TrimSpace(options)
	if strings.HasPrefix(trimmed, "-o ") {
		return trimmed
	}

	var result []string
	lines := strings.Split(options, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Replace the first space with = for command line format
		if key, value, found := strings.Cut(line, " "); found {
			line = key + "=" + value
		}
		result = append(result, "-o "+formatSSHConfigValue(line))
	}

	return strings.Join(result, " ")
}

// isConcreteHostName reports whether a Host pattern names an actual host:
// patterns with wildcards (*, ?) and negations (!name) do not
func isConcreteHostName(name string) bool {
	return !strings.ContainsAny(name, "*?") && !isNegatedPattern(name)
}

// isNegatedPattern reports whether a Host pattern is a negation (!name)
func isNegatedPattern(pattern string) bool {
	return strings.HasPrefix(pattern, "!")
}

// negatedPatterns returns the negations (!name) among Host patterns, which a
// rewritten Host line must keep
func negatedPatterns(patterns []string) []string {
	var negated []string
	for _, pattern := range patterns {
		if isNegatedPattern(pattern) {
			negated = append(negated, pattern)
		}
	}
	return negated
}

// hostLineKeepingNegations returns the Host line for the given names, followed
// by the negations of the Host line it replaces
func hostLineKeepingNegations(names []string, replacedPatterns []string) string {
	patterns := append(append([]string{}, names...), negatedPatterns(replacedPatterns)...)
	return "Host " + formatHostNames(patterns...)
}

// hostLineNames returns the host patterns of a Host line, read the way the
// parser reads them, and false if the line is not a Host line.
func hostLineNames(line string) ([]string, bool) {
	parsed, ok := splitConfigLine(line)
	if !ok || !strings.EqualFold(parsed.keyword, "host") {
		return nil, false
	}
	return parsed.args, true
}

// isHostLine reports whether the line starts a Host block.
func isHostLine(line string) bool {
	_, ok := hostLineNames(line)
	return ok
}

// blockEnd returns the index of the first line after the block body that
// starts at lines[start]: the next blank line, Host line or Match line
func blockEnd(lines []string, start int) int {
	end := start
	for end < len(lines) && strings.TrimSpace(lines[end]) != "" && !isBlockStart(lines[end]) {
		end++
	}
	return end
}

// isBlockStart reports whether a config line starts a new block, which ends
// the block before it: a Host line or a Match line
func isBlockStart(line string) bool {
	parsed, ok := splitConfigLine(line)
	return ok && (strings.EqualFold(parsed.keyword, "host") || strings.EqualFold(parsed.keyword, "match"))
}

// HostExists checks if a host already exists in the config
func HostExists(hostName string) (bool, error) {
	hosts, err := ParseSSHConfig()
	if err != nil {
		return false, err
	}

	for _, host := range hosts {
		if host.Name == hostName {
			return true, nil
		}
	}
	return false, nil
}

// HostExistsInFile checks if a host exists in a specific config file
func HostExistsInFile(hostName string, configPath string) (bool, error) {
	// Parse only the specific file, not its includes
	return HostExistsInSpecificFile(hostName, configPath)
}

// HostExistsInSpecificFile checks if a host exists in a specific file only (no includes)
func HostExistsInSpecificFile(hostName string, configPath string) (bool, error) {
	file, err := os.Open(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Check for Host declaration
		if hostNames, ok := hostLineNames(line); ok {

			for _, name := range hostNames {
				if name == hostName {
					return true, nil
				}
			}
		}
	}

	return false, scanner.Err()
}

// GetSSHHost retrieves a specific host configuration by name
func GetSSHHost(hostName string) (*SSHHost, error) {
	hosts, err := ParseSSHConfig()
	if err != nil {
		return nil, err
	}

	for _, host := range hosts {
		if host.Name == hostName {
			return &host, nil
		}
	}
	return nil, fmt.Errorf("host '%s' not found", hostName)
}

// GetSSHHostFromFile retrieves a specific host configuration by name from a specific config file
func GetSSHHostFromFile(hostName string, configPath string) (*SSHHost, error) {
	hosts, err := ParseSSHConfigFile(configPath)
	if err != nil {
		return nil, err
	}

	for _, host := range hosts {
		if host.Name == hostName {
			return &host, nil
		}
	}
	return nil, fmt.Errorf("host '%s' not found", hostName)
}

// QuickHostExists performs a fast check if a host exists without full parsing
// This is optimized for connection scenarios where we just need to verify existence
func QuickHostExists(hostName string) (bool, error) {
	configPath, err := GetDefaultSSHConfigPath()
	if err != nil {
		return false, err
	}
	return QuickHostExistsInFile(hostName, configPath)
}

// QuickHostExistsInFile performs a fast check if a host exists in config files
// This stops parsing as soon as the host is found, making it much faster for connection scenarios
func QuickHostExistsInFile(hostName string, configPath string) (bool, error) {
	return quickHostSearchInFile(hostName, configPath, make(map[string]bool))
}

// quickHostSearchInFile performs optimized host search with early termination
func quickHostSearchInFile(hostName string, configPath string, processedFiles map[string]bool) (bool, error) {
	// Resolve absolute path to prevent infinite recursion
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return false, fmt.Errorf("failed to resolve absolute path for %s: %w", configPath, err)
	}

	// Check for circular includes
	if processedFiles[absPath] {
		return false, nil // Skip already processed files silently
	}
	processedFiles[absPath] = true

	// Check if the file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return false, nil // File doesn't exist, host not found
	}

	file, err := os.Open(configPath)
	if err != nil {
		return false, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		// Split the line the way OpenSSH does; this also skips empty lines and comments
		parsed, ok := splitConfigLine(scanner.Text())
		if !ok || len(parsed.args) == 0 {
			continue
		}

		switch strings.ToLower(parsed.keyword) {
		case "include":
			// Handle Include directive - search in included files, one glob pattern per argument
			for _, pattern := range parsed.args {
				if found, err := quickSearchInclude(hostName, pattern, configPath, processedFiles); err == nil && found {
					return true, nil // Found in included file
				}
			}
		case "host":
			// Check if our target host is in this Host declaration
			for _, candidateHostName := range parsed.args {
				// Skip patterns (wildcards and negations)
				if isConcreteHostName(candidateHostName) && candidateHostName == hostName {
					return true, nil // Found the host!
				}
			}
		}
	}

	return false, scanner.Err()
}

// quickSearchInclude handles Include directives during quick host search
func quickSearchInclude(hostName, pattern, baseConfigPath string, processedFiles map[string]bool) (bool, error) {
	// Expand tilde to home directory
	if strings.HasPrefix(pattern, "~") {
		homeDir, err := getHomeDir()
		if err != nil {
			return false, fmt.Errorf("failed to get home directory: %w", err)
		}
		pattern = filepath.Join(homeDir, pattern[1:])
	}

	// If pattern is not absolute, make it relative to the base config directory
	if !filepath.IsAbs(pattern) {
		baseDir := filepath.Dir(baseConfigPath)
		pattern = filepath.Join(baseDir, pattern)
	}

	// Use glob to find matching files
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return false, fmt.Errorf("failed to glob pattern %s: %w", pattern, err)
	}

	for _, match := range matches {
		// Skip directories
		if info, err := os.Stat(match); err == nil && info.IsDir() {
			continue
		}

		// Skip non-SSH config files (this avoids parsing README, etc.)
		if isNonSSHConfigFile(match) {
			continue
		}

		// Search in the included file
		if found, err := quickHostSearchInFile(hostName, match, processedFiles); err == nil && found {
			return true, nil // Found in this included file
		}
	}

	return false, nil
}

// UpdateSSHHost updates an existing SSH host configuration
func UpdateSSHHost(oldName string, newHost SSHHost) error {
	return UpdateSSHHostV2(oldName, newHost)
}

// IsPartOfMultiHostDeclaration checks if a host is part of a multi-host declaration
func IsPartOfMultiHostDeclaration(hostName string, configPath string) (bool, []string, error) {
	content, err := os.ReadFile(configPath)
	if err != nil {
		return false, nil, err
	}

	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if patterns, ok := hostLineNames(line); ok {
			// Negations (!name) are not hosts: "Host web !web-old" is a single-host block
			var hostNames []string
			for _, name := range patterns {
				if !isNegatedPattern(name) {
					hostNames = append(hostNames, name)
				}
			}

			// Check if our target host is in this Host declaration
			for _, name := range hostNames {
				if name == hostName {
					if len(hostNames) > 1 {
						return true, hostNames, nil
					}
					return false, hostNames, nil
				}
			}
		}
	}

	return false, nil, scanner.Err()
}

// UpdateSSHHostInFile updates an existing SSH host configuration in a specific file
func UpdateSSHHostInFile(oldName string, newHost SSHHost, configPath string) error {
	return UpdateSSHHostInFileWithLine(oldName, 0, newHost, configPath)
}

// UpdateSSHHostInFileWithLine updates an existing SSH host configuration in a specific file,
// targeting the block at targetLineNumber when > 0.
func UpdateSSHHostInFileWithLine(oldName string, targetLineNumber int, newHost SSHHost, configPath string) error {
	configMutex.Lock()
	defer configMutex.Unlock()

	// Create backup before modification
	if err := backupConfig(configPath); err != nil {
		return fmt.Errorf("failed to create backup: %w", err)
	}

	// Check if this host is part of a multi-host declaration
	isMultiHost, hostNames, err := IsPartOfMultiHostDeclaration(oldName, configPath)
	if err != nil {
		return fmt.Errorf("failed to check multi-host declaration: %w", err)
	}

	// Read the current config
	content, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	normalized := strings.ReplaceAll(string(content), "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var newLines []string
	i := 0
	hostFound := false

	for i < len(lines) {
		currentLineNumber := i + 1
		line := strings.TrimSpace(lines[i])

		// Check for tags comment followed by Host
		if strings.HasPrefix(line, "# Tags:") && i+1 < len(lines) {
			nextLine := strings.TrimSpace(lines[i+1])
			nextLineNumber := i + 2

			// Check if this is a Host line that contains our target host
			if foundHostNames, ok := hostLineNames(nextLine); ok {

				// Check if our target host is in this Host declaration
				targetHostIndex := -1
				for idx, hostName := range foundHostNames {
					if hostName == oldName {
						targetHostIndex = idx
						break
					}
				}

				if targetHostIndex != -1 && (targetLineNumber == 0 || nextLineNumber == targetLineNumber) {
					hostFound = true

					if isMultiHost && len(hostNames) > 1 {
						// Strategy: Remove old host from the line, add new host as separate entry
						// Remove the old host name from the Host line
						var remainingHosts []string
						for idx, hostName := range foundHostNames {
							if idx != targetHostIndex {
								remainingHosts = append(remainingHosts, hostName)
							}
						}

						// Keep the tags comment
						newLines = append(newLines, lines[i])

						// Update the Host line with remaining hosts
						if len(remainingHosts) > 0 {
							newLines = append(newLines, "Host "+formatHostNames(remainingHosts...))

							// Copy the existing configuration for remaining hosts
							i += 2 // Skip tags and original Host line
							end := blockEnd(lines, i)
							newLines = append(newLines, lines[i:end]...)
							i = end
						} else {
							// No remaining hosts, skip the entire block
							i += 2 // Skip tags and Host line
							i = blockEnd(lines, i)
						}

						// Add the new host as a separate entry
						newLines = append(newLines, "")
						if len(newHost.Tags) > 0 {
							newLines = append(newLines, "# Tags: "+strings.Join(newHost.Tags, ", "))
						}
						newLines = append(newLines, "Host "+formatHostNames(newHost.Name))
						newLines = append(newLines, hostDirectiveLines(newHost)...)
						newLines = append(newLines, "")

						continue
					} else {
						// Simple case: only one host, replace entire block
						// Skip until we find the end of this host block (empty line or next Host)
						i += 2 // Skip tags and Host line
						i = blockEnd(lines, i)

						// Skip any trailing empty lines after the host block
						for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
							i++
						}

						// Insert new configuration at this position
						// Add empty line only if the previous line is not empty
						if len(newLines) > 0 && strings.TrimSpace(newLines[len(newLines)-1]) != "" {
							newLines = append(newLines, "")
						}
						if len(newHost.Tags) > 0 {
							newLines = append(newLines, "# Tags: "+strings.Join(newHost.Tags, ", "))
						}
						newLines = append(newLines, hostLineKeepingNegations([]string{newHost.Name}, foundHostNames))
						newLines = append(newLines, hostDirectiveLines(newHost)...)

						// Add empty line after the host configuration for separation
						newLines = append(newLines, "")

						continue
					}
				}
			}
		}

		// Check for Host line without tags
		if foundHostNames, ok := hostLineNames(line); ok {

			// Check if our target host is in this Host declaration
			targetHostIndex := -1
			for idx, hostName := range foundHostNames {
				if hostName == oldName {
					targetHostIndex = idx
					break
				}
			}

			if targetHostIndex != -1 && (targetLineNumber == 0 || currentLineNumber == targetLineNumber) {
				hostFound = true

				if isMultiHost && len(hostNames) > 1 {
					// Strategy: Remove old host from the line, add new host as separate entry
					// Remove the old host name from the Host line
					var remainingHosts []string
					for idx, hostName := range foundHostNames {
						if idx != targetHostIndex {
							remainingHosts = append(remainingHosts, hostName)
						}
					}

					// Update the Host line with remaining hosts
					if len(remainingHosts) > 0 {
						newLines = append(newLines, "Host "+formatHostNames(remainingHosts...))

						// Copy the existing configuration for remaining hosts
						i++ // Skip original Host line
						end := blockEnd(lines, i)
						newLines = append(newLines, lines[i:end]...)
						i = end
					} else {
						// No remaining hosts, skip the entire block
						i++ // Skip Host line
						i = blockEnd(lines, i)
					}

					// Add the new host as a separate entry
					newLines = append(newLines, "")
					if len(newHost.Tags) > 0 {
						newLines = append(newLines, "# Tags: "+strings.Join(newHost.Tags, ", "))
					}
					newLines = append(newLines, "Host "+formatHostNames(newHost.Name))
					newLines = append(newLines, hostDirectiveLines(newHost)...)
					newLines = append(newLines, "")

					continue
				} else {
					// Simple case: only one host, replace entire block
					// Skip until we find the end of this host block
					i++ // Skip Host line
					i = blockEnd(lines, i)

					// Skip any trailing empty lines after the host block
					for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
						i++
					}

					// Insert new configuration
					// Add empty line only if the previous line is not empty
					if len(newLines) > 0 && strings.TrimSpace(newLines[len(newLines)-1]) != "" {
						newLines = append(newLines, "")
					}
					if len(newHost.Tags) > 0 {
						newLines = append(newLines, "# Tags: "+strings.Join(newHost.Tags, ", "))
					}
					newLines = append(newLines, hostLineKeepingNegations([]string{newHost.Name}, foundHostNames))
					newLines = append(newLines, hostDirectiveLines(newHost)...)

					// Add empty line after the host configuration for separation
					newLines = append(newLines, "")

					continue
				}
			}
		}

		// Keep other lines as-is
		newLines = append(newLines, lines[i])
		i++
	}

	if !hostFound {
		return fmt.Errorf("host '%s' not found", oldName)
	}

	// Write back to file
	newContent := strings.Join(newLines, "\n")
	return WriteFileAtomic(configPath, []byte(newContent), 0600)
}

// DeleteSSHHost removes an SSH host configuration from the config file
func DeleteSSHHost(hostName string) error {
	return DeleteSSHHostV2(hostName, 0) // Legacy: without line number
}

// DeleteSSHHostWithLine deletes a specific SSH host by name and line number
func DeleteSSHHostWithLine(host SSHHost) error {
	return DeleteSSHHostFromFileWithLine(host.Name, host.SourceFile, host.LineNumber)
}

// DeleteSSHHostFromFile deletes an SSH host from a specific config file
func DeleteSSHHostFromFile(hostName, configPath string) error {
	return DeleteSSHHostFromFileWithLine(hostName, configPath, 0) // Legacy: without line number
}

// DeleteSSHHostFromFileWithLine deletes an SSH host from a specific config file at a specific line
func DeleteSSHHostFromFileWithLine(hostName, configPath string, targetLineNumber int) error {
	configMutex.Lock()
	defer configMutex.Unlock()

	// Create backup before modification
	if err := backupConfig(configPath); err != nil {
		return fmt.Errorf("failed to create backup: %w", err)
	}

	// Check if this host is part of a multi-host declaration
	isMultiHost, hostNames, err := IsPartOfMultiHostDeclaration(hostName, configPath)
	if err != nil {
		return fmt.Errorf("failed to check multi-host declaration: %w", err)
	}

	// Read the current config
	content, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	var newLines []string
	i := 0
	hostFound := false

	for i < len(lines) {
		currentLineNumber := i + 1 // Convert 0-indexed to 1-indexed
		line := strings.TrimSpace(lines[i])

		// Check for tags comment followed by Host
		if strings.HasPrefix(line, "# Tags:") && i+1 < len(lines) {
			nextLine := strings.TrimSpace(lines[i+1])
			nextLineNumber := i + 2 // The Host line is at i+1, so its 1-indexed number is i+2

			// Check if this is a Host line that contains our target host
			if foundHostNames, ok := hostLineNames(nextLine); ok {

				// Check if our target host is in this Host declaration
				targetHostIndex := -1
				for idx, host := range foundHostNames {
					if host == hostName {
						targetHostIndex = idx
						break
					}
				}

				// Only proceed if:
				// 1. We found the host name
				// 2. Either no line number was specified (targetLineNumber == 0) OR the line numbers match
				if targetHostIndex != -1 && (targetLineNumber == 0 || nextLineNumber == targetLineNumber) {
					hostFound = true

					if isMultiHost && len(hostNames) > 1 {
						// Remove the target host from the multi-host line
						var remainingHosts []string
						for idx, host := range foundHostNames {
							if idx != targetHostIndex {
								remainingHosts = append(remainingHosts, host)
							}
						}

						// Keep the tags comment
						newLines = append(newLines, lines[i])

						if len(remainingHosts) > 0 {
							// Update the Host line with remaining hosts
							newLines = append(newLines, "Host "+formatHostNames(remainingHosts...))

							// Copy the existing configuration for remaining hosts
							i += 2 // Skip tags and original Host line
							end := blockEnd(lines, i)
							newLines = append(newLines, lines[i:end]...)
							i = end
						} else {
							// No remaining hosts, skip the entire block
							i += 2 // Skip tags and Host line
							i = blockEnd(lines, i)
						}

						// Skip any trailing empty lines after the host block
						for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
							i++
						}

						// Copy remaining lines and break to prevent deleting other duplicates
						for i < len(lines) {
							newLines = append(newLines, lines[i])
							i++
						}
						break
					} else {
						// Single host or last host in multi-host block, delete entire block
						// Skip tags comment and Host line
						i += 2

						// Skip until we find the end of this host block (empty line or next Host)
						i = blockEnd(lines, i)

						// Skip any trailing empty lines after the host block
						for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
							i++
						}

						// Copy remaining lines and break to prevent deleting other duplicates
						for i < len(lines) {
							newLines = append(newLines, lines[i])
							i++
						}
						break
					}
				}
			}
		}

		// Check for Host line without tags
		if foundHostNames, ok := hostLineNames(line); ok {

			// Check if our target host is in this Host declaration
			targetHostIndex := -1
			for idx, host := range foundHostNames {
				if host == hostName {
					targetHostIndex = idx
					break
				}
			}

			// Only proceed if:
			// 1. We found the host name
			// 2. Either no line number was specified (targetLineNumber == 0) OR the line numbers match
			if targetHostIndex != -1 && (targetLineNumber == 0 || currentLineNumber == targetLineNumber) {
				hostFound = true

				if isMultiHost && len(hostNames) > 1 {
					// Remove the target host from the multi-host line
					var remainingHosts []string
					for idx, host := range foundHostNames {
						if idx != targetHostIndex {
							remainingHosts = append(remainingHosts, host)
						}
					}

					if len(remainingHosts) > 0 {
						// Update the Host line with remaining hosts
						newLines = append(newLines, "Host "+formatHostNames(remainingHosts...))

						// Copy the existing configuration for remaining hosts
						i++ // Skip original Host line
						end := blockEnd(lines, i)
						newLines = append(newLines, lines[i:end]...)
						i = end
					} else {
						// No remaining hosts, skip the entire block
						i++ // Skip Host line
						i = blockEnd(lines, i)
					}

					// Skip any trailing empty lines after the host block
					for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
						i++
					}

					// Copy remaining lines and break to prevent deleting other duplicates
					for i < len(lines) {
						newLines = append(newLines, lines[i])
						i++
					}
					break
				} else {
					// Single host, delete entire block
					// Skip Host line
					i++

					// Skip until we find the end of this host block
					i = blockEnd(lines, i)

					// Skip any trailing empty lines after the host block
					for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
						i++
					}

					// Copy remaining lines and break to prevent deleting other duplicates
					for i < len(lines) {
						newLines = append(newLines, lines[i])
						i++
					}
					break
				}
			}
		}

		// Keep other lines as-is
		newLines = append(newLines, lines[i])
		i++
	}

	if !hostFound {
		return fmt.Errorf("host '%s' not found", hostName)
	}

	// Write back to file
	newContent := strings.Join(newLines, "\n")
	return WriteFileAtomic(configPath, []byte(newContent), 0600)
}

// FindHostInAllConfigs finds a host in all configuration files and returns the host with its source file
func FindHostInAllConfigs(hostName string) (*SSHHost, error) {
	hosts, err := ParseSSHConfig()
	if err != nil {
		return nil, err
	}

	for _, host := range hosts {
		if host.Name == hostName {
			return &host, nil
		}
	}

	return nil, fmt.Errorf("host '%s' not found in any configuration file", hostName)
}

// GetAllConfigFiles returns all SSH config files (main + included files)
func GetAllConfigFiles() ([]string, error) {
	configPath, err := GetDefaultSSHConfigPath()
	if err != nil {
		return nil, err
	}

	processedFiles := make(map[string]bool)
	var subnetRules []SubnetRule
	_, _ = parseSSHConfigFileWithProcessedFiles(configPath, processedFiles, &subnetRules)

	files := make([]string, 0, len(processedFiles))
	for file := range processedFiles {
		files = append(files, file)
	}

	return files, nil
}

// FilterVisibleHosts returns only hosts that do not have the "hidden" tag.
func FilterVisibleHosts(hosts []SSHHost) []SSHHost {
	var visible []SSHHost
	for _, h := range hosts {
		if !hostHasTag(h.EffectiveTags(), "hidden") {
			visible = append(visible, h)
		}
	}
	return visible
}

// hostHasTag reports whether the given tag list contains the target tag (case-insensitive).
func hostHasTag(tags []string, target string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, target) {
			return true
		}
	}
	return false
}

// GetAllConfigFilesFromBase returns all SSH config files starting from a specific base config file
func GetAllConfigFilesFromBase(baseConfigPath string) ([]string, error) {
	if baseConfigPath == "" {
		// Fallback to default behavior
		return GetAllConfigFiles()
	}

	processedFiles := make(map[string]bool)
	var subnetRules []SubnetRule
	_, _ = parseSSHConfigFileWithProcessedFiles(baseConfigPath, processedFiles, &subnetRules)

	files := make([]string, 0, len(processedFiles))
	for file := range processedFiles {
		files = append(files, file)
	}

	return files, nil
} // UpdateSSHHostV2 updates an existing SSH host configuration, searching in all config files
func UpdateSSHHostV2(oldName string, newHost SSHHost) error {
	// Find the host to determine which file it's in
	existingHost, err := FindHostInAllConfigs(oldName)
	if err != nil {
		return err
	}

	// Update the host in its source file
	newHost.SourceFile = existingHost.SourceFile
	return UpdateSSHHostInFile(oldName, newHost, existingHost.SourceFile)
}

// DeleteSSHHostV2 removes an SSH host configuration, searching in all config files
func DeleteSSHHostV2(hostName string, targetLineNumber int) error {
	// Find the host to determine which file it's in
	existingHost, err := FindHostInAllConfigs(hostName)
	if err != nil {
		return err
	}

	// Delete the host from its source file using line number if provided
	return DeleteSSHHostFromFileWithLine(hostName, existingHost.SourceFile, targetLineNumber)
}

// AddSSHHostWithFileSelection adds a new SSH host to a user-specified config file
func AddSSHHostWithFileSelection(host SSHHost, targetFile string) error {
	if targetFile == "" {
		// Use default file if none specified
		return AddSSHHost(host)
	}
	return AddSSHHostToFile(host, targetFile)
}

// GetIncludedConfigFiles returns a list of config files that can be used for adding hosts
func GetIncludedConfigFiles() ([]string, error) {
	allFiles, err := GetAllConfigFiles()
	if err != nil {
		return nil, err
	}

	// Filter out files that don't exist or can't be written to
	var writableFiles []string
	mainConfig, err := GetDefaultSSHConfigPath()
	if err == nil {
		writableFiles = append(writableFiles, mainConfig)
	}

	for _, file := range allFiles {
		if file == mainConfig {
			continue // Already added
		}

		// Check if file exists and is writable
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			writableFiles = append(writableFiles, file)
		}
	}

	return writableFiles, nil
}

// MoveHostToFile moves an SSH host from its current config file to a target config file
func MoveHostToFile(hostName string, targetConfigFile string) error {
	return MoveHostToFileFromBase(hostName, targetConfigFile, "")
}

// MoveHostToFileFromBase moves an SSH host from its current config file to a target config file,
// searching within baseConfigFile when non-empty.
func MoveHostToFileFromBase(hostName string, targetConfigFile string, baseConfigFile string) error {
	var host *SSHHost
	var err error
	if baseConfigFile != "" {
		host, err = GetSSHHostFromFile(hostName, baseConfigFile)
	} else {
		host, err = FindHostInAllConfigs(hostName)
	}
	if err != nil {
		return err
	}

	// Check if the target file is different from the current source file
	if host.SourceFile == targetConfigFile {
		return fmt.Errorf("host '%s' is already in the target config file '%s'", hostName, targetConfigFile)
	}

	// Snapshot target file for rollback if removal from source fails.
	prevTarget, prevErr := os.ReadFile(targetConfigFile)
	existedBefore := prevErr == nil

	// First, add the host to the target config file
	err = AddSSHHostToFile(*host, targetConfigFile)
	if err != nil {
		return fmt.Errorf("failed to add host to target file: %v", err)
	}

	// Then, remove the host from its exact source location
	err = DeleteSSHHostFromFileWithLine(hostName, host.SourceFile, host.LineNumber)
	if err != nil {
		if existedBefore {
			_ = WriteFileAtomic(targetConfigFile, prevTarget, 0600)
		} else {
			_ = os.Remove(targetConfigFile)
		}
		return fmt.Errorf("failed to remove host from source file: %v", err)
	}

	return nil
}

// GetConfigFilesExcludingCurrent returns all config files except the one containing the specified host
func GetConfigFilesExcludingCurrent(hostName string, baseConfigFile string) ([]string, error) {
	// Get all config files
	var allFiles []string
	var err error

	if baseConfigFile != "" {
		allFiles, err = GetAllConfigFilesFromBase(baseConfigFile)
	} else {
		allFiles, err = GetAllConfigFiles()
	}

	if err != nil {
		return nil, err
	}

	// Find the host to get its current source file
	var host *SSHHost
	if baseConfigFile != "" {
		host, err = GetSSHHostFromFile(hostName, baseConfigFile)
	} else {
		host, err = FindHostInAllConfigs(hostName)
	}
	if err != nil {
		return nil, err
	}

	// Filter out the current source file
	var filteredFiles []string
	for _, file := range allFiles {
		if file != host.SourceFile {
			filteredFiles = append(filteredFiles, file)
		}
	}

	return filteredFiles, nil
}

// UpdateMultiHostBlock updates a multi-host block configuration
func UpdateMultiHostBlock(originalHosts, newHosts []string, commonProperties SSHHost, configPath string) error {
	configMutex.Lock()
	defer configMutex.Unlock()

	// Create backup before modification
	if err := backupConfig(configPath); err != nil {
		return fmt.Errorf("failed to create backup: %w", err)
	}

	// Read the current config
	content, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	normalized := strings.ReplaceAll(string(content), "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var newLines []string
	i := 0
	blockFound := false

	for i < len(lines) {
		line := strings.TrimSpace(lines[i])

		// Check for tags comment followed by Host
		if strings.HasPrefix(line, "# Tags:") && i+1 < len(lines) {
			nextLine := strings.TrimSpace(lines[i+1])

			// Check if this is a Host line that contains any of our original hosts
			if foundHostNames, ok := hostLineNames(nextLine); ok {

				// Check if any of our original hosts are in this Host declaration
				hasOriginalHost := false
				for _, origHost := range originalHosts {
					for _, foundHost := range foundHostNames {
						if foundHost == origHost {
							hasOriginalHost = true
							break
						}
					}
					if hasOriginalHost {
						break
					}
				}

				if hasOriginalHost {
					blockFound = true

					// Skip the old block entirely
					i += 2 // Skip tags and Host line
					i = blockEnd(lines, i)

					// Skip any trailing empty lines after the host block
					for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
						i++
					}

					// Insert new multi-host configuration
					if len(newLines) > 0 && strings.TrimSpace(newLines[len(newLines)-1]) != "" {
						newLines = append(newLines, "")
					}

					// Add tags if present
					if len(commonProperties.Tags) > 0 {
						newLines = append(newLines, "# Tags: "+strings.Join(commonProperties.Tags, ", "))
					}

					// Add Host line with new host names
					newLines = append(newLines, hostLineKeepingNegations(newHosts, foundHostNames))

					// Add common properties
					newLines = append(newLines, hostDirectiveLines(commonProperties)...)

					// Add empty line after the block
					newLines = append(newLines, "")

					continue
				}
			}
		}

		// Check for Host line without tags (same logic)
		if foundHostNames, ok := hostLineNames(line); ok {

			// Check if any of our original hosts are in this Host declaration
			hasOriginalHost := false
			for _, origHost := range originalHosts {
				for _, foundHost := range foundHostNames {
					if foundHost == origHost {
						hasOriginalHost = true
						break
					}
				}
				if hasOriginalHost {
					break
				}
			}

			if hasOriginalHost {
				blockFound = true

				// Skip the old block entirely
				i++ // Skip Host line
				i = blockEnd(lines, i)

				// Skip any trailing empty lines after the host block
				for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
					i++
				}

				// Insert new multi-host configuration
				if len(newLines) > 0 && strings.TrimSpace(newLines[len(newLines)-1]) != "" {
					newLines = append(newLines, "")
				}

				// Add tags if present
				if len(commonProperties.Tags) > 0 {
					newLines = append(newLines, "# Tags: "+strings.Join(commonProperties.Tags, ", "))
				}

				// Add Host line with new host names
				newLines = append(newLines, hostLineKeepingNegations(newHosts, foundHostNames))

				// Add common properties
				newLines = append(newLines, hostDirectiveLines(commonProperties)...)

				// Add empty line after the block
				newLines = append(newLines, "")

				continue
			}
		}

		// Keep other lines as-is
		newLines = append(newLines, lines[i])
		i++
	}

	if !blockFound {
		return fmt.Errorf("multi-host block not found")
	}

	// Write back to file
	newContent := strings.Join(newLines, "\n")
	return WriteFileAtomic(configPath, []byte(newContent), 0600)
}

// HasTag reports whether the host carries the given tag (case-insensitive),
// explicit or derived from a # Subnet: rule.
func (h SSHHost) HasTag(tag string) bool {
	return hostHasTag(h.EffectiveTags(), tag)
}

// IsExplicitJumpHost reports whether the host is tagged as a jump or bastion server.
func (h SSHHost) IsExplicitJumpHost() bool {
	return h.HasTag("jump") || h.HasTag("bastion")
}

// IsJumpHost reports whether the host is tagged as a jump/bastion server or referenced
// by another host's ProxyJump directive.
func (h SSHHost) IsJumpHost(allHosts []SSHHost) bool {
	if h.IsExplicitJumpHost() {
		return true
	}
	for _, other := range allHosts {
		if other.Name == h.Name || other.ProxyJump == "" {
			continue
		}
		if proxyJumpReferencesHost(other.ProxyJump, h.Name) {
			return true
		}
	}
	return false
}

func proxyJumpReferencesHost(proxyJump, hostName string) bool {
	for _, hop := range strings.Split(proxyJump, ",") {
		hop = strings.TrimSpace(hop)
		hop = strings.Trim(hop, `"'`)
		if hop == "" {
			continue
		}
		if _, rest, ok := strings.Cut(hop, "@"); ok {
			hop = rest
		}
		if h, _, ok := strings.Cut(hop, ":"); ok && !strings.HasPrefix(hop, "[") {
			hop = h
		}
		if strings.EqualFold(hop, hostName) {
			return true
		}
	}
	return false
}

// JumpHostCandidates returns deduplicated candidate jump hosts from hosts,
// excluding excludeName. Explicitly tagged jump/bastion hosts are ordered first,
// followed by hosts referenced in ProxyJump, followed by all remaining hosts.
func JumpHostCandidates(hosts []SSHHost, excludeName string) []SSHHost {
	referenced := make(map[string]bool)
	for _, h := range hosts {
		if h.ProxyJump == "" {
			continue
		}
		for _, candidate := range hosts {
			if proxyJumpReferencesHost(h.ProxyJump, candidate.Name) {
				referenced[strings.ToLower(candidate.Name)] = true
			}
		}
	}

	seen := make(map[string]bool, len(hosts))
	var explicit, usedAsJump, others []SSHHost
	for _, h := range hosts {
		if h.Name == "" || (excludeName != "" && h.Name == excludeName) {
			continue
		}
		key := strings.ToLower(h.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		switch {
		case h.IsExplicitJumpHost():
			explicit = append(explicit, h)
		case referenced[key]:
			usedAsJump = append(usedAsJump, h)
		default:
			others = append(others, h)
		}
	}

	sortByName := func(list []SSHHost) {
		slices.SortFunc(list, func(a, b SSHHost) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}
	sortByName(explicit)
	sortByName(usedAsJump)
	sortByName(others)

	out := make([]SSHHost, 0, len(explicit)+len(usedAsJump)+len(others))
	out = append(out, explicit...)
	out = append(out, usedAsJump...)
	out = append(out, others...)
	return out
}

// ResolveJumpArg computes the effective OpenSSH -J argument when a travel or
// one-off jump server is active. It avoids self-loops and chains with any
// existing ProxyJump on the host.
func ResolveJumpArg(host SSHHost, jumpHost string) string {
	jumpHost = strings.TrimSpace(jumpHost)
	if jumpHost == "" {
		return ""
	}
	if strings.EqualFold(host.Name, jumpHost) || (host.Hostname != "" && strings.EqualFold(host.Hostname, jumpHost)) {
		return ""
	}
	if proxyJumpReferencesHost(jumpHost, host.Name) {
		return ""
	}
	if host.ProxyCommand != "" {
		return ""
	}
	existing := strings.TrimSpace(host.ProxyJump)
	if existing == "" || strings.EqualFold(existing, "none") {
		return jumpHost
	}
	if proxyJumpReferencesHost(existing, jumpHost) || strings.EqualFold(existing, jumpHost) {
		return existing
	}
	return jumpHost + "," + existing
}

// BulkUpdateProxyJump sets or clears ProxyJump on every host in hostNames.
// Hosts matching proxyJump itself are skipped to prevent jump self-loops.
func BulkUpdateProxyJump(hostNames []string, proxyJump string, baseConfigFile string) (int, error) {
	proxyJump = strings.TrimSpace(proxyJump)
	updated := 0
	for _, name := range hostNames {
		if name == "" || (proxyJump != "" && strings.EqualFold(name, proxyJump)) {
			continue
		}
		var host *SSHHost
		var err error
		if baseConfigFile != "" {
			host, err = GetSSHHostFromFile(name, baseConfigFile)
		} else {
			host, err = FindHostInAllConfigs(name)
		}
		if err != nil {
			return updated, err
		}
		if host.ProxyJump == proxyJump {
			continue
		}
		host.ProxyJump = proxyJump
		if err := UpdateSSHHostInFileWithLine(host.Name, host.LineNumber, *host, host.SourceFile); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// EnsureIncludeDirective ensures that mainConfigPath contains an Include line
// for includeTarget near the top of the file (creating mainConfigPath with 0600
// permissions if it does not exist).
func EnsureIncludeDirective(mainConfigPath string, includeTarget string) error {
	configMutex.Lock()
	defer configMutex.Unlock()

	includeTarget = strings.TrimSpace(includeTarget)
	if includeTarget == "" {
		return fmt.Errorf("include target cannot be empty")
	}

	sshDir := filepath.Dir(mainConfigPath)
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		return err
	}

	var content string
	if data, err := os.ReadFile(mainConfigPath); err == nil {
		content = strings.ReplaceAll(string(data), "\r\n", "\n")
		for _, line := range strings.Split(content, "\n") {
			parsed, ok := splitConfigLine(line)
			if !ok || !strings.EqualFold(parsed.keyword, "include") {
				continue
			}
			for _, arg := range parsed.args {
				if arg == includeTarget || filepath.Clean(arg) == filepath.Clean(includeTarget) {
					return nil
				}
			}
		}
		if err := backupConfig(mainConfigPath); err != nil {
			return fmt.Errorf("failed to create backup: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	includeLine := "Include " + formatSSHConfigValue(includeTarget)
	var updated string
	if strings.TrimSpace(content) == "" {
		updated = includeLine + "\n"
	} else {
		updated = includeLine + "\n\n" + strings.TrimLeft(content, "\n")
	}
	return WriteFileAtomic(mainConfigPath, []byte(updated), 0600)
}

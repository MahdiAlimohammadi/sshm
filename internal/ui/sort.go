package ui

import (
	"regexp"
	"sort"
	"strings"

	"github.com/Gu1llaum-3/sshm/internal/config"
)

// sortHosts sorts hosts according to the current sort mode
func (m Model) sortHosts(hosts []config.SSHHost) []config.SSHHost {
	if m.historyManager == nil {
		return sortHostsByName(hosts)
	}

	switch m.sortMode {
	case SortByLastUsed:
		return m.historyManager.SortHostsByLastUsed(hosts)
	case SortByName:
		fallthrough
	default:
		return sortHostsByName(hosts)
	}
}

// sortHostsByName sorts a slice of SSH hosts alphabetically by name
func sortHostsByName(hosts []config.SSHHost) []config.SSHHost {
	sorted := make([]config.SSHHost, len(hosts))
	copy(sorted, hosts)

	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Name) < strings.ToLower(sorted[j].Name)
	})

	return sorted
}

// filterHosts filters hosts according to the search query (name, hostname, user, proxyjump, or tags).
// Space-separated terms are ANDed together in a single linear pass.
func (m Model) filterHosts(query string) []config.SSHHost {
	rawTerms := strings.Fields(query)
	if len(rawTerms) == 0 {
		return m.sortHosts(m.hosts)
	}

	terms := make([]searchTerm, len(rawTerms))
	for i, raw := range rawTerms {
		terms[i] = newSearchTerm(raw)
	}

	filtered := make([]config.SSHHost, 0, len(m.hosts))
	for _, host := range m.hosts {
		if hostMatchesAllTerms(host, terms) {
			filtered = append(filtered, host)
		}
	}

	return m.sortHosts(filtered)
}

func hostMatchesAllTerms(host config.SSHHost, terms []searchTerm) bool {
	for _, term := range terms {
		if term.matches(host.Name) ||
			term.matches(host.Hostname) ||
			term.matches(host.User) ||
			term.matches(host.ProxyJump) {
			continue
		}
		tagMatched := false
		for _, tag := range host.EffectiveTags() {
			if term.matches(tag) {
				tagMatched = true
				break
			}
		}
		if !tagMatched {
			return false
		}
	}
	return true
}

// searchTerm matches one space-separated search term. The term is compiled as
// a case-insensitive regular expression; terms that are not valid regexes
// (for example "web[") fall back to a literal, case-insensitive match.
type searchTerm struct {
	pattern *regexp.Regexp
	literal string
}

func newSearchTerm(term string) searchTerm {
	if re, err := regexp.Compile("(?i)" + term); err == nil {
		return searchTerm{pattern: re}
	}
	return searchTerm{literal: strings.ToLower(term)}
}

func (t searchTerm) matches(value string) bool {
	if value == "" {
		return false
	}
	if t.pattern != nil {
		return t.pattern.MatchString(value)
	}
	return strings.Contains(strings.ToLower(value), t.literal)
}

// filterHostsByWord filters hosts according to a single word
func (m Model) filterHostsByWord(word string) []config.SSHHost {
	if word == "" {
		return m.sortHosts(m.hosts)
	}
	term := newSearchTerm(word)
	filtered := make([]config.SSHHost, 0, len(m.hosts))
	for _, host := range m.hosts {
		if hostMatchesAllTerms(host, []searchTerm{term}) {
			filtered = append(filtered, host)
		}
	}
	return m.sortHosts(filtered)
}

// matchesAllTerms reports whether every space-separated term matches at least
// one of the fields, using the same regex-with-literal-fallback rules as host
// search.
func matchesAllTerms(query string, fields ...string) bool {
	for _, raw := range strings.Fields(query) {
		term := newSearchTerm(raw)
		matched := false
		for _, field := range fields {
			if term.matches(field) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

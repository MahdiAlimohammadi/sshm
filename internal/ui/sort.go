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

// filterHosts filters hosts according to the search query (name or tags)
func (m Model) filterHosts(query string) []config.SSHHost {
	subqueries := strings.Split(query, " ")
	subqueriesLength := len(subqueries)
	subfilteredHosts := make([][]config.SSHHost, subqueriesLength)
	for i, subquery := range subqueries {
		subfilteredHosts[i] = m.filterHostsByWord(subquery)
	}

	// return the intersection of search results
	result := make([]config.SSHHost, 0)
	tempMap := map[string]int{}
	for _, hosts := range subfilteredHosts {
		for _, host := range hosts {
			if _, ok := tempMap[host.Name]; !ok {
				tempMap[host.Name] = 1
			} else {
				tempMap[host.Name] = tempMap[host.Name] + 1
			}

			if tempMap[host.Name] == subqueriesLength {
				result = append(result, host)
			}
		}
	}

	return result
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
	if t.pattern != nil {
		return t.pattern.MatchString(value)
	}
	return strings.Contains(strings.ToLower(value), t.literal)
}

// filterHostsByWord filters hosts according to a single word
func (m Model) filterHostsByWord(word string) []config.SSHHost {
	var filtered []config.SSHHost

	if word == "" {
		filtered = m.hosts
	} else {
		term := newSearchTerm(word)

		for _, host := range m.hosts {
			// Check the host name
			if term.matches(host.Name) {
				filtered = append(filtered, host)
				continue
			}

			// Check the hostname
			if term.matches(host.Hostname) {
				filtered = append(filtered, host)
				continue
			}

			// Check the user
			if term.matches(host.User) {
				filtered = append(filtered, host)
				continue
			}

			// Check the tags
			for _, tag := range host.Tags {
				if term.matches(tag) {
					filtered = append(filtered, host)
					break
				}
			}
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

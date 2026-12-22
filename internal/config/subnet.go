package config

import (
	"net"
	"sort"
	"strings"
)

// SubnetRule maps an IP range to tags. Hosts whose address falls inside the
// range receive the tags when the SSH config is parsed.
type SubnetRule struct {
	CIDR  string
	Tags  []string
	ipNet *net.IPNet
	bits  int
}

// parseSubnetRule parses a "# Subnet: <cidr> -> <tag>[, <tag>]" comment
// directive. ok is false for any other comment and for a malformed rule;
// malformed rules are ignored, exactly as OpenSSH ignores every comment.
func parseSubnetRule(line string) (SubnetRule, bool) {
	const prefix = "# Subnet:"

	spec := strings.TrimSpace(line)
	if !strings.HasPrefix(spec, prefix) {
		return SubnetRule{}, false
	}
	spec = strings.TrimSpace(strings.TrimPrefix(spec, prefix))

	cidrText, tagsText, found := strings.Cut(spec, "->")
	if !found {
		return SubnetRule{}, false
	}
	cidrText = strings.TrimSpace(cidrText)
	if cidrText == "" {
		return SubnetRule{}, false
	}

	// A bare address is a single-host range
	if !strings.Contains(cidrText, "/") {
		ip := net.ParseIP(cidrText)
		if ip == nil {
			return SubnetRule{}, false
		}
		if ip.To4() != nil {
			cidrText += "/32"
		} else {
			cidrText += "/128"
		}
	}
	_, ipNet, err := net.ParseCIDR(cidrText)
	if err != nil {
		return SubnetRule{}, false
	}

	var tags []string
	for _, tag := range strings.Split(tagsText, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		return SubnetRule{}, false
	}

	bits, _ := ipNet.Mask.Size()
	return SubnetRule{CIDR: cidrText, Tags: tags, ipNet: ipNet, bits: bits}, true
}

// applySubnetTags fills DerivedTags for every host whose address falls inside
// a rule. Rules are evaluated from the most specific prefix to the least, so
// the tags of a matching /24 are listed before the tags of a covering /16.
func applySubnetTags(hosts []SSHHost, rules []SubnetRule) {
	if len(rules) == 0 {
		return
	}
	ordered := make([]SubnetRule, len(rules))
	copy(ordered, rules)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].bits > ordered[j].bits
	})

	for i := range hosts {
		ip := hostAddress(hosts[i])
		if ip == nil {
			continue
		}
		for _, rule := range ordered {
			if rule.ipNet.Contains(ip) {
				hosts[i].DerivedTags = appendUniqueTags(hosts[i].DerivedTags, rule.Tags)
			}
		}
	}
}

// hostAddress returns the address a subnet rule matches on: the HostName when
// set, otherwise the Host alias, which some configs use as the address.
// DNS names return nil; sshm never resolves names while loading a config.
func hostAddress(host SSHHost) net.IP {
	target := strings.TrimSpace(host.Hostname)
	if target == "" {
		target = strings.TrimSpace(host.Name)
	}
	return net.ParseIP(target)
}

// appendUniqueTags appends the tags of src that dst does not already contain,
// comparing case-insensitively and keeping the first spelling.
func appendUniqueTags(dst, src []string) []string {
	for _, tag := range src {
		if !hostHasTag(dst, tag) {
			dst = append(dst, tag)
		}
	}
	return dst
}

// EffectiveTags returns the explicit tags followed by the tags derived from
// # Subnet: rules, without duplicates (case-insensitive). Every path that
// reads tags uses this; every path that writes tags uses Tags, so a derived
// tag is never persisted into the SSH config.
func (h SSHHost) EffectiveTags() []string {
	if len(h.DerivedTags) == 0 {
		return h.Tags
	}
	out := make([]string, 0, len(h.Tags)+len(h.DerivedTags))
	out = append(out, h.Tags...)
	return appendUniqueTags(out, h.DerivedTags)
}

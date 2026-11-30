package engine

import (
	"path"
	"strings"
)

// Shield policy decisions, from `[shield] allow/deny` or from `shield
// allow/deny` on one repo.
const (
	PolicyAllow = "allow"
	PolicyDeny  = "deny"
)

// ShieldPolicy is the `[shield]` allow and deny lists. Deny wins.
type ShieldPolicy struct {
	Allow []string
	Deny  []string
}

// Decide returns PolicyDeny, PolicyAllow or "" for a repo, matching each
// pattern against host/owner/repo and owner/repo, case-insensitively.
func (p ShieldPolicy) Decide(host, owner, name string) string {
	if owner == "" || name == "" {
		return ""
	}
	keys := []string{strings.ToLower(owner + "/" + name)}
	if host != "" {
		keys = append(keys, strings.ToLower(host+"/"+owner+"/"+name))
	}
	match := func(patterns []string) bool {
		for _, pat := range patterns {
			for _, k := range keys {
				if ok, _ := path.Match(strings.ToLower(pat), k); ok {
					return true
				}
			}
		}
		return false
	}
	switch {
	case match(p.Deny):
		return PolicyDeny
	case match(p.Allow):
		return PolicyAllow
	}
	return ""
}

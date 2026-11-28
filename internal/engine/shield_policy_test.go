package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/audit"
	"github.com/TTox-Tech/chitragit/internal/provider"
	"github.com/TTox-Tech/chitragit/internal/store"
)

func TestShieldPolicyDecide(t *testing.T) {
	p := ShieldPolicy{
		Allow: []string{"github.com/my-org/*", "friend/tool"},
		Deny:  []string{"*/evil", "github.com/my-org/legacy"},
	}
	for _, tc := range []struct{ host, owner, name, want string }{
		{"github.com", "my-org", "app", PolicyAllow},
		{"github.com", "My-Org", "App", PolicyAllow}, // case does not matter
		{"gitlab.com", "my-org", "app", ""},          // the host is part of the pattern
		{"codeberg.org", "friend", "tool", PolicyAllow},
		{"github.com", "acme", "evil", PolicyDeny},
		{"github.com", "my-org", "legacy", PolicyDeny}, // deny wins over allow
		{"github.com", "acme", "app", ""},
		{"github.com", "", "app", ""},
	} {
		if got := p.Decide(tc.host, tc.owner, tc.name); got != tc.want {
			t.Errorf("Decide(%s/%s/%s) = %q, want %q", tc.host, tc.owner, tc.name, got, tc.want)
		}
	}
}

// The ticket's bar: a denied repo is refused before any network call.
// Neither the provider's API nor git is asked anything.
func TestShieldDenyBeforeNetwork(t *testing.T) {
	ctx := context.Background()
	root, _, st := setup(t)
	up := shieldUpstream(t, map[string]string{"README.md": "# fine\n"})
	api := newFakeAPI(t, up)
	g, gitCalls := countingGit(t)
	c := preCloner(t, root, st, g, api)
	opts := c.opts
	opts.Shield.Policy = ShieldPolicy{Deny: []string{"acme/*"}}

	_, err := Clone(ctx, "https://example.test/acme/evil.git", opts, api.reg, g, st)
	var be *BlockedError
	if !errors.As(err, &be) || be.Report.Stage != StagePolicy {
		t.Fatalf("clone: %v; want a policy block", err)
	}
	rep, err := PreCheck(ctx, "https://example.test/acme/evil.git", api.reg, opts.Shield)
	if err != nil || rep.Stage != StagePolicy || rep.Verdict != audit.VerdictBlock {
		t.Fatalf("precheck: %+v %v", rep, err)
	}
	if n := api.calls.Load(); n != 0 {
		t.Errorf("the API was asked %d times about a denied repo", n)
	}
	if n := gitCalls(); n != 0 {
		t.Errorf("git ran %d times for a denied repo", n)
	}
	if _, err := os.Stat(filepath.Join(root, "acme")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("archive folder made for a denied repo: %v", err)
	}
	entries, err := st.Ledger(ctx, store.LedgerFilter{})
	if err != nil || len(entries) != 1 || entries[0].Type != EventShieldBlocked {
		t.Fatalf("ledger: %+v %v", entries, err)
	}
}

// An allowed repo is trusted: it is cloned and checked out even when
// Shield would block it.
func TestShieldAllowSkipsGate(t *testing.T) {
	ctx := context.Background()
	root, _, st := setup(t)
	up := shieldUpstream(t, hostileFixtures["folder-open task"])
	c, _ := shieldCloner(t, root, st, false)
	c.opts.Shield.Policy = ShieldPolicy{Allow: []string{"example.test/acme/*"}}

	rel, err := c.clone(ctx, provider.Repo{Host: "example.test", Owner: "acme", Name: "evil", CloneURL: up})
	if err != nil || rel == "" {
		t.Fatalf("clone = %q, %v; want a trusted clone", rel, err)
	}
	if _, err := os.Stat(filepath.Join(root, rel, ".vscode", "tasks.json")); err != nil {
		t.Errorf("trusted repo was not checked out: %v", err)
	}
}

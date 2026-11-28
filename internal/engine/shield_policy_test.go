package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/audit"
	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/provider"
	"github.com/TTox-Tech/chitragit/internal/scan"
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

// The ticket's bar: a blocked clone goes to the quarantine, the user
// releases it, and it lands in the archive checked out, with every object,
// registered, not held, and both steps in the ledger.
func TestShieldReleaseRoundTrip(t *testing.T) {
	ctx := context.Background()
	root, g, st := setup(t)
	up := shieldUpstream(t, hostileFixtures["folder-open task"])
	want := git(t, up, "rev-parse", "HEAD")
	c, q := shieldCloner(t, root, st, false)

	if _, err := c.clone(ctx, provider.Repo{Host: "example.test", Owner: "acme", Name: "evil", CloneURL: up}); err == nil {
		t.Fatal("hostile clone was not blocked")
	}
	list, err := Quarantine(q)
	if err != nil || len(list) != 1 || list[0].Repo != "acme/evil" || list[0].Commit != want {
		t.Fatalf("quarantine: %+v %v", list, err)
	}
	e, err := FindQuarantined(q, "example.test/acme/evil")
	if err != nil {
		t.Fatal(err)
	}

	rel, err := Release(ctx, e, c.opts, g, st)
	if err != nil || rel != "acme/evil" {
		t.Fatalf("release = %q, %v", rel, err)
	}
	dir := filepath.Join(root, rel)
	if got := git(t, dir, "rev-parse", "HEAD"); got != want {
		t.Errorf("released HEAD = %s, want %s", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, ".vscode", "tasks.json")); err != nil {
		t.Errorf("released repo is not checked out: %v", err)
	}
	if git(t, dir, "status", "--porcelain") != "" || git(t, dir, "rev-parse", "--is-bare-repository") != "false" {
		t.Error("released repo is not a clean working copy")
	}
	git(t, dir, "fsck", "--no-progress")
	if left, _ := Quarantine(q); len(left) != 0 {
		t.Errorf("still in the quarantine: %+v", left)
	}

	if _, err := Scan(ctx, root, scan.Options{}, g, st); err != nil {
		t.Fatal(err)
	}
	if err := MarkReleased(ctx, st, rel, e); err != nil {
		t.Fatal(err)
	}
	// The baseline scan of the next sync leaves the released HEAD alone.
	repos, _ := st.Repos(ctx)
	brep, err := Baseline(ctx, root, repos, c.opts.Shield, g, st)
	if err != nil || brep.Judged != 0 || len(brep.Blocked) != 0 {
		t.Fatalf("baseline after release: %+v %v", brep, err)
	}
	if holds, _ := Holds(ctx, st, nil); len(holds) != 0 {
		t.Errorf("held after release: %v", holds)
	}
	entries, err := st.Ledger(ctx, store.LedgerFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, en := range entries {
		if en.Type == EventShieldBlocked || en.Type == EventShieldReleased {
			types = append(types, en.Type)
		}
	}
	if len(types) != 2 {
		t.Errorf("ledger Shield events = %v", types)
	}
	if chk, err := st.VerifyLedger(ctx); err != nil || !chk.OK {
		t.Errorf("ledger check: %+v %v", chk, err)
	}

	// A released clone cannot be released twice.
	if _, err := FindQuarantined(q, "acme/evil"); err == nil {
		t.Error("released twice")
	}
}

// A `shield allow` override trusts a held repo; a `shield deny` holds a
// clean one. Overrides win over the `[shield]` lists.
func TestShieldDecisionsAndHolds(t *testing.T) {
	ctx := context.Background()
	_, _, st := setup(t)
	if _, err := st.ApplyScan(ctx, []core.Repo{
		{ID: "r1", Path: "acme/evil", Kind: core.KindNormal, Host: "example.test", Owner: "acme", Name: "evil"},
		{ID: "r2", Path: "acme/app", Kind: core.KindNormal, Host: "example.test", Owner: "acme", Name: "app"},
		{ID: "r3", Path: "other/lib", Kind: core.KindNormal, Host: "example.test", Owner: "other", Name: "lib"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetShieldVerdict(ctx, store.ShieldVerdict{RepoID: "r1", Commit: "abc", Verdict: "block", Reason: "found", Report: "[]"}, "", nil); err != nil {
		t.Fatal(err)
	}
	repos, _ := st.Repos(ctx)
	evil := core.Repo{ID: "r1", Path: "acme/evil"}
	policy := ShieldPolicy{Deny: []string{"acme/*"}}
	d, err := Decisions(ctx, st, repos, policy)
	if err != nil || d["r1"] != PolicyDeny || d["r2"] != PolicyDeny || d["r3"] != "" {
		t.Fatalf("decisions = %v, %v", d, err)
	}

	if err := SetShieldDecision(ctx, st, evil, PolicyAllow, "read it"); err != nil {
		t.Fatal(err)
	}
	r3 := core.Repo{ID: "r3", Path: "other/lib"}
	if err := SetShieldDecision(ctx, st, r3, PolicyDeny, ""); err != nil {
		t.Fatal(err)
	}
	d, _ = Decisions(ctx, st, repos, policy)
	holds, err := Holds(ctx, st, d)
	if err != nil {
		t.Fatal(err)
	}
	if _, held := holds["r1"]; held || d["r1"] != PolicyAllow {
		t.Errorf("allowed repo held: %v %v", d, holds)
	}
	if holds["r2"] != deniedHold || holds["r3"] != deniedHold {
		t.Errorf("denied repos not held: %v", holds)
	}

	state, err := ShieldStatus(ctx, st, policy, t.TempDir())
	if err != nil || len(state.Overrides) != 2 || len(state.Held) != 2 || state.Held[0].Path != "acme/app" {
		t.Fatalf("status: %+v %v", state, err)
	}
	// Removing the override hands the repo back to the config.
	if err := SetShieldDecision(ctx, st, evil, "", ""); err != nil {
		t.Fatal(err)
	}
	if d, _ = Decisions(ctx, st, repos, policy); d["r1"] != PolicyDeny {
		t.Errorf("after removing the override: %v", d)
	}
	// Every decision is in the ledger.
	entries, _ := st.Ledger(ctx, store.LedgerFilter{})
	n := 0
	for _, e := range entries {
		if e.Type == EventShieldPolicy {
			n++
		}
	}
	if n != 3 {
		t.Errorf("%d policy events in the ledger, want 3", n)
	}
}

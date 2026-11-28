package store

import (
	"context"
	"strings"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/core"
)

func TestShieldOverrides(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seed(t, s, core.Repo{ID: "r1", Path: "acme/app", Kind: "normal"}, core.Repo{ID: "r2", Path: "acme/evil", Kind: "normal"})

	if err := s.SetShieldOverride(ctx, ShieldOverride{RepoID: "r1", Decision: "allow", Reason: "ours"}, "shield.allowed", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetShieldOverride(ctx, ShieldOverride{RepoID: "r2", Decision: "deny"}, "shield.denied", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetShieldOverride(ctx, ShieldOverride{RepoID: "r1", Decision: "deny"}, "shield.denied", nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.ShieldOverrides(ctx)
	if err != nil || len(got) != 2 || got["r1"].Decision != "deny" || got["r1"].Reason != "" {
		t.Fatalf("overrides = %+v, %v", got, err)
	}
	if err := s.SetShieldOverride(ctx, ShieldOverride{RepoID: "r1"}, "shield.cleared", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.ShieldOverrides(ctx); len(got) != 1 || got["r2"].Decision != "deny" {
		t.Fatalf("after clear: %+v", got)
	}
	// Every change is in the ledger, and the chain holds.
	entries, err := s.Ledger(ctx, LedgerFilter{})
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Type, "shield.") {
			n++
		}
	}
	if err != nil || n != 4 {
		t.Fatalf("ledger: %d Shield entries, %v", n, err)
	}
	if c, err := s.VerifyLedger(ctx); err != nil || !c.OK {
		t.Fatalf("ledger check: %+v %v", c, err)
	}
}

func TestReleaseShield(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	seed(t, s, core.Repo{ID: "r1", Path: "acme/evil", Kind: "normal"})
	v := ShieldVerdict{RepoID: "r1", Commit: "abc", Verdict: "block", Findings: 2, Reason: "held", Report: "[]"}
	if err := s.SetShieldVerdict(ctx, v, "shield.baseline", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseShield(ctx, "r1", "abc", "shield.released", map[string]string{"repo": "acme/evil"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ShieldVerdictOf(ctx, "r1")
	if err != nil || got.Verdict != "released" || got.Commit != "abc" || got.Findings != 2 {
		t.Fatalf("verdict = %+v, %v", got, err)
	}
	var status string
	if err := s.DB.QueryRowContext(ctx, `SELECT status FROM repos WHERE id = 'r1'`).Scan(&status); err != nil || status != "unknown" {
		t.Errorf("status = %q, %v", status, err)
	}
}

package store

import (
	"context"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/core"
)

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

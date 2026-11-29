package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

func TestRestoreAndUndo(t *testing.T) {
	s, clone := syncedOnce(t)
	ctx := context.Background()
	h, err := s.History(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	pre, _ := snapshots(h)
	after := git(t, "-C", clone, "rev-parse", "HEAD")

	plan, err := s.PlanRestore(ctx, "proj", pre)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Moves) == 0 {
		t.Fatal("empty plan")
	}

	// A plan that is not what the user saw is refused, and nothing moves.
	if _, err := s.Restore(ctx, "proj", pre, []engine.RefMove{}, false); !errors.Is(err, errPlanChanged) {
		t.Fatalf("Restore with a stale plan = %v", err)
	}
	if got := git(t, "-C", clone, "rev-parse", "HEAD"); got != after {
		t.Fatal("HEAD moved on a refused restore")
	}

	done, err := s.Restore(ctx, "proj", pre, plan.Moves, false)
	if err != nil {
		t.Fatal(err)
	}
	before := git(t, "-C", clone, "rev-parse", "HEAD")
	if before == after || done.Pre == 0 {
		t.Fatalf("restore did not move HEAD or kept no snapshot: %+v", done)
	}

	// The snapshot taken just before the restore undoes it.
	undo, err := s.PlanRestore(ctx, "proj", done.Pre)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(ctx, "proj", done.Pre, undo.Moves, false); err != nil {
		t.Fatal(err)
	}
	if got := git(t, "-C", clone, "rev-parse", "HEAD"); got != after {
		t.Fatalf("undo left HEAD at %s, want %s", got, after)
	}
}

func TestRestoreKeepsUncommittedWork(t *testing.T) {
	s, clone := syncedOnce(t)
	ctx := context.Background()
	h, err := s.History(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	pre, _ := snapshots(h)
	git(t, "-C", clone, "config", "user.email", "t@example.com")
	git(t, "-C", clone, "config", "user.name", "T")
	// Windows runners set core.autocrlf, so stash pop would hand the file
	// back with CRLF. Turn it off to compare the bytes exactly.
	git(t, "-C", clone, "config", "core.autocrlf", "false")
	file := filepath.Join(clone, "notes.txt")
	if err := os.WriteFile(file, []byte("work in progress\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, "-C", clone, "add", "notes.txt")
	plan, err := s.PlanRestore(ctx, "proj", pre)
	if err != nil {
		t.Fatal(err)
	}
	// Without stash a dirty tree is refused; with stash the work comes back.
	if _, err := s.Restore(ctx, "proj", pre, plan.Moves, false); err == nil {
		t.Fatal("restore over uncommitted work: want an error")
	}
	if _, err := s.Restore(ctx, "proj", pre, plan.Moves, true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil || string(b) != "work in progress\n" {
		t.Fatalf("uncommitted work = %q, %v", b, err)
	}
}

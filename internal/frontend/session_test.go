package frontend

import (
	"context"
	"errors"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

func TestOpenAndLocal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ctx := context.Background()
	arc, _, err := engine.InitArchive(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	found, err := FindArchive(arc.Root)
	if err != nil || found.Root != arc.Root {
		t.Fatalf("FindArchive = %v, %v", found, err)
	}
	cfg, _, err := LoadConfig(arc)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, arc, cfg, "test", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := NewLocal(s, "test (interactive)")
	defer l.Close()

	repos, err := l.Repos(ctx)
	if err != nil || len(repos) != 0 {
		t.Fatalf("Repos = %v, %v", repos, err)
	}
	if run, err := l.Interrupted(ctx); err != nil || run != nil {
		t.Fatalf("Interrupted = %v, %v", run, err)
	}

	// A writer holds the lock, so the interactive side must not take it
	// and must not call a live run interrupted.
	w, err := Open(ctx, arc, cfg, "writer", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	var locked *engine.LockedError
	if _, err := l.Lock(); !errors.As(err, &locked) {
		t.Fatalf("Lock while a writer runs = %v, want LockedError", err)
	}
	if run, err := l.Interrupted(ctx); err != nil || run != nil {
		t.Fatalf("Interrupted while locked = %v, %v", run, err)
	}
	w.Close()
	lk, err := l.Lock()
	if err != nil {
		t.Fatal(err)
	}
	_ = lk.Release()
}

func TestLocalWithoutArchive(t *testing.T) {
	l := NewLocal(nil, "test")
	if repos, err := l.Repos(context.Background()); err != nil || repos != nil {
		t.Fatalf("Repos = %v, %v", repos, err)
	}
	if _, err := l.Sync(context.Background(), SyncStart{}, func(SyncUpdate) {}); !errors.Is(err, engine.ErrNoArchive) {
		t.Fatalf("Sync = %v, want ErrNoArchive", err)
	}
	l.Close()
}

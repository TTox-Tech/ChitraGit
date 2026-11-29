package gui

import (
	"context"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

func TestInfoWithArchive(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ctx := context.Background()
	arc, _, err := engine.InitArchive(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(arc.Root)
	s.Start(ctx)
	defer s.Stop()
	info, err := s.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if info.Archive != arc.Root || info.Repos != 0 || info.Problem != "" || info.Version == "" {
		t.Fatalf("Info = %+v", info)
	}
	// Opening read-only must not hold the lock: the CLI can still write.
	l, err := arc.Acquire("cli")
	if err != nil {
		t.Fatalf("lock held by the app: %v", err)
	}
	_ = l.Release()
}

func TestInfoWithoutArchive(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	ctx := context.Background()
	s := New("")
	s.Start(ctx)
	defer s.Stop()
	info, err := s.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if info.Archive != "" || !info.NoArchive || info.Problem == "" {
		t.Fatalf("Info = %+v", info)
	}
}

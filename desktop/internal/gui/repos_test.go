package gui

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/frontend"
)

// scannedArchive makes an archive with two repos and scans it, the way
// `chitragit scan` does.
func scannedArchive(t *testing.T) *engine.Archive {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ctx := context.Background()
	root := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		dir := filepath.Join(root, name)
		for _, args := range [][]string{{"init", "-q", dir}, {"-C", dir, "commit", "-q", "--allow-empty", "-m", "init"}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	arc, _, err := engine.InitArchive(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := frontend.LoadConfig(arc)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := frontend.Open(ctx, arc, cfg, "test scan", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if _, err := engine.Scan(ctx, arc.Root, sess.ScanOptions(), sess.Git, sess.St); err != nil {
		t.Fatal(err)
	}
	return arc
}

func TestReposAndOverview(t *testing.T) {
	arc := scannedArchive(t)
	ctx := context.Background()
	s := New(arc.Root)
	s.Start(ctx)
	defer s.Stop()

	rows, err := s.Repos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Path != "alpha" || rows[1].Path != "beta" {
		t.Fatalf("Repos = %+v", rows)
	}
	ov, err := s.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Total != 2 || ov.Busy {
		t.Fatalf("Overview = %+v", ov)
	}

	// While the CLI holds the lock the app says so and does not wait.
	lk, err := arc.Acquire("chitragit sync")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lk.Release() }()
	ov, err = s.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !ov.Busy || ov.BusyWith != "chitragit sync" {
		t.Fatalf("Overview while locked = %+v", ov)
	}
}

func TestReposWithoutArchive(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	s := New("")
	s.Start(context.Background())
	if _, err := s.Repos(context.Background()); err == nil {
		t.Fatal("Repos without an archive: want an error")
	}
}

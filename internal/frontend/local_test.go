package frontend

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

func run(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// The TUI and the desktop app open the archive read-only, so the session
// has no git runner. A sync from them must still run the Shield gate with
// a real one; it used to get nil and fail every updated repo.
func TestLocalSyncUpdatesARepo(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := context.Background()
	up := filepath.Join(t.TempDir(), "up.git")
	work := filepath.Join(t.TempDir(), "work")
	root := t.TempDir()
	clone := filepath.Join(root, "proj")
	run(t, "init", "-q", "--bare", "-b", "main", up)
	run(t, "clone", "-q", up, work)
	run(t, "-C", work, "commit", "-q", "--allow-empty", "-m", "one")
	run(t, "-C", work, "push", "-q", "origin", "HEAD:main")
	run(t, "clone", "-q", up, clone)
	run(t, "-C", work, "commit", "-q", "--allow-empty", "-m", "two")
	run(t, "-C", work, "push", "-q", "origin", "HEAD:main")
	head := run(t, "-C", work, "rev-parse", "HEAD")

	arc, _, err := engine.InitArchive(ctx, root)
	if err != nil {
		t.Fatal(err)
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

	rep, err := l.Sync(ctx, SyncStart{}, func(SyncUpdate) {})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Counts["failed"] != 0 || rep.Counts["updated"] != 1 {
		t.Fatalf("counts = %v", rep.Counts)
	}
	if got := run(t, "-C", clone, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD = %s, want %s", got, head)
	}
}

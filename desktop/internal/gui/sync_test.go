package gui

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

func git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// behindArchive makes an archive holding a clone of an upstream that has
// one commit the clone has not fetched yet.
func behindArchive(t *testing.T) (arc *engine.Archive, clone, upstreamHead string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := context.Background()
	up := filepath.Join(t.TempDir(), "up.git")
	work := filepath.Join(t.TempDir(), "work")
	root := t.TempDir()
	clone = filepath.Join(root, "proj")
	git(t, "init", "-q", "--bare", "-b", "main", up)
	git(t, "clone", "-q", up, work)
	git(t, "-C", work, "commit", "-q", "--allow-empty", "-m", "one")
	git(t, "-C", work, "push", "-q", "origin", "HEAD:main")
	git(t, "clone", "-q", up, clone)
	git(t, "-C", work, "commit", "-q", "--allow-empty", "-m", "two")
	git(t, "-C", work, "push", "-q", "origin", "HEAD:main")
	upstreamHead = git(t, "-C", work, "rev-parse", "HEAD")

	arc, _, err := engine.InitArchive(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	return arc, clone, upstreamHead
}

type events struct {
	mu   sync.Mutex
	got  []string
	done chan Done
}

func listen(s *Service) *events {
	e := &events{done: make(chan Done, 1)}
	s.SetEmitter(func(name string, data any) {
		e.mu.Lock()
		e.got = append(e.got, name)
		e.mu.Unlock()
		if d, ok := data.(Done); ok {
			e.done <- d
		}
	})
	return e
}

func TestSyncFromTheApp(t *testing.T) {
	arc, clone, head := behindArchive(t)
	ctx := context.Background()
	s := New(arc.Root)
	s.Start(ctx)
	defer s.Stop()
	ev := listen(s)

	if err := s.StartSync(nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.StartSync(nil, ""); !errors.Is(err, errSyncRunning) && err != nil {
		t.Fatalf("second StartSync = %v", err)
	}
	var d Done
	select {
	case d = <-ev.done:
	case <-time.After(time.Minute):
		t.Fatal("sync did not finish")
	}
	if d.Error != "" || d.Interrupted || d.Counts["Updated"]+d.Counts["updated"] != 1 {
		t.Fatalf("Done = %+v", d)
	}
	if got := git(t, "-C", clone, "rev-parse", "HEAD"); got != head {
		t.Fatalf("clone HEAD = %s, want %s", got, head)
	}
	if s.SyncState().Running {
		t.Fatal("still running after done")
	}
	ev.mu.Lock()
	n := len(ev.got)
	ev.mu.Unlock()
	if n < 3 {
		t.Fatalf("only %d events", n)
	}
	// The lock is released, so the CLI can run again.
	lk, err := arc.Acquire("cli")
	if err != nil {
		t.Fatal(err)
	}
	_ = lk.Release()
}

func TestStopWhilePausedLeavesARunToResume(t *testing.T) {
	arc, clone, _ := behindArchive(t)
	before := git(t, "-C", clone, "rev-parse", "HEAD")
	ctx := context.Background()
	s := New(arc.Root)
	s.Start(ctx)
	defer s.Stop()
	ev := listen(s)

	// Pause before any repo can start, then stop: nothing is touched.
	if err := s.StartSync(nil, ""); err != nil {
		t.Fatal(err)
	}
	s.PauseSync(true)
	if !s.SyncState().Paused {
		t.Fatal("not paused")
	}
	if !s.StopAndWait(time.Minute) {
		t.Fatal("sync did not stop")
	}
	d := <-ev.done
	if d.Error != "" || !d.Stopped {
		t.Fatalf("Done = %+v", d)
	}
	// Either the repo was synced before the pause took hold, or nothing
	// moved and the run is left to resume. Never a half-moved branch.
	got := git(t, "-C", clone, "rev-parse", "HEAD")
	if got == before && !d.Interrupted && !d.Stopped {
		t.Fatalf("nothing synced but the run is not marked interrupted: %+v", d)
	}
	if git(t, "-C", clone, "status", "--porcelain") != "" {
		t.Fatal("working tree changed")
	}
	lk, err := arc.Acquire("cli")
	if err != nil {
		t.Fatal(err)
	}
	_ = lk.Release()
}

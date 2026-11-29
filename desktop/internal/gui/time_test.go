package gui

import (
	"context"
	"testing"
	"time"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

// syncedOnce returns a started service whose archive has one repo that a
// sync just moved forward by one commit, so it has a pre and a post
// snapshot.
func syncedOnce(t *testing.T) (*Service, string) {
	t.Helper()
	arc, clone, _ := behindArchive(t)
	s := New(arc.Root)
	s.Start(context.Background())
	t.Cleanup(s.Stop)
	ev := listen(s)
	if err := s.StartSync(nil, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case d := <-ev.done:
		if d.Error != "" {
			t.Fatal(d.Error)
		}
	case <-time.After(time.Minute):
		t.Fatal("sync did not finish")
	}
	return s, clone
}

func snapshots(h *History) (pre, post int64) {
	for _, e := range h.Entries {
		if e.Kind != engine.TimelineSnapshot {
			continue
		}
		switch e.SnapshotKind {
		case "pre":
			pre = e.Snapshot
		case "post":
			post = e.Snapshot
		}
	}
	return pre, post
}

func TestHistoryAndDiff(t *testing.T) {
	s, _ := syncedOnce(t)
	ctx := context.Background()
	h, err := s.History(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	pre, post := snapshots(h)
	if h.Path != "proj" || pre == 0 || post == 0 {
		t.Fatalf("History = %+v", h)
	}
	for _, to := range []int64{post, 0} {
		d, err := s.Diff(ctx, h.RepoID, pre, to)
		if err != nil {
			t.Fatal(err)
		}
		forward := 0
		for _, c := range d.Changes {
			if c.Kind == engine.DiffForward && c.New == 1 {
				forward++
			}
		}
		if forward == 0 || d.Removed != 0 {
			t.Fatalf("Diff(%d, %d) = %+v", pre, to, d)
		}
	}
	if _, err := s.History(ctx, "no-such-repo"); err == nil {
		t.Fatal("History of an unknown repo: want an error")
	}
}

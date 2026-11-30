package gui

import (
	"context"
	"errors"
	"slices"

	"github.com/TTox-Tech/chitragit/internal/engine"
)

// History is a repo's Time Machine: every snapshot, every ref a sync moved
// and every logged event, newest first. It is `chitragit history <repo>`.
type History struct {
	RepoID  string                 `json:"repoId"`
	Path    string                 `json:"path"`
	Entries []engine.TimelineEntry `json:"entries"`
}

// History reads the timeline of the repo with this ID or path.
func (s *Service) History(ctx context.Context, repo string) (*History, error) {
	l, err := s.archive()
	if err != nil {
		return nil, err
	}
	st := l.Session().St
	r, err := st.FindRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	list, err := st.Timeline(ctx, r.ID, 200)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []engine.TimelineEntry{}
	}
	return &History{RepoID: r.ID, Path: r.Path, Entries: list}, nil
}

// Diff compares snapshot from with snapshot to of a repo, or with the
// repo's refs now when to is 0. It is `chitragit diff` and changes nothing.
func (s *Service) Diff(ctx context.Context, repo string, from, to int64) (*engine.RepoDiff, error) {
	l, err := s.archive()
	if err != nil {
		return nil, err
	}
	git, err := l.Runner(ctx)
	if err != nil {
		return nil, err
	}
	sess := l.Session()
	r, err := sess.St.FindRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	d, err := engine.DiffSnapshots(ctx, sess.Arc.Root, r, from, to, git, sess.St)
	if err != nil {
		return nil, err
	}
	if d.Changes == nil {
		d.Changes = []engine.RefChange{}
	}
	return d, nil
}

// PlanRestore lists the ref moves that would put a repo back to a
// snapshot, as `chitragit restore --dry-run`. It changes nothing.
func (s *Service) PlanRestore(ctx context.Context, repo string, snapshot int64) (*engine.RestorePlan, error) {
	l, err := s.archive()
	if err != nil {
		return nil, err
	}
	git, err := l.Runner(ctx)
	if err != nil {
		return nil, err
	}
	sess := l.Session()
	r, err := sess.St.FindRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	p, err := engine.PlanRestore(ctx, sess.Arc.Root, r, snapshot, git, sess.St)
	if err != nil {
		return nil, err
	}
	if p.Moves == nil {
		p.Moves = []engine.RefMove{}
	}
	return p, nil
}

// errPlanChanged means the repo moved between the preview and the click.
var errPlanChanged = errors.New("the repo changed since the preview; look at the new plan before restoring")

// Restore puts a repo back to a snapshot, as `chitragit restore`. It takes
// the archive lock, plans again and refuses if the plan is not the one
// the user saw (seen), so nothing moves that was not shown. The engine
// first records the current refs as a new snapshot, so the restore can be
// undone; stash puts uncommitted changes aside and back.
func (s *Service) Restore(ctx context.Context, repo string, snapshot int64, seen []engine.RefMove, stash bool) (*engine.RestorePlan, error) {
	l, err := s.archive()
	if err != nil {
		return nil, err
	}
	if s.SyncState().Running {
		return nil, errSyncRunning
	}
	git, err := l.Runner(ctx)
	if err != nil {
		return nil, err
	}
	lk, err := l.Lock()
	if err != nil {
		return nil, err
	}
	defer func() { _ = lk.Release() }()
	sess := l.Session()
	r, err := sess.St.FindRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	p, err := engine.PlanRestore(ctx, sess.Arc.Root, r, snapshot, git, sess.St)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(p.Moves, seen) {
		return nil, errPlanChanged
	}
	if err := engine.Restore(ctx, sess.Arc.Root, r, p, stash, git, sess.St); err != nil {
		return nil, err
	}
	return p, nil
}

package gui

import (
	"context"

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

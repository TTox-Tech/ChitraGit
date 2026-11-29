package gui

import (
	"context"
	"errors"
	"time"

	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/frontend"
)

// RepoRow is one line of the Repos screen.
type RepoRow struct {
	ID               string `json:"id"`
	Path             string `json:"path"`
	Host             string `json:"host,omitempty"`
	Status           string `json:"status"` // the sync status, or "missing"
	Reason           string `json:"reason,omitempty"`
	LastSynced       string `json:"lastSynced,omitempty"` // RFC 3339
	Favourite        bool   `json:"favourite,omitempty"`
	Locked           bool   `json:"locked,omitempty"`
	Rescued          bool   `json:"rescued,omitempty"`
	ArchivedUpstream bool   `json:"archivedUpstream,omitempty"`
}

// Repos lists every repo in the archive with its status from the last
// sync, the same data as `chitragit status`.
func (s *Service) Repos(ctx context.Context) ([]RepoRow, error) {
	l, err := s.archive()
	if err != nil {
		return nil, err
	}
	repos, err := l.Repos(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]RepoRow, 0, len(repos))
	for _, r := range repos {
		st := r.Status
		if r.Missing { // as `chitragit status` shows it
			st = "missing"
		}
		rows = append(rows, RepoRow{ID: r.ID, Path: r.Path, Host: r.Host, Status: st, Reason: r.StatusReason,
			LastSynced: r.LastSyncedAt, Favourite: r.Favourite, Locked: r.Locked, Rescued: r.Rescued,
			ArchivedUpstream: r.ArchivedUpstream})
	}
	return rows, nil
}

// Overview is the strip above the repo list: the health cards of the TUI's
// health screen, the last sync, and whether a sync is running right now.
type Overview struct {
	Total     int                `json:"total"`
	Cards     map[string]int     `json:"cards"`
	DiskTotal int64              `json:"diskTotal"`
	Measured  int                `json:"measured"` // repos with a known size
	LastRun   *engine.RunSummary `json:"lastRun,omitempty"`
	// Busy says another process (the CLI, a scheduled run) holds the
	// archive lock; BusyWith names it.
	Busy     bool   `json:"busy,omitempty"`
	BusyWith string `json:"busyWith,omitempty"`
	// Syncing says this window is running a sync.
	Syncing bool `json:"syncing,omitempty"`
}

// Overview reads the archive's health and its last sync.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	l, err := s.archive()
	if err != nil {
		return Overview{}, err
	}
	sess := l.Session()
	h, err := sess.St.Health(ctx, time.Duration(sess.Cfg.Guardian.StaleAfter))
	if err != nil {
		return Overview{}, err
	}
	ov := Overview{Total: h.Total, Cards: h.Cards, DiskTotal: h.DiskTotal, Measured: h.Measured}
	if len(h.Runs) > 0 {
		ov.LastRun = &h.Runs[0]
	}
	if ov.Syncing = s.SyncState().Running; ov.Syncing {
		return ov, nil // the lock is ours
	}
	ov.Busy, ov.BusyWith, err = busy(l)
	return ov, err
}

// busy reports whether someone else holds the archive lock. It takes the
// lock for an instant when it is free, as the TUI does.
func busy(l *frontend.Local) (bool, string, error) {
	lk, err := l.Lock()
	var locked *engine.LockedError
	if errors.As(err, &locked) {
		return true, locked.Holder.Command, nil
	}
	if err != nil {
		return false, "", err
	}
	return false, "", lk.Release()
}

// archive returns the open archive, or why there is none.
func (s *Service) archive() (*frontend.Local, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.local == nil {
		if s.err != nil {
			return nil, s.err
		}
		return nil, engine.ErrNoArchive
	}
	return s.local, nil
}

package frontend

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/engine"
)

// Local serves an interactive front end (the TUI or the desktop app) from
// an archive on this machine. The archive is opened read-only; the lock
// is taken only while a write runs, so browsing never blocks a scheduled
// run. Before a first-run wizard creates an archive the session is nil
// and the archive looks empty.
type Local struct {
	Command string // names the lock holder, for "locked by ..." messages

	smu sync.RWMutex
	s   *Session

	mu  sync.Mutex
	git *engine.GitRunner
}

// NewLocal serves s, which may be nil until SetSession is called.
func NewLocal(s *Session, command string) *Local {
	return &Local{s: s, Command: command}
}

// Session returns the open session, or nil.
func (l *Local) Session() *Session {
	l.smu.RLock()
	defer l.smu.RUnlock()
	return l.s
}

// SetSession replaces the session, for when a wizard opens a new archive.
func (l *Local) SetSession(s *Session) {
	l.smu.Lock()
	l.s = s
	l.smu.Unlock()
}

// Close closes the session, if any.
func (l *Local) Close() {
	if s := l.Session(); s != nil {
		s.Close()
	}
}

// Repos lists the repos in the archive.
func (l *Local) Repos(ctx context.Context) ([]core.Repo, error) {
	s := l.Session()
	if s == nil {
		return nil, nil
	}
	return s.St.Repos(ctx)
}

// Runner finds git and checks its version once, on first use.
func (l *Local) Runner(ctx context.Context) (*engine.GitRunner, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.git != nil {
		return l.git, nil
	}
	git, v, err := engine.Git(ctx, 0)
	if err != nil {
		return nil, err
	}
	if s := l.Session(); s != nil {
		if s.Cfg.Sync.LFS == "always" {
			git.DownloadLFS()
		}
		if len(v.KnownCVEs()) > 0 { // doctor explains why
			s.Cfg.Sync.Submodules = false
		}
	}
	l.git = git
	return git, nil
}

// Lock takes the archive lock for one operation.
func (l *Local) Lock() (*engine.ArchiveLock, error) {
	return l.Session().Arc.Acquire(l.Command)
}

// Interrupted describes a sync that did not finish.
type Interrupted struct {
	RunID     int64
	StartedAt time.Time
	Total     int
	Pending   int
}

// Interrupted returns the last sync if it stopped before finishing, or
// nil. It returns nil while another process is syncing.
func (l *Local) Interrupted(ctx context.Context) (*Interrupted, error) {
	s := l.Session()
	if s == nil {
		return nil, nil
	}
	// A run marked "running" is only dead if nobody holds the lock.
	lk, err := l.Lock()
	var locked *engine.LockedError
	if errors.As(err, &locked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = lk.Release() }()
	run, err := s.St.LastUnfinishedRun(ctx)
	if err != nil || run == nil {
		return nil, err
	}
	started, _ := time.Parse(time.RFC3339Nano, run.StartedAt)
	return &Interrupted{RunID: run.ID, StartedAt: started, Total: run.Total, Pending: len(run.Pending)}, nil
}

// Discard forgets an interrupted run without syncing anything.
func (l *Local) Discard(ctx context.Context, runID int64) error {
	lk, err := l.Lock()
	if err != nil {
		return err
	}
	defer func() { _ = lk.Release() }()
	return l.Session().St.SetRunState(ctx, runID, "discarded")
}

// SyncStart says what to sync.
type SyncStart struct {
	IDs []string // empty = every repo
	// OnInterrupted is "resume" or "fresh"; it matters only when the last
	// run did not finish. Empty means the configured choice.
	OnInterrupted string
	Gate          func(ctx context.Context) error // pause support; see syncer.Options.Gate
}

// SyncUpdate is one progress report from a running sync. Exactly one
// field is set.
type SyncUpdate struct {
	Scanned *engine.ScanReport
	Planned *int
	Event   *engine.SyncEvent
}

// Sync scans the archive, then syncs it. It holds the archive lock for
// the whole run and calls listen from worker goroutines, one at a time.
func (l *Local) Sync(ctx context.Context, req SyncStart, listen func(SyncUpdate)) (*engine.SyncReport, error) {
	s := l.Session()
	if s == nil {
		return nil, engine.ErrNoArchive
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

	rep, err := engine.Scan(ctx, s.Arc.Root, s.ScanOptions(), git, s.St)
	if err != nil {
		return nil, err
	}
	listen(SyncUpdate{Scanned: rep})

	// The session is read-only and has no git of its own, so the Shield
	// gate must use the runner found above.
	opts, shield, err := s.SyncOptions(git)
	if err != nil {
		return nil, err
	}
	opts.Gate = req.Gate
	onInterrupted := req.OnInterrupted
	if onInterrupted == "" {
		onInterrupted = s.Cfg.Sync.OnInterrupted
	}
	sreq := engine.SyncRequest{
		Root: s.Arc.Root, IDs: req.IDs, OnInterrupted: onInterrupted, Options: opts, Baseline: shield,
		Listen:  func(e engine.SyncEvent) { listen(SyncUpdate{Event: &e}) },
		Planned: func(n int) { listen(SyncUpdate{Planned: &n}) },
	}
	s.WithProviders(ctx, &sreq)
	return engine.Sync(ctx, sreq, git, s.St)
}

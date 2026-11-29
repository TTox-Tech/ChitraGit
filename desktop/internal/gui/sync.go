package gui

import (
	"context"
	"errors"
	"time"

	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/frontend"
)

// Events the page listens for while a sync runs.
const (
	EventSyncProgress = "sync:progress"
	EventSyncDone     = "sync:done"
)

// Progress is one "sync:progress" event. Exactly one of Scanned, Planned
// or Repo is set.
type Progress struct {
	Scanned *int       `json:"scanned,omitempty"` // repos found by the scan before the sync
	Planned *int       `json:"planned,omitempty"` // repos the sync will visit
	Repo    *RepoEvent `json:"repo,omitempty"`
}

// RepoEvent is one repo starting, changing phase or finishing.
type RepoEvent struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"` // started | phase | finished
	Phase   string `json:"phase,omitempty"`
	Outcome string `json:"outcome,omitempty"` // Updated | Unchanged | Skipped | Failed
	Status  string `json:"status,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Done is the "sync:done" event.
type Done struct {
	RunID       int64          `json:"runId,omitempty"`
	Interrupted bool           `json:"interrupted,omitempty"` // stopped before every repo was visited; resumable
	Stopped     bool           `json:"stopped,omitempty"`     // the user pressed Stop
	Counts      map[string]int `json:"counts,omitempty"`
	Warnings    []string       `json:"warnings,omitempty"`
	Seconds     float64        `json:"seconds"`
	Error       string         `json:"error,omitempty"`
}

// run is the sync in progress, if any.
type run struct {
	cancel context.CancelFunc
	gate   *frontend.Gate
	done   chan struct{}
}

// SetEmitter sets how events reach the page. main wires it to Wails.
func (s *Service) SetEmitter(emit func(name string, data any)) {
	s.mu.Lock()
	s.emit = emit
	s.mu.Unlock()
}

func (s *Service) send(name string, data any) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(name, data)
	}
}

// Interrupted returns the last sync if it stopped before finishing, so the
// page can offer to resume or discard it, as the TUI does.
func (s *Service) Interrupted(ctx context.Context) (*frontend.Interrupted, error) {
	l, err := s.archive()
	if err != nil {
		return nil, err
	}
	return l.Interrupted(ctx)
}

// Discard forgets an interrupted run without syncing anything. Repos it
// already synced keep their results.
func (s *Service) Discard(ctx context.Context, runID int64) error {
	l, err := s.archive()
	if err != nil {
		return err
	}
	return l.Discard(ctx, runID)
}

// errSyncRunning is returned when a second sync is started from the app.
var errSyncRunning = errors.New("a sync is already running in this window")

// StartSync starts a sync of ids (all repos when empty) and returns at
// once; progress arrives as events. onInterrupted is "resume", "fresh" or
// "" for the configured choice. The engine records each repo as soon as
// it finishes, so stopping or a crash keeps everything already done.
func (s *Service) StartSync(ids []string, onInterrupted string) error {
	l, err := s.archive()
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.run != nil {
		s.mu.Unlock()
		return errSyncRunning
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{cancel: cancel, gate: frontend.NewGate(), done: make(chan struct{})}
	s.run = r
	s.mu.Unlock()

	go func() {
		start := time.Now()
		rep, err := l.Sync(ctx, frontend.SyncStart{IDs: ids, OnInterrupted: onInterrupted, Gate: r.gate.Wait},
			func(u frontend.SyncUpdate) { s.send(EventSyncProgress, progressOf(u)) })
		d := Done{Seconds: time.Since(start).Seconds()}
		if rep != nil {
			d.RunID, d.Interrupted, d.Counts, d.Warnings = rep.RunID, rep.Interrupted, rep.Counts, rep.Warnings
		}
		d.Stopped = ctx.Err() != nil // only StopSync cancels ctx
		if err != nil && !d.Stopped {
			d.Error = err.Error()
		}
		cancel()
		s.mu.Lock()
		s.run = nil
		s.mu.Unlock()
		close(r.done)
		s.send(EventSyncDone, d)
	}()
	return nil
}

func progressOf(u frontend.SyncUpdate) Progress {
	switch {
	case u.Scanned != nil:
		n := u.Scanned.Found
		return Progress{Scanned: &n}
	case u.Planned != nil:
		return Progress{Planned: u.Planned}
	}
	e := u.Event
	re := &RepoEvent{Path: e.Repo.Path}
	switch e.Kind {
	case engine.RepoStarted:
		re.Kind = "started"
	case engine.PhaseChanged:
		re.Kind, re.Phase = "phase", e.Phase
	default:
		re.Kind = "finished"
		if r := e.Result; r != nil {
			re.Outcome, re.Status, re.Reason = r.Outcome, r.Status, r.Reason
		}
	}
	return Progress{Repo: re}
}

// SyncState is what the page needs to redraw a running sync.
type SyncState struct {
	Running bool `json:"running"`
	Paused  bool `json:"paused"`
}

// SyncState reports whether this window is syncing.
func (s *Service) SyncState() SyncState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return SyncState{}
	}
	return SyncState{Running: true, Paused: s.run.gate.Paused()}
}

// PauseSync pauses (or resumes) the sync between repos. Repos already
// running finish their current step.
func (s *Service) PauseSync(paused bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != nil {
		s.run.gate.Set(paused)
	}
}

// StopSync stops the sync like Ctrl-C in the CLI: no new repo starts,
// repos already running finish their current step safely, and the run
// can be resumed later.
func (s *Service) StopSync() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != nil {
		s.run.cancel()
	}
}

// StopAndWait stops a running sync and waits up to timeout for it to end
// safely. It reports whether the sync has ended. The app calls it before
// quitting.
func (s *Service) StopAndWait(timeout time.Duration) bool {
	s.mu.Lock()
	r := s.run
	s.mu.Unlock()
	if r == nil {
		return true
	}
	r.cancel()
	select {
	case <-r.done:
		return true
	case <-time.After(timeout):
		return false
	}
}

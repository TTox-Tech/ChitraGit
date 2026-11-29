package cli

import (
	"context"
	"errors"
	"os"

	"golang.org/x/term"

	"github.com/TTox-Tech/chitragit/internal/config"
	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/frontend"
	"github.com/TTox-Tech/chitragit/internal/platform"
	"github.com/TTox-Tech/chitragit/internal/ui/tui"
)

// interactive reports whether the TUI can start: both ends of the
// terminal must be a TTY, and the user did not ask for JSON.
func (a *app) interactive() bool {
	return !a.jsonOut && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

// runTUI opens the archive read-only and hands it to the TUI. Writes take
// the archive lock only while a sync runs, so browsing never blocks a
// scheduled run. With no archive yet, or an archive that was never
// scanned, the first-run wizard opens first (PRD F16).
func (a *app) runTUI(ctx context.Context) error {
	b := newLocalBackend(a)
	defer b.Close()
	s, err := a.open(ctx, "", false)
	firstRun := false
	switch {
	case err == nil:
		b.SetSession(s)
		firstRun, err = neverScanned(ctx, s)
		if err != nil {
			return err
		}
	case errors.Is(err, engine.ErrNoArchive) && a.archivePath == "":
		firstRun = true
	default:
		return err
	}
	firstRun = firstRun && !a.noWizard
	cfg := (*config.Config)(nil)
	if b.Session() != nil {
		cfg = b.sess().Cfg
	} else if cfg, _, err = a.loadConfig(nil); err != nil {
		return err
	}
	if b.Session() == nil && !firstRun {
		return engine.ErrNoArchive
	}
	wd, _ := os.Getwd()
	t := platform.DetectTerminal()
	t.NoColor = t.NoColor || a.noColor
	root := ""
	if b.Session() != nil {
		root = b.sess().Arc.Root
	}
	return tui.Run(ctx, tui.Options{
		Backend:    b,
		Setup:      b,
		Config:     cfg,
		Archive:    root,
		Terminal:   t,
		Stderr:     a.errOut,
		FirstRun:   firstRun,
		StartDir:   wd,
		Accessible: a.accessible || cfg.UI.Accessible,
	})
}

// neverScanned reports whether an archive has no repos and no sync yet.
func neverScanned(ctx context.Context, s *session) (bool, error) {
	repos, err := s.St.Repos(ctx)
	if err != nil || len(repos) > 0 {
		return false, err
	}
	last, err := s.St.LastRun(ctx)
	return last == nil, err
}

// localBackend serves the TUI from an archive on this machine, through
// the same frontend.Local the desktop app uses.
type localBackend struct {
	a *app
	*frontend.Local
}

func newLocalBackend(a *app) *localBackend {
	return &localBackend{a: a, Local: frontend.NewLocal(nil, "chitragit (interactive)")}
}

func (b *localBackend) sess() *session { return b.Session() }

func (b *localBackend) runner(ctx context.Context) (*engine.GitRunner, error) { return b.Runner(ctx) }

func (b *localBackend) lock() (*engine.ArchiveLock, error) { return b.Lock() }

func (b *localBackend) Interrupted(ctx context.Context) (*tui.Interrupted, error) {
	run, err := b.Local.Interrupted(ctx)
	if err != nil || run == nil {
		return nil, err
	}
	return &tui.Interrupted{RunID: run.RunID, StartedAt: run.StartedAt, Total: run.Total, Pending: run.Pending}, nil
}

func (b *localBackend) Sync(ctx context.Context, req tui.SyncStart, listen func(tui.SyncUpdate)) (*engine.SyncReport, error) {
	return b.Local.Sync(ctx, frontend.SyncStart{IDs: req.IDs, OnInterrupted: req.OnInterrupted, Gate: req.Gate},
		func(u frontend.SyncUpdate) {
			listen(tui.SyncUpdate{Scanned: u.Scanned, Planned: u.Planned, Event: u.Event})
		})
}

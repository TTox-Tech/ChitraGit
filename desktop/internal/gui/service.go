// Package gui is the Go side of ChitraGit Desktop. Its methods are bound
// to the window's JavaScript, and each one calls internal/frontend and
// internal/engine, exactly like the CLI and TUI. It has no Wails imports,
// so it is tested like any other Go package.
package gui

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/frontend"
	"github.com/TTox-Tech/chitragit/internal/version"
)

// lockName is what a "locked by ..." message shows while the app syncs.
const lockName = "chitragit desktop"

// Service is bound to the window. Its exported methods are what the page
// can call.
type Service struct {
	archivePath string // --archive, or "" to search from the working folder

	mu    sync.Mutex
	local *frontend.Local
	err   error                       // why no archive is open, shown on the start screen
	emit  func(name string, data any) // sends events to the page; nil in tests
	run   *run                        // the sync this window started, if any
}

// New serves the archive at path, or the one found from the working
// folder when path is empty.
func New(path string) *Service {
	return &Service{archivePath: path}
}

// Start opens the archive read-only. The lock is taken only while a write
// runs, so the app never blocks a scheduled sync or the CLI.
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.local, s.err = open(ctx, s.archivePath)
}

// Stop stops a running sync safely, then closes the archive. If the sync
// does not end within a minute the database is left open for it: the
// process is exiting, and the next run sees the run as interrupted.
func (s *Service) Stop() {
	if !s.StopAndWait(time.Minute) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.local != nil {
		s.local.Close()
		s.local = nil
	}
}

func open(ctx context.Context, path string) (*frontend.Local, error) {
	arc, err := frontend.FindArchive(path)
	if err != nil {
		return nil, err
	}
	cfg, _, err := frontend.LoadConfig(arc)
	if err != nil {
		return nil, err
	}
	sess, err := frontend.Open(ctx, arc, cfg, lockName, false, nil)
	if err != nil {
		return nil, err
	}
	return frontend.NewLocal(sess, lockName), nil
}

// Info is what the window shows in its title bar and start screen.
type Info struct {
	Version string `json:"version"`
	Archive string `json:"archive"` // root folder, "" when none is open
	Repos   int    `json:"repos"`
	// Problem says why no archive is open; NoArchive is set when the
	// reason is simply that none exists yet.
	Problem   string `json:"problem,omitempty"`
	NoArchive bool   `json:"noArchive,omitempty"`
}

// Info reports the version and the open archive.
func (s *Service) Info(ctx context.Context) (Info, error) {
	s.mu.Lock()
	l, oerr := s.local, s.err
	s.mu.Unlock()
	info := Info{Version: version.String()}
	if l == nil {
		if oerr != nil {
			info.Problem = oerr.Error()
			info.NoArchive = errors.Is(oerr, engine.ErrNoArchive)
		}
		return info, nil
	}
	info.Archive = l.Session().Arc.Root
	repos, err := l.Repos(ctx)
	if err != nil {
		return info, err
	}
	info.Repos = len(repos)
	return info, nil
}

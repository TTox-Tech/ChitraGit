package syncer

import (
	"context"
	"fmt"
	"math/rand/v2" // nosemgrep: math-random-used -- retry jitter only, not a secret
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/gitx"
)

// Options controls a sync run. Zero values get sensible defaults.
type Options struct {
	Mode              string         // fetch | ff | dry-run
	Workers           int            // 0 = min(16, 2×CPU)
	PerHostLimit      map[string]int // max parallel repos per host; hosts not listed share only Workers
	Timeout           time.Duration  // per repo
	Retries           int            // extra attempts for network, timeout and rate-limit errors
	RetryDelay        time.Duration  // first backoff step; doubles per attempt, plus jitter
	Prune             bool           // plain prune; off keeps deleted branches under refs/chitragit/archived
	StashLocalChanges bool           // put local changes aside, update, put them back
	FetchAllRemotes   bool
	Submodules        bool
	// Gate, if set, is called before each repo starts and may block, e.g.
	// while the user has paused the run. Repos already running are not
	// affected. An error (normally ctx's) stops new repos from starting.
	Gate func(ctx context.Context) error
	// Shield, if set, judges each fetched upstream tip before a branch
	// moves to it; a block holds every branch of the repo (CG-42.7).
	Shield ShieldFunc
}

// Job is one repo to sync. Dir is its absolute folder.
type Job struct {
	Repo core.Repo
	Dir  string
	// Hold, when set, is why KodeKavach Shield holds this repo (CG-42.17):
	// it is fetched and its refs are kept, but no branch moves and no file
	// is written. Bare repos have no files and are not held.
	Hold string
	// Trusted repos are synced without the Shield hook: the user allowed
	// them with `[shield] allow` or `shield allow` (CG-42.9).
	Trusted bool
}

// Result is what happened to one repo.
type Result struct {
	Repo     core.Repo
	Outcome  string // Updated | Unchanged | Skipped | Failed
	Status   string // Status* constant stored on the repo
	Reason   string // plain-language explanation, empty when all is well
	Category string // error category for failures
	Err      error  // the full error, with git's output, for failures
	Changes  []core.RefChange
	Notes    []string // history kept on the side (archived or rewritten refs)
	// ConflictFiles lists the files that clashed when Status is
	// StatusConflict (may be empty when git could not tell).
	ConflictFiles []string
	// Smart is true when the provider API showed nothing had changed, so
	// the repo was not fetched at all (PRD F2 smart skip).
	Smart   bool
	Remotes map[string]string
	// Before and After are the repo's refs (ref -> SHA) when the sync
	// started and finished; the engine stores them as pre and post
	// snapshots. Nil when the sync did not get that far, or in dry-run.
	Before   map[string]string
	After    map[string]string
	Attempts int
	Started  time.Time
	Finished time.Time
}

// EventKind tells a listener what happened.
type EventKind int

const (
	RepoStarted EventKind = iota
	RepoFinished
	PhaseChanged
)

// Phases of one repo's pipeline, reported with PhaseChanged.
const (
	PhasePreflight = "preflight"
	PhaseFetch     = "fetch"
	PhaseIntegrate = "integrate"
)

// Event is emitted for every repo. Listeners are called one at a time.
type Event struct {
	Kind   EventKind
	Repo   core.Repo
	Phase  string  // set for PhaseChanged
	Result *Result // set for RepoFinished
}

// breakAfter is how many repos on one host may fail with network errors,
// with no success in between, before the rest of that host fails fast.
// It stops an offline run from waiting through every repo's retries.
const breakAfter = 5

// Run syncs jobs in priority order (the order given) and returns one result
// per job, in the same order. Cancelling ctx stops new repos from starting;
// repos already running finish their current step safely.
func Run(ctx context.Context, git *gitx.Runner, jobs []Job, opts Options, listen func(Event)) []Result {
	if opts.Workers <= 0 {
		opts.Workers = min(16, 2*runtime.NumCPU())
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Minute
	}
	if opts.RetryDelay <= 0 {
		opts.RetryDelay = 2 * time.Second
	}
	if opts.Mode == "" {
		opts.Mode = "ff"
	}

	p := &pool{git: git, opts: opts, listen: listen, hosts: map[string]*hostGate{}}
	results := make([]Result, len(jobs))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(opts.Workers, max(len(jobs), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				results[i] = p.syncOne(ctx, jobs[i])
			}
		}()
	}
feed:
	for i := range jobs {
		if ctx.Err() != nil {
			break
		}
		if opts.Gate != nil && opts.Gate(ctx) != nil {
			break
		}
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()
	return results
}

type pool struct {
	git    *gitx.Runner
	opts   Options
	listen func(Event)

	mu    sync.Mutex // guards hosts and serialises listen
	hosts map[string]*hostGate
}

func (p *pool) emit(e Event) {
	if p.listen == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listen(e)
}

func (p *pool) host(name string) *hostGate {
	p.mu.Lock()
	defer p.mu.Unlock()
	g, ok := p.hosts[name]
	if !ok {
		limit := p.opts.Workers
		if n := p.opts.PerHostLimit[name]; n > 0 {
			limit = min(n, limit)
		}
		g = newHostGate(limit)
		p.hosts[name] = g
	}
	return g
}

// throttlePause is how long no new repo of a host starts after the host
// rate limits a request, in steps of the retry delay.
const throttlePause = 4

func (p *pool) syncOne(ctx context.Context, job Job) (res Result) {
	res = Result{Repo: job.Repo, Started: time.Now()}
	p.emit(Event{Kind: RepoStarted, Repo: job.Repo})
	defer func() {
		// A bug in one repo's pipeline must not stop the run (PRD §9).
		if v := recover(); v != nil {
			err := &core.Error{Category: core.CatInternal, Message: "internal error (please report it)",
				Detail: fmt.Sprintf("%v\n%s", v, debug.Stack())}
			res.Outcome, res.Status, res.Reason, res.Category, res.Err = Failed, StatusFailed, err.Message, string(err.Category), err
		}
		res.Finished = time.Now()
		p.emit(Event{Kind: RepoFinished, Repo: job.Repo, Result: &res})
	}()

	h := p.host(job.Repo.Host)
	if h.enter(ctx) != nil {
		return res // never started: no outcome, nothing recorded
	}
	limited := false
	defer func() { h.leave(limited) }()
	if h.down() {
		res.Outcome, res.Status, res.Category = Failed, StatusFailed, string(core.CatNetwork)
		res.Reason = "skipped because " + job.Repo.Host + " could not be reached for several repos in a row"
		return res
	}

	// A started repo runs to the end of its pipeline even after Ctrl+C:
	// killing git mid-update could leave lock files or a half-moved branch.
	// Its own timeout still bounds it, and a second Ctrl+C exits at once.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.opts.Timeout)
	defer cancel()
	s := &repoSync{git: p.git, dir: job.Dir, opts: &p.opts, res: &res, stop: ctx, hold: job.Hold, trusted: job.Trusted}
	s.phase = func(name string) { p.emit(Event{Kind: PhaseChanged, Repo: job.Repo, Phase: name}) }
	s.limited = func() {
		limited = true
		h.limited(throttlePause * p.opts.RetryDelay)
	}
	s.fetch = func(ctx context.Context, args ...string) error {
		return s.withRetry(ctx, func(ctx context.Context) error {
			_, err := p.git.Run(ctx, job.Dir, args...)
			return err
		})
	}
	s.run(rctx)
	h.note(res)
	return res
}

// down is true once breakAfter repos in a row failed to reach the host.
func (g *hostGate) down() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.failures >= breakAfter
}

func (g *hostGate) note(res Result) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case res.Category == string(core.CatNetwork):
		g.failures++
	case res.Outcome == Updated || res.Outcome == Unchanged:
		g.failures = 0
	}
}

// withRetry runs op, retrying network, timeout and rate-limit errors with
// exponential backoff and jitter (PRD §9.4). Other errors fail at once. A
// rate limit also slows the whole host down, see hostGate.
func (s *repoSync) withRetry(ctx context.Context, op func(context.Context) error) error {
	delay := s.opts.RetryDelay
	for attempt := 0; ; attempt++ {
		s.res.Attempts++
		err := op(ctx)
		if core.CategoryOf(err) == core.CatRateLimited && s.limited != nil {
			s.limited()
		}
		if err == nil || attempt >= s.opts.Retries || !retryable(core.CategoryOf(err)) || s.stop.Err() != nil {
			return err
		}
		wait := delay + rand.N(delay)
		delay *= 2
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return err
		case <-s.stop.Done():
			return err
		}
	}
}

func retryable(c core.Category) bool {
	return c == core.CatNetwork || c == core.CatTimeout || c == core.CatRateLimited
}

package engine

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/gitx"
	"github.com/TTox-Tech/chitragit/internal/provider"
	"github.com/TTox-Tech/chitragit/internal/store"
	"github.com/TTox-Tech/chitragit/internal/syncer"
)

// SyncRequest selects repos and says how to sync them.
type SyncRequest struct {
	Root string
	Only string   // glob on the repo path, e.g. "torvalds/*"; empty = all
	IDs  []string // if set, only these repos (a selection made in the TUI)
	// OnInterrupted decides what happens when the last sync did not finish:
	// "resume" syncs only the repos it had not done yet, "fresh" starts over.
	OnInterrupted string
	Options       syncer.Options
	Listen        func(syncer.Event)
	// Planned, if set, is told how many repos the run will sync, before
	// the first one starts.
	Planned func(total int)

	// Providers enables API features: smart skip and rescue detection.
	// Nil means plain fetches only, and rescues only for plain URLs.
	Providers *provider.Registry
	SmartSkip bool
	Guardian  GuardianOptions
	// Baseline, if set, judges repos already on disk that have no Shield
	// verdict yet before the sync starts (CG-42.17). Held repos are held
	// whether or not it is set.
	Baseline *ShieldOptions
}

// SyncReport summarises a run.
type SyncReport struct {
	RunID       int64           `json:"run_id"`
	ResumedFrom int64           `json:"resumed_from,omitempty"` // the interrupted run this one continued
	Mode        string          `json:"mode"`
	Interrupted bool            `json:"interrupted"`
	Counts      map[string]int  `json:"counts"`
	SmartSkips  int             `json:"smart_skipped"` // unchanged repos the API vouched for, not fetched
	Rescued     []Rescue        `json:"rescued,omitempty"`
	Moved       []Move          `json:"moved,omitempty"`
	Warnings    []string        `json:"warnings,omitempty"`
	Baseline    *BaselineReport `json:"baseline,omitempty"`
	Results     []syncer.Result `json:"-"`
	Duration    time.Duration   `json:"-"`
}

// Sync updates every selected repo and records each result as soon as it
// finishes, so an interrupted run keeps everything already done.
func Sync(ctx context.Context, req SyncRequest, git *gitx.Runner, st *store.Store) (*SyncReport, error) {
	if req.Only != "" {
		if _, err := path.Match(req.Only, ""); err != nil {
			return nil, &core.Error{Category: core.CatConfig, Message: "invalid --only pattern " + req.Only, Err: err}
		}
	}
	repos, err := st.Repos(ctx)
	if err != nil {
		return nil, err
	}
	mode := req.Options.Mode
	var resume map[string]bool
	var resumedFrom int64
	if mode != "dry-run" {
		last, err := st.LastUnfinishedRun(ctx)
		if err != nil {
			return nil, err
		}
		if last != nil {
			state := "discarded"
			if req.OnInterrupted == "resume" {
				state, resumedFrom, resume = "resumed", last.ID, map[string]bool{}
				for _, id := range last.Pending {
					resume[id] = true
				}
			}
			if err := st.SetRunState(ctx, last.ID, state); err != nil {
				return nil, err
			}
		}
	}
	var only map[string]bool
	if len(req.IDs) > 0 && resume == nil {
		only = map[string]bool{}
		for _, id := range req.IDs {
			only[id] = true
		}
	}
	var policy ShieldPolicy
	if req.Baseline != nil {
		policy = req.Baseline.Policy
	}
	decisions, err := Decisions(ctx, st, repos, policy)
	if err != nil {
		return nil, err
	}
	var baseline *BaselineReport
	if req.Baseline != nil && mode != "dry-run" {
		// The policy already decided on allowed and denied repos.
		judge := make([]core.Repo, 0, len(repos))
		for _, r := range repos {
			if decisions[r.ID] == "" {
				judge = append(judge, r)
			}
		}
		if baseline, err = Baseline(ctx, req.Root, judge, req.Baseline, git, st); err != nil {
			return nil, err
		}
	}
	holds, err := Holds(ctx, st, decisions)
	if err != nil {
		return nil, err
	}
	var jobs []syncer.Job
	var ids []string
	for _, r := range repos {
		if r.Missing || (resume != nil && !resume[r.ID]) || (only != nil && !only[r.ID]) {
			continue
		}
		if req.Only != "" && resume == nil {
			if ok, _ := path.Match(req.Only, r.Path); !ok {
				continue
			}
		}
		jobs = append(jobs, syncer.Job{Repo: r, Dir: filepath.Join(req.Root, filepath.FromSlash(r.Path)), Hold: holds[r.ID],
			Trusted: decisions[r.ID] == PolicyAllow})
		ids = append(ids, r.ID)
	}

	// A dry run changes nothing, so it leaves no journal to resume.
	var runID int64
	if mode != "dry-run" {
		host, _ := os.Hostname()
		if runID, err = st.StartRun(ctx, "sync", mode, ids, os.Getpid(), host); err != nil {
			return nil, err
		}
	}

	// The database must record results even after Ctrl+C.
	dbctx := context.WithoutCancel(ctx)
	var recordErr error
	listen := func(e syncer.Event) {
		if e.Kind == syncer.RepoFinished && e.Result.Outcome != "" && mode != "dry-run" {
			if err := st.RecordItem(dbctx, runID, item(e.Result)); err != nil && recordErr == nil {
				recordErr = err
			}
			// A held repo's block is in the ledger once, from the baseline.
			if e.Result.Category == string(core.CatBlocked) && holds[e.Result.Repo.ID] == "" {
				_ = st.AddEvent(dbctx, e.Result.Repo.ID, EventShieldBlocked, map[string]any{
					"message": e.Result.Reason, "repo": e.Result.Repo.Path, "run": runID,
				})
			}
		}
		if req.Listen != nil {
			req.Listen(e)
		}
	}

	if req.Planned != nil {
		req.Planned(len(jobs))
	}
	start := time.Now()
	report := &SyncReport{RunID: runID, ResumedFrom: resumedFrom, Mode: mode, Counts: map[string]int{}, Baseline: baseline}
	if baseline != nil {
		for _, f := range baseline.Failed {
			report.Warnings = append(report.Warnings, "KodeKavach could not judge "+f+"; it is tried again next sync")
		}
	}

	// Smart skip: repos the API says are unchanged are recorded as such
	// without a fetch.
	var results []syncer.Result
	if req.SmartSkip && req.Providers != nil && mode != "dry-run" {
		skip, answers, warnings := smartSkip(ctx, git, req.Providers, st, jobs)
		report.Warnings = append(report.Warnings, warnings...)
		meta := make(map[string]core.RepoMeta, len(answers))
		for id, h := range answers {
			_ = st.SetArchivedUpstream(dbctx, id, h.Archived)
			meta[id] = h.Meta
		}
		if err := st.SetRepoMeta(dbctx, meta); err != nil {
			report.Warnings = append(report.Warnings, core.Message(err))
		}
		rest := jobs[:0:0]
		for i, j := range jobs {
			if !skip[i] || j.Hold != "" { // a held repo keeps its blocked status
				rest = append(rest, j)
				continue
			}
			now := time.Now()
			r := syncer.Result{Repo: j.Repo, Outcome: syncer.Unchanged, Status: syncer.StatusOK, Smart: true, Started: now, Finished: now}
			listen(syncer.Event{Kind: syncer.RepoStarted, Repo: j.Repo})
			listen(syncer.Event{Kind: syncer.RepoFinished, Repo: j.Repo, Result: &r})
			results = append(results, r)
			report.SmartSkips++
		}
		jobs = rest
	}
	results = append(results, syncer.Run(ctx, git, jobs, req.Options, listen)...)

	// Guardian: find out why repos failed; follow renames, count rescues.
	if runID != 0 && ctx.Err() == nil {
		g := &guard{git: git, st: st, reg: req.Providers, opts: req.Guardian, run: runID, down: map[string]bool{}}
		byID := map[string]syncer.Job{}
		for _, j := range jobs {
			byID[j.Repo.ID] = j
		}
		g.check(dbctx, results, byID)
		if len(g.resync) > 0 {
			again := syncer.Run(ctx, git, g.resync, req.Options, listen)
			retried := map[string]syncer.Result{}
			for _, r := range again {
				retried[r.Repo.ID] = r
			}
			for i, r := range results {
				if a, ok := retried[r.Repo.ID]; ok && a.Outcome != "" {
					results[i] = a
				}
			}
		}
		report.Rescued, report.Moved, report.Warnings = g.rescued, g.moved, append(report.Warnings, g.warnings...)
	}

	report.Interrupted, report.Duration = ctx.Err() != nil, time.Since(start)
	for _, r := range results {
		if r.Outcome != "" {
			report.Results = append(report.Results, r)
			report.Counts[r.Outcome]++
		}
	}
	state := "finished"
	if report.Interrupted {
		state = "interrupted"
	}
	if runID != 0 {
		if err := st.FinishRun(dbctx, runID, state, report.Counts); err != nil {
			return report, err
		}
	}
	return report, recordErr
}

func item(r *syncer.Result) store.RunItem {
	it := store.RunItem{
		RepoID: r.Repo.ID, Outcome: r.Outcome, Status: r.Status, Reason: r.Reason, Category: r.Category,
		StartedAt: r.Started.UTC().Format(time.RFC3339Nano), FinishedAt: r.Finished.UTC().Format(time.RFC3339Nano),
		Changes: r.Changes, Before: r.Before, After: r.After,
		Conflict: r.Status == syncer.StatusConflict || r.Status == syncer.StatusResolving, ConflictFiles: r.ConflictFiles,
	}
	if r.Remotes != nil {
		rr := core.Repo{ID: r.Repo.ID, Remotes: r.Remotes}
		setOrigin(&rr)
		it.Remotes = &rr
	}
	return it
}

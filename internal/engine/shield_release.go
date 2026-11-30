package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/gitx"
	"github.com/TTox-Tech/chitragit/internal/provider"
	"github.com/TTox-Tech/chitragit/internal/store"
)

// Ledger events of the user's Shield decisions (CG-42.9).
const (
	EventShieldPolicy   = "shield_policy"
	EventShieldReleased = "shield_released"
)

// Quarantined is one blocked clone kept in the quarantine folder.
type Quarantined struct {
	Dir      string        `json:"dir"`
	Repo     string        `json:"repo"`
	URL      string        `json:"url"`
	Commit   string        `json:"commit,omitempty"`
	Findings int           `json:"findings"`
	Report   *ShieldReport `json:"-"`
	host     string
}

// Quarantine lists the blocked clones in dir (<host>/<owner>/<repo>.git,
// each with its report), sorted by folder. A missing folder is empty.
func Quarantine(dir string) ([]Quarantined, error) {
	var out []Quarantined
	if dir == "" {
		return nil, nil
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*", "*", "*.git"))
	if err != nil {
		return nil, err
	}
	for _, m := range matches {
		b, err := os.ReadFile(filepath.Join(m, shieldReportFile))
		if err != nil {
			continue // not one of ours
		}
		var rep ShieldReport
		if json.Unmarshal(b, &rep) != nil {
			continue
		}
		host := filepath.Base(filepath.Dir(filepath.Dir(m)))
		out = append(out, Quarantined{Dir: m, Repo: rep.Repo, URL: rep.URL, Commit: rep.Commit,
			Findings: len(rep.Findings), Report: &rep, host: host})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

// FindQuarantined finds one blocked clone by its folder, host/owner/repo
// or owner/repo.
func FindQuarantined(dir, query string) (*Quarantined, error) {
	all, err := Quarantine(dir)
	if err != nil {
		return nil, &core.Error{Category: core.CatDisk, Message: "cannot read the quarantine", Err: err}
	}
	q := strings.Trim(strings.ReplaceAll(query, "\\", "/"), "/")
	var hits []*Quarantined
	for i := range all {
		e := &all[i]
		if abs, err := filepath.Abs(query); err == nil && abs == e.Dir ||
			strings.EqualFold(q, e.Repo) || strings.EqualFold(q, e.host+"/"+e.Repo) {
			hits = append(hits, e)
		}
	}
	switch len(hits) {
	case 0:
		return nil, &core.Error{Category: core.CatConfig, Message: "nothing in the quarantine matches \"" + query + "\"",
			Hint: "see `chitragit shield status`"}
	case 1:
		return hits[0], nil
	}
	dirs := make([]string, 0, len(hits))
	for _, h := range hits {
		dirs = append(dirs, h.Dir)
	}
	return nil, &core.Error{Category: core.CatConfig, Message: "\"" + query + "\" matches more than one blocked clone",
		Detail: strings.Join(dirs, "\n"), Hint: "give its folder"}
}

// Release moves a blocked clone from the quarantine into the archive at
// its layout path and checks it out. The user has read the report. It
// returns the archive path; the caller scans it, then calls MarkReleased.
// Every object moves along, so nothing is lost; on a failure the clone is
// put back in the quarantine.
func Release(ctx context.Context, e *Quarantined, opts CloneOptions, git *gitx.Runner, st *store.Store) (string, error) {
	c, err := newCloner(ctx, opts, git, st)
	if err != nil {
		return "", err
	}
	owner, name := path.Split(e.Repo)
	r := provider.Repo{Host: e.host, Owner: strings.TrimSuffix(owner, "/"), Name: name, CloneURL: e.URL}
	if p := provider.Parse(e.URL); p.Host != "" && p.Name != "" {
		r.Host, r.Owner, r.Name = p.Host, p.Owner, p.Name
	}
	rel, err := c.pathFor(r)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(opts.Root, filepath.FromSlash(rel))
	if _, err := os.Lstat(dest); err == nil || c.paths[strings.ToLower(rel)] {
		return "", &core.Error{Category: core.CatConfig, Message: rel + " is already in the archive",
			Hint: "move it away first; the blocked clone stays in " + e.Dir}
	}
	if err := os.MkdirAll(opts.TmpDir, 0o700); err != nil {
		return "", &core.Error{Category: core.CatPermission, Message: "cannot create " + opts.TmpDir, Err: err}
	}
	tmp := filepath.Join(opts.TmpDir, "clone-"+uuid.NewString())
	if err := os.Mkdir(tmp, 0o700); err != nil {
		return "", &core.Error{Category: core.CatDisk, Message: "cannot create " + tmp, Err: err}
	}
	gitDir := filepath.Join(tmp, ".git")
	undo := func() {
		if _, err := os.Lstat(e.Dir); errors.Is(err, fs.ErrNotExist) {
			_ = moveDir(gitDir, e.Dir)
			_, _ = git.Run(context.WithoutCancel(ctx), e.Dir, "config", "--file", "config", "core.bare", "true")
		}
		_ = os.RemoveAll(tmp)
	}
	if err := moveDir(e.Dir, gitDir); err != nil {
		_ = os.RemoveAll(tmp)
		return "", &core.Error{Category: core.CatDisk, Message: "cannot move the blocked clone out of the quarantine", Err: err}
	}
	if _, err := os.Lstat(e.Dir); err == nil {
		_ = os.RemoveAll(e.Dir) // moveDir copied it across disks
	}
	if _, err := git.Run(ctx, gitDir, "config", "--file", "config", "core.bare", "false"); err != nil {
		undo()
		return "", err
	}
	if err := checkout(ctx, git, tmp); err != nil {
		undo()
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		undo()
		return "", &core.Error{Category: core.CatPermission, Message: "cannot create " + filepath.Dir(dest), Err: err}
	}
	if err := os.Rename(tmp, dest); err != nil {
		undo()
		return "", &core.Error{Category: core.CatDisk, Message: "cannot move the released clone into place", Err: err}
	}
	return rel, nil
}

// MarkReleased records that the user let the blocked clone at rel in: its
// verdict becomes "released", so it is not held for what was found. Later
// updates are still judged. The release goes to the ledger.
func MarkReleased(ctx context.Context, st *store.Store, rel string, e *Quarantined) error {
	r, err := st.FindRepo(ctx, rel)
	if err != nil {
		return err
	}
	return st.ReleaseShield(ctx, r.ID, e.Commit, EventShieldReleased, map[string]any{
		"message": "released " + e.Repo + " from the KodeKavach quarantine into " + rel,
		"repo":    rel, "from": e.Dir, "commit": e.Commit, "findings": e.Findings,
	})
}

// SetShieldDecision saves the user's allow or deny for one repo, or
// removes it when decision is "", with a ledger event.
func SetShieldDecision(ctx context.Context, st *store.Store, r core.Repo, decision, reason string) error {
	msg := "removed the KodeKavach Shield decision for " + r.Path
	if decision != "" {
		msg = "KodeKavach Shield will " + decision + " " + r.Path
	}
	return st.SetShieldOverride(ctx, store.ShieldOverride{RepoID: r.ID, Decision: decision, Reason: reason}, EventShieldPolicy,
		map[string]any{"message": msg, "repo": r.Path, "decision": decision, "reason": reason})
}

// ShieldState is what `shield status` shows.
type ShieldState struct {
	Allow      []string         `json:"allow"`
	Deny       []string         `json:"deny"`
	Overrides  []ShieldOverride `json:"overrides"`
	Held       []HeldRepo       `json:"held"`
	Quarantine []Quarantined    `json:"quarantine"`
}

// ShieldOverride is one repo's allow or deny, with its path.
type ShieldOverride struct {
	Path string `json:"path"`
	store.ShieldOverride
}

// HeldRepo is a repo on disk that syncs hold back.
type HeldRepo struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// ShieldStatus gathers the policy, the overrides, the held repos and the
// quarantine.
func ShieldStatus(ctx context.Context, st *store.Store, policy ShieldPolicy, quarantine string) (*ShieldState, error) {
	repos, err := st.Repos(ctx)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]string, len(repos))
	for _, r := range repos {
		paths[r.ID] = r.Path
	}
	out := &ShieldState{Allow: nonNil(policy.Allow), Deny: nonNil(policy.Deny), Overrides: []ShieldOverride{}, Held: []HeldRepo{}}
	overrides, err := st.ShieldOverrides(ctx)
	if err != nil {
		return nil, err
	}
	for id, o := range overrides {
		out.Overrides = append(out.Overrides, ShieldOverride{Path: paths[id], ShieldOverride: o})
	}
	sort.Slice(out.Overrides, func(i, j int) bool { return out.Overrides[i].Path < out.Overrides[j].Path })
	decisions, err := Decisions(ctx, st, repos, policy)
	if err != nil {
		return nil, err
	}
	holds, err := Holds(ctx, st, decisions)
	if err != nil {
		return nil, err
	}
	for id, why := range holds {
		if p, ok := paths[id]; ok {
			out.Held = append(out.Held, HeldRepo{Path: p, Reason: why})
		}
	}
	sort.Slice(out.Held, func(i, j int) bool { return out.Held[i].Path < out.Held[j].Path })
	if out.Quarantine, err = Quarantine(quarantine); err != nil {
		return nil, &core.Error{Category: core.CatDisk, Message: "cannot read the quarantine", Err: err}
	}
	if out.Quarantine == nil {
		out.Quarantine = []Quarantined{}
	}
	return out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

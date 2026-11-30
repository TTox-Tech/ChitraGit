package store

import (
	"context"
	"database/sql"
	"errors"
)

// ShieldVerdict is KodeKavach Shield's judgement of one repo's HEAD
// (CG-42.17). Verdict "block" holds the repo on later syncs.
type ShieldVerdict struct {
	RepoID   string `json:"repo_id"`
	Commit   string `json:"commit"`
	Verdict  string `json:"verdict"`
	Findings int    `json:"findings"`
	Reason   string `json:"reason"`
	Report   string `json:"report"` // JSON list of findings
	At       string `json:"at"`
}

// ShieldVerdicts returns every repo's verdict by repo id.
func (s *Store) ShieldVerdicts(ctx context.Context) (map[string]ShieldVerdict, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT repo_id, commit_sha, verdict, findings, reason, report, at FROM shield_verdicts`)
	if err != nil {
		return nil, dbError("cannot read Shield verdicts", err)
	}
	defer rows.Close()
	out := map[string]ShieldVerdict{}
	for rows.Next() {
		var v ShieldVerdict
		if err := rows.Scan(&v.RepoID, &v.Commit, &v.Verdict, &v.Findings, &v.Reason, &v.Report, &v.At); err != nil {
			return nil, dbError("cannot read Shield verdicts", err)
		}
		out[v.RepoID] = v
	}
	if err := rows.Err(); err != nil {
		return nil, dbError("cannot read Shield verdicts", err)
	}
	return out, nil
}

// ShieldVerdictOf returns one repo's verdict, or nil.
func (s *Store) ShieldVerdictOf(ctx context.Context, repoID string) (*ShieldVerdict, error) {
	v := ShieldVerdict{RepoID: repoID}
	err := s.DB.QueryRowContext(ctx, `SELECT commit_sha, verdict, findings, reason, report, at FROM shield_verdicts WHERE repo_id = ?`,
		repoID).Scan(&v.Commit, &v.Verdict, &v.Findings, &v.Reason, &v.Report, &v.At)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dbError("cannot read a Shield verdict", err)
	}
	return &v, nil
}

// SetShieldVerdict saves a repo's verdict. A block also marks the repo
// blocked with the reason and adds event (with payload) to the ledger, in
// the same transaction, so a verdict is never saved without its trace.
func (s *Store) SetShieldVerdict(ctx context.Context, v ShieldVerdict, event string, payload any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return dbError("cannot save a Shield verdict", err)
	}
	defer func() { _ = tx.Rollback() }()
	if v.At == "" {
		v.At = Now()
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO shield_verdicts(repo_id, commit_sha, verdict, findings, reason, report, at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(repo_id) DO UPDATE SET commit_sha = excluded.commit_sha, verdict = excluded.verdict,
			findings = excluded.findings, reason = excluded.reason, report = excluded.report, at = excluded.at`,
		v.RepoID, v.Commit, v.Verdict, v.Findings, v.Reason, v.Report, v.At); err != nil {
		return dbError("cannot save a Shield verdict", err)
	}
	if v.Verdict == "block" {
		if _, err := tx.ExecContext(ctx, `UPDATE repos SET status = 'blocked', status_reason = ? WHERE id = ?`, v.Reason, v.RepoID); err != nil {
			return dbError("cannot save a Shield verdict", err)
		}
	}
	if event != "" {
		if err := addEvent(ctx, tx, v.RepoID, event, payload); err != nil {
			return err
		}
	}
	if err := s.commit(ctx, tx); err != nil {
		return dbError("cannot save a Shield verdict", err)
	}
	return nil
}

// ShieldOverride is the user's own Shield decision for one repo (CG-42.9).
type ShieldOverride struct {
	RepoID   string `json:"repo_id"`
	Decision string `json:"decision"` // allow | deny
	Reason   string `json:"reason,omitempty"`
	At       string `json:"at"`
}

// ShieldOverrides returns every repo's override by repo id.
func (s *Store) ShieldOverrides(ctx context.Context) (map[string]ShieldOverride, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT repo_id, decision, reason, at FROM shield_overrides`)
	if err != nil {
		return nil, dbError("cannot read Shield overrides", err)
	}
	defer rows.Close()
	out := map[string]ShieldOverride{}
	for rows.Next() {
		var o ShieldOverride
		if err := rows.Scan(&o.RepoID, &o.Decision, &o.Reason, &o.At); err != nil {
			return nil, dbError("cannot read Shield overrides", err)
		}
		out[o.RepoID] = o
	}
	if err := rows.Err(); err != nil {
		return nil, dbError("cannot read Shield overrides", err)
	}
	return out, nil
}

// SetShieldOverride saves a repo's override, or removes it when Decision
// is "", and adds event to the ledger in the same transaction.
func (s *Store) SetShieldOverride(ctx context.Context, o ShieldOverride, event string, payload any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return dbError("cannot save a Shield override", err)
	}
	defer func() { _ = tx.Rollback() }()
	if o.At == "" {
		o.At = Now()
	}
	if o.Decision == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM shield_overrides WHERE repo_id = ?`, o.RepoID)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO shield_overrides(repo_id, decision, reason, at) VALUES (?, ?, ?, ?)
			ON CONFLICT(repo_id) DO UPDATE SET decision = excluded.decision, reason = excluded.reason, at = excluded.at`,
			o.RepoID, o.Decision, o.Reason, o.At)
	}
	if err != nil {
		return dbError("cannot save a Shield override", err)
	}
	if err := addEvent(ctx, tx, o.RepoID, event, payload); err != nil {
		return err
	}
	if err := s.commit(ctx, tx); err != nil {
		return dbError("cannot save a Shield override", err)
	}
	return nil
}

// ReleaseShield lifts a repo's block at commit: its verdict becomes
// "released", so the baseline scan leaves that HEAD alone and syncs move
// its branches again. A blocked status is cleared until the next sync. The
// event goes to the ledger in the same transaction.
func (s *Store) ReleaseShield(ctx context.Context, repoID, commit, event string, payload any) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return dbError("cannot release a repo", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO shield_verdicts(repo_id, commit_sha, verdict, findings, reason, report, at)
		VALUES (?, ?, 'released', 0, '', '[]', ?)
		ON CONFLICT(repo_id) DO UPDATE SET commit_sha = excluded.commit_sha, verdict = 'released', at = excluded.at`,
		repoID, commit, Now()); err != nil {
		return dbError("cannot release a repo", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE repos SET status = 'unknown', status_reason = NULL
		WHERE id = ? AND status = 'blocked'`, repoID); err != nil {
		return dbError("cannot release a repo", err)
	}
	if err := addEvent(ctx, tx, repoID, event, payload); err != nil {
		return err
	}
	if err := s.commit(ctx, tx); err != nil {
		return dbError("cannot release a repo", err)
	}
	return nil
}

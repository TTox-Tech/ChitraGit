package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/TTox-Tech/chitragit/internal/core"
	"github.com/TTox-Tech/chitragit/internal/engine"
	"github.com/TTox-Tech/chitragit/internal/frontend"
	"github.com/TTox-Tech/chitragit/internal/i18n"
)

func (a *app) shieldCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "shield",
		Short: "KodeKavach Shield: judge repos before their files reach your disk",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "check <url | provider:owner/repo>",
		Short: "Judge a repo from its provider's API, without cloning it",
		Long: "Reads the file list and the files that matter (workflows, agent files, editor tasks,\n" +
			".gitmodules, programs) of the repo's default branch through the GitHub, GitLab or\n" +
			"Gitea API and runs Shield's checks on them. Nothing is cloned or written.\n\n" +
			"Exit 6 means a clone would be blocked. When the API cannot answer in full (a host\n" +
			"with no API, a tree too large for it, a rate limit), the exit is 1: a clone is then\n" +
			"judged from its own objects instead. `clone` and `follow` run this check first.",
		Args: argsN(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cfg, warnings, err := a.loadConfigHere()
			if err != nil {
				return err
			}
			a.printWarnings(warnings)
			opts, err := frontend.ShieldOptions(cfg)
			if err != nil {
				return err
			}
			rep, err := engine.PreCheck(ctx, args[0], frontend.Registry(ctx, cfg), opts)
			var skip *engine.PreCheckSkipped
			if errors.As(err, &skip) {
				if a.jsonOut {
					if jerr := a.printJSON(map[string]string{"schema": jsonSchema, "verdict": "unknown", "reason": skip.Reason}); jerr != nil {
						return jerr
					}
				} else {
					a.warn(i18n.T("shield.skipped", "reason", skip.Reason))
				}
				return &silentError{code: core.ExitPartial}
			}
			if err != nil {
				return err
			}
			if a.jsonOut {
				if err := a.printJSON(struct {
					Schema string `json:"schema"`
					*engine.ShieldReport
				}{jsonSchema, rep}); err != nil {
					return err
				}
			} else {
				a.printShieldReport(rep)
			}
			if rep.Verdict == engine.VerdictBlock {
				return &silentError{code: core.ExitBlocked}
			}
			return nil
		},
	})
	cmd.AddCommand(a.shieldDecideCmd(engine.PolicyAllow), a.shieldDecideCmd(engine.PolicyDeny),
		a.shieldReleaseCmd(), a.shieldStatusCmd())
	return cmd
}

// shieldDecideCmd is `shield allow` or `shield deny` on one repo of the
// archive. To allow or deny repos not cloned yet, use `[shield]` in config.
func (a *app) shieldDecideCmd(decision string) *cobra.Command {
	var reason string
	var undo bool
	short, long := "Trust a repo: sync it without Shield's checks, even when it is held",
		"Shield stops judging this repo's updates, and a repo it held syncs again. The\n"+
			"decision is saved in the archive and wins over `[shield] allow/deny` in config.\n"+
			"For repos you have not cloned yet, use `[shield] allow` instead."
	if decision == engine.PolicyDeny {
		short, long = "Hold a repo: fetch it, but never move its branches or change its files",
			"Its updates are still downloaded, so nothing is lost, but no branch moves and no\n"+
				"file changes until you take the decision back with --undo. The decision is saved\n"+
				"in the archive and wins over `[shield]` in config. To stop repos being cloned at\n"+
				"all, use `[shield] deny`."
	}
	cmd := &cobra.Command{
		Use:   decision + " <repo>",
		Short: short,
		Long:  long + "\n\nEvery decision is written to the ledger.",
		Args:  argsN(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			s, err := a.open(ctx, "", false)
			if err != nil {
				return err
			}
			defer s.Close()
			r, err := s.St.FindRepo(ctx, args[0])
			if err != nil {
				return err
			}
			d := decision
			if undo {
				d, reason = "", ""
			}
			if err := engine.SetShieldDecision(ctx, s.St, r, d, reason); err != nil {
				return err
			}
			if a.jsonOut {
				return a.printJSON(map[string]string{"schema": jsonSchema, "repo": r.Path, "decision": d})
			}
			key := "shield." + decision + "_done"
			if undo {
				key = "shield.undo_done"
			}
			fmt.Fprintln(a.out, a.styles.OK.Render(a.icon(iconOK))+a.styles.Text.Render(i18n.T(key, "repo", r.Path)))
			return nil
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why, kept with the decision and in the ledger")
	cmd.Flags().BoolVar(&undo, "undo", false, "take the decision back; the repo follows `[shield]` in config again")
	return cmd
}

func (a *app) shieldReleaseCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "release <owner/repo | host/owner/repo | folder>",
		Short: "Let a blocked clone in: move it from the quarantine into the archive and check it out",
		Long: "Shows the report of a clone Shield blocked, then, once you agree, moves it with\n" +
			"every object into the archive at its layout path and writes its files. What was\n" +
			"found is not held against it; later updates are still judged (use `shield allow`\n" +
			"to trust the repo). The release is written to the ledger.\n\n" +
			"`chitragit shield status` lists what is in the quarantine.",
		Args: argsN(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			q, err := frontend.QuarantineDir()
			if err != nil {
				return err
			}
			e, err := engine.FindQuarantined(q, args[0])
			if err != nil {
				return err
			}
			if !a.jsonOut {
				for _, f := range e.Report.Findings {
					a.printFinding(f)
				}
				fmt.Fprintln(a.out, a.styles.Fail.Render(a.icon(iconFail))+a.styles.Text.Render(i18n.T("shield.quarantined",
					"repo", e.Repo, "commit", shortSHA(e.Commit), "count", e.Findings, "dir", e.Dir)))
			}
			if !yes {
				if a.jsonOut || !term.IsTerminal(int(os.Stdin.Fd())) {
					return &usageError{fmt.Errorf("not released: pass --yes to release without a prompt")}
				}
				fmt.Fprint(a.errOut, i18n.T("shield.release_confirm", "repo", e.Repo, "count", e.Findings))
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if ans := strings.ToLower(strings.TrimSpace(line)); ans != "y" && ans != "yes" {
					return &usageError{fmt.Errorf("not released")}
				}
			}
			s, err := a.open(ctx, "chitragit shield release", true)
			if err != nil {
				return err
			}
			defer s.Close()
			opts, err := s.CloneOptions()
			if err != nil {
				return err
			}
			rel, err := engine.Release(ctx, e, opts, s.Git, s.St)
			if err != nil {
				return err
			}
			if _, err := engine.Scan(ctx, s.Arc.Root, s.ScanOptions(), s.Git, s.St); err != nil {
				return err
			}
			if err := engine.MarkReleased(ctx, s.St, rel, e); err != nil {
				return err
			}
			if a.jsonOut {
				return a.printJSON(map[string]string{"schema": jsonSchema, "path": rel, "commit": e.Commit})
			}
			fmt.Fprintln(a.out, a.styles.OK.Render(a.icon(iconOK))+a.styles.Text.Render(i18n.T("shield.released", "repo", e.Repo, "path", rel)))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "release without asking")
	return cmd
}

func (a *app) shieldStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show Shield's policy, your allow/deny decisions, held repos and the quarantine",
		Args:  argsN(0, 0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			s, err := a.open(ctx, "", false)
			if err != nil {
				return err
			}
			defer s.Close()
			q, err := frontend.QuarantineDir()
			if err != nil {
				return err
			}
			state, err := engine.ShieldStatus(ctx, s.St, frontend.ShieldPolicy(s.Cfg), q)
			if err != nil {
				return err
			}
			if a.jsonOut {
				return a.printJSON(struct {
					Schema string `json:"schema"`
					*engine.ShieldState
				}{jsonSchema, state})
			}
			a.printShieldState(state)
			return nil
		},
	}
}

func (a *app) printShieldState(st *engine.ShieldState) {
	head := func(key string, n int) {
		fmt.Fprintln(a.out, a.styles.Title.Render(i18n.T(key, "count", n)))
	}
	item := func(text, note string) {
		line := "  " + a.styles.Text.Render(text)
		if note != "" {
			line += a.styles.Muted.Render("  " + note)
		}
		fmt.Fprintln(a.out, line)
	}
	head("shield.status_policy", len(st.Allow)+len(st.Deny))
	for _, p := range st.Allow {
		item(p, engine.PolicyAllow)
	}
	for _, p := range st.Deny {
		item(p, engine.PolicyDeny)
	}
	head("shield.status_overrides", len(st.Overrides))
	for _, o := range st.Overrides {
		item(o.Path, strings.TrimSpace(o.Decision+"  "+o.Reason))
	}
	head("shield.status_held", len(st.Held))
	for _, h := range st.Held {
		item(h.Path, h.Reason)
	}
	head("shield.status_quarantine", len(st.Quarantine))
	for _, e := range st.Quarantine {
		item(e.Repo, i18n.T("shield.status_quarantined", "count", e.Findings, "dir", e.Dir))
	}
}

func (a *app) printShieldReport(rep *engine.ShieldReport) {
	for _, f := range rep.Findings {
		a.printFinding(f)
	}
	line := i18n.T("shield.verdict_"+string(rep.Verdict), "repo", rep.Repo, "count", len(rep.Findings), "commit", shortSHA(rep.Commit))
	switch rep.Verdict {
	case engine.VerdictBlock:
		fmt.Fprintln(a.out, a.styles.Fail.Render(a.icon(iconFail))+a.styles.Text.Render(line))
	case engine.VerdictWarn:
		fmt.Fprintln(a.out, a.styles.Warn.Render(a.icon(iconWarn))+a.styles.Text.Render(line))
	default:
		fmt.Fprintln(a.out, a.styles.OK.Render(a.icon(iconOK))+a.styles.Text.Render(line))
	}
}

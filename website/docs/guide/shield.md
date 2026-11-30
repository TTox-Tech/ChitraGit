# KodeKavach Shield

Shield judges a repo's files before they reach your disk. A new clone is fetched without
a checkout and its files are checked from git objects; a sync checks each fetched commit
before a branch moves to it. A clone with a high or critical finding is blocked and kept
in the quarantine, and a sync that would bring one in is held. Nothing is ever deleted.
This page is about the parts you control: which repos Shield trusts, which it refuses,
and how to let a blocked clone in.

## Check a repo before cloning it

```sh
chitragit shield check github:owner/repo
```

On GitHub, GitLab, Gitea, Forgejo and Codeberg this reads the file list and the files that
matter through the API and judges them, without cloning anything. It exits `6` when a
clone would be blocked and `1` when the API cannot answer in full.

## Allow and deny in config

Set the policy in the `[shield]` section of your config (`chitragit config --edit`):

```toml
[shield]
allow = ["github.com/my-org/*"]    # trusted: cloned and synced without Shield's checks
deny  = ["github.com/evil-org/*", "*/crypto-miner"]
```

A pattern is a glob over `host/owner/repo` or `owner/repo`, and case does not matter.
Deny wins when a repo matches both.

- A **denied** repo is never cloned. `clone` and `shield check` refuse it from its name
  alone, before any API call or download; `follow` and `sync` skip it before fetching
  anything of it. The refusal is in the ledger. A denied
  repo already on disk is still fetched on sync, so its history is backed up, but it is
  held: no branch moves and no file changes.
- An **allowed** repo is trusted. It is cloned and checked out, and synced, without
  Shield's checks or size limits, even when Shield held it before.

## Decide for one repo

For a repo already in the archive, you can decide without touching the config:

```sh
chitragit shield allow owner/repo --reason "our own code"
chitragit shield deny owner/repo
chitragit shield deny owner/repo --undo    # follow the config again
```

Your decision wins over `[shield]`. It is kept in the archive and written to the ledger
with its reason.

## Release a blocked clone

A blocked clone is not put in the archive. Every object is kept as a bare repo in the
quarantine (`quarantine/<host>/<owner>/<repo>.git` in the user data folder) with its report
in `kodekavach-report.json`. After you have read the report and decided the repo is safe:

```sh
chitragit shield release owner/repo
```

This prints the findings and asks before it writes anything. Once you agree, the clone is
moved with every object into the archive at its layout path, checked out, and registered.
What was found is not held against it, but later updates are still judged; run `shield
allow` on it to trust it from then on. The release is in the ledger. `--yes` skips the
question, for scripts.

## See where things stand

```sh
chitragit shield status
```

lists the `[shield]` patterns, your decisions, every held repo with the reason, and what is
in the quarantine. `--json` gives the same for scripts.

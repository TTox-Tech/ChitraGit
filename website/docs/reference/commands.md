<!-- Generated from the code by TestReferenceDocs in internal/ui/cli. Do not edit. -->
# Commands

Every command works without the interactive ledger, takes `--json` for scripts and
returns the [exit codes](#exit-codes) below. Run `chitragit <command> --help` for the same text.

## Global flags

| Flag | |
|---|---|
| `--accessible` | screen-reader friendly output: no colour, words instead of symbols |
| `-C, --archive string` | path to the archive (default: search upward from the current folder) |
| `--headless` | never ask questions or start the TUI; sync also writes a log (used by schedules) |
| `--json` | machine-readable JSON output |
| `--no-color` | disable colours |
| `-v, --verbose` | show technical details |

## activity

Show what changed across the archive, newest first.

A timeline built from what past syncs recorded: new commits, branches and tags,
history kept after a force-push, and events like rescues and renames.
It reads only the archive database, so it works offline.

```
chitragit activity [flags]
```

| Flag | |
|---|---|
| `--label string` | only repos with this label |
| `--limit int` | show at most this many entries (default `200`) |
| `--owner string` | only repos of this owner |
| `--repo string` | only this repo |
| `--since string` | only changes newer than this, e.g. 24h or 7d |
| `--type stringSlice` | only these event types, e.g. refs, rescued, renamed |

## alias

Add or remove the short names chit, cg and git-chit.

The short names are links to this same program, so `chit sync` is `chitragit sync`.
`git-chit` lets you type `git chit sync`. A name another program already uses is left alone.

```
chitragit alias
```

## alias add

Add a short name.

```
chitragit alias add <chit|cg|git-chit>
```

## alias ls

List the short names that point at this program.

```
chitragit alias ls
```

## alias rm

Remove a short name (only if it points at this program).

```
chitragit alias rm <chit|cg|git-chit>
```

## audit

Check the archive for leaked secrets, vulnerable dependencies, risky workflows and poisoned agent files (KodeKavach).

KodeKavach reads every repo in the archive and reports leaked secrets such as API
keys, tokens and private keys, in the files and in the whole git history, so a key
that was committed and later deleted is still found. Bare and mirror repos work too.

Checks:  secrets  keys and tokens in all history
         deps     lockfiles at HEAD (go.mod, package-lock.json, yarn.lock, pnpm-lock.yaml,
                  Cargo.lock, poetry.lock, uv.lock, Pipfile.lock, requirements.txt,
                  Gemfile.lock, composer.lock, gradle.lockfile, packages.lock.json,
                  pubspec.lock) matched against the offline OSV database; download it
                  once with `chitragit audit db update`. Upgraded ones are marked fixed.
         actions  GitHub Actions workflows at HEAD: unpinned actions, script injection,
                  pull_request_target checkouts, write-all tokens and more
         agents   AI agent files at HEAD (agent instructions, skills, rules, MCP configs,
                  hook settings): hidden characters, download-and-run, prompt overrides,
                  exfiltration endpoints, auto-approve settings and more
         Problems removed from HEAD since an earlier audit are marked fixed.
zizmor and SkillSpector can also run as an opt-in extra (audit.zizmor, audit.skillspector,
off by default), offline and without the repo's own ignore settings.

The audit only reads. It never changes a repo, never runs a repo's own diff drivers
or hooks, and sends nothing about your repos over the network (the only downloads are
the OSV database, see `audit db`, and a weekly signed rules pack, see `audit rules`). A secret is never stored or printed
in full: findings show a redacted preview such as "ghp_****".

By default only commits added since the last audit are read, so a daily audit of a
large archive stays fast. The first audit reads all history.

History:  incremental (default)  new commits only · full  all history again · head  files at HEAD only
Exit code 5 means an open finding is at least as severe as --fail-on (default: high).

```
chitragit audit [repo…] [flags]
```

Examples:

```sh
chitragit audit
  chitragit audit --only 'torvalds/*' --history full
  chitragit audit --sarif kodekavach.sarif --fail-on critical
  chitragit audit --checks deps
```

| Flag | |
|---|---|
| `--checks string` | comma-separated checks to run: secrets, deps, actions, agents (default from audit.checks) |
| `--fail-on string` | exit with code 5 if an open finding is at least this severe (default from audit.fail_on) |
| `--history string` | head \| incremental \| full (default from audit.history) |
| `--only string` | audit only repos whose path matches this glob, e.g. 'torvalds/*' |
| `--sarif string` | also write the findings to this file as SARIF 2.1.0 |
| `--workers int` | repos audited in parallel (default from audit.workers) |

## audit db

Manage the offline vulnerability database for the deps check.

The deps check matches the versions pinned in each repo's lockfiles against a local
copy of the OSV database (osv.dev). `audit db update` downloads it, about 300 MB
in total, into ChitraGit's cache folder. The download is the same whatever your
repos hold, so it tells nobody what you depend on; matching happens on this machine.

```
chitragit audit db
```

## audit db status

Show what the vulnerability database holds and how old it is.

```
chitragit audit db status
```

## audit db update

Download or refresh the vulnerability database.

Downloads the OSV export of every ecosystem the deps check reads (Go, npm, PyPI, crates.io, RubyGems, Packagist, Maven, NuGet, Pub)
and indexes it locally. Each ecosystem is replaced in one step only after its download
is complete and its checksum matches, so a failed or interrupted update keeps the
previous data. Run it again any time; unchanged exports are not re-indexed.

```
chitragit audit db update [flags]
```

Examples:

```sh
chitragit audit db update
  chitragit audit db update --ecosystems npm,PyPI
```

| Flag | |
|---|---|
| `--ecosystems string` | only these ecosystems, comma-separated (default: all) |

## audit findings

List what earlier audits found.

Lists stored findings, most severe first, without reading any repo again.

```
chitragit audit findings [repo…] [flags]
```

| Flag | |
|---|---|
| `--check string` | only this check: secrets, deps, actions or agents |
| `--fixed` | include fixed findings (upgraded dependencies, workflow and agent file problems gone from HEAD) |
| `--ignored` | include ignored findings |
| `--only string` | only repos whose path matches this glob |
| `--sarif string` | also write them to this file as SARIF 2.1.0 |
| `--severity string` | only findings at least this severe |

## audit ignore

Accept a finding so it stops being reported.

Marks a finding as accepted, for example a test key that was never real. The
finding is kept and shown with --ignored; `audit unignore` brings it back.

```
chitragit audit ignore <finding-id> [flags]
```

| Flag | |
|---|---|
| `--reason string` | why this finding is safe to ignore (required) |

## audit rules

Show the rules pack the actions and agents checks use.

The actions and agents checks read their agent file names, content patterns and
rule settings from a rules pack. One is built into ChitraGit; `audit rules update`
fetches a newer one from ChitraGit's own GitHub Releases. A downloaded pack is used
only if its Ed25519 signature checks out and it is newer than the built-in one.

```
chitragit audit rules
```

## audit rules update

Download a newer signed rules pack.

Downloads the latest rules pack from ChitraGit's GitHub Releases and installs it
if its signature is valid and it is newer than the pack in use. It sends no data
about your archive. If anything fails, the current pack stays in use.

For a machine without internet, download kodekavach-rules.json and
kodekavach-rules.json.sig elsewhere and use --from with the folder that has them.

```
chitragit audit rules update [flags]
```

Examples:

```sh
chitragit audit rules update
  chitragit audit rules update --from ./usb/kodekavach
```

| Flag | |
|---|---|
| `--from string` | install from this folder instead of downloading |

## audit unignore

Report an ignored finding again.

```
chitragit audit unignore <finding-id>
```

## auth

Log in to GitHub, GitLab or Gitea for private repos, stars and higher API limits.

Tokens are kept in your OS keychain (or, where there is none, in a file only you
can read), never in the archive, config or logs. Git itself keeps using your own
credentials and SSH keys; ChitraGit never puts a token into a remote URL.

Tokens are also read from GH_TOKEN / GITHUB_TOKEN (github.com), GITLAB_TOKEN
(gitlab.com), CODEBERG_TOKEN, GITEA_TOKEN (gitea.com), CHITRAGIT_TOKEN_<HOST>
(e.g. CHITRAGIT_TOKEN_GIT_EXAMPLE_COM) and `gh auth token`.

```
chitragit auth
```

## auth login

Log in and save a token.

```
chitragit auth login <github|gitlab|codeberg|gitea|host> [flags]
```

| Flag | |
|---|---|
| `--with-token` | read a personal access token from standard input |

## auth logout

Forget the saved token.

```
chitragit auth logout <github|gitlab|codeberg|gitea|host>
```

## auth status

Show which servers you are logged in to.

```
chitragit auth status [github|gitlab|codeberg|gitea|host]
```

## blame

Show who last changed each line of a file.

Shows, for each line of a file as committed at <rev> (HEAD when left out), the commit
that last changed it, following renames. The path can also follow a colon: repo@rev:path.

```
chitragit blame <repo>[@<rev>] <path>
```

## bundle

Write a single-file backup (git bundle) of repos' full history.

Bundles go to .chitragit/bundles/<repo path>.bundle. A bundle holds every branch,
tag and ChitraGit safety ref; restore one with `git clone <file>.bundle`.

```
chitragit bundle <repo>... | --rescued [flags]
```

| Flag | |
|---|---|
| `--rescued` | bundle every rescued repo |

## clone

Clone one repo into the archive, using the clone layout.

```
chitragit clone <url | provider:owner/repo>
```

## config

View and change settings.

Settings are layered, later wins:

```text
built-in defaults → user config → archive config → CHITRAGIT_* environment → flags
```

Keys are written as section.key, e.g. sync.workers.

```
chitragit config [flags]
```

| Flag | |
|---|---|
| `-e, --edit` | same as config edit |
| `--get` | accepted for git habit: config <key> already reads |
| `-l, --list` | same as config list |
| `--user` | with <key> <value> or --edit: your personal config instead of the archive's |

## config edit

Open the config file in your editor (archive config, or --user).

```
chitragit config edit [flags]
```

| Flag | |
|---|---|
| `--user` | edit your personal config instead of the archive's |

## config get

Print the effective value of a setting.

```
chitragit config get <key>
```

## config list

Show every setting with its effective value.

```
chitragit config list
```

## config path

Show where config files live.

```
chitragit config path
```

## config set

Change a setting (in the archive config, or --user).

```
chitragit config set <key> <value> [flags]
```

| Flag | |
|---|---|
| `--user` | write to your personal config instead of the archive's |

## config validate

Check config files for mistakes.

```
chitragit config validate
```

## conflicts

List and resolve clashes between your changes and updates.

When your uncommitted changes clash with an update, sync puts the repo back
exactly as it was and lists it here. Resolving applies the update again and
lays the clashes out in the files, for you to settle file by file or hunk by
hunk: keep mine, take theirs (upstream), or keep both.

```text
chitragit conflicts                         list repos with conflicts
chitragit conflicts start <repo>            apply the update, show the clashes
chitragit conflicts show <repo> [file]      files, or one file's hunks
chitragit conflicts resolve <repo> <file> mine|theirs|both [--hunk N]
chitragit conflicts edit <repo> <file>      fix it in your editor
chitragit conflicts finish <repo>           keep the result as uncommitted changes
chitragit conflicts abort <repo>            put the repo back exactly as it was
chitragit conflicts dismiss <repo>          take it off the list, change nothing
```

Nothing is ever lost: your original changes are kept under
refs/chitragit/resolved/, and an aborted session's work under refs/chitragit/aborted/.

```
chitragit conflicts
```

## conflicts abort

Put the repo back exactly as it was before the session.

```
chitragit conflicts abort <repo>
```

## conflicts dismiss

Take a repo off the conflict list without changing it.

```
chitragit conflicts dismiss <repo>
```

## conflicts done

Mark a file resolved after fixing it by hand.

```
chitragit conflicts done <repo> <file>
```

## conflicts edit

Fix a conflicted file in your editor.

```
chitragit conflicts edit <repo> <file>
```

## conflicts finish

End the session; keep the result as uncommitted changes.

```
chitragit conflicts finish <repo>
```

## conflicts resolve

Settle a conflicted file, or one hunk of it with --hunk.

```
chitragit conflicts resolve <repo> <file> <mine|theirs|both> [flags]
```

| Flag | |
|---|---|
| `--hunk int` | settle only this hunk (numbered as `conflicts show` lists them) |

## conflicts show

List the conflicted files, or show one file's hunks.

```
chitragit conflicts show <repo> [file]
```

## conflicts start

Apply the waiting update and lay out the clashes.

```
chitragit conflicts start <repo>
```

## diff

Show what changed between two snapshots, or in the last sync.

With no snapshot, shows what the last sync run (or --run N) changed in every
repo it touched; a repo narrows that to one. With one snapshot, compares it with
the repo's refs now; with two, compares them (both of the same repo, see
`chitragit history <repo>` for IDs). A snapshot can be a name from `tag`: with no
repo, a name compares every repo it was given to. Every changed branch, remote-tracking branch
and tag is listed as added, deleted, forward, back or rewritten, with the commits
it gained and dropped. Commits no ref reaches any more are still kept by the
snapshots, so `chitragit restore` can bring them back. Changes nothing.

```
chitragit diff [snapshot] [snapshot] [repo] [flags]
```

| Flag | |
|---|---|
| `--run int64` | show what this sync run changed (see `chitragit log`) |
| `--stat` | one line per repo, without the refs |

## doctor

Check that your system and archive are ready.

```
chitragit doctor
```

## fav

Mark repositories as favourites (synced first, shown with ★).

```
chitragit fav [repo…] [flags]
```

| Flag | |
|---|---|
| `--only string` | also every repo whose path matches this glob |

## follow

Clone every repo of a user, org or group, now and on every sync.

Sources:

```text
github:torvalds          all repos of a user or org
github:@starred          your starred repos (needs `auth login`)
gitlab:gnome/            a GitLab group, with its subgroups
codeberg:forgejo         Codeberg (Gitea/Forgejo)
gitea@git.example.com:team   a self-hosted server
```

Forks are skipped unless --forks. Repos removed from a source are never deleted
from your archive: they go through the rescue flow instead.

```
chitragit follow <source> [flags]
```

| Flag | |
|---|---|
| `--forks` | also clone forks |
| `--language string` | only repos in this language |
| `--max-size int64` | skip repos larger than this many MB (0 = no limit) |
| `--name string` | only repos whose name matches this glob |
| `--no-archived` | skip repos archived upstream |
| `--no-clone` | only save the source; clone on the next sync |

## health

Show the archive's health: problems, disk usage and recent runs.

Counts the repos that need a look (failing, diverged, dirty, stale…), the
largest repos on disk and the last runs. --card <name> lists the repos behind
one count. --measure first measures every repo's size on disk.

```
chitragit health [flags]
```

| Flag | |
|---|---|
| `--card string` | list the repos behind one count: rescued, failing, conflicts, diverged, rewritten, dirty, stale, never_synced, missing, locked, favourites |
| `--measure` | measure every repo's size on disk first (reads every file) |

## history

Show everything that happened to one repo, newest first.

Every ref a sync created, moved, rewrote or saw deleted upstream, every
snapshot, and events such as a rescue or a rename, in time order. Snapshot
IDs can be passed to `chitragit snapshot show`. Reads only the archive
database, so it works offline.

```
chitragit history <repo> [flags]
```

| Flag | |
|---|---|
| `--limit int` | show at most this many entries (default `200`) |

## init

Set up a folder as a ChitraGit archive.

Creates a .chitragit folder in the archive root. It holds the archive's database,
settings, logs and backups, so the archive stays portable.

```
chitragit init [path]
```

## label

Label repositories with your own words, e.g. work or to-read.

Labels are your own words for repos, e.g. work, fonts, to-read. Filter with `activity --label`.

```
chitragit label
```

## label add

Add labels to repositories.

```
chitragit label add <label[,label…]> [repo…] [flags]
```

| Flag | |
|---|---|
| `--only string` | also every repo whose path matches this glob |

## label ls

List labels in use, or one repo's labels.

```
chitragit label ls [repo]
```

## label rm

Remove labels from repositories.

```
chitragit label rm <label[,label…]> [repo…] [flags]
```

| Flag | |
|---|---|
| `--only string` | also every repo whose path matches this glob |

## lock

Protect a repo: ChitraGit will refuse to delete or move it.

```
chitragit lock <repo>
```

## log

Show the operation ledger: every change made to the archive.

Lists the archive's event log, newest first: syncs, scans, tags, rescues,
bundles, resolved conflicts and every other change ChitraGit made. Each entry
carries a hash of itself and the entry before it, so editing or deleting an
entry breaks the chain. --verify recomputes the chain and fails if it is broken.
As with `git log <path>`, `log <repo>` shows what happened to that repo: the
same as `history <repo>`.

```
chitragit log [repo] [flags]
```

| Flag | |
|---|---|
| `-n, --limit int` | show at most this many entries (default `200`) |
| `--max-count int` | same as --limit (default `200`) |
| `--repo string` | only entries about this repo |
| `--since string` | only entries newer than this, e.g. 24h or 7d |
| `--verify` | recompute the hash chain and fail if it is broken |

## ls

List repositories in the archive.

Lists every repo, sorted by path. --language and --topic use what the forge said
about each repo at the last sync or follow with a token (see `chitragit show`);
repos it said nothing about, such as plain git remotes, never match them.

```
chitragit ls [flags]
```

| Flag | |
|---|---|
| `--language string` | only repos whose main language is this, e.g. go |
| `--only string` | only repos whose path matches this glob |
| `--status string` | only repos with this status, e.g. diverged, failed, missing |
| `--topic string` | only repos with this topic |

## ls-tree

List the files of a repo at a branch, tag or commit.

Lists the files in a folder of a repo as committed, read from the archive and never from
a work tree. <rev> is a branch, tag or commit, HEAD when left out. A folder path lists
what is in it; -r lists everything below.

```
chitragit ls-tree <repo>[@<rev>] [path] [flags]
```

| Flag | |
|---|---|
| `-r, --recursive` | list every file below the folder |

## remote

List, add or remove followed sources (same as sources, follow, unfollow).

```
chitragit remote
```

## remote add

Clone every repo of a user, org or group, now and on every sync.

Sources:

```text
github:torvalds          all repos of a user or org
github:@starred          your starred repos (needs `auth login`)
gitlab:gnome/            a GitLab group, with its subgroups
codeberg:forgejo         Codeberg (Gitea/Forgejo)
gitea@git.example.com:team   a self-hosted server
```

Forks are skipped unless --forks. Repos removed from a source are never deleted
from your archive: they go through the rescue flow instead.

```
chitragit remote add <source> [flags]
```

| Flag | |
|---|---|
| `--forks` | also clone forks |
| `--language string` | only repos in this language |
| `--max-size int64` | skip repos larger than this many MB (0 = no limit) |
| `--name string` | only repos whose name matches this glob |
| `--no-archived` | skip repos archived upstream |
| `--no-clone` | only save the source; clone on the next sync |

## remote remove

Stop following a source (repos already cloned stay).

```
chitragit remote remove <source>
```

Also: `rm`.

## restore

Put a repo's branches and tags back as a snapshot recorded them.

Moves, creates and deletes refs so the repo's branches, remote-tracking
branches and tags equal the snapshot (see `chitragit history <repo>` for IDs).
First the current refs are recorded as a new snapshot, so a restore can itself
be undone. All refs move in one transaction. The checked-out branch moves with
its files and needs a clean working tree; --stash puts uncommitted changes aside
and back, and puts everything back as it was if they clash. --to also takes a
name given with `chitragit tag` or `sync --tag`.

```
chitragit restore <repo> --to <snapshot> [flags]
```

| Flag | |
|---|---|
| `--dry-run` | show what would change and change nothing |
| `--source string` | same as --to, as in git restore --source |
| `--stash` | put uncommitted changes aside and back instead of refusing |
| `--to string` | the snapshot ID or name (from `tag`) to restore (required) |
| `-y, --yes` | restore without asking |

## retention

Remove old snapshots the [retention] policy no longer keeps.

Plans which snapshots to remove under the [retention] settings, and with --apply
removes them and their pins under refs/chitragit/snap/. Without --apply nothing
is changed.

Always kept: the newest snapshot of every repo, every named snapshot, and any
snapshot that holds a commit or tag nothing else reaches, such as history a
force-push removed upstream. Retention never makes a commit unreachable, so git
gc can only drop objects that a branch, a tag or a kept snapshot still covers.

It also removes half-written bundle files (*.bundle.tmp-*) that an interrupted
bundle run left behind. Finished bundles are never touched.

```
chitragit retention [flags]
```

Also: `gc`.

Examples:

```sh
chitragit retention            # show what would be removed
  chitragit retention --apply    # remove it
```

| Flag | |
|---|---|
| `--all` | also list the snapshots that are kept, with why |
| `--apply` | remove the snapshots and pins (without it, only show the plan) |

## scan

Find every repository in the archive.

Walks the archive folder and records every repository it finds: normal clones,
bare/mirror clones, linked worktrees and repos nested inside other repos.
Each repo gets a stable ID saved in its own git config (chitragit.id), so a
moved or renamed folder keeps its history. Folders that disappeared are marked
missing; nothing is ever deleted. A rescan reads only folders that changed since
the last one; --full reads every folder.

```
chitragit scan [flags]
```

| Flag | |
|---|---|
| `--full` | read every folder, not only those changed since the last scan |

## schedule

Run sync automatically every day or week.

Adds a job to your system's own scheduler: cron on Linux, launchd on macOS,
Task Scheduler on Windows. The job runs `chitragit sync --headless` for this
archive, never asks questions, writes a log to .chitragit/logs/ and shows a
desktop notification when it finishes. If a sync is already running when the
job starts, the job exits without touching anything.

With --verify the job also runs `verify` after each sync, and a failed check
shows up as a desktop notification.

```
chitragit schedule
```

## schedule install

Set up the scheduled sync (replaces an existing one).

```
chitragit schedule install (--daily HH:MM | --weekly HH:MM --day <day>) [flags]
```

Examples:

```sh
chitragit schedule install --daily 02:00
  chitragit schedule install --weekly 03:30 --day sun
  chitragit schedule install --daily 02:00 --verify
```

| Flag | |
|---|---|
| `--daily string` | run every day at this time (24-hour HH:MM) |
| `--day string` | day of the week for --weekly, e.g. sun or monday (default sun) |
| `--verify` | also run `verify` after each sync; a failed check sends a notification |
| `--weekly string` | run once a week at this time (24-hour HH:MM) |

## schedule remove

Stop the scheduled sync for this archive.

```
chitragit schedule remove
```

## schedule status

Show the schedule, the next run and how the last run went.

```
chitragit schedule status
```

## shield

KodeKavach Shield: judge repos before their files reach your disk.

```
chitragit shield
```

## shield allow

Trust a repo: sync it without Shield's checks, even when it is held.

Shield stops judging this repo's updates, and a repo it held syncs again. The
decision is saved in the archive and wins over `[shield] allow/deny` in config.
For repos you have not cloned yet, use `[shield] allow` instead.

Every decision is written to the ledger.

```
chitragit shield allow <repo> [flags]
```

| Flag | |
|---|---|
| `--reason string` | why, kept with the decision and in the ledger |
| `--undo` | take the decision back; the repo follows `[shield]` in config again |

## shield check

Judge a repo from its provider's API, without cloning it.

Reads the file list and the files that matter (workflows, agent files, editor tasks,
.gitmodules, programs) of the repo's default branch through the GitHub, GitLab or
Gitea API and runs Shield's checks on them. Nothing is cloned or written.

Exit 6 means a clone would be blocked. When the API cannot answer in full (a host
with no API, a tree too large for it, a rate limit), the exit is 1: a clone is then
judged from its own objects instead. `clone` and `follow` run this check first.

```
chitragit shield check <url | provider:owner/repo>
```

## shield deny

Hold a repo: fetch it, but never move its branches or change its files.

Its updates are still downloaded, so nothing is lost, but no branch moves and no
file changes until you take the decision back with --undo. The decision is saved
in the archive and wins over `[shield]` in config. To stop repos being cloned at
all, use `[shield] deny`.

Every decision is written to the ledger.

```
chitragit shield deny <repo> [flags]
```

| Flag | |
|---|---|
| `--reason string` | why, kept with the decision and in the ledger |
| `--undo` | take the decision back; the repo follows `[shield]` in config again |

## shield release

Let a blocked clone in: move it from the quarantine into the archive and check it out.

Shows the report of a clone Shield blocked, then, once you agree, moves it with
every object into the archive at its layout path and writes its files. What was
found is not held against it; later updates are still judged (use `shield allow`
to trust the repo). The release is written to the ledger.

`chitragit shield status` lists what is in the quarantine.

```
chitragit shield release <owner/repo | host/owner/repo | folder> [flags]
```

| Flag | |
|---|---|
| `-y, --yes` | release without asking |

## shield status

Show Shield's policy, your allow/deny decisions, held repos and the quarantine.

```
chitragit shield status
```

## show

Show everything about one repository, a commit or file in it, or one snapshot.

Shows a repo's remotes, status, tags, recent commits, branches and sync history.
<repo> can be its path in the archive, owner/name, its folder name if unique, or its ID.
<repo>@<rev> shows a commit: its header, the files it changed and the diff.
<repo>[@<rev>]:<path> prints a file as committed at <rev> (HEAD when left out), with
syntax colours in a terminal, or lists a folder.
A number that names no repo is read as a snapshot ID, like `snapshot show`.

```
chitragit show <repo | repo@rev | repo[@rev]:path | snapshot-id> [flags]
```

| Flag | |
|---|---|
| `--commits int` | how many recent commits to show (default `10`) |
| `--raw` | with a path: write the file's bytes as they are, binary too |
| `--stat` | with a commit: list the files it changed, without the diff |

## snapshot

List, show and take snapshots of your repos' refs.

A snapshot is the full ref state of one repo at one moment: every branch,
remote-tracking branch and tag with its commit. Every sync takes one before and
one after it touches a repo, and stores nothing when the repo did not change.
The objects a snapshot points at are kept under refs/chitragit/snap/ so git gc
never removes them.

```
chitragit snapshot
```

## snapshot ls

List snapshots, newest first.

```
chitragit snapshot ls [flags]
```

| Flag | |
|---|---|
| `--limit int` | show at most this many snapshots (default `200`) |
| `--repo string` | only snapshots of this repo |

## snapshot show

Show every ref a snapshot recorded.

```
chitragit snapshot show <id>
```

## snapshot take

Record a snapshot of repos now.

```
chitragit snapshot take [repo…] [flags]
```

| Flag | |
|---|---|
| `--only string` | every repo whose path matches this glob, e.g. 'github/me/*' |

## sources

List followed sources.

```
chitragit sources
```

## status

Show the health of every repository, from the last sync.

```
chitragit status [flags]
```

| Flag | |
|---|---|
| `--porcelain` | same as --short; the format stays stable for scripts |
| `-s, --short` | one plain line per repo: status and path |

## sync

Update repositories from their remotes.

Downloads new commits, branches and tags for every repo, then fast-forwards
branches when that is safe: a fast-forward simply moves a branch ahead to the
new commits, so nothing is merged, rebased or overwritten.

Local changes are put aside (stashed), the branch is updated, and the changes
are put back. If they clash with the update, the repo is restored exactly as it
was and the summary says so. Branches deleted upstream are kept under
refs/chitragit/archived/, and history replaced by a force-push under
refs/chitragit/rewritten/, so the archive never loses a commit.

Repos with local commits, a detached HEAD or a merge in progress still get the
new data, but their branches are left alone, with the reason in the summary.

Modes:  ff (default) download and fast-forward · fetch  download only
        dry-run  ask the remotes what changed, download nothing

As in git, `pull` is sync and `fetch` is sync --mode fetch.

```
chitragit sync [flags]
```

Also: `pull`, `fetch`.

| Flag | |
|---|---|
| `--dry-run` | same as --mode dry-run |
| `--fresh` | if the last sync was interrupted, start over with every repo |
| `--mode string` | ff \| fetch \| dry-run (default from config: sync.mode) |
| `--no-follow` | do not check followed sources for new repos |
| `--no-scan` | skip the quick folder scan before syncing |
| `--only string` | sync only repos whose path matches this glob, e.g. 'torvalds/*' |
| `--resume` | if the last sync was interrupted, finish only the repos it had not done |
| `--tag string` | name the state the sync leaves, as `tag <name>` would (for restore and diff) |
| `--verify` | run `verify` after the sync and fail if a check fails |
| `--workers int` | repos to sync in parallel (default from config: sync.workers) |

## tag

Name the state of your repos now, or list and delete names.

Gives every repo's branches and tags as they are now a name, such as pre-move,
that `restore --to` and `diff` accept in place of a snapshot ID. With repos or
--only it names just those. The name marks one snapshot per repo, taken now and
pinned against git gc; retention never removes a named snapshot. With no name,
or -l, lists the names; -d removes one (the snapshots stay). Your own repo
labels are `chitragit label`.

```
chitragit tag [<name> [repo…]] [flags]
```

| Flag | |
|---|---|
| `-d, --delete` | remove a name; its snapshots stay |
| `-l, --list` | list the names |
| `--only string` | name only repos whose path matches this glob, e.g. 'work/*' |

## undo

Put back every ref the last sync moved.

Undoes the last sync run (or --run N, IDs in `chitragit log`): every branch,
remote-tracking branch and tag it created, moved or deleted goes back to where it
was before. A ref that changed again since, such as a branch you committed to, is
kept as it is, and repos the run cloned stay. Each repo goes through `restore`, so
its refs are snapshotted first and the undo can itself be undone. Nothing is ever
deleted: the commits the sync brought stay in its snapshots. The checked-out
branch needs a clean working tree, or --stash.

```
chitragit undo [flags]
```

| Flag | |
|---|---|
| `--dry-run` | show what would change and change nothing |
| `--run int64` | undo this sync run instead of the last one |
| `--stash` | put uncommitted changes aside and back instead of refusing |
| `-y, --yes` | undo without asking |

## unfav

Remove repositories from favourites.

```
chitragit unfav [repo…] [flags]
```

| Flag | |
|---|---|
| `--only string` | also every repo whose path matches this glob |

## unfollow

Stop following a source (repos already cloned stay).

```
chitragit unfollow <source>
```

## unlock

Remove a repo's protection (asks you to type its path).

```
chitragit unlock <repo> [flags]
```

| Flag | |
|---|---|
| `--confirm string` | the repo path, typed again, to unlock without a prompt |

## verify

Check that the archive is whole: the ledger's hash chain and more.

Runs read-only checks on the archive and reports what is wrong, without repairing
anything:

```text
ledger   recompute the event log's hash chain; an entry edited or removed
         outside ChitraGit breaks it
pinned   every object a snapshot points at is still in its repo, and pinned
         so git gc cannot remove it
bundles  every bundle backup passes `git bundle verify`, and every bundle
         a rescue record points at is still there
fsck     git fsck on every repo: connectivity (every ref reaches a whole
         history); with --full, every object is read and hashed too
```

Exit 0 when every check passes, 1 when one fails.

```
chitragit verify [flags]
```

Also: `fsck`.

| Flag | |
|---|---|
| `--full` | git fsck reads and hashes every object (slow on a big archive) |

## version

Show version information.

Shows the version of this build. With --check it also asks GitHub for the latest
release and says whether a newer one exists; nothing about your archive is sent.
Set ui.update_check = false to turn the check off.

```
chitragit version [flags]
```

| Flag | |
|---|---|
| `--check` | ask GitHub whether a newer release exists |

## Shell completion

`chitragit completion bash|zsh|fish|powershell` prints a completion script. For example:

```sh
chitragit completion bash > ~/.local/share/bash-completion/completions/chitragit
```

## Exit codes

| Code | Meaning |
|---|---|
| `0` | everything succeeded |
| `1` | finished, but some repos failed |
| `2` | bad flags, arguments or configuration |
| `3` | another run holds the archive lock |
| `4` | git is missing or too old, or the system is unusable |
| `5` | `audit` found an open issue at least as severe as `--fail-on` |
| `6` | KodeKavach Shield blocked a repo: a new clone was quarantined, or a sync held its branches |
| `130` | stopped by Ctrl+C |

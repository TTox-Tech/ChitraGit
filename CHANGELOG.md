# Changelog

All notable changes to ChitraGit are listed here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

<!-- Until v1.0.0 ships, add new entries to the [1.0.0] section below: every release
candidate (v1.0.0-rc.N) takes its notes from that section. -->

## [1.0.0] - Unreleased

The first release: the whole v1.0 product spec ([`docs/PRD.md`](docs/PRD.md)),
milestones M0 to M8, then verify, KodeKavach Shield and the short name `chit`.

### Added

#### Sync engine, safety and providers

- `init`, `doctor`, `config` and `version` commands, layered settings
  (defaults, user, archive, `CHITRAGIT_*` environment variables, flags) and a
  SQLite archive database.
- A hardened git runner: hooks and `core.fsmonitor` inside archived repos never
  run, and no prompt can hang a run.
- `scan`: finds every repo at any depth, including bare and mirror clones,
  linked worktrees and nested repos, and gives each a stable ID. A rescan reads only the
  folders that changed since the last one (about twice as fast on deep working trees);
  `scan --full` reads them all.
- `sync`: parallel updates with a worker pool, per-host limits, retries with
  backoff and per-repo timeouts; `--mode dry-run|fetch`, `--only`. A host that rate limits
  gets fewer repos at once until it recovers, and API answers are asked for with ETags, so an
  unchanged one is not downloaded or counted against GitHub's limit again.
- `status` and `ls`: the health of every repo from the last sync.
- `--json` output (`"schema": "chitragit/v1"`) and stable exit codes.
- Local changes are stashed, the branch is updated and the changes are put back;
  on a clash the repo is restored exactly as it was.
- Branches deleted upstream are kept under `refs/chitragit/archived/`, and
  history replaced by a force-push under `refs/chitragit/rewritten/`.
- Every run is journaled: a repo left half-updated by a crash is repaired on the
  next run, and an interrupted sync can `--resume` or start `--fresh`.
- GitHub, GitLab and Gitea/Forgejo/Codeberg support, including self-hosted
  servers (`[providers] hosts`).
- `auth login|logout|status`: tokens live in the OS keychain (or a file only you
  can read), from env vars or `gh auth token`; never in git URLs or logs.
- Smart skip: one GitHub API call checks 100 repos, and unchanged repos are not
  fetched.
- Archive guardian: a repo whose upstream is deleted or taken down is marked
  RESCUED after two runs, protected (`lock`/`unlock`) and backed up as a
  verified git bundle (`bundle`). Renamed upstreams are followed automatically.
- `follow`, `unfollow`, `sources` and `clone`: clone every repo of a user, org,
  group or your stars, with filters, and pick up new ones on every sync.

#### The interactive ledger

- Running `chitragit` in a terminal opens a full-screen app with clickable tabs,
  mouse support, help and dialogs, in three themes (`ledger`, `ledger-light`,
  `high-contrast`) with Full / Light / Off / Auto animation.
- Repo Browser with fuzzy search, filters, sorting, multi-select and bulk actions
  (tag, favourite, lock, bundle); Repo Detail with README, commits, branches,
  remotes and sync history.
- Sync screen with live progress, one lane per repo in flight, pause, resume and
  stop; the program always lets repos in flight finish their step.
- Activity Feed, Health Dashboard, Conflict Screen and Settings screen.
- First-run wizard: archive folder, scan, theme, animation and a scheduled sync.
- `activity`, `health`, `show`, `tag` and `fav` commands.

#### Conflicts

- `conflicts`: when local changes clash with an update, resolve them file by file
  or hunk by hunk (mine, theirs or both), in your editor, or abort and get the repo
  back exactly as it was. Original changes are kept under `refs/chitragit/resolved/`.

#### Scheduling and accessibility

- `schedule install|status|remove`: daily or weekly sync through cron, launchd or
  Task Scheduler, with a log per run and a desktop notification at the end.
- `--headless` for scheduled runs and `--accessible` (or `ui.accessible`) for
  screen readers: no colour or animation, words instead of symbols.

#### Packaging

- Release archives for Linux, macOS and Windows on x86-64 and ARM64, with
  `checksums.txt` and build provenance.
- Install with Winget (`winget install TTox-Tech.ChitraGit`), Scoop, `install.sh`,
  `install.ps1` or `go install`. The install scripts verify the checksum.
- Linux packages for x86-64 and ARM64: a `.deb` for Debian, Ubuntu and Raspberry Pi OS
  (64-bit, so a Raspberry Pi 4 or 5 runs it), an Arch `.pkg.tar.zst`, and the AUR packages
  `chitragit-bin` and `chitragit`. Each puts `chitragit` and `chit` in `/usr/bin` with shell
  completions, and every release installs them on x86-64, ARM64 and Arch to check.
- A docs site with guides and a command and settings reference generated from
  the code: <https://ttox-tech.github.io/ChitraGit/>.
- Every release is installed with the install scripts on all three OSes and runs
  an end-to-end check that local work survives a sync.

#### Verify, Shield, retention and the short name

- KodeKavach Shield policy: `[shield] allow` and `deny` take globs over `host/owner/repo`
  or `owner/repo`. A denied repo is refused before any API call or download; one already
  on disk is still fetched but held. An allowed repo is trusted: cloned and synced without
  Shield's checks. Deny wins. `chitragit shield allow|deny <repo>` saves the same decision
  for one repo of the archive (it wins over config, `--undo` takes it back), `shield
  release <repo>` shows a quarantined clone's report and, once you agree, moves it with
  every object into the archive and checks it out, and `shield status` lists the policy,
  your decisions, held repos and the quarantine. Every decision and release is in the
  ledger.
- `chitragit retention` (or `chitragit gc`) shows which old snapshots the new `[retention]`
  settings would remove, and `--apply` removes them and their pins. The newest snapshot of
  each repo, named snapshots, and any snapshot holding the only copy of a commit or tag are
  always kept, so retention never makes history unreachable. It also clears half-written
  bundle files an interrupted bundle run left behind.
- `chitragit schedule install --verify` makes the scheduled job check the archive after
  each sync.
- `chitragit sync --verify` runs `verify` once the sync is done. A failed check sends a
  desktop notification and makes sync exit `1`.
- `chitragit verify` runs `git fsck` on every repo. By default it checks connectivity
  (every ref reaches a whole history, so a missing object is found); `verify --full` also
  reads and hashes every object, which finds damaged ones but takes longer.
- `chitragit verify` reads every bundle backup in full: each file under
  `.chitragit/bundles` must pass `git bundle verify` and unpack cleanly (so a bundle cut
  short or damaged is found), and every bundle a rescued repo points at must still exist.
- The ledger's last event is also kept outside the database, in `chitragit.db.head`, so
  `chitragit log --verify` now finds events removed from the end of the log (or a database
  restored from an older copy), which the hash chain alone could not show. Deleting that
  file accepts the shorter log.
- `chitragit verify` checks that every object a snapshot points at is still in its repo
  and pinned under `refs/chitragit/snap/`, so `git gc` cannot remove it. A missing object
  means that snapshot can no longer be restored; an unpinned one may be lost to the next gc.
- `chitragit verify` (also `chit fsck`) checks that the archive is whole and changes
  nothing. Its first check recomputes the ledger's hash chain; more checks follow. It
  exits `1` when a check fails, and `--json` gives each check's result.
- KodeKavach Shield judges repos that were already on disk before it: the first sync after
  the upgrade (and any later repo with no verdict yet) checks each repo's HEAD from git
  objects. A hostile repo is marked `blocked` and held: later syncs still download into it,
  but never move a branch or change a file, and the block is logged in the ledger once.
  Nothing is deleted or moved. A held repo whose HEAD changes is judged again, so removing
  what was found lets it sync. Bare mirrors are reported, never held.
- KodeKavach Shield checks a new repo before cloning it: on GitHub, GitLab, Gitea, Forgejo
  and Codeberg, the default branch's file list and the files that matter are read through
  the API and judged with the same checks as a clone. A hostile repo is blocked before a
  single object is downloaded. `chitragit shield check <url>` runs this check alone and
  exits `6` when a clone would be blocked, `1` when the API cannot answer in full. A tree
  the API cuts short, a rate limit or a host with no API falls back to the clone gate.
- KodeKavach Shield size limits: a new repo over 2 GB of objects, 200,000 files, a 100 MB
  file, 64 nested folders or 100,000 refs is blocked. A clone is stopped while it downloads
  once it grows past the size limit, and a repo blocked by a limit is deleted rather than
  quarantined, so a pack bomb cannot fill the disk. `sync` holds an update whose tree goes
  past the file, file-size or depth limit. Settings for these come with `[shield]` config.
- KodeKavach Shield also guards `sync`: every fetched upstream commit is checked from git
  objects before a branch moves to it. When one is blocked (a high or critical finding),
  the new commits are downloaded and pinned but no branch moves and no file changes; the
  repo shows status `blocked` with the reason, stays held on later syncs, the block is
  logged in the ledger, and the run exits with code `6`.
- KodeKavach Shield guards every new clone (`clone`, `follow`, and new repos found by
  `sync`): the repo is fetched without a checkout, its files are checked from git objects,
  and they are written only when nothing high or critical is found. A blocked repo is not
  put in the archive; every object is kept as a bare repo in the user data folder
  (`quarantine/<host>/<owner>/<repo>.git`, set by `CHITRAGIT_DATA_DIR`) with a
  `kodekavach-report.json`, the block is logged in the ledger, and the run exits with the
  new code `6`. Medium and low findings only warn.
- `chit` is the short name for `chitragit`: the same program, linked under a second name.
  Help, errors and hints print the name you typed (`chit`, `cg` and `git-chit` too).
- Docs: "Coming from git" maps every git word to its `chit` command; README and quick
  start use `chit`.
- The install scripts also add `chit`, a short name for `chitragit` (a link to the same
  program). `CHITRAGIT_ALIASES` picks `chit`, `cg` and `git-chit`, or `none`; a name
  another program already uses is skipped.
- Scoop installs `chit` next to `chitragit`, the short name for the same program.
- Safer clones and syncs: every object git receives is checked, paths that disguise a
  `.git` folder on Windows or macOS are refused, and the `ext::` and `fd::` transports are
  off. A repo that sends unsafe objects is refused before anything is written.
- Git's words work: `pull` and `fetch` (sync, and sync in fetch mode, with `--dry-run`),
  `remote`, `remote add`, `remote rm` (sources, follow, unfollow), `log <repo>` (history),
  `log -n`, `status -s` and `--porcelain`, `restore --source`, `config <key> [value]`,
  `config --list` and `--edit`, `show <snapshot-id>`, and `-C <archive>`. Old names stay.
- `sync.lfs` now works: checkouts keep Git LFS pointer files unless it is `always`, so an
  archived repo cannot make git-lfs download whatever it points at.
- `chitragit alias add|rm|ls` adds the short names `chit`, `cg` or `git-chit` (for
  `git chit sync`) as links next to the program, for installs that did not make them
  (winget, a downloaded zip). A name another program already uses is never taken.
- `chitragit doctor` warns when git lacks the fix for CVE-2024-32002 or CVE-2025-48384,
  and sync stops fetching submodules until git is updated.
- Typing a git command that writes history (`commit`, `push`, `merge`, `rebase`,
  `checkout`, …) explains that ChitraGit does not write commits and prints the
  `git -C "<repo folder>" <command>` to run instead.
- `chitragit restore <repo> --to <snapshot>`: puts a repo's branches and tags back as a
  snapshot recorded them, after first snapshotting the current refs so the restore can be
  undone. All refs move in one transaction; the checked-out branch moves with its files and
  needs a clean tree, or `--stash`. `--dry-run`, `--json`, `--yes`.
- `chitragit tag <name> [repo…]` names the state of your repos now, one pinned snapshot per
  repo, kept by retention. `tag -l` lists the names and `tag -d` removes one; the snapshots
  stay. `sync --tag <name>` names the state a sync leaves, and `restore --to` and `diff`
  take a name as well as an ID; `diff <name>` shows what changed in every named repo since.
- Repo details offline: description, topics, stars, language, licence, homepage and fork
  are kept from API answers a sync or follow already gets (no extra calls). `show` prints
  them and `ls --language` and `ls --topic` filter on them.
- `chitragit diff [snapshot] [snapshot] [repo]`: what the last sync (or `--run N`) changed in
  every repo, or what changed between two snapshots or since one. Each branch and tag shows
  as added, deleted, forward, back or rewritten with the commits it gained and dropped, plus
  totals. `--stat` gives one line per repo; `--json`.
- `chitragit undo`: puts back every ref the last sync (or `--run N`) moved. Refs that changed
  again since, such as a branch you committed to, are kept, and repos the run cloned stay.
  Each repo goes through `restore`, so the undo can itself be undone. `--dry-run`,
  `--stash`, `--yes`, `--json`.
- Reading code in the archive, as in git: `chitragit show <repo>[@<rev>]:<path>` prints a
  file as committed (syntax colours in a terminal, `--raw` for the bytes) or lists a folder,
  `chitragit ls-tree <repo>[@<rev>] [path]` lists files, and `chitragit blame <repo>[@<rev>]
  <path>` shows who last changed each line. All read the object store, so bare repos work.
- `chitragit show <repo>@<rev>` shows a commit as `git show` does: its header, the files it
  changed with line counts, and the diff, coloured in a terminal. A merge is shown against its
  first parent. `--stat` lists only the files; `--json` gives everything.
- `chitragit history <repo>`: everything that happened to one repo, newest first: every ref
  a sync created, moved, rewrote or saw deleted upstream, every snapshot and events such as
  rescues and renames. `--json` and `--limit`.
- Snapshots: every sync records each repo's full ref state before and after it touches the
  repo, storing nothing when the repo did not change, and pins every object a snapshot names
  under `refs/chitragit/snap/` so `git gc` never removes it. `chitragit snapshot ls`,
  `snapshot show` and `snapshot take` list, inspect and record them.
- An operation log: every change ChitraGit makes to an archive (syncs, scans, tags,
  favourites, sources, rescues, bundles, resolved conflicts, audits) is recorded in the
  same transaction as the change, in a SHA-256 hash chain. `chitragit log` lists it
  (`--repo`, `--since`, `--json`) and `chitragit log --verify` reports the first entry that
  was changed or removed. Older archives are chained on first open.
- TRADEMARKS.md (the code is MIT, the name and logo are not) and an "Official builds"
  section in SECURITY.md that lists every official channel and how to verify a download.
  The docs site now asks AI training crawlers not to use it.
- KodeKavach, a read-only security audit (`chitragit audit`). It finds leaked
  secrets in every repo's files and whole git history, bare and mirror clones
  included, using ChitraGit's own detector with patterns converted from the
  Gitleaks rule set (MIT). Audits are incremental, never
  change a repo, never run a repo's diff drivers, and never store a secret in
  full. `audit findings`, `audit ignore` and `audit unignore` manage results;
  `--json` and `--sarif` export them; exit code `5` means findings at or above
  `--fail-on`. New `[audit]` settings.
- KodeKavach `deps` check: dependencies with known vulnerabilities. It reads the
  lockfiles at each repo's HEAD (Go, npm, yarn, pnpm, Cargo, Poetry, uv, PDM,
  Pipenv, requirements.txt, Bundler, Composer, Gradle, NuGet and Pub) and matches
  every pinned version against an offline copy of the OSV database, so no package
  list leaves the machine. `audit db update` downloads it (also offered in the
  first-run wizard) and `audit db status` shows its age. Aliases are merged into
  one finding, severity comes from the advisory or its CVSS v3 score, and an
  upgraded dependency is marked fixed rather than deleted (`audit findings
  --fixed`). New setting `audit.osv_db`; schema v4 adds `findings.fixed_at`.
- KodeKavach `actions` check: risky GitHub Actions workflows (pull_request_target
  checkouts, script injection, write-all tokens, unpinned actions and more), and
  `agents` check: poisoned AI agent files (instructions, skills, rules, MCP configs,
  hook settings) across every common coding agent. Detection data ships as an
  Ed25519-signed rules pack that `audit rules update` refreshes from ChitraGit's own
  GitHub Releases (weekly by default, `--from` for offline machines). zizmor and
  SkillSpector can run as an opt-in extra (off by default), offline and
  sandboxed; `doctor` shows whether they are installed. A problem removed from
  HEAD is marked fixed, like an upgraded dependency.
- Every release archive comes with an SPDX SBOM (`<archive>.sbom.json`) that lists what is
  inside it. The SBOMs are in `checksums.txt` and covered by the build provenance.
- Releases sign `checksums.txt` with keyless cosign. `checksums.txt.sigstore.json` holds the signature
  and the certificate that ties it to ChitraGit's release workflow, so one check covers every archive.
- `chitragit version --check` asks GitHub for the latest release and says whether a newer one
  exists (`--json` too). Nothing about your archive is sent, and `ui.update_check = false` turns it off.

### Changed

- Your own repo labels are now `label add|rm|ls` and `activity --label`, and `tag` means
  what it means in git: a named point in history. `tag add|rm|ls` points you to `label`.
  The TUI says "Labels" too.
- Every error now ends with a "Try:" line. Errors that had their own fix keep it, and the rest get the
  general fix for their kind (network, login, disk, lock and so on). `--json` errors carry it as `hint`.
- The brand font is now M PLUS Code Latin (variable, weight 100 to 700) for the wordmark,
  titles, artwork and code, embedded in every SVG; the docs site keeps Inter for long body
  text. Inter Display and JetBrains Mono are gone from `docs/assets/fonts`.
- New look: the ledger theme, the logo, the README artwork, the docs site and the demo
  GIFs now use black, dark grey and blue (neel) instead of brown and saffron. Theme
  names and settings are unchanged. Text banners for terminals live in `docs/assets/ascii`.
- The startup screen shows the new mark: the ledger tile and a block wordmark, with an
  ASCII version for consoles without Unicode. The demo GIFs are re-recorded with it.
- A livelier README: a 30-second promo GIF, a stats strip, a before/after picture, a
  feature grid, install steps per OS, a "Try it in 30 seconds" section and an FAQ.

### Fixed

- Builds use Go 1.26.11 instead of 1.26.0, which fixes 29 known Go standard library
  vulnerabilities that ChitraGit's code can reach (TLS, x509, net/http, net/url, os and
  html/template among them).
- KodeKavach reports a prompt-injection phrase that a guide or skill cites inside a code span,
  a code block or double quotes as low instead of high, so security docs and prompt filters
  stop raising alarms. The same phrase as plain text, or in an MCP or settings file, stays
  high. Rules pack 2026.11.09.
- KodeKavach reports the official installers of rustup, Homebrew, nvm, uv, Docker, Bun, Deno
  and similar tools piped into a shell as medium instead of high. A line with any other URL
  stays high. Rules pack 2026.11.09.
- KodeKavach no longer reports emoji or Hindi text as hidden characters. A single zero-width
  joiner (U+200D or U+200C) is part of every family emoji and of many Devanagari conjuncts;
  only a run of two or more joiners is reported now. Rules pack 2026.11.09.
- On a case-insensitive disk (macOS, Windows), a repo with two files whose names differ only
  in case always looked changed, so a sync stashed it and could not put the stash back,
  leaving the repo stuck. The sync now downloads the updates, leaves the working tree alone
  and says which file clashes.
- A sync killed between fetching and pinning a repo could leave the old tips of force-pushed
  branches unreachable, so `git gc` could remove them. Every tip is now pinned before the
  fetch. Found by the new chaos tests, which kill a real sync at random points.
- A connection the server dropped mid-transfer ("empty reply from server", "transfer closed",
  "bytes missing", "RPC failed") was reported as an internal error and not retried; it is now a network error.
- Day durations too large for a duration (`106752d` and up) wrapped around to negative
  values; they are now refused. A source owner with a control character, and a remote URL
  with an empty host such as `git@:team/tool`, are refused or treated as generic too.
- `config edit` and `conflicts edit` now open editors installed under a path with spaces,
  such as `"C:\Program Files\Notepad++\notepad++.exe"`, from $VISUAL or $EDITOR.
- An archive on an NFS or SMB share (a NAS, a mapped network drive or a `\\server\share`
  path) no longer uses SQLite's WAL mode, which needs shared memory those shares do not
  provide and could corrupt the archive database. Local disks still use WAL.
- Cancelling a sync on Windows now also stops the helpers git started
  (`git-remote-https`, `ssh`), so none keeps `index.lock` open and fails the next sync.
- Git's automatic gc and maintenance no longer start after ChitraGit merges, stashes or commits in a
  repo. Since git 2.47 they run in the background and kept writing to `.git` after a sync ended, which
  could hold locks the next command needed; they could also pack away objects that were not pinned yet.

[Unreleased]: https://github.com/TTox-Tech/ChitraGit/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/TTox-Tech/ChitraGit/releases/tag/v1.0.0

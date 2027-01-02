# gito roadmap (English summary)

> This is a summary of the Korean [ROADMAP.md](ROADMAP.md), which is the full and authoritative version. If they differ, the Korean file wins. Please keep both in sync.

The latest release is v1.8.0. Every item can be discussed and changed through issues and pull requests. Sizes are rough effort: S (within a day), M (a few days), L (a week or more).

## Vision and principles

gito handles common git tasks quickly and safely in a keyboard-driven TUI.

- **Small, focused subcommands.** One command does one job. Deepening existing commands comes before adding new ones.
- **Safe by default.** Irreversible actions ask for confirmation, and `internal/git` keeps option-injection checks (such as `--end-of-options`).
- **Minimal, readable code.** One Bubble Tea model per command, and `internal/git` never imports the TUI. The repeated structure makes new commands easy to add.

## Current status

- 20 subcommands (the `dispatch` cases; `help`, `version`, `menu`, `completion` not counted): commit, log, branch, status, stash, tag, remote, diff, reflog, blame, rebase, cherry-pick, conflict, undo, worktree, config, sync, pr, hooks, run. 18 appear in the menu; hooks and run do not.
- Messages in en, ko, ja, zh.
- AI commit messages: OrcaRouter by default, OpenAI-compatible providers selectable (see [ai-commit.md](ai-commit.md)).
- Config file (`./gito.json` or `~/.config/gito/config.json`): `lang`, `theme`, `commit_types`, `protected_branches`, `keys`, `hooks`, `hooks_policy`.
- Releases: tag-based GoReleaser for linux/darwin/windows on amd64/arm64, plus a Homebrew tap. Latest tag is v1.8.0.
- CI: gofmt, build, vet, `go test -race` with a coverage summary, gosec, install smoke test, shellcheck. Windows runs build and test (without `-race`). Build and test also run on ubuntu and macos with Go 1.25 and Go 1.26. Dependabot updates dependencies weekly.
- Test coverage: `internal/git` about 84%, `internal/ai` about 80%, `internal/i18n` about 93%, `internal/config` about 89%, `internal/hooks` about 87%. All subcommand screens and the menu have UI tests.
- Changes are recorded in `CHANGELOG.md` and the GitHub release notes. Release cadence is 4 to 6 weeks (see [CONTRIBUTING.md](../CONTRIBUTING.md)).
- Not yet available: tooling that keeps release notes and `CHANGELOG.md` in sync. This is done by hand in release PRs.

## P0. Stability and quality

Make existing features dependable.

- [x] **Expand UI tests (L)**: branch, stash, remote, diff, rebase, cherry-pick, undo, worktree.
- [x] **CI coverage report (S)**: per-package coverage visible on every PR.
- [x] **Windows CI (M)**: build and test on `windows-latest`.
- [x] **macOS CI and Go version matrix (S)**: `macos-latest` with the minimum supported Go (now Go 1.25) and the latest stable (Go 1.26).
- [x] **Error path review (M)**: no hangs or panics on git failures, conflicts, or empty repositories, pinned by tests.

## P1. Growth and adoption

Make gito easy to find, install, and contribute to.

- [x] **CHANGELOG and release cadence (S)**
- [x] **good first issue triage (S)**: labels created and S-sized items filed as issues (#40 to #47).
- [ ] **More package channels (M)**: Scoop, winget, AUR, nix, each documented in the README.
- [x] **Refresh the demo (S)**: regenerate `docs/demo.gif` from `demo.tape` to show recent features.
- [x] **Expand docs (M)**: per-command guides and key binding tables in `docs/` (see [commands.md](commands.md)).
- [x] **"Add a new command" guide (S)**: step-by-step example in CONTRIBUTING.

## P2. Features

- [x] **`gito config` command (M)**: change `lang`, `theme`, `commit_types` from the TUI.
- [x] **Custom key bindings (M)**: configurable keys, with conflicts reported as errors.
- [x] **Conflict resolution helper (L)**: pick ours/theirs during rebase or cherry-pick ([design](design/conflict-helper.md), Korean).
- [x] **Interactive stash push (M)**: stash selected files or hunks.
- [x] **Conventional Commits check (S)**: warn on malformed messages, switchable in config.
- [x] **AI provider abstraction (M)**: an interface in `internal/ai`, with a second provider example.

## P3. Ecosystem

- [x] **Custom command hooks (L)**: external commands registered in config and shown in the menu, with the security model written first ([design](design/custom-hooks.md), Korean).
- [x] **Community translation guide (S)**: how to add a locale and find missing translations.
- [ ] **Telemetry-free metrics (S)**: review public metrics (stars, downloads, issue response time) each quarter, with no remote collection.

## P4. Next phase (after v1.6)

Summarizes the proposals (IDs A1 to I3) in the [research notes](design/roadmap-next-research.md) (Korean), which hold the problem statements, risks, and dependent files. All items are proposals and depend on the maintainer questions in section 9 of those notes. `[GFI]` marks good first issue candidates. This English section is intentionally condensed and omits the per-item completion criteria; ROADMAP.md (Korean) is authoritative and complete.

- **A. Daily workflow**
  - [x] **A1. `gito sync` (M)**: fetch, `pull --ff-only`, push with ahead/behind shown; no force push in v1.6; force push is added in v1.9, only as `--force-with-lease=<ref>:<expected hash>` with the branch name typed to confirm (B2 and B4 are done). (done, including the force push: `P` when diverged, lists the remote commits it drops, uses the remote hash shown on screen as the lease, asks once more for main, master and default branches, refuses `protected_branches`; moved from v1.7 to v1.8 on 2027-01-01 and to v1.9 on 2027-01-02)
  - [ ] **A2. `gito merge` (M)**: `--no-ff`, abort, continue; conflicts go to the conflict helper.
  - [ ] **A3. Amend and fixup from the log (M)**
  - [ ] **A4. Rebase screen gaps (M)**: reorder, reword, drop, squash and fixup already exist; only `edit` is missing. Decide whether to add it (overlaps with A2 continue flow).
  - [ ] **A5. `gito bisect` (M)**
  - [ ] **A6. Submodules (S, then M)**: read-only status first.
  - [x] **A7. Log search (S)** `[GFI]`: pickaxe, author and date filters, file history.
  - [ ] **A8. sparse-checkout and worktree extras (S or M)**: low priority.
  - [x] **A9. Merges and structure in `gito log` (L, in four steps)**: owner request (2027-01-01). Today `gito log` lists commits reachable from HEAD with short hash, date, subject and author only (`logFormat` in `internal/git/log.go`). It reads no parents and no branch or tag decorations, so a merge commit looks like any other. The detail view runs `git show --stat -p`, so a merge shows only git's default combined diff (`--cc`) (`GetCommitDetail` in `internal/git/git.go`). The existing `-S`, `-G`, `--author`, `--since`, `--until`, path filters, `/` search and 500-commit paging (A7, E1) stay as they are; this adds:
    1. Merge marks and decorations (S): a merge marker and parent count on merge commits, and the merged branch name read from the subject (`Merge branch 'x'`, `Merge pull request #n from …`). Branch, tag and HEAD decorations on each commit line (add `%P` and `%D` to `logFormat`).
    2. Merge filters (S): merges only and no merges, as options named like git's `--merges` and `--no-merges`, also switchable by a key inside the screen. They must work with the existing filters, search and paging.
    3. Graph toggle (M): one key turns graph lanes on and off inside the log screen. Lanes come from `internal/graph` in #90, not a second implementation. With the graph on, the log is reread with `--topo-order`, and with a path filter the lanes follow git's simplified parents (`--parents`); tests pin both. Starts after #90 is merged.
    4. Per-parent diff (S or M): in a merge commit's detail, pick a parent ("against first parent", "against second parent", …) instead of the combined diff (`git diff <parent> <commit>`, hashes after `--end-of-options`).

    Split with `gito graph`: `gito graph` draws HEAD, every local branch and every tag at once to show the structure of the whole repository. `gito log` stays a filter- and search-centered list and only adds structure: merge marks, decorations and an optional graph. So the log graph is off by default, and log gets no option to read every branch. Done when: merge commits show the marker, parent count and merged branch name, and decorations, merge filters, the graph toggle and per-parent diff each have tests in `internal/ui/log_test.go` and `internal/git/log_test.go`, with keys and options in the log section of `docs/commands.md`. (All four steps done: `--merges`/`--no-merges` and the `m` merge filter, the `t` graph toggle and `p` to pick a parent in a merge detail. [commands.md](commands.md#log))
- **B. Safety and recovery**
  - [ ] **B1. Backup refs before destructive actions (M)**
  - [x] **B2. Protected branches (S)** `[GFI]` (deletion and the A1 force push, which uses the same setting)
  - [ ] **B3. `gito doctor` (S)** `[GFI]`
  - [x] **B4. Confirmation audit (S)** `[GFI]` (see [destructive-actions.md](destructive-actions.md))
- **C. Hosting integration (no dashboard)**
  - [x] **C1. Pull request screen `gito pr` (M)**: through the user's `gh`, shows the current branch's PR (number, title, state, review, check summary), lists your PRs and those requesting your review, checks one out and opens a new one. Without `gh` or a login it only explains; actions that change a remote ask `y` first. ([commands.md](commands.md#pr), #86)
  - [ ] **C3. GitLab merge requests via `glab` (M)**: the same screen for GitLab.
  - [ ] **C2. Open in browser (S)** `[GFI]`

  **Hosting decision changed (2026-12-31).** The earlier decision was "`gh`/`glab` calls are read-only, C1 shows status only, no PR dashboard" ([research notes](design/roadmap-next-research.md), section 9). When the maintainer approved PR #86 it became:

  - `gito pr` supports viewing, checking out and creating pull requests.
  - Actions that change a remote or the checked-out branch (`gh pr create`, `gh pr checkout`) always ask `y` first.
  - gito never reads or stores a token; `gh` handles authentication.
  - Merging, submitting reviews and commenting stay out of scope for now.

  Why: looking up the current branch's PR, moving to a PR to review and opening a PR for a pushed branch are common reasons to leave gito. Leaving authentication and the API to `gh` adds them without handling tokens, and the confirmation keeps the "safe by default" principle.

- **D. Customization**
  - [ ] **D1. Key bindings on every screen (L)**: split per screen.
  - [ ] **D2. Themes (S or M)**: `NO_COLOR`, built-in palettes.
  - [ ] **D3. Menu customization and aliases (S)**
- **E. Large repositories**
  - [ ] **E1. Log paging, lazy loading, git timeouts (M)** (log paging and search cancellation done)
- **F. Accessibility**
  - [ ] **F1. Non-TTY and `--plain` output (M)**
- **G. AI**
  - [ ] **G1. Redact secret-like strings and cap diff size before sending (S or M)**: a safety issue, done first. (done: redaction and size cap; the preview screen is a follow-up)
  - [ ] **G2. Local model docs (S)** `[GFI]`: docs only; `docs/ai-commit.md` already has Ollama and LM Studio examples, so expand with an Ollama section, model choice and troubleshooting.
  - [ ] **G3. `gito changelog` or PR description draft (M)** (PR description draft done: `ctrl+g` in the `gito pr` form; `gito changelog` remains)
- **H. Hooks**
  - [ ] **H1. `gito hooks trust|untrust` (S or M)**
  - [ ] **H2. Hook events (L)**: design doc first, after sync and merge land.
- **I. Distribution and docs**
  - [ ] **I1. Finish #43 to #46 (M)**: Scoop, AUR, nix, winget.
  - [ ] **I2. man page and shell completion check (S)** `[GFI]`
  - [ ] **I3. Docs (S)**: guides for new commands, FAQ, short "gito vs lazygit".

### Known limits to fix

1. Key bindings exist only on the launcher menu: D1 (L, per screen).
2. stash push does not handle untracked files (S) (done).
3. 18 menu items but only 10 number shortcuts: two-digit entry, letter shortcuts, or a `/` filter (S or M).
4. The last commit type cannot be deleted in config: allow it and fall back to defaults (S, `[GFI]`). (done)
5. `ctrl+c` in the config screen quits without the unsaved prompt (S, `[GFI]`). (done)
6. No `gito hooks trust` subcommand: H1.
7. The trust hash covers only the hooks section: decide whether to include `hooks_policy`. Doing so invalidates existing trust once, so discuss with the maintainer (M).

### Priority

1. Limits 4, 5, 2 and G1 (small, visible, G1 is a safety issue).
2. A1 sync (every comparable tool has it).
3. B2 and B4 (done) and the A1 force push (done), which ships in v1.9.
4. H1 and limits 6, 7.
5. A2 merge and A9 merges in `gito log`: making merges and reading them belong together. A9 steps 1 and 2 (S) come first; step 3 waits for #90.
6. D1 and limit 3 (largest item, split per screen).
7. A3, A4.
8. B1, B3, F1, D2.
9. C1 (done), C2, C3.
10. A5, A6, A7, E1, G3.
11. I1 (needs external accounts, tracked separately).

A7 and I2 are small and are bundled into a milestone regardless of order. A7 shipped in v1.6; I2 moved to v1.9 by way of v1.8.

### Not doing

- An issue/PR dashboard like gh-dash. `gito pr` only views, checks out and creates pull requests; merging, review submission, comments and issue management are out of scope for now (see the 2026-12-31 decision change)
- Telemetry or usage analytics
- Dynamic plugin loading (external-command hooks cover it)
- Replacing git exec with go-git or libgit2
- A built-in three-way merge editor beyond ours/theirs/hunk
- A background daemon or auto-fetch
- Storing hosting tokens
- AI that runs git commands or commits without confirmation
- A lazygit-style mouse-driven multi-panel UI
- A documentation website for now

## Milestones

v1.8.0 is the latest release; the next version is v1.9. These targets are proposals and will be adjusted.

| Version | Goal | Done when |
| --- | --- | --- |
| v1.5 | Quality foundation | At least half of the P0 UI test expansion, CI coverage report, Windows CI, CHANGELOG |
| v1.6 | Wider adoption and known limits | Demo refresh (done), known limits 2, 4, 5 (done), G1 redaction (done, except preview), `gito config` (done), A1 sync (done, no force push) |
| v1.7 | Safety and hooks | B2 (done), B4 (done), A7 (done). Released as v1.7.0 on 2027-01-01 together with C1 `gito pr` and the dependency security fixes. The rest moved to v1.8 (see below) |
| v1.8 | History structure | `gito graph` (#90, done), A9 merges in `gito log` (owner request, done). Released as v1.8.0 on 2027-01-02. The rest moved to v1.9 (see below) |
| v1.9 | Safety and hooks (moved from v1.7 through v1.8), workflow expansion | A1 force push (done), H1 and the trust hash decision, I2, rest of P1 (at least 2 new package channels, carried over since v1.6), A2 merge, A3, A4, B1, B3, C2 |
| v2.0 | Extensibility and polish | D1 keys on every screen, limit 3 menu, F1 and D2, C1 (done), A5, E1. UI tests for all commands (done). The major version is bumped only for incompatible config or behavior changes (for example the trust hash scope) |

**v1.7 scope change (2027-01-01)**: the maintainer chose to release v1.7.0 right away and moved the remaining v1.7 items (A1 force push, H1 and the trust hash decision, I2, new package channels) to v1.8. Reason: the golang.org/x/text security fix (GHSA-jpjm-c3r5-q96r) and `gito pr` were ready, and the security fix should not wait for the remaining items.

**v1.8 addition (2027-01-01, owner request)**: at the owner's request, A9 (merges and structure in `gito log`) joins v1.8. Merge commits cannot be told apart in the log today, and #90's `internal/graph` makes the lane layout reusable. The split stays: `gito graph` for the whole structure, `gito log` for filtering and search.

**v1.8 scope change (2027-01-02)**: the owner chose to release v1.8.0 right away and moved the remaining v1.8 items (A1 force push, H1 and the trust hash decision, I2, new package channels, A2, A3, A4, B1, B3, C2) to v1.9. v1.8.0 ships only the finished `gito graph` (#90) and A9 (#93). Reason: both were ready, and the release should not wait for the remaining items.

## How to contribute

1. Pick an item and check for an existing issue. If none exists, open one with the `feature_request` template.
2. Agree on the approach in the issue before starting. For L-sized items, share a design first.
3. Pass the checks in [CONTRIBUTING.md](../CONTRIBUTING.md) (`gofmt -l .`, `go build ./...`, `go vet ./...`, `go test -race ./...`) and open a PR with a Conventional Commits title.
4. New here? Start with an S-sized item or an issue labeled `good first issue`.

## Updating this roadmap

- A PR that finishes an item ticks its checkbox, only when the result is visible in the repository.
- At each release, review the milestone table and the numbers under "Current status".
- Priority changes, additions, and removals are proposed by PR with the reason in the description.
- Items with no progress for 6 months are discussed in an issue before being dropped.

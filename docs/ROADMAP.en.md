# gito roadmap (English summary)

This is an English summary of the full roadmap in [ROADMAP.md](ROADMAP.md)
(written in Korean). The Korean document is the source of truth; if the two
disagree, the Korean version wins. The latest release is v1.4.0. Item sizes
are rough effort estimates: S (within a day), M (a few days), L (a week or
more).

## Vision and principles

gito is a tool for handling frequently used git operations quickly and safely
through a keyboard-driven TUI.

- **Small, focused subcommands**: one command owns one job. Deepening existing
  commands takes priority over adding features.
- **Safe by default**: irreversible actions go through confirmation, and
  `internal/git` keeps validation (such as `--end-of-options`) that blocks
  option injection.
- **Readable, minimal code**: one Bubble Tea model per command, and
  `internal/git` never imports TUI code. The repetitive structure makes new
  commands easy to add.

## Current state

- 14 subcommands: commit, log, branch, status, stash, tag, remote, diff,
  reflog, blame, rebase, cherry-pick, undo, worktree.
- Multilingual messages: en, ko, ja, zh.
- AI commit messages via OrcaRouter (see [ai-commit.md](ai-commit.md)).
- Config file `./gito.json` or `~/.config/gito/config.json` with `lang`,
  `theme`, and `commit_types`.
- Tag-driven releases with GoReleaser (linux/darwin/windows, amd64/arm64)
  and a Homebrew tap. The latest tag is v1.4.0.
- CI runs gofmt, build, vet, `go test -race` (with a coverage summary),
  gosec, an install smoke test, and shellcheck. The Windows runner uses Go
  1.24 and runs build and test only (no `-race`); the build-test matrix
  covers ubuntu-latest and macos-latest with Go 1.24 and the latest stable
  version. Dependabot updates dependencies weekly.
- Test coverage: `internal/git` about 84%, `internal/ai` about 78%,
  `internal/i18n` about 93%, `internal/config` 100%. All 14 commands have UI
  tests, as does the menu.
- `CHANGELOG.md` (Keep a Changelog format, written retroactively up to
  v1.4.0) is kept alongside GoReleaser-generated GitHub release notes, on a
  4–6 week release cadence.
- Still missing: a tool that automatically keeps the release notes and
  `CHANGELOG.md` in sync; the notes are currently copied by hand in the
  release PR.

## P0. Stability and quality

Making existing features trustworthy to use.

- [x] **Expand UI tests (L)**: branch, stash, remote, diff, rebase,
  cherry-pick, undo, worktree. Each command has at least one test covering
  navigation, selection, cancellation, and error display.
- [x] **CI coverage report (S)**: `go test -coverprofile` runs and the
  summary is left in the job summary or as an artifact, so per-package
  coverage is visible on every PR.
- [x] **Windows CI (M)**: CI runs build and test on `windows-latest`,
  since GoReleaser already ships Windows builds.
- [x] **macOS CI and Go version matrix (S)**: `macos-latest` with Go 1.24
  and the latest stable version in a matrix; all combinations green.
- [x] **Error path review (M)**: every command is checked not to hang or
  panic on git failures, conflicts, or empty repositories; reproducible
  cases are pinned down as tests.

## P1. Growth and adoption

Making gito easy to find, install, and contribute to.

- [x] **CHANGELOG and release cadence (S)**: `CHANGELOG.md` added and a
  4–6 week release interval set; change history appears in both the file
  and the GitHub release from the next release on.
- [x] **Good first issue triage and issue labels (S)**: `good first issue`
  and `help wanted` labels created, and S-sized roadmap items filed as
  issues (issues #40–#47), with at least 5 open `good first issue`s.
- [ ] **More package channels (M)**: Homebrew, `install.sh`, and
  `go install` exist today; Scoop, winget, AUR, and nix to be added in that
  order, with install instructions in the README for each channel.
- [ ] **Demo refresh (S)**: regenerate `docs/demo.gif` from `demo.tape`
  to show recent features (hunk staging, log search) so the GIF matches the
  current UI.
- [x] **Documentation expansion (M)**: per-command usage guides and key
  binding tables under `docs/`; all 14 commands have their key bindings
  documented. A separate docs site is deferred until the docs grow further.
- [x] **New-command guide (S)**: CONTRIBUTING now walks through adding a
  command step by step — `internal/git` function, UI model, i18n keys,
  MenuItems, and tests — so a command can be added from the guide alone.

## P2. Features

- [ ] **`gito config` command (M)**: change `lang`, `theme`, and
  `commit_types` through the TUI instead of editing the config file by
  hand; changes are saved to the config file and take effect on the next
  run.
- [ ] **Customizable key bindings (M)**: remap keys via the config file;
  conflicting keys are detected and reported as an error.
- [ ] **Conflict resolution helper (L)**: show conflicting files during
  rebase or cherry-pick and help pick ours/theirs, so simple conflicts can
  be finished inside the TUI.
- [ ] **Interactive stash push (M)**: pick files or hunks to stash;
  unselected changes stay in the working tree.
- [ ] **Conventional Commits check (S)**: validate commit message format
  and warn on mismatch; toggleable via config.
- [ ] **AI provider abstraction (M)**: put an interface in `internal/ai`
  so providers other than OrcaRouter can be attached; existing OrcaRouter
  behavior and tests keep passing, with a second provider as an example.

## P3. Ecosystem

- [ ] **Custom command hooks (L)**: register external commands in the
  config file and expose them in the menu. The security model (allowed
  execution scope) is documented first; implementation follows an approved
  design document.
- [ ] **Community translation guide (S)**: document how to add a new
  language and how to check for missing translations, so a new-locale PR
  can be made by following the guide.
- [ ] **Telemetry-free metrics (S)**: no remote collection — only public
  indicators (GitHub stars, release download counts, issue response time)
  reviewed quarterly and recorded in a single issue per quarter.

## Milestones

The latest release is v1.4.0, so the next versions start at v1.5. These
targets are proposals and may be adjusted as work progresses.

| Version | Goal | Done when |
| --- | --- | --- |
| v1.5 | Quality foundation | More than half of the P0 UI test expansion, CI coverage report, Windows CI, CHANGELOG introduced |
| v1.6 | Wider adoption | All of P1 (at least 2 more package channels, good first issue triage, documentation expansion), plus `gito config` |
| v2.0 | Extensibility | UI tests for all 14 commands, customizable key bindings, AI provider abstraction, conflict resolution helper. The major version only goes up when config files or command behavior change incompatibly |

## How to contribute

1. Pick an item from the roadmap and check whether an issue already exists
   for it; if not, create one with the `feature_request` template.
2. Agree on the approach in the issue before starting. For L-sized items,
   share the design first.
3. Pass the verification steps in
   [CONTRIBUTING.md](../CONTRIBUTING.md) (`gofmt -l .`, `go build ./...`,
   `go vet ./...`, `go test -race ./...`) and open the PR with a
   Conventional Commits message.
4. If this is your first contribution, start with an S-sized item or one
   labelled `good first issue`.

## Roadmap update rules

- A PR that finishes an item flips its checkbox to `[x]`, only when the
  result is actually verifiable in the repository.
- Each release, check the milestone table and the numbers in "Current
  state" (coverage, latest tag) and fix them if needed.
- Priority changes and item additions or removals are proposed by PR and
  reviewed by a maintainer; state the reason in the PR description.
- Items with no progress for 6 months or more are discussed in an issue
  before being cleaned up.

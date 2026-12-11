# gito roadmap (English summary)

> This is a summary of the Korean [ROADMAP.md](ROADMAP.md), which is the full and authoritative version. If they differ, the Korean file wins. Please keep both in sync.

The latest release is v1.5.0. Every item can be discussed and changed through issues and pull requests. Sizes are rough effort: S (within a day), M (a few days), L (a week or more).

## Vision and principles

gito handles common git tasks quickly and safely in a keyboard-driven TUI.

- **Small, focused subcommands.** One command does one job. Deepening existing commands comes before adding new ones.
- **Safe by default.** Irreversible actions ask for confirmation, and `internal/git` keeps option-injection checks (such as `--end-of-options`).
- **Minimal, readable code.** One Bubble Tea model per command, and `internal/git` never imports the TUI. The repeated structure makes new commands easy to add.

## Current status

- 18 subcommands: commit, log, branch, status, stash, tag, remote, diff, reflog, blame, rebase, cherry-pick, conflict, undo, worktree, config, hooks, run. 16 appear in the menu; hooks and run do not.
- Messages in en, ko, ja, zh.
- AI commit messages: OrcaRouter by default, OpenAI-compatible providers selectable (see [ai-commit.md](ai-commit.md)).
- Config file (`./gito.json` or `~/.config/gito/config.json`): `lang`, `theme`, `commit_types`, `keys`, `hooks`, `hooks_policy`.
- Releases: tag-based GoReleaser for linux/darwin/windows on amd64/arm64, plus a Homebrew tap. Latest tag is v1.5.0.
- CI: gofmt, build, vet, `go test -race` with a coverage summary, gosec, install smoke test, shellcheck. Windows runs build and test (without `-race`). Build and test also run on ubuntu and macos with Go 1.24 and the latest stable. Dependabot updates dependencies weekly.
- Test coverage: `internal/git` about 84%, `internal/ai` about 80%, `internal/i18n` about 93%, `internal/config` about 89%, `internal/hooks` about 87%. All subcommand screens and the menu have UI tests.
- Changes are recorded in `CHANGELOG.md` and the GitHub release notes. Release cadence is 4 to 6 weeks (see [CONTRIBUTING.md](../CONTRIBUTING.md)).
- Not yet available: tooling that keeps release notes and `CHANGELOG.md` in sync. This is done by hand in release PRs.

## P0. Stability and quality

Make existing features dependable.

- [x] **Expand UI tests (L)**: branch, stash, remote, diff, rebase, cherry-pick, undo, worktree.
- [x] **CI coverage report (S)**: per-package coverage visible on every PR.
- [x] **Windows CI (M)**: build and test on `windows-latest`.
- [x] **macOS CI and Go version matrix (S)**: `macos-latest` with Go 1.24 and the latest stable.
- [x] **Error path review (M)**: no hangs or panics on git failures, conflicts, or empty repositories, pinned by tests.

## P1. Growth and adoption

Make gito easy to find, install, and contribute to.

- [x] **CHANGELOG and release cadence (S)**
- [x] **good first issue triage (S)**: labels created and S-sized items filed as issues (#40 to #47).
- [ ] **More package channels (M)**: Scoop, winget, AUR, nix, each documented in the README.
- [ ] **Refresh the demo (S)**: regenerate `docs/demo.gif` from `demo.tape` to show recent features.
- [x] **Expand docs (M)**: per-command guides and key binding tables in `docs/` (see [commands.md](commands.md)).
- [x] **"Add a new command" guide (S)**: step-by-step example in CONTRIBUTING.

## P2. Features

- [x] **`gito config` command (M)**: change `lang`, `theme`, `commit_types` from the TUI.
- [x] **Custom key bindings (M)**: configurable keys, with conflicts reported as errors.
- [x] **Conflict resolution helper (L)**: pick ours/theirs during rebase or cherry-pick ([design](design/conflict-helper.md), Korean).
- [x] **Interactive stash push (M)**: stash selected files or hunks.
- [ ] **Conventional Commits check (S)**: warn on malformed messages, switchable in config.
- [x] **AI provider abstraction (M)**: an interface in `internal/ai`, with a second provider example.

## P3. Ecosystem

- [x] **Custom command hooks (L)**: external commands registered in config and shown in the menu, with the security model written first ([design](design/custom-hooks.md), Korean).
- [ ] **Community translation guide (S)**: how to add a locale and find missing translations.
- [ ] **Telemetry-free metrics (S)**: review public metrics (stars, downloads, issue response time) each quarter, with no remote collection.

## Milestones

v1.5.0 is the latest release; the next version is v1.6. These targets are proposals and will be adjusted.

| Version | Goal | Done when |
| --- | --- | --- |
| v1.5 | Quality foundation | At least half of the P0 UI test expansion, CI coverage report, Windows CI, CHANGELOG |
| v1.6 | Wider adoption | All of P1 (at least 2 new package channels, good first issue triage, docs), `gito config` |
| v2.0 | Extensibility | UI tests for all 14 commands, custom key bindings, AI provider abstraction, conflict helper. The major version is bumped only for incompatible config or behavior changes |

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

# Changelog

All notable changes to gito are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

Entries are written from the Conventional Commit history, using the same rule as
the GitHub release notes in `.goreleaser.yaml`: `feat:` and `fix:` changes are
listed, while `docs:`, `test:`, `chore:` and `ci:` changes are left out unless
they affect users. Releases are planned every 4 to 6 weeks (see
[CONTRIBUTING.md](CONTRIBUTING.md#releases)).

## [Unreleased]

### Added

- `gito sync` can force push when the branch and its upstream have diverged. After a rejected push it suggests a fetch, and `P` then lists the remote commits that would be dropped and the remote commit it expects. It pushes only after you type the branch name, with `git push --force-with-lease=<ref>:<hash>` using the hash shown on screen, so git refuses if the remote moved in the meantime. `main`, `master` and the default branch ask once more, and branches in `protected_branches` are refused. gito never uses `--force` or a lease without a hash.

### Fixed

- `gito log` with the lanes on (`t`) and a filter that hides commits (`m`, `--merges`, `--no-merges`, `--author`, dates, `-S`, `-G`) no longer opens a lane for each parent the filter hides. Those lanes stayed open to the bottom of the list, so the graph filled with vertical lines after a screen of merges and the rows grew wider with every page. On git.git with `--merges`, all 21,625 merges left 20,639 lanes open and the layout held 468 MB; on rails/rails with `--no-merges` it held 2.9 GB. Lines to hidden parents are now left out, as in `git log --graph`.
- The merge badge in `gito log` also names the branch in `Merge pull request #1 from owner:branch` and in the `Merge remote branch 'origin/x'` subjects of older git versions.

## [1.8.0] - 2027-01-02

### Added

- `gito graph` shows the commit history with branches and merges drawn as lanes, labeled with branches, tags and HEAD. The lanes are computed from each commit's parents and loaded 500 commits at a time as you scroll. A narrow terminal draws fewer lanes, Hangul and other wide characters are measured as two columns, and `enter` opens the same commit detail as `gito log`. `a` adds remote branches. `gito help`, the menu and shell completion list it. (#90)
- `gito log` marks merge commits with their number of parents and the merged branch read from the subject (`[merge ×2 ← feature]`), and shows branches, tags and HEAD on each row. `--merges` and `--no-merges` select merges or leave them out, and `m` switches between all commits, merges only and no merges on the screen. `t` draws the graph lanes of `gito graph` for the listed commits (off by default; with a path they follow git's simplified history). In the detail of a merge, `p` switches from the combined diff to the diff against each parent in turn, in `gito log` and `gito graph`. The existing filters, `/` search and 500-commit pages work as before. (#93)

### Removed

- Scoop is no longer a supported install method, and the READMEs no longer list it. The `mrkayhyun/scoop-bucket` repository is archived. On Windows, use the release archive or `go install`. `packaging/scoop/gito.json` is still generated but not maintained as an install channel. (#91)

## [1.7.0] - 2027-01-01

### Added

- `gito pr` shows the current branch's GitHub pull request (number, title, state, review decision and a check summary), lists your open pull requests and those waiting for your review, checks one out with `gh pr checkout`, and opens a new one with `gh pr create`. It runs your own `gh` in the background and never handles a token; without `gh` or a login it only explains what is missing. The new pull request form fills the title and body from the commits since the base branch, and `ctrl+g` asks the configured AI provider for a draft, with the same secret masking as AI commit messages. Checkout and create ask first. `gito help`, the menu and shell completion list it. (#86)

### Changed

- **Behavior change:** building from source (`go install github.com/mrkayhyun/gito@latest`) now needs Go 1.25 or newer instead of 1.24.7, because golang.org/x/text 0.39.0 and later require it. With an older Go, `go install` downloads a Go 1.25 toolchain when `GOTOOLCHAIN` is `auto` (the default), and stops with a `requires go >= 1.25.0` error when it is `local`, as in the official `golang` Docker images. Release binaries, Homebrew and Scoop are not affected; release binaries are now built with Go 1.26. (#87)

### Security

- Update golang.org/x/text from 0.3.8 to 0.41.0. 0.39.0 fixes an infinite loop in `unicode/norm` on invalid UTF-8 ([GHSA-jpjm-c3r5-q96r](https://github.com/advisories/GHSA-jpjm-c3r5-q96r), CVE-2026-56852, GO-2026-5970), and 0.41.0 fixes a panic in `secure/precis` on crafted input (CVE-2026-56851, GO-2026-6629). The gito binary links only `x/text/transform` (on Windows, through Bubble Tea) and never called either affected package, but dependency scanners reported the old version. (#87, #88)
- Update golang.org/x/sys to 0.47.0, which fixes an integer overflow in `windows.NewNTUnicodeString` (GO-2026-5024). gito does not call it. (#88)

## [1.6.1] - 2026-12-31

### Added

- `gito doctor` checks the git version (2.23 or newer), git identity, config files, hooks and AI provider settings, and exits 1 when something is broken. It reports API keys only as set or not set and strips credentials from base URLs. It works outside a repository and makes no network requests. `gito help` and shell completion list it. (#80)
- Release archives get signed build provenance (GitHub artifact attestations). Check a download with `gh attestation verify gito_<version>_<os>_<arch>.tar.gz --repo mrkayhyun/gito`. (#82)
- Scoop manifest (`packaging/scoop/gito.json`) for installing on Windows from its raw URL. winget manifests and an AUR `PKGBUILD` (`gito-tui-bin`) are kept in `packaging/` but not published yet. `packaging/update-manifests.sh` regenerates them from a release's `checksums.txt`, and `go test` checks the committed copies. (#43, #44, #46)

### Changed

- **Behavior change:** `gito branch`: switching to a remote branch of any remote now checks out the local branch of the same name, or creates it to track the remote branch. Before, only `origin/` entries did this, and a branch of another remote left HEAD detached. Remote names that contain `/` are handled. (#81)

### Fixed

- `gito status`: `Space` on a staged rename unstages both paths. Before, only the new path was unstaged and the old path's deletion stayed staged, so the next commit deleted that file. (#81)
- `gito status`: unstaging works in a repository with no commits yet. Before, it failed with `fatal: could not resolve HEAD`. (#81)
- `gito status`: an error message is cleared by the next key press instead of staying on screen. (#81)
- `gito branch`: branches checked out in another linked worktree are listed by name, so switch, rename, delete and the protected-branch check work on them. Before, they kept git's `+ ` prefix. The symbolic `remotes/origin/HEAD -> origin/main` entry is no longer listed as a branch. (#81)
- `gito tag`: annotated tags show the hash of the commit they point to. Before, the commit hash and the tag object hash were shown joined together. (#81)
- `gito blame`: the file picker opens files with non-ASCII names, such as Korean names. Before, git returned them C-quoted and they could not be opened. (#81)
- The branch create and rename, tag create, reflog branch and worktree add forms clear the error from an earlier failed attempt once an attempt succeeds. (#81)

## [1.6.0] - 2026-12-30

### Changed

- AI commit suggestions now redact secret-like strings (AWS keys, GitHub tokens, private key blocks, JWT-like strings, `password`/`secret`/`token`/`api_key` values) from the staged diff before sending it, for both OrcaRouter and OpenAI-compatible providers. This is best-effort, not a guarantee. Truncated diffs now say how many bytes were sent. To send the full diff, set `GITO_AI_FULL_DIFF=1` or `"ai": {"send_full_diff": true}` in the user config.
- **Behavior change:** `ai.send_full_diff` is read only from the user config (`~/.config/gito/config.json`) or `GITO_AI_FULL_DIFF`. A repository `gito.json` that sets it is ignored, so a cloned repository can no longer turn secret redaction off.
- **Behavior change:** repository hooks may not set any `LD_*` variable or the shell and interpreter variables that make a command load other code (such as `BASH_ENV`, `NODE_OPTIONS`, `PYTHONPATH`, `PERL5OPT`, `JAVA_TOOL_OPTIONS`). A repository hook that sets one is disabled, even if it was trusted before, and `gito hooks` shows the reason. User config hooks are not affected. The trust screen now lists each hook's `cwd` and `env`, and the confirmation screen shows `env`.
- `gito commit`: `a` (amend) on the confirm step now asks before replacing the last commit.
- `gito log` parses options. Put `--` before a path that starts with `-`.

### Added

- `gito sync` fetches, pulls and pushes the current branch and shows ahead/behind counts. Pull only fast-forwards. Push asks first, never adds a force option, and sets the upstream on the first push.
- `gito log` filters: `-S <text>`, `-G <regex>`, `--author`, `--since` and `--until`, combined with paths.
- `gito log` loads the next 500 commits when you reach the end of the list, and stops a full-history search you have moved on from.
- `protected_branches` in the config: names or globs of branches that `gito branch` refuses to delete.
- The commit wizard can check the message against the Conventional Commits format and show a warning on the confirm screen. It never blocks the commit. Set `"commit_lint": true` in `gito.json` to turn it on (default off). Allowed types come from `commit_types`. (#40)

### Fixed

- AI commit suggestions are now offered when only an OpenAI-compatible provider such as Ollama is configured. Before, the key appeared only with `ORCAROUTER_API_KEY` set. The screen names the model the diff is sent to.
- `gito log`: the title line no longer scrolls off the top of the list.
- `gito remote`: a fetch that needs a password fails with git's message instead of waiting for input the screen cannot take.
- `gito config`: the last commit type can now be deleted. With none configured the defaults apply, and the screen says so. Other `gito.json` keys are kept.
- `gito config`: `ctrl+c` now asks before discarding unsaved changes, like `esc` and `q`. From the commit type screens it returns to the list and shows the same prompt.
- `gito stash` push now lists new (untracked) files, marked `(new)`. Selecting one asks for confirmation, then stashes it with `-u` and removes it from the working tree. Ignored files are not listed.
- `gito status` and `gito stash` act on the exact file when run from a subdirectory or when a file name contains glob characters such as `*`. Before, they could stage, discard or stash a different file.
- `gito rebase` and `gito cherry-pick` refuse to start while a rebase, merge, cherry-pick or revert is already in progress, instead of aborting the operation the user had open.
- Commit subjects, author and branch names and diff text are shown with terminal escape sequences removed (colors are kept), so a repository cannot write the clipboard, change the window title or redraw the screen.
- `gito undo` resets to the commit the preview showed and refuses if HEAD moved while the prompt was open. Before, a commit made in another terminal could be discarded.
- `gito stash` drops, pops and applies the entry the user selected, even if another stash was pushed meanwhile.
- `gito rebase`, `gito cherry-pick` and `gito undo` ignore keys while the command runs, so a repeated `y` no longer starts it twice.
- `install.sh --uninstall` no longer drops the rest of `~/.zshrc` when the end marker is missing, and keeps a symlinked rc file and its permissions.

## [1.5.0] - 2026-12-11

### Changed

- **Behavior change:** `gito rebase` and `gito cherry-pick` no longer abort automatically when a conflict occurs. The operation stays in progress and gito opens the `gito conflict` screen, where you resolve the hunks and continue, or abort. There is no option to restore the old behavior. Failures that are not conflicts are still rolled back.

### Added

- `gito conflict`: screen listing conflicted files and their hunks during a merge, rebase or cherry-pick, with side labels that match the operation. Resolve hunks with ours, theirs or both, resolve whole files or delete/modify conflicts, then continue or abort after a confirmation. A backup ref is created under `refs/gito/conflict-backup/` before the first change.
- `gito config` to change `lang`, `theme` and `commit_types` from a TUI and save them to the config file.
- Custom key bindings for the launcher menu through a `keys` section in the config file. Conflicting keys are reported as an error.
- Custom hooks, which register external commands in the config file:
  - `gito hooks` lists hooks and manages trust for repository hooks. Repository hooks are loaded only when `hooks_policy.allow_repo_hooks` is set in the user config and the SHA-256 of the hooks section has a matching trust entry. Approval covers only the hooks section, not the files hooks point to. The trust store is safe against concurrent gito processes.
  - `gito run <name>` runs a hook after a confirmation screen and shows the result in a viewer. Hooks run without a shell, with a timeout and an output cap.
  - Hooks with `output: "terminal"` run with the terminal handed over to the hook (editors, interactive tools) and return to gito afterwards. They have no timeout and show only the exit code.
  - Registered hooks appear below the built-in commands in the launcher menu, and `gito run <name>` completes hook names in bash, zsh and fish (reads configuration only, never runs a hook).
  - Texts are available in en, ko, ja and zh. See [docs/commands.md](docs/commands.md) and [SECURITY.md](SECURITY.md) for the trust model.
- AI provider abstraction: `internal/ai.Provider` interface and `GITO_AI_PROVIDER=openai` for OpenAI-compatible endpoints such as Ollama. OrcaRouter stays the default.
- `gito stash` can push selected files or hunks (`s`); unselected changes stay in the working tree.
- Per-command key binding guide in [docs/commands.md](docs/commands.md).
- This CHANGELOG and a documented release cadence of 4 to 6 weeks.

## [1.4.0] - 2026-10-15

### Added

- Log search, path arguments, shell completion and a light-terminal theme (#25).

## [1.3.0] - 2026-09-22

### Added

- Safe hunk staging and unstaging in `gito status`.

## [1.2.1] - 2026-09-17

### Fixed

- `gito tag` validates the ref target of `CreateTag` against option injection (#22).
- `install.sh` rejects an `INSTALL_DIR` that contains shell-injecting characters (#23).

## [1.2.0] - 2026-09-10

### Added

- `gito rebase`, `gito cherry-pick`, `gito undo` and `gito worktree` (#18).
- Optional AI commit message suggestions through OrcaRouter (#15). See
  [docs/ai-commit.md](docs/ai-commit.md).

### Fixed

- The Homebrew formula is published into the `Formula/` directory of the tap.

## [1.1.1] - 2026-08-11

### Added

- English README, MIT license, VHS demo and the GoReleaser release pipeline.
- SECURITY, CONTRIBUTING and CODE_OF_CONDUCT documents, issue and PR templates.

### Fixed

- The Go module path is declared as `github.com/mrkayhyun/gito`, so
  `go install github.com/mrkayhyun/gito@latest` works.

## [1.1.0] - 2026-07-23

### Added

- Multi-language UI (en, ko, ja, zh) with locale auto-detection.
- Menu shortcut for the 10th command and an `esc` key to go back in commit confirmation.
- Remote tag deletion asks for confirmation, and the commit form shows a subject length hint.

### Security

- Ref and remote arguments passed to `git` are guarded against option injection.

## [1.0.0] - 2026-07-09

### Added

- `gito commit`, `log`, `branch`, `status`, `stash`, `tag`, `remote`, `diff`,
  `reflog` and `blame` commands.
- Interactive launcher menu.

## [0.2.0] - 2026-07-22

The `v0.2.0` tag sits on a side branch of the history that was never merged
into the `v1.1.x` line. Its `rebase`, `cherry-pick`, `undo` and `worktree`
commands first shipped in 1.2.0.

[Unreleased]: https://github.com/mrkayhyun/gito/compare/v1.8.0...HEAD
[1.8.0]: https://github.com/mrkayhyun/gito/compare/v1.7.0...v1.8.0
[1.7.0]: https://github.com/mrkayhyun/gito/compare/v1.6.1...v1.7.0
[1.6.1]: https://github.com/mrkayhyun/gito/compare/v1.6.0...v1.6.1
[1.6.0]: https://github.com/mrkayhyun/gito/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/mrkayhyun/gito/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/mrkayhyun/gito/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/mrkayhyun/gito/compare/v1.2.1...v1.3.0
[1.2.1]: https://github.com/mrkayhyun/gito/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/mrkayhyun/gito/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/mrkayhyun/gito/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/mrkayhyun/gito/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/mrkayhyun/gito/releases/tag/v1.0.0
[0.2.0]: https://github.com/mrkayhyun/gito/releases/tag/v0.2.0

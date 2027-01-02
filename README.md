<div align="center">

# gito

**A keyboard-driven Git interface for the terminal.**

Stage part of a file, find the commit that changed it, or resolve a conflict one hunk at a time.

[![CI](https://github.com/mrkayhyun/gito/actions/workflows/ci.yml/badge.svg)](https://github.com/mrkayhyun/gito/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mrkayhyun/gito?sort=semver)](https://github.com/mrkayhyun/gito/releases)
[![Release downloads](https://img.shields.io/github/downloads/mrkayhyun/gito/total?label=release%20downloads)](https://github.com/mrkayhyun/gito/releases)
[![MIT](https://img.shields.io/badge/license-MIT-yellow.svg)](LICENSE)

English · [한국어](README.ko.md)

[Install](#install) · [19 commands](#commands) · [Key bindings](docs/commands.md) · [FAQ](docs/faq.md) · [vs lazygit/gitui](docs/comparison.md) · [Contribute](CONTRIBUTING.md)

<img src="docs/demo.gif" alt="Stage the second hunk in server.toml, search the log for timeout and open the matching commit, then view the merged branches in gito graph, the merge badges, graph lanes and merge filter in gito log, and a merge diff against each parent" width="920">

</div>

## Install

You need Git on your `PATH`. Choose one installation method.

| Platform | Install |
| --- | --- |
| macOS or Linux with Homebrew | `brew install mrkayhyun/tap/gito` |
| Go 1.25 or newer | `go install github.com/mrkayhyun/gito@latest` |
| macOS, Linux or Windows | Download the [release archive](https://github.com/mrkayhyun/gito/releases/latest) for your OS and CPU, extract it and put the binary on your `PATH`. |

Run `gito version` to verify your installation. With `go install`, add `$(go env GOPATH)/bin` to your `PATH` if you haven't set `GOBIN`.

## Try it in a repository

Run `gito` to open the launcher, or jump straight to a task. Each command returns to the shell when you quit. The UI supports English, Korean, Japanese and Chinese, including over SSH.

```bash
gito status       # review changes before staging
gito log src/     # limit history to a directory
gito blame main.go
```

### Stage part of a file

In the demo, `server.toml` has two edits. Only the logging change belongs in the next commit.

1. In `gito status`, select a modified text file and press `d`.
2. Press `n` to select the next hunk or `p` to go back. The arrow keys scroll the diff. The `▶` marker tracks the selection.
3. Press `Space` to stage the selection. Press `q` to return. The file appears under both **Staged** and **Unstaged** when edits remain. Open the staged diff to unstage a hunk the same way.

The working file stays intact. If the file or index changed after the preview, press `r` to refresh and review the new diff. For new or deleted files, staged renames, binary files, mode changes, symlinks, submodules and conflicts, use file-level actions or Git.

### Find a change

In `gito log`, press `/` and type a subject, author or hash. In the demo, `timeout` narrows nine commits to one. Press `Enter` to finish filtering and search beyond the loaded history if needed. Press `Enter` again to inspect the patch.

### See merges and branches

Run `gito graph` to see branches and merges drawn as lanes, with branches, tags and HEAD on each commit. In `gito log`, a merge commit starts with a badge such as `[merge ×2 ← feature/metrics]`. Press `t` to draw the same lanes next to the list and `m` to show only merges or hide them. In the detail of a merge, `p` switches from the combined diff to the diff against each parent in turn. In the demo, two feature branches were merged into `main`.

### Resolve a conflict

When a rebase or cherry-pick stops on a conflict, gito opens the [conflict screen](docs/commands.md#conflict). Run `gito conflict` to reopen it, including during a merge. Read the side labels, choose `o`, `t` or `b` (both) for each hunk, then press `w` to write and stage the file. Once all conflicts are resolved, `c` continues the operation. `A` asks to abort it. Quitting with `q` leaves it in progress.

## Commands

The launcher lists 19 built-in commands. Use `↑` and `↓` to move or `1`–`9` and `0` to open the first ten directly. Run `gito hooks` and `gito run <name>` from the shell.

| Command | Task | Key bindings |
| --- | --- | --- |
| [`status`](docs/commands.md#status) | Stage a file or just one hunk | `d` diff · `n` / `p` hunk · `Space` toggle |
| [`commit`](docs/commands.md#commit) | Compose a commit in five steps | `y` commit · `e` edit · `a` amend at confirmation |
| [`log [option] [path...]`](docs/commands.md#log) | Search commits by subject, author, hash, changed text or date | `/` search · `m` merges · `t` graph · `Enter` open |
| [`branch`](docs/commands.md#branch) | Filter, switch, create, rename or delete branches | `Enter` switch · `Ctrl+B` create · `Ctrl+R` rename |
| [`diff`](docs/commands.md#diff) | Compare branches or tags | `Enter` select base, then target |
| [`stash`](docs/commands.md#stash) | Stash tracked changes or restore a stash | `s` select files · `h` hunks in selection · `p` pop |
| [`tag`](docs/commands.md#tag) | Create, push or delete tags | `c` create · `p` push · `d` details |
| [`remote`](docs/commands.md#remote) | Fetch and inspect ahead/behind counts | `f` fetch · `F` fetch all · `r` refresh |
| [`reflog`](docs/commands.md#reflog) | Recover a commit on a new branch | `b` create branch here |
| [`blame [file]`](docs/commands.md#blame) | Trace the last change to each line | `Enter` open file |
| [`graph`](docs/commands.md#graph) | See branches and merges as lanes, with branch, tag and HEAD labels | `Enter` detail · `a` remote branches |
| [`sync`](docs/commands.md#sync) | Fetch, fast-forward pull and push the current branch; force push with lease after typing the branch name | `f` fetch · `l` pull · `p` push · `P` force push |
| [`pr`](docs/commands.md#pr) | See the current branch's GitHub pull request, list yours and those waiting for your review, check one out or open a new one (uses `gh`) | `tab` view · `c` checkout · `n` new PR |
| [`rebase`](docs/commands.md#rebase) | Reorder, combine, reword or drop commits | `K` / `J` move · `Enter` review · `y` run |
| [`cherry-pick`](docs/commands.md#cherry-pick) | Apply selected commits from another branch | `Space` select · `Enter` review · `y` run |
| [`conflict`](docs/commands.md#conflict) | Resolve merge, rebase or cherry-pick conflicts | `o` / `t` / `b` choose sides · `w` write and stage |
| [`undo`](docs/commands.md#undo) | Reset to the previous HEAD | `s` soft · `h` hard · `y` confirm |
| [`worktree`](docs/commands.md#worktree) | Manage working trees | `a` add · `n` new branch · `D` remove |
| [`config`](docs/commands.md#config) | Edit language, theme and commit types | `←` / `→` change · `s` save |
| [`hooks`](docs/commands.md#hooks) | Inspect hooks and manage repository trust | `t` trust · `u` revoke |
| [`run <name>`](docs/commands.md#run) | Review and run a named hook | `y` run · `Esc` cancel |

`gito undo` refuses to reset immediately after a branch switch. Use `git switch -` to return to the previous branch. A hard reset can discard uncommitted work. Review `gito status` first.

Run `gito help` for the command list. `gito config` also works outside a repository. If something does not work after installing, run [`gito doctor`](docs/commands.md#doctor). It checks git, the config files, hooks and the AI provider settings, and never prints a key. Use `Esc` to leave most lists and `q` or `Esc` to return from a detail view.

### Shell completion

```bash
# bash (~/.bashrc)
source <(gito completion bash)
# zsh (~/.zshrc, after compinit)
source <(gito completion zsh)
# fish
gito completion fish > ~/.config/fish/completions/gito.fish
```

## Configuration (optional)

Define commit types to match your team's conventions. Config is resolved in this order:

1. `./gito.json` (current directory, takes precedence)
2. `~/.config/gito/config.json`

```json
{
  "lang": "en",
  "theme": "auto",
  "commit_types": [
    {"key": "feat", "label": "feat      A new feature"},
    {"key": "fix",  "label": "fix       A bug fix"},
    {"key": "docs", "label": "docs      Documentation only"}
  ]
}
```

The launcher menu keys can be changed with a `keys` section, for example `"keys": {"menu": {"quit": ["q"]}}`. Conflicting keys are reported as an error. See [docs/commands.md](docs/commands.md#launcher-menu).

`"protected_branches": ["main", "release/*"]` makes `gito branch` refuse to delete the branches it matches, and `gito sync` refuse to force push them. `*` does not cross a `/`. Only one config file is read, so repeat the setting in `./gito.json` if a repository has one.

Run `gito config` to change `lang`, `theme` and `commit_types` from a TUI instead of editing the file by hand.
It saves to the file above (creating `~/.config/gito/config.json` if none exists), keeps other keys, and the changes apply on the next run.

Without config, gito uses Conventional Commits defaults (feat/fix/docs/style/refactor/test/chore).
The `lang` field (`en` / `ko` / `ja` / `zh`) takes precedence over `GITO_LANG` and the system locale.

Colors adapt to light and dark terminal backgrounds automatically. If your terminal does not report its
background (some SSH/tmux setups), force it with `"theme": "light"` / `"dark"` or `GITO_THEME=light|dark`
(the environment variable wins). `NO_COLOR=1` disables colors entirely.

### Optional commit suggestions

After [configuring a provider](docs/ai-commit.md), press `a` on the **type selection** screen of `gito commit` to send the staged diff to that model. Check `git diff --cached` for sensitive content first. On the **confirmation** screen, `a` amends the previous commit.

## Custom hooks

Register your own commands and run them from gito. Hooks are listed below the built-in commands in the launcher menu (no number shortcuts), and `gito run <name>` runs one directly. A hook never runs on its own: only when you select it.

```json
{
  "hooks_policy": {"allow_repo_hooks": false},
  "hooks": [
    {"name": "lint", "title": "Run lint", "command": "make", "args": ["lint"], "timeout_sec": 120},
    {"name": "pr", "command": "gh", "args": ["pr", "create", "--head", "{branch}", "--fill"], "output": "terminal"}
  ]
}
```

- `command` and `args` are an argument list, never a shell string. Placeholders: `{repo}`, `{branch}`, `{head}`.
- `output` is `capture` (default: output shown in a scrollable viewer, 60 s timeout by default, at most 600, 1 MiB output cap, `esc` cancels) or `terminal` (the terminal is handed to the hook, no timeout).
- The hook gets a minimal environment. Secret-looking variables are not passed unless a user hook lists them in `env_passthrough`.
- A confirmation screen shows the exact command line before it runs.
- Hooks in `~/.config/gito/config.json` are yours. Hooks in a repository's `gito.json` stay disabled unless you set `hooks_policy.allow_repo_hooks` to `true` in your user config and trust the repository from `gito hooks` (`t`). Trust is tied to the `hooks` section only, so it does not cover changes to scripts a hook calls. See [SECURITY.md](SECURITY.md) and [docs/commands.md](docs/commands.md#hooks).

## Build from source

```bash
git clone https://github.com/mrkayhyun/gito && cd gito
go build -o gito .
./gito version
```

Optionally, run `./install.sh` to install to `~/.local/bin` and add a `PATH` block to `~/.zshrc`. Set `INSTALL_DIR` to choose another directory. Use the same directory with `./install.sh --uninstall` to remove the binary and the block.

## Development

Built in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss). Each screen has its own model in `internal/ui`. Git commands live in `internal/git`. See the [translation guide](docs/translation-guide.md) and [demo instructions](docs/README.md).

```bash
go build ./...     # build
go vet ./...       # static analysis
go test -race ./...      # tests (the git layer is verified against real temp repos)
```

## Contributing

Issues and pull requests are welcome — see [CONTRIBUTING.md](CONTRIBUTING.md).

Planned work and priorities are in the [roadmap](docs/ROADMAP.en.md) (English summary; the full roadmap is [in Korean](docs/ROADMAP.md)).

Security problems should be reported privately; see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE) © mrkayhyun

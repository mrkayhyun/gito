# FAQ

Short answers to the questions people ask before and right after installing gito. For key bindings see [commands.md](commands.md). For how gito differs from lazygit and gitui see [comparison.md](comparison.md).

## Getting started

### What is gito?

A terminal program that runs one Git task per screen: stage part of a file, search the log, pick commits to cherry-pick, resolve a conflict hunk by hunk. Each command (`gito status`, `gito log`, `gito conflict` ...) opens its screen and returns to the shell when you quit. Running `gito` with no arguments opens a launcher that lists every command.

### How is it different from lazygit or gitui?

lazygit and gitui are workspaces you stay in, with more features such as line staging. gito opens one screen per task and asks before anything that can lose work. See [comparison.md](comparison.md) for a table.

### What do I need?

Git 2.23 or newer on your `PATH`. gito runs the `git` command for every operation, so your own git config, credential helper and hooks apply as usual. Prebuilt binaries exist for macOS, Linux and Windows on amd64 and arm64. Building from source needs Go 1.25 or newer.

### How do I install it?

See [Install](../README.md#install): Homebrew, `go install`, or a release archive. Run `gito version` afterwards.

### Something does not work after installing. Where do I start?

Run `gito doctor`. It checks the git version and identity, which config file is in use and whether it is valid, hooks that wait for trust, and the AI provider settings, then prints `[ok]`, `[warn]` or `[fail]` for each. It exits 1 if anything failed. It never prints API keys and makes no network requests. See [commands.md](commands.md#doctor).

### Why does it say "This is not a git repository"?

Every command except `gito config` and `gito doctor` works on the repository in the current directory. `cd` into a repository, or create one with `git init`.

## Safety

### Can gito lose my work?

The commands that can discard changes are listed in [destructive-actions.md](destructive-actions.md), together with what each one asks before it runs. Discarding a file, a hard undo, dropping a stash, deleting a branch or tag, and removing a worktree all ask for `y` first. The only force push is `P` in `gito sync`: it uses `--force-with-lease` with the remote commit shown on screen and runs only after you type the branch name. Plain push never forces, and `gito sync` pulls with `--ff-only`, so it never creates a merge commit behind your back.

### I ran the wrong thing. How do I go back?

`gito undo` resets to the previous `HEAD` from the reflog, soft by default. `gito reflog` lets you put a new branch on any earlier commit. A hard reset still throws away uncommitted changes, so check `gito status` first.

### Can I stop gito from deleting `main`?

Yes. Add `"protected_branches": ["main", "release/*"]` to your config. `gito branch` then refuses to delete matching branches, and `gito sync` refuses to force push them. `*` does not cross a `/`.

## Configuration

### Where does gito read its settings?

From `./gito.json` in the current directory if it exists, otherwise from `~/.config/gito/config.json`. Only one file is read. `gito config` edits that file from a TUI, and `gito doctor` tells you which one is in use and whether it parses.

### Can I change the language or colors?

The UI is in English, Korean, Japanese and Chinese. gito picks one from `GITO_LANG`, then `LC_ALL`, `LC_MESSAGES` and `LANG`. A `"lang"` entry in the config overrides them. Colors follow the terminal background. If detection is wrong (some SSH and tmux setups), set `"theme": "light"` or `"dark"`, or `GITO_THEME`. `NO_COLOR=1` turns colors off.

### Can I rebind keys?

The launcher menu keys can be changed with a `keys` section in the config. Other screens use fixed keys for now. Per-screen key settings are on the [roadmap](ROADMAP.en.md).

### Does gito support the mouse?

No. Every action has a key, and screens are designed to be used from the keyboard only.

## AI commit messages

### Is AI required?

No. AI suggestions are off until you set a provider, and nothing is sent anywhere until you press `a` on the commit type screen. Without a key, `gito commit` works as a plain wizard.

### Which providers work? Can I use a local model?

OrcaRouter is the default. Any OpenAI-compatible endpoint works with `GITO_AI_PROVIDER=openai`, including OpenAI, Ollama and LM Studio. For Ollama, set `GITO_AI_BASE_URL=http://localhost:11434/v1` and `GITO_AI_MODEL` to a model you pulled. No API key is needed for a local server. See [ai-commit.md](ai-commit.md).

### What is sent to the provider?

Only the staged diff (`git diff --cached`), cut to 60 KB. Strings that look like secrets (private keys, tokens, `password=` values) are replaced with `[REDACTED]` first. Redaction is pattern matching, so review your staged changes before pressing `a`. `GITO_AI_FULL_DIFF=1` or `"ai": {"send_full_diff": true}` turns redaction off.

## GitHub pull requests

### Does `gito pr` need a GitHub token?

No. `gito pr` runs the [GitHub CLI](https://cli.github.com) (`gh`) you already use, so it sees what `gh` can see. gito never reads or stores a token. Without `gh`, or before `gh auth login`, the screen only explains what is missing. See [commands.md](commands.md#pr).

### Does it work with GitLab or Bitbucket?

Not yet. `gito pr` works with GitHub and GitHub Enterprise repositories that `gh` supports.

### Is my diff sent anywhere when I write a pull request?

Only if you set up an AI provider and press `ctrl+g` in the new pull request form. Then the commit subjects and the diff against the base branch go to that provider, with the same secret masking and size limit as AI commit messages. Without a provider, `ctrl+g` builds the body from the commit list locally.

## Hooks

### Can I add my own commands?

Yes. Hooks in your config appear in the launcher below the built-in commands, and `gito run <name>` runs one directly. A hook is an argument list, never a shell string. A confirmation screen shows the exact command line before it runs, unless a hook in your own config sets `"confirm": false`. Repository hooks always ask. See [Custom hooks](../README.md#custom-hooks).

### Will a cloned repository run hooks on my machine?

Not unless you allow it twice. Hooks in a repository's `gito.json` stay disabled until you set `hooks_policy.allow_repo_hooks` to `true` in your own config and trust that repository in `gito hooks`. Trust is tied to the exact `hooks` section, so any change to it needs trust again. It does not cover scripts a hook calls. See [SECURITY.md](../SECURITY.md).

## Privacy and project

### Does gito collect usage data?

No. gito has no telemetry and makes no network requests of its own. The only outgoing connections are the git commands you run (fetch, pull, push), the `gh` commands `gito pr` runs for you, and the AI provider you configured, when you ask for a suggestion.

### Is the AUR package `gito-bin` this project?

No. `gito-bin` on the AUR is [another project named gito](https://github.com/AlvaroHoux/gito). This project's package is prepared as `gito-tui-bin`. See [packaging/README.md](../packaging/README.md).

### How do I report a bug or ask for a feature?

Open an issue at [github.com/mrkayhyun/gito/issues](https://github.com/mrkayhyun/gito/issues) and include the output of `gito version` and `gito doctor`. Report security problems privately as described in [SECURITY.md](../SECURITY.md).

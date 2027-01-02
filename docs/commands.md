# Command guides

Key bindings for every `gito` command. They are taken from each screen's key handling in [`internal/ui`](../internal/ui), so they describe what the code accepts. If a screen is not listed below a table, it has no other keys.

Run `gito` with no arguments for the launcher menu, or `gito <command>` from inside a Git repository.

## Common behavior

- `ctrl+c` quits from any screen.
- Lists move with `↑`/`↓` or `k`/`j`. Where noted, `g`/`G` jump to the top/bottom.
- Screens that read a typed filter or name (`branch`, `blame`, `log` search) use `↑`/`↓` only, since letters go to the input.
- Detail, diff and output screens return to the list with `q` or `esc`. Scrolling uses the viewport keys (arrows, `PgUp`/`PgDn`).
- Confirmation prompts accept `y` (or `Y`) to proceed. Any other key cancels, except where noted.

## Launcher menu

`gito` or `gito menu`.

| Key | Action |
|-----|--------|
| `↑`/`k`/`ctrl+p`, `↓`/`j`/`ctrl+n` | Move |
| `g` / `G` | First / last item |
| `enter`, `l`, `→` | Open the selected command |
| `q`, `esc` | Quit |

These keys can be changed with a `keys` section in the config file (launcher menu only for now). Actions are `quit`, `up`, `down`, `top`, `bottom` and `select`; an overridden action replaces its default keys:

```json
{"keys": {"menu": {"quit": ["q"], "down": ["j", "down"]}}}
```

If a key is bound to two actions on the same screen, or is reserved (`ctrl+c` and the digits), gito prints an error that names the keys and actions and does not start the menu.

## commit

`gito commit` is a 5-step wizard: type, scope, subject, body, confirm. Commit types come from [`gito.json`](../README.md#configuration-optional).

| Step | Key | Action |
|------|-----|--------|
| Type | `↑`/`k`, `↓`/`j` | Choose a type |
| Type | `enter` | Next step |
| Type | `a` | Generate an AI suggestion (only when AI is configured, see [ai-commit.md](ai-commit.md)) |
| Type | `q` | Quit |
| Scope, Subject, Body | `enter` | Next step (subject must not be empty) |
| Scope, Subject, Body | `esc` | Previous step |
| Confirm | `y`, `enter` | Create the commit |
| Confirm | `a` | Amend the previous commit with this message (asks `y` to confirm) |
| Confirm | `e` | Edit the subject |
| Confirm | `r` | Regenerate the AI suggestion (only when AI is configured) |
| Confirm | `esc` | Back to the body |
| Confirm | `n` | Quit without committing |

While an AI suggestion is loading, only `ctrl+c` is accepted.

### Conventional Commits check

AI suggestions redact secret-like strings (AWS keys, GitHub tokens, private keys, JWTs, `password`/`secret`/`token`/`api_key` values) from the staged diff before sending it and cap its size. This is best-effort, not a guarantee. To send the full diff, set `GITO_AI_FULL_DIFF=1` or `"ai": {"send_full_diff": true}` in the user config (`~/.config/gito/config.json`; a repository `gito.json` cannot turn redaction off). See [ai-commit.md](ai-commit.md#secret-redaction).

Set `"commit_lint": true` in `gito.json` (or `~/.config/gito/config.json`) to check the message on the confirm step. gito warns when the header is not `type(scope): description`, the type is not in `commit_types`, the description or scope is malformed, or the body is not separated by a blank line. The warning never blocks the commit. The default is off, and `gito config` keeps the key as it is.

## log

`gito log [option] [path...]`. With paths, only commits touching those paths are shown.

| Option | Shows commits |
|--------|---------------|
| `-S <text>` | that add or remove an occurrence of the text |
| `-G <regex>` | whose changed lines match the regex (not together with `-S`) |
| `--author <regex>` | whose author name or email matches |
| `--since <date>`, `--until <date>` | in a date range, in any form git accepts (`2026-01-31`, `"2 weeks ago"`) |
| `--merges` | that are merges (two or more parents) |
| `--no-merges` | that are not merges (not together with `--merges`) |
| `--` | treats everything after it as a path |

For example, `gito log -S retryLimit --since "3 months ago" internal/`. Options combine, and `/` searches within the result. The list loads 500 commits and reads more when you reach the end.

Each row shows the commit's branches, tags and HEAD (`HEAD → main` for the checked-out branch), as in `gito graph`. A merge commit starts with a badge that gives its number of parents and, when the subject names it, the merged branch: `[merge ×2 ← feature]`. The branch is read from the subjects git and GitHub write (`Merge branch 'feature'`, `Merge remote-tracking branch 'origin/x'` or the older `Merge remote branch 'origin/x'`, `Merge pull request #12 from owner/feature` or `owner:feature`); any other subject leaves it out.

`t` draws the graph lanes to the left of the hashes. It is off by default, and turning it on reloads the list children before parents (`git log --topo-order`). The lanes use the same layout as `gito graph`, but only for the commits this list selects (HEAD, with the options above); `gito graph` shows every branch. With a path the lanes follow the history git simplifies for that path (`--parents`), so every line ends at a listed commit. With `-S`, `-G`, `--author`, dates, `--merges` or `--no-merges`, no line is drawn to a parent the filter hides, as in `git log --graph`, so a commit whose parents are all hidden ends its lane. gito asks git which parents the filter keeps, one extra `git log --no-walk` per page. The lanes are hidden while a `/` search narrows the list. A narrow terminal draws fewer lanes, and Hangul and other wide characters count as two columns.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `g` / `G` | Top / bottom |
| `/` | Search by subject, author or hash |
| `m` | Switch between all commits, merges only (`--merges`) and no merges (`--no-merges`); reloads the list |
| `t` | Show or hide the graph lanes (reloads the list) |
| `enter` | Open the commit detail |
| `esc` | Clear an active filter, otherwise quit |
| `q` | Quit |

In the search box, `enter` keeps the filter and returns to navigation (on a truncated history it also searches the full history), `esc` clears the filter, and `↑`/`↓` move through results. In the detail view, `q` or `esc` goes back.

The detail of a merge commit opens on git's combined diff (`git show`, the same as `--cc`). `p` steps to the diff against the first parent, then the second and any further parent (`git diff <parent> <commit>`), and then back to the combined diff. The line under the subject says which one is shown. `gito graph` opens the same detail.

## branch

`gito branch` filters as you type.

| Key | Action |
|-----|--------|
| `↑`/`ctrl+p`, `↓`/`ctrl+n` | Move |
| type | Filter branches |
| `enter` | Switch to the selected branch |
| `ctrl+b` | Create a branch and switch to it |
| `ctrl+r` | Rename the selected branch |
| `ctrl+d` | Delete the selected branch (asks `y` to confirm) |
| `ctrl+x` | Force-delete the selected branch (asks `y` to confirm) |
| `esc` | Quit |

The current branch, remote branches and branches matching `protected_branches` in the [config](../README.md#configuration-optional) cannot be deleted. In the create and rename prompts, `enter` submits and `esc` cancels.

## status

`gito status` lists staged and unstaged files.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `space` | Stage or unstage the selected file |
| `a` | Stage all |
| `d` | Open the diff for the selected file |
| `D` | Discard changes to an unstaged file (asks `y` to confirm) |
| `q`, `esc` | Quit |

In the diff view:

| Key | Action |
|-----|--------|
| `n` / `p` | Select next / previous hunk |
| `space` | Stage or unstage the selected hunk |
| `r` | Reload the diff |
| `q`, `esc` | Back to the list |

See [Stage part of a file](../README.md#stage-part-of-a-file) for what hunk staging supports.

## stash

`gito stash`

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `enter`, `p` | Pop the selected stash |
| `a` | Apply the selected stash and keep it |
| `d` | Show the stash diff |
| `s` | Stash selected files or hunks (see below) |
| `D` | Drop the selected stash (asks `y` to confirm) |
| `q`, `esc` | Quit |

In the diff view, `q` or `esc` goes back.

Push view (`s`): `space` marks a file, `h` lists its hunks, `enter` stashes the marked files (or the current one). In the hunk list, `space` marks hunks and `enter` stashes them. Unselected changes stay in the working tree. New (untracked) files are listed with `(new)`. Stashing one asks `y` to confirm, because it is stashed with `-u` and removed from the working tree. Ignored files are never listed, and a new file cannot be split into hunks.

## tag

`gito tag`

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `g` / `G` | First / last tag |
| `enter`, `d` | Show tag detail |
| `c` | Create a tag on HEAD |
| `p` | Push the tag to `origin` |
| `P` | Delete the tag on `origin` (asks `y` to confirm) |
| `D` | Delete the local tag (asks `y` to confirm) |
| `q`, `esc` | Quit |

In the create form, `tab`/`↓` and `shift+tab`/`↑` switch between name and message. `enter` on the name moves to the message, and `enter` on the message creates the tag (an empty message makes the tag lightweight, a message makes it annotated). `esc` cancels. In the detail view, `q` or `esc` goes back.

## remote

`gito remote` shows remotes and ahead/behind counts.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `f` | Fetch the selected remote |
| `F` | Fetch all remotes |
| `r` | Refresh ahead/behind |
| `q`, `esc` | Quit |

In the fetch output view, `q` or `esc` goes back.

## sync

`gito sync` fetches, pulls and pushes the current branch, and shows how far it is ahead of (`↑`) and behind (`↓`) its upstream as of the last fetch.

| Key | Action |
|-----|--------|
| `f` | Fetch the tracked remote and prune deleted branches |
| `l` | Pull, fast-forward only |
| `p` | Push (asks `y` to confirm) |
| `P` | Force push with lease, when the branch and its upstream have diverged (type the branch name to confirm) |
| `tab` | Choose the remote to publish to, when the branch has no upstream and there are several remotes |
| `r` | Refresh the counts without fetching |
| `q`, `esc` | Quit |

Pull never creates a merge commit, and `p` never forces. If the two sides have diverged, merge or rebase with git first, or replace the remote commits with `P`. The first push of a branch sets its upstream.

When a push is rejected because the remote has commits you don't have, the screen suggests fetching (`f`). After the fetch the branch shows as diverged, and `P` offers a force push. The confirmation lists the remote commits the push drops (up to 10, then a count) and the remote commit it expects, and runs only after you type the remote branch name exactly and press `enter`. For `main`, `master`, git's `init.defaultBranch` and the remote's default branch (`refs/remotes/<remote>/HEAD`) it asks `y` once more. Branches in `protected_branches` cannot be force pushed. gito runs `git push --force-with-lease=<ref>:<hash> --end-of-options <remote> <branch>:<ref>` with the hash the screen showed, never `--force` or a lease without a hash, so git refuses if anyone pushed in the meantime. Fetch again to see their commits before trying again. git cannot ask for a password here, so use a credential helper or an SSH agent.

## pr

`gito pr` shows GitHub pull requests through your own [GitHub CLI](https://cli.github.com) (`gh`). gito runs `gh` for every request and never reads or stores a token. If `gh` is not installed or not logged in, the screen says so and does nothing else; run `gh auth login` and open it again. Every `gh` call runs in the background, so the screen keeps responding while GitHub answers.

The screen has three views:

1. **Current branch**: number, title, state (`OPEN`, `DRAFT`, `MERGED`, `CLOSED`), review decision, a check summary (`✓` passed, `✗` failed, `●` pending, `–` skipped), the branches, the author, the URL and the start of the description.
2. **My PRs**: your open pull requests in this repository.
3. **Review requested**: open pull requests that ask for your review.

| Key | Action |
|-----|--------|
| `tab` / `shift+tab`, `1`–`3` | Change view |
| `↑`/`k`, `↓`/`j`, `g` / `G` | Move in a list |
| `enter`, `c` | Check out the selected pull request with `gh pr checkout` (asks `y` to confirm) |
| `n` | New pull request from the current branch |
| `r` | Reload the current view |
| `q`, `esc` | Quit |

`n` opens a form with the title, the base branch (the repository's default branch) and the body. With one commit since the base, the title is its subject; otherwise it is the branch name. The body lists the commit subjects. In the form:

| Key | Action |
|-----|--------|
| `tab` / `shift+tab` | Next / previous field (`enter` also moves on from the title and base; in the body it starts a new line) |
| `ctrl+g` | Rewrite the draft. With an [AI provider](ai-commit.md) set up, it writes the title and body from the commit subjects and the diff against the base, which are masked like the commit message diff before they are sent. Without one, it rebuilds the body from the commit list |
| `ctrl+s` | Create the pull request with `gh pr create` (asks `y` to confirm) |
| `esc` | Leave the form |

The branch must be pushed first (`gito sync`, then `p`); `ctrl+s` refuses until it has an upstream, and the confirmation warns about local commits that are not pushed yet. gito refuses a second pull request when one is already open for the branch. Titles, descriptions, branch names and error messages from GitHub have terminal control sequences removed before they are shown.

## diff

`gito diff` compares two refs (branches or tags).

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `enter` | First press selects the base, second selects the target and shows the diff |
| `esc` | Step back from target to base selection, otherwise quit |
| `q` | Quit |

Choosing the same ref twice shows an error. In the diff view, `q` or `esc` returns to the picker.

## reflog

`gito reflog` browses the reflog. Recovery is non-destructive: it creates a new branch.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `g` / `G` | First / last entry |
| `b` | Create a branch at the selected entry |
| `q`, `esc` | Quit |

In the branch name prompt, `enter` creates the branch and `esc` cancels.

## blame

`gito blame [file]`. With a file argument (exactly one, and it must be tracked), the blame view opens directly. Without one, you pick a file first.

| Screen | Key | Action |
|--------|-----|--------|
| File picker | `↑`/`ctrl+p`, `↓`/`ctrl+n` | Move |
| File picker | type | Filter files |
| File picker | `enter` | Open blame for the file |
| File picker | `esc` | Quit |
| Blame view | `q`, `esc` | Back to the picker (quits when opened with a file argument) |

## graph

`gito graph`. Shows the history of HEAD, every local branch and every tag, with branches and merges drawn as lanes. The lanes are computed from each commit's parents (`git log --topo-order`), not read from `git log --graph`. Each row shows the commit's branches, tags and HEAD (`HEAD → main` for the checked-out branch, `◉` for the HEAD commit), then the subject and, on terminals 60 columns or wider, the author and date.

The graph loads 500 commits and reads the next 500 as you move near the end. On a narrow terminal fewer lanes are drawn; `…` marks hidden lanes, and a commit in a hidden lane is drawn in the last visible one. Hangul and other wide characters count as two columns when subjects are cut to fit.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `PgUp` / `PgDn` | Page up / down |
| `g` / `G` | Top / last loaded commit |
| `enter` | Open the commit detail (the same view as `gito log`, with `p` for a merge's parents) |
| `a` | Show or hide remote branches (reloads the graph) |
| `q`, `esc` | Quit (in the detail view, go back) |

## rebase

`gito rebase` is a safe interactive rebase. A backup ref is created before it runs. If the rebase stops on a conflict it is not aborted: gito opens the conflict screen (`gito conflict`) so you can resolve and continue, or abort from there.

| Key | Action |
|-----|--------|
| `↑`/`k`/`ctrl+p`, `↓`/`j`/`ctrl+n` | Move |
| `g` / `G` | First / last commit |
| `p` | Mark pick |
| `r` | Reword (opens a message prompt) |
| `s` | Mark squash |
| `f` | Mark fixup |
| `d` | Mark drop |
| `K`, `shift+↑`, `ctrl+↑` | Move the commit up |
| `J`, `shift+↓`, `ctrl+↓` | Move the commit down |
| `enter` | Review the plan and go to confirmation |
| `q`, `esc` | Quit |

In the reword prompt, `enter` saves and `esc` cancels. At the confirmation prompt, `y` runs the rebase and any other key returns to the list.

## cherry-pick

`gito cherry-pick` picks commits from another branch. If a pick stops on a conflict it is not aborted: gito opens the conflict screen (`gito conflict`) so you can resolve and continue, or abort from there.

| Screen | Key | Action |
|--------|-----|--------|
| Branch list | `↑`/`k`, `↓`/`j` | Move |
| Branch list | `g` / `G` | First / last branch |
| Branch list | `enter` | Load that branch's commits |
| Branch list | `q`, `esc` | Quit |
| Commit list | `↑`/`k`, `↓`/`j` | Move |
| Commit list | `g` / `G` | First / last commit |
| Commit list | `space` | Select or deselect a commit |
| Commit list | `a` | Select all, or deselect all if all are selected |
| Commit list | `enter` | Go to confirmation (needs at least one selection) |
| Commit list | `q`, `esc` | Quit |
| Confirm | `y` | Run the cherry-pick |
| Confirm | any other key | Back to the commit list |

On the result screen, any key exits.

## undo

`gito undo` resets the last git operation. It refuses to run right after a branch switch (see the [README](../README.md#commands)).

| Key | Action |
|-----|--------|
| `s`, `enter` | Soft undo (go to confirmation) |
| `h` | Hard undo (go to confirmation) |
| `q`, `esc` | Quit |

At the confirmation prompt, `y` runs the undo and any other key returns to the previous screen.

## worktree

`gito worktree`

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `g` / `G` | First / last worktree |
| `a` | Add a worktree for an existing branch |
| `n` | Add a worktree on a new branch |
| `D` | Remove the selected worktree (asks `y` to confirm; the main worktree cannot be removed) |
| `q`, `esc` | Quit |

In the add form, `tab`/`↓` and `shift+tab`/`↑` switch between path and branch. `enter` on the path moves to the branch, and `enter` on the branch creates the worktree. `esc` cancels. On the result screen, any key exits.

## conflict

`gito conflict` shows the conflicted files of an in-progress merge, rebase or cherry-pick, and the hunks of each file. You resolve each hunk with one key, write the file, and continue or abort the operation without leaving the screen. See [the design](design/conflict-helper.md).

Each side of a hunk is labelled by what it means for the current operation. In a rebase, "Base side" is the branch you rebase onto and "My commit" is the commit being replayed. Binary files, files without readable markers and delete/modify conflicts are marked `!`: they have no hunks, so resolve them for the whole file (`O`/`T`, `K`/`x`).

Choices stay in memory until you press `w`, which writes the file atomically (keeping line endings and permissions) and stages it. A file with unresolved hunks is never written. Before the first change gito records `HEAD` under `refs/gito/conflict-backup/`; the ref is shown on screen. Whole-file choices, deleting, continuing and aborting ask for confirmation (`y` confirms, any other key cancels). `continue` is available once no conflicted file is left; a rebase can stop again on the next commit.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move between files (or hunks when the hunk pane is focused) |
| `tab` | Switch between the file and hunk panes |
| `n` / `p` | Next / previous hunk |
| `o` / `t` / `b` | Resolve the current hunk with the first side, the second side, or both (first side, then second) |
| `u` | Clear the choice of the current hunk |
| `w` | Write the file and stage it (all hunks must be resolved) |
| `O` / `T` | Use the first / second side for the whole file (asks first) |
| `K` | Keep the file of a delete/modify or one-sided add conflict |
| `x` | Delete the file of such a conflict (asks first) |
| `c` | Continue the operation when no conflicted file is left (asks first) |
| `A` | Abort the operation (asks first) |
| `q`, `esc` | Quit and leave the operation as it is |

## hooks

`gito hooks` lists the custom hooks from your user config and, if enabled, the repository's `gito.json`. Each row shows the hook name, its source and its state (runnable, needs trust, or disabled with a reason). Hooks also appear below the built-in commands in the launcher menu, where `enter` runs the selected one. See [Custom hooks](../README.md#custom-hooks) for the config format and [SECURITY.md](../SECURITY.md) for the trust model.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `enter` | Run the selected hook (shows the trust screen first if it needs trust) |
| `t` | Trust the repository hooks (needs `hooks_policy.allow_repo_hooks` in the user config) |
| `u` | Remove trust for this repository |
| `q`, `esc` | Quit |

Confirmation screen (shows the exact command line, working directory and source):

| Key | Action |
|-----|--------|
| `y`, `enter` | Run |
| `esc`, `n`, `q` | Cancel |

Trust screen: `y` trusts the repository's hooks section, `esc`, `n` or `q` cancels. Trust covers only the `hooks` section, not the files a hook calls.

While a `capture` hook runs, `esc` or `ctrl+c` cancels it and kills its process tree. `terminal` hooks own the terminal until they exit and cannot be cancelled by gito.

Result screen:

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Scroll |
| `PgUp`, `PgDn` | Scroll one page |
| `q`, `esc`, `enter` | Back to the list |

## run

`gito run <name>` runs one hook without opening the list. It goes through the same confirmation (or trust) screen, runs the hook, and shows the result. `q`, `esc` or `enter` on the result screen exits gito, and `esc` on the confirmation screen exits as well. Hook names complete in bash, zsh and fish. Hooks are never run by the launcher or completion on their own.

## doctor

`gito doctor` prints a report of what gito depends on, for the first run or when something stops working. It works outside a Git repository, reads only local files and environment variables, and makes no network requests.

| Section | What it checks |
| --- | --- |
| Git | `git` is on `PATH` and is 2.23 or newer (`git restore --staged` is the newest command gito uses); the current repository; `user.name` and `user.email` are set |
| Config | which file is in use (`./gito.json` in the current directory first, then `~/.config/gito/config.json`); invalid JSON, which gito otherwise ignores silently; invalid `lang`, `theme`, `commit_types` or `keys`; `protected_branches` globs that do not parse; unsupported `GITO_THEME` or `GITO_LANG` values |
| Hooks | hooks that are disabled and why; repository hooks that wait for trust in `gito hooks` |
| AI commit | the selected provider (`GITO_AI_PROVIDER`), model and endpoint; required variables that are missing; an API key sent over plain HTTP to a non-local host; secret redaction turned off |

Each line starts with `[ok]`, `[info]`, `[warn]` or `[fail]`. The exit code is 1 when any line is `[fail]` and 0 otherwise, so `gito doctor` can run in a script. API keys are only reported as `set` or `not set`. The endpoint is printed without user info, query string or fragment, so credentials embedded in a URL are not shown. doctor does not check that a key works, because that would send a request to the provider.

## config

`gito config` edits `lang`, `theme` and `commit_types` without hand-editing JSON. It works outside a Git repository.

It edits the file gito reads: `./gito.json` if it exists, otherwise `~/.config/gito/config.json` (created on first save). Keys gito does not manage are kept. The file is written atomically, and the changes apply the next time gito runs. If `GITO_THEME` is set, it still overrides the saved theme.

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `←`/`h`, `→`/`l`, `space` | Change the selected language or theme |
| `enter` | Change the language or theme, or open the commit types list |
| `s` | Save to the config file |
| `q`, `esc` | Quit (asks `y` to confirm when there are unsaved changes) |

In the commit types list:

| Key | Action |
|-----|--------|
| `↑`/`k`, `↓`/`j` | Move |
| `K` / `J` | Move the selected type up / down |
| `a` | Add a type |
| `e`, `enter` | Edit the selected type |
| `d` | Delete the selected type |
| `r` | Reset to the localized defaults |
| `q`, `esc` | Back to the settings list |

In the add and edit form, `tab`/`↓` and `shift+tab`/`↑` switch between key and label. `enter` on the key moves to the label, and `enter` on the label applies the change. Keys must be unique and contain no spaces. `esc` cancels. Changes in the list are only written to disk when you press `s` on the settings list.

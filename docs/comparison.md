# gito, lazygit and gitui

[lazygit](https://github.com/jesseduffield/lazygit) and [gitui](https://github.com/gitui-org/gitui) are the two best-known terminal Git interfaces. Both are mature, and if one of them already fits how you work, keep using it. This page explains where gito is different so you can decide in a minute.

The lazygit and gitui columns come from their READMEs and lazygit's `docs/Config.md`, checked against lazygit v0.69.0 and gitui 0.28.1. Corrections are welcome in an issue.

## The short version

- **lazygit** is a full-screen workspace with panels for files, branches, commits and stash side by side. It has the most features of the three, including line staging, bisect, custom patches and a commit graph.
- **gitui** is the same idea built for speed in Rust, with a libgit2-based backend and a focus on large repositories. Its README lists interactive rebase as not done yet.
- **gito** opens one screen per task (`gito status`, `gito log`, `gito conflict` ...) and returns to the shell when you quit. It has fewer features than lazygit and puts more weight on asking before anything that can lose work.

## Comparison

| | gito | lazygit | gitui |
| --- | --- | --- | --- |
| Layout | One screen per command, plus a launcher | Multi-panel workspace | Tabbed workspace |
| Language | Go, runs the `git` command | Go, runs the `git` command | Rust, its `asyncgit` crate built on libgit2 |
| Stage hunks | Yes | Yes | Yes |
| Stage single lines | No | Yes | Yes |
| Interactive rebase | Reorder, squash, reword, drop, with a backup ref | Yes, plus custom patches and amending old commits | Not yet (README road to 1.0) |
| Cherry-pick | Pick from another branch's list | Copy and paste commits | Not listed |
| Conflicts | Dedicated screen: ours, theirs or both per hunk, then continue or abort | Not listed | Not listed |
| Undo | `gito undo` (reflog, soft by default) and `gito reflog` recovery | `z` undo and redo through the reflog | Not listed |
| Commit graph | `gito graph` draws every branch and tag as lanes; `t` in `gito log` adds lanes to the list | Yes | Branch graph on the road to 1.0 |
| Bisect | No | Yes | Not listed |
| Worktrees | Yes | Yes | Not listed |
| Custom commands | Hooks as argument lists, confirmation before each run, repository hooks off until trusted | Flexible custom command system | Not listed |
| AI commit message | Optional, any OpenAI-compatible endpoint, secrets redacted before sending | No | No |
| Mouse | No | Yes (`gui.mouseEvents`, on by default) | No ("keyboard only control") |
| Key rebinding | Launcher only | All keys | All keys |
| UI languages | English, Korean, Japanese, Chinese | 10, including Korean, Japanese and Chinese | Not listed |
| Packages | Homebrew tap, `go install`, release archives | Most package managers | Most package managers |

"Not listed" means the README does not mention the feature. It does not mean the tool lacks it.

## When gito fits

- You live in the shell and want a screen for one job, not a workspace to stay in. `gito log src/` or `gito blame main.go` opens straight to the task.
- You want to see what an action will do before it happens. Every action that can lose work asks first, and gito never force-pushes; the full list is in [destructive-actions.md](destructive-actions.md).
- Your team shares a repository config and you do not want a cloned repository to run commands on your machine. Repository hooks need your explicit opt-in and trust, tied to a hash of the hook definitions.
- You want Korean, Japanese or Chinese UI text, or AI commit suggestions from a local model such as Ollama.

## When another tool fits better

- You stage individual lines, run bisect, or move hunks between old commits: use lazygit.
- You work in very large repositories and need the fastest UI: gitui publishes benchmarks for that case.
- You want the mouse or full key rebinding today: both lazygit and gitui have them. In gito only the launcher keys can be changed so far ([roadmap](ROADMAP.en.md)).

The tools do not conflict. They all work on the same repository, so you can use gito for conflicts and rebases and another tool for line staging.

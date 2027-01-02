# Destructive actions

Every gito action that can lose work, rewrite history or change a remote, and what stands between the key and the effect. `TestDestructiveActionsAskFirst` in [`internal/ui/destructive_test.go`](../internal/ui/destructive_test.go) checks that the actions marked "asks" run nothing on the first key and that `esc` cancels. When you add an action, add it here and to that test.

| Command | Key | Effect | Before it runs |
|---------|-----|--------|----------------|
| `branch` | `ctrl+d` | Delete a merged branch | asks; refused for current, remote and protected branches |
| `branch` | `ctrl+x` | Delete a branch with unmerged commits | asks; same refusals |
| `status` | `D` | Discard unstaged changes to a file | asks; **cannot be undone** |
| `stash` | `D` | Drop a stash | asks |
| `stash` push | `enter` | Move a new file out of the working tree | asks when a new file is selected |
| `tag` | `D` | Delete a local tag | asks |
| `tag` | `P` | Delete a tag on `origin` | asks |
| `worktree` | `D` | Remove a worktree | asks; git refuses one with changes |
| `undo` | `s` | Move HEAD back and keep the changes | asks |
| `undo` | `h` | Move HEAD back and drop uncommitted changes | asks; **uncommitted changes cannot be recovered** |
| `commit` | `a` | Replace the last commit | asks |
| `rebase` | `enter` | Rewrite commits | asks; creates a backup ref |
| `cherry-pick` | `enter` | Add commits | asks |
| `conflict` | `O`, `T`, `x`, `c`, `A` | Take one side, delete a file, continue, abort | asks; creates a backup ref of HEAD before the first change |
| `sync` | `p` | Push the current branch | asks; never forces |
| `sync` | `P` | Force push with `--force-with-lease=<ref>:<hash>`, replacing remote commits | only when diverged; lists the remote commits it drops; the branch name must be typed; main, master and default branches ask `y` once more; refused for protected branches; git refuses if the remote moved since the screen read it |
| `pr` | `enter`, `c` | Check out a pull request with `gh pr checkout` (switches branch) | asks |
| `pr` | `ctrl+s` | Open a pull request on GitHub with `gh pr create` | asks; refused until the branch is pushed |
| `hooks`, `run` | `enter` | Run an external command | asks unless the hook sets `confirm: false` in the user config |

These run on one key on purpose:

| Command | Key | Why |
|---------|-----|-----|
| `stash` | `p`, `enter` | git keeps the stash when popping it conflicts |
| `sync` | `l` | Fast-forward only, so no local commit can be lost |
| `tag` | `p` | Publishes a tag; git refuses to replace a different one on the remote |
| `conflict` | `w`, `K` | Writes the choices made on screen, after the backup ref |
| `branch` | `ctrl+r` | Renaming keeps every commit |

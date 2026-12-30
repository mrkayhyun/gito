package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// StashChangedFiles lists tracked files that differ from HEAD (staged or not).
func StashChangedFiles() ([]string, error) {
	out, err := exec.Command("git", "diff", "--name-only", "-z", "--no-renames", "HEAD").Output()
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// StashUntrackedFiles lists untracked files that are not ignored, relative to
// the repository root (the same base as StashChangedFiles).
func StashUntrackedFiles() ([]string, error) {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, fmt.Errorf("git repository root: %w", err)
	}
	root := strings.TrimSuffix(string(top), "\n")
	out, err := outGitRaw(root, "ls-files", "-z", "--others", "--exclude-standard", "--full-name")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(out, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// GetHeadPatch returns the diff of path in the working tree against HEAD.
// It is the input for StashPushHunks.
func GetHeadPatch(path string) (FilePatch, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return FilePatch{}, fmt.Errorf("git repository root: %w", err)
	}
	return getFilePatchRev(strings.TrimSuffix(string(out), "\n"), path, false, true)
}

// StashPushPaths stashes all changes of the given tracked paths and leaves
// every other change in the working tree. An empty message uses git's default.
func StashPushPaths(message string, paths []string) error {
	return StashPushPathsUntracked(message, paths, false)
}

// StashPushPathsUntracked is StashPushPaths that can also stash untracked
// files. With includeUntracked, untracked files among paths are stashed (git's
// -u), and the working tree copies are removed. Without it, an untracked path
// makes git fail with "did not match any file(s) known to git".
func StashPushPathsUntracked(message string, paths []string, includeUntracked bool) error {
	if len(paths) == 0 {
		return fmt.Errorf("no files selected")
	}
	// paths come from StashChangedFiles and StashUntrackedFiles, which are
	// relative to the repository root; runRepoPath runs at the root with
	// --literal-pathspecs.
	args := []string{"stash", "push"}
	if includeUntracked {
		args = append(args, "--include-untracked")
	}
	if message != "" {
		args = append(args, "-m", message)
	}
	args = append(args, "--")
	args = append(args, paths...)
	return runRepoPath(args...)
}

// StashPushHunks stashes only the selected hunks of a patch from GetHeadPatch.
// The stash entry is built from a temporary index, so the real index and the
// unselected hunks are never touched. The selected hunks are then reverted in
// the working tree (and in the index, when they were staged).
func StashPushHunks(patch FilePatch, selected []int, message string) error {
	if len(selected) == 0 || patch.root == "" {
		return fmt.Errorf("no hunks selected")
	}
	current, err := getFilePatchRev(patch.root, patch.Path, false, true)
	if err != nil {
		return err
	}
	if current.Content != patch.Content {
		return ErrStalePatch
	}
	var sb strings.Builder
	sb.WriteString(current.header)
	seen := map[int]bool{}
	for _, i := range selected {
		if i < 0 || i >= len(current.Hunks) || seen[i] {
			return fmt.Errorf("no selectable hunk")
		}
		seen[i] = true
	}
	for i := range current.Hunks {
		if seen[i] {
			sb.WriteString(current.Hunks[i].Text)
		}
	}
	selectedPatch := sb.String()

	if err := runGit(patch.root, nil, selectedPatch, "apply", "--reverse", "--check", "--whitespace=nowarn", "-"); err != nil {
		return fmt.Errorf("selected hunks do not apply to the working tree: %w", err)
	}

	tmp, err := os.MkdirTemp("", "gito-stash-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}
	if err := runGit(patch.root, env, "", "read-tree", "HEAD"); err != nil {
		return err
	}
	if err := runGit(patch.root, env, selectedPatch, "apply", "--cached", "--whitespace=nowarn", "-"); err != nil {
		return err
	}
	tree, err := outGit(patch.root, env, "write-tree")
	if err != nil {
		return err
	}
	head, err := outGit(patch.root, nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	branch, err := outGit(patch.root, nil, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || branch == "" {
		branch = "(no branch)"
	}
	subject := "WIP"
	if message != "" {
		subject = message
	}
	indexCommit, err := outGit(patch.root, nil, "commit-tree", tree, "-p", head, "-m", "index on "+branch+": "+subject)
	if err != nil {
		return err
	}
	title := "On " + branch + ": " + subject
	stash, err := outGit(patch.root, nil, "commit-tree", tree, "-p", head, "-p", indexCommit, "-m", title)
	if err != nil {
		return err
	}
	// `git stash store` rejects --end-of-options; stash is a hash from commit-tree,
	// so it cannot start with a dash.
	if err := runGit(patch.root, nil, "", "stash", "store", "-m", title, stash); err != nil {
		return err
	}
	if err := runGit(patch.root, nil, selectedPatch, "apply", "--reverse", "--whitespace=nowarn", "-"); err != nil {
		return fmt.Errorf("stash saved but working tree not reverted: %w", err)
	}
	// Best effort: drop the same hunks from the index if they were staged.
	_ = runGit(patch.root, nil, selectedPatch, "apply", "--cached", "--reverse", "--whitespace=nowarn", "-")
	return nil
}

func runGit(dir string, env []string, stdin string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(out)))
	}
	return nil
}

func outGit(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

// outGitRaw is outGit without trimming, for NUL separated output.
func outGitRaw(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}

package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// repoRoot returns the symlink-resolved top-level directory of the
// repository containing the current directory.
func repoRoot() (string, error) {
	out, err := outGit("", nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(out)
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	return root, nil
}

// resolveRepoPath validates that path (relative to root, as reported by
// git status) stays inside root and returns its absolute form. It is a pure
// lexical check plus symlink resolution of the parent directory; the leaf is
// checked separately because a symlink leaf must be refused, not followed.
func resolveRepoPath(root, path string) (string, error) {
	if path == "" {
		return "", errors.New("empty path")
	}
	if strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("invalid path %q", path)
	}
	if filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
		return "", fmt.Errorf("path %q must be relative to the repository root", path)
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the repository", path)
	}
	// Evaluate both sides so a root reached through a symlink (macOS /var ->
	// /private/var) or an 8.3 short name (Windows) compares consistently.
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	abs := filepath.Join(realRoot, clean)
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", path, err)
	}
	rel, err := filepath.Rel(realRoot, parent)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the repository", path)
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}

// ResolveFile writes content to path (relative to the repository root) and
// stages it. The write is atomic and keeps the original permission bits.
// Content that still contains conflict markers is refused before anything is
// written.
func ResolveFile(path string, content []byte) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	abs, err := resolveRepoPath(root, path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return fmt.Errorf("stat %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to write symlink %q", path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%q is not a regular file", path)
	}

	size := ConflictMarkerSize(abs)
	segs, perr := ParseConflicts(content, size)
	if perr != nil || HasMarkers(content, size) {
		return fmt.Errorf("%q still contains conflict markers", path)
	}
	for _, s := range segs {
		if s.Hunk != nil {
			return fmt.Errorf("%q still contains conflict markers", path)
		}
	}

	if err := atomicReplace(abs, content, info.Mode().Perm()); err != nil {
		return err
	}
	return runGit(root, nil, "", "--literal-pathspecs", "add", "--", path)
}

func atomicReplace(abs string, content []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".gito-resolve-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	fail := func(e error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return e
	}
	if _, err := tmp.Write(content); err != nil {
		return fail(fmt.Errorf("write temp file: %w", err))
	}
	if err := tmp.Chmod(perm); err != nil {
		return fail(fmt.Errorf("chmod temp file: %w", err))
	}
	if err := tmp.Close(); err != nil {
		return fail(fmt.Errorf("close temp file: %w", err))
	}
	if err := os.Rename(tmpName, abs); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace file: %w", err)
	}
	return nil
}

// ResolveFileSide resolves a whole file to stage 2 (Ours) or stage 3 (Theirs)
// and stages it. It is the way to resolve binary conflicts.
func ResolveFileSide(path string, side Choice) error {
	var flag string
	switch side {
	case Ours:
		flag = "--ours"
	case Theirs:
		flag = "--theirs"
	default:
		return fmt.Errorf("side must be Ours or Theirs")
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if _, err := resolveRepoPath(root, path); err != nil {
		return err
	}
	if err := runGit(root, nil, "", "--literal-pathspecs", "checkout", flag, "--", path); err != nil {
		return err
	}
	return runGit(root, nil, "", "--literal-pathspecs", "add", "--", path)
}

// ResolveDeleted resolves a delete/modify conflict (DU, UD): keep stages the
// file as it exists in the working tree, otherwise the file is removed.
func ResolveDeleted(path string, keep bool) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if _, err := resolveRepoPath(root, path); err != nil {
		return err
	}
	if keep {
		return runGit(root, nil, "", "--literal-pathspecs", "add", "--", path)
	}
	return runGit(root, nil, "", "--literal-pathspecs", "rm", "-q", "--force", "--", path)
}

// operationHasState reports whether git still holds in-progress state for op.
func operationHasState(op Operation) bool {
	switch op {
	case OpMerge:
		return gitPathExists("MERGE_HEAD")
	case OpCherryPick:
		return gitPathExists("CHERRY_PICK_HEAD")
	case OpRebase:
		return gitPathExists("rebase-merge") || gitPathExists("rebase-apply")
	case OpRevert:
		return gitPathExists("REVERT_HEAD")
	}
	return false
}

var noEditor = []string{"GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true"}

// stagedMarkerFiles lists staged text files whose index content still has
// conflict markers.
func stagedMarkerFiles(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "diff", "--cached", "--name-only", "-z", "--diff-filter=AM").Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --cached: %w", err)
	}
	var bad []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" {
			continue
		}
		blob, err := exec.Command("git", "-C", root, "show", ":"+p).Output()
		if err != nil {
			continue
		}
		if HasMarkers(blob, ConflictMarkerSize(filepath.Join(root, filepath.FromSlash(p)))) {
			bad = append(bad, p)
		}
	}
	return bad, nil
}

// ContinueOperation continues op once every conflict is resolved. It refuses
// while unmerged paths remain or while a staged file still has markers.
func ContinueOperation(op Operation) error {
	switch op {
	case OpMerge, OpCherryPick, OpRebase:
	default:
		return fmt.Errorf("continue is not supported for %s", op)
	}
	st, err := GetConflictState()
	if err != nil {
		return err
	}
	if len(st.Files) > 0 {
		return fmt.Errorf("%d conflicted file(s) remain, resolve them first", len(st.Files))
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	bad, err := stagedMarkerFiles(root)
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return fmt.Errorf("staged files still contain conflict markers: %s", strings.Join(bad, ", "))
	}

	switch op {
	case OpMerge:
		if err := runGit(root, noEditor, "", "merge", "--continue"); err != nil {
			if operationHasState(OpMerge) {
				if err2 := runGit(root, noEditor, "", "commit", "--no-edit"); err2 != nil {
					return fmt.Errorf("%v; fallback: %v", err, err2)
				}
			} else {
				return err
			}
		}
		if operationHasState(OpMerge) {
			return errors.New("merge is still in progress after continue")
		}
	case OpCherryPick:
		if err := runGit(root, noEditor, "", "cherry-pick", "--continue"); err != nil {
			return err
		}
		if operationHasState(OpCherryPick) {
			return errors.New("cherry-pick is still in progress after continue")
		}
	case OpRebase:
		// A rebase may legitimately stop again on the next commit's conflict.
		if err := runGit(root, noEditor, "", "rebase", "--continue"); err != nil {
			return err
		}
	}
	return nil
}

// AbortOperation aborts op and verifies git's in-progress state is gone.
func AbortOperation(op Operation) error {
	var name string
	switch op {
	case OpMerge:
		name = "merge"
	case OpCherryPick:
		name = "cherry-pick"
	case OpRebase:
		name = "rebase"
	default:
		return fmt.Errorf("abort is not supported for %s", op)
	}
	if err := runGit("", noEditor, "", name, "--abort"); err != nil {
		return err
	}
	if operationHasState(op) {
		return fmt.Errorf("%s is still in progress after abort", name)
	}
	return nil
}

// CreateConflictBackupRef records HEAD under refs/gito/conflict-backup/ so the
// pre-resolution state can be recovered, and returns the ref name.
func CreateConflictBackupRef() (string, error) {
	head, err := outGit("", nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	ref := fmt.Sprintf("refs/gito/conflict-backup/%d-%s", time.Now().Unix(), randomHex(4))
	if err := runGit("", nil, "", "update-ref", "--end-of-options", ref, head); err != nil {
		return "", err
	}
	return ref, nil
}

// ErrHunkMismatch is returned by ResolveFileHunks when the file on disk no
// longer has the number of conflict hunks the caller saw.
var ErrHunkMismatch = errors.New("conflict hunks changed on disk")

// ResolveFileHunks applies one choice per conflict hunk of path (in file
// order), writes the result atomically and stages it. Every choice must be
// Ours, Theirs or Both; nothing is written otherwise. Line endings and
// unrelated text are preserved byte for byte.
func ResolveFileHunks(path string, choices []Choice) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	abs, err := resolveRepoPath(root, path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return fmt.Errorf("stat %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%q is not a regular file", path)
	}
	if info.Size() > MaxConflictViewBytes {
		return fmt.Errorf("%q is too large to resolve here", path)
	}
	// #nosec G304 -- abs comes from resolveRepoPath, which confines it to the repository.
	data, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("read %q: %w", path, err)
	}
	segs, err := ParseConflicts(data, ConflictMarkerSize(abs))
	if err != nil {
		return fmt.Errorf("%v: %w", err, ErrManualConflict)
	}
	n := 0
	for _, s := range segs {
		if s.Hunk != nil {
			n++
		}
	}
	if n != len(choices) {
		return fmt.Errorf("%w: %q has %d hunks, expected %d", ErrHunkMismatch, path, n, len(choices))
	}
	i := 0
	for _, s := range segs {
		if s.Hunk == nil {
			continue
		}
		switch choices[i] {
		case Ours, Theirs, Both:
			s.Hunk.Choice = choices[i]
		default:
			return fmt.Errorf("%w: hunk %d of %q", ErrUnresolved, i+1, path)
		}
		i++
	}
	out, err := RenderResolved(segs)
	if err != nil {
		return err
	}
	return ResolveFile(path, out)
}

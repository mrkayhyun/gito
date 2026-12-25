package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
)

// MaxConflictViewBytes is the largest file LoadConflictHunks will parse.
// Larger files are shown as "resolve manually" so the TUI never stalls.
const MaxConflictViewBytes = 5 << 20

// ErrManualConflict marks a file whose hunks cannot be shown (binary, too
// large, symlink or unparsable markers). Callers show it as "manual".
var ErrManualConflict = errors.New("manual resolution required")

// LoadConflictHunks reads the working-tree copy of path (relative to the
// repository root) and returns its conflict hunks in file order. It is
// read-only. Files that cannot be shown safely return an error wrapping
// ErrManualConflict.
func LoadConflictHunks(path string) ([]*ConflictHunk, error) {
	root, err := repoRoot()
	if err != nil {
		return nil, err
	}
	abs, err := resolveRepoPath(root, path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q is not a regular file: %w", path, ErrManualConflict)
	}
	if info.Size() > MaxConflictViewBytes {
		return nil, fmt.Errorf("%q is too large: %w", path, ErrManualConflict)
	}
	// #nosec G304 -- abs comes from resolveRepoPath, which confines it to the repository.
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("%q is binary: %w", path, ErrManualConflict)
	}
	segs, err := ParseConflicts(data, ConflictMarkerSize(path))
	if err != nil {
		return nil, fmt.Errorf("%v: %w", err, ErrManualConflict)
	}
	var hunks []*ConflictHunk
	for _, s := range segs {
		if s.Hunk != nil {
			hunks = append(hunks, s.Hunk)
		}
	}
	return hunks, nil
}

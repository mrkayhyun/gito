package git

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// ConflictKind classifies an unmerged path by its porcelain v2 XY code.
type ConflictKind int

const (
	BothModified  ConflictKind = iota // UU
	BothAdded                         // AA
	BothDeleted                       // DD
	DeletedByUs                       // DU
	DeletedByThem                     // UD
	AddedByUs                         // AU
	AddedByThem                       // UA
)

// String returns a stable identifier for the kind (not an i18n string).
func (k ConflictKind) String() string {
	switch k {
	case BothModified:
		return "both-modified"
	case BothAdded:
		return "both-added"
	case BothDeleted:
		return "both-deleted"
	case DeletedByUs:
		return "deleted-by-us"
	case DeletedByThem:
		return "deleted-by-them"
	case AddedByUs:
		return "added-by-us"
	case AddedByThem:
		return "added-by-them"
	}
	return "unknown"
}

// ConflictFile is one unmerged path.
type ConflictFile struct {
	Path   string
	Kind   ConflictKind
	Binary bool
	// Modes holds the file modes of stages 1 (base), 2 (ours) and 3 (theirs).
	// A stage that does not exist is "000000".
	Modes [3]string
}

// Operation is the git operation that produced the conflict.
type Operation int

const (
	OpNone Operation = iota
	OpMerge
	OpCherryPick
	OpRebase
	OpRevert
)

// String returns a stable identifier for the operation.
func (o Operation) String() string {
	switch o {
	case OpMerge:
		return "merge"
	case OpCherryPick:
		return "cherry-pick"
	case OpRebase:
		return "rebase"
	case OpRevert:
		return "revert"
	}
	return "none"
}

// Progress is the position within a multi-step operation (rebase). Both
// fields are zero when unknown or not applicable.
type Progress struct {
	Current int
	Total   int
}

// ConflictState describes an in-progress operation and its unmerged files.
type ConflictState struct {
	Op       Operation
	Files    []ConflictFile
	Progress Progress
}

// Side label identifiers. Callers map these to i18n strings.
const (
	SideCurrentBranch  = "current-branch"
	SideIncomingBranch = "incoming-branch"
	SidePickedCommit   = "picked-commit"
	SideBase           = "base"
	SideMyCommit       = "my-commit"
)

// SideLabels returns stable identifiers for what stage 2 ("ours") and stage 3
// ("theirs") mean for op. For rebase, stage 2 is the new base and stage 3 is
// the commit being replayed. Unknown operations return empty strings.
func SideLabels(op Operation) (ours, theirs string) {
	switch op {
	case OpMerge:
		return SideCurrentBranch, SideIncomingBranch
	case OpCherryPick, OpRevert:
		return SideCurrentBranch, SidePickedCommit
	case OpRebase:
		return SideBase, SideMyCommit
	}
	return "", ""
}

// GetConflictState reports the in-progress operation and unmerged files of
// the repository in the current directory.
func GetConflictState() (ConflictState, error) {
	out, err := exec.Command("git", "status", "--porcelain=v2", "-z").Output()
	if err != nil {
		return ConflictState{}, fmt.Errorf("git status: %w", err)
	}
	files, err := parseConflictStatus(out)
	if err != nil {
		return ConflictState{}, err
	}
	if len(files) > 0 {
		// Paths are relative to the repository root, not the current directory.
		root, err := repoRoot()
		if err != nil {
			return ConflictState{}, err
		}
		for i := range files {
			files[i].Binary = isBinaryConflict(root, files[i].Path)
		}
	}
	op, progress := detectOperation()
	return ConflictState{Op: op, Files: files, Progress: progress}, nil
}

// parseConflictStatus extracts the unmerged ("u") entries from
// `git status --porcelain=v2 -z` output.
//
// Format: u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
// With -z, entries are NUL separated and the path is not quoted. Rename
// entries ("2") carry an extra NUL-separated original path that is skipped.
func parseConflictStatus(data []byte) ([]ConflictFile, error) {
	var files []ConflictFile
	parts := bytes.Split(data, []byte{0})
	for i := 0; i < len(parts); i++ {
		rec := string(parts[i])
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '2':
			i++ // skip the original path
		case 'u':
			fields := strings.SplitN(rec, " ", 11)
			if len(fields) != 11 {
				return nil, fmt.Errorf("malformed unmerged entry: %q", rec)
			}
			kind, ok := conflictKindFromXY(fields[1])
			if !ok {
				return nil, fmt.Errorf("unknown conflict code %q", fields[1])
			}
			files = append(files, ConflictFile{
				Path:  fields[10],
				Kind:  kind,
				Modes: [3]string{fields[3], fields[4], fields[5]},
			})
		}
	}
	return files, nil
}

func conflictKindFromXY(xy string) (ConflictKind, bool) {
	switch xy {
	case "UU":
		return BothModified, true
	case "AA":
		return BothAdded, true
	case "DD":
		return BothDeleted, true
	case "DU":
		return DeletedByUs, true
	case "UD":
		return DeletedByThem, true
	case "AU":
		return AddedByUs, true
	case "UA":
		return AddedByThem, true
	}
	return 0, false
}

// isBinaryConflict reports whether the working-tree copy of path looks binary,
// using a NUL byte in the first 8000 bytes (git's own heuristic), or git
// diff --numstat reporting "-\t-".
func isBinaryConflict(root, path string) bool {
	// Only regular files are read: a symlink in the repo must not make gito
	// open its target.
	if abs, err := resolveRepoPath(root, path); err == nil {
		if fi, err := os.Lstat(abs); err == nil && fi.Mode().IsRegular() {
			// #nosec G304 -- abs comes from resolveRepoPath, which confines it to the repository
			if f, err := os.Open(abs); err == nil {
				buf := make([]byte, 8000)
				n, _ := f.Read(buf)
				_ = f.Close()
				if bytes.IndexByte(buf[:n], 0) >= 0 {
					return true
				}
			}
		}
	}
	out, err := outGitRaw(root, "--literal-pathspecs", "diff", "--numstat", "--", path)
	if err != nil {
		return false
	}
	return strings.HasPrefix(out, "-\t-\t")
}

// gitPathExists reports whether the given path under the git dir exists.
func gitPathExists(name string) bool {
	_, ok := gitPathStat(name)
	return ok
}

func gitPathStat(name string) (string, bool) {
	out, err := exec.Command("git", "rev-parse", "--git-path", name).Output()
	if err != nil {
		return "", false
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", false
	}
	if _, err := os.Stat(path); err != nil {
		return path, false
	}
	return path, true
}

func readGitPathInt(name string) int {
	path, ok := gitPathStat(name)
	if !ok {
		return 0
	}
	// #nosec G304 -- path is a git-internal file located by `git rev-parse --git-path`
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return n
}

// detectOperation identifies the operation in progress. Rebase is checked
// first because a rebase can also leave CHERRY_PICK_HEAD behind.
func detectOperation() (Operation, Progress) {
	switch {
	case gitPathExists("rebase-merge"):
		return OpRebase, Progress{
			Current: readGitPathInt("rebase-merge/msgnum"),
			Total:   readGitPathInt("rebase-merge/end"),
		}
	case gitPathExists("rebase-apply"):
		return OpRebase, Progress{
			Current: readGitPathInt("rebase-apply/next"),
			Total:   readGitPathInt("rebase-apply/last"),
		}
	case gitPathExists("MERGE_HEAD"):
		return OpMerge, Progress{}
	case gitPathExists("CHERRY_PICK_HEAD"):
		return OpCherryPick, Progress{}
	case gitPathExists("REVERT_HEAD"):
		return OpRevert, Progress{}
	}
	return OpNone, Progress{}
}

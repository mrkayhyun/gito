package git

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// MergeFilter selects commits by their number of parents.
type MergeFilter int

const (
	AllCommits MergeFilter = iota
	OnlyMerges             // --merges: commits with two or more parents
	NoMerges               // --no-merges: commits with at most one parent
)

// LogFilter narrows `git log`. The zero value selects every commit.
type LogFilter struct {
	Text   string // -S: commits changing the number of occurrences of this text
	Regex  string // -G: commits whose diff has a line matching this regex
	Author string // --author: regex on "Name <email>"
	Since  string // --since: any date git understands, e.g. "2 weeks ago"
	Until  string // --until
	Merges MergeFilter
	Paths  []string

	// Graph orders the commits for drawing lanes: children before parents
	// (--topo-order) and, with paths, the parents of the simplified history
	// (--parents) so every line ends at a listed commit. It selects the
	// same commits.
	Graph bool
}

// args returns the options and, after "--", the pathspecs. Each value is glued
// to its option in a single argument, so a value that starts with "-" is never
// parsed as an option, and neither is a path.
func (f LogFilter) args() []string {
	args := f.commitArgs()
	if len(f.Paths) > 0 {
		args = append(args, "--")
		args = append(args, f.Paths...)
	}
	return args
}

// commitArgs returns the options that decide from the commit alone whether
// it is listed: every option except the paths.
func (f LogFilter) commitArgs() []string {
	var args []string
	for _, o := range []struct{ flag, value string }{
		{"-S", f.Text},
		{"-G", f.Regex},
		{"--author=", f.Author},
		{"--since=", f.Since},
		{"--until=", f.Until},
	} {
		if o.value != "" {
			args = append(args, o.flag+o.value)
		}
	}
	switch f.Merges {
	case OnlyMerges:
		args = append(args, "--merges")
	case NoMerges:
		args = append(args, "--no-merges")
	}
	return args
}

// logArgs builds a `git log` invocation for f with extra options. Entries use
// the graph's format, so they carry parents and decorations.
func logArgs(extra []string, f LogFilter) []string {
	args := []string{"log", graphFormat, "--date=short", "--decorate=full"}
	if f.Graph {
		args = append(args, "--topo-order")
		if len(f.Paths) > 0 {
			args = append(args, "--parents")
		}
	}
	args = append(args, extra...)
	return append(args, f.args()...)
}

// logError adds git's own message (e.g. an invalid -G regex) to err.
func logError(err error, stderr string) error {
	if s := strings.TrimSpace(stderr); s != "" {
		return fmt.Errorf("git log: %s", s)
	}
	return fmt.Errorf("git log: %w", err)
}

// IsMerge reports whether c has more than one parent.
func (c CommitEntry) IsMerge() bool { return len(c.Parents) > 1 }

// MergedBranch reads the merged branch from a merge commit subject written by
// git or a hosting service, for example "Merge branch 'x' into main",
// "Merge remote-tracking branch 'origin/x'" or "Merge pull request #1 from
// owner/x" (or owner:x). Several branches are joined with ", ". It returns "" for any
// other subject, including merges of a tag or a commit.
func MergedBranch(subject string) string {
	if rest, ok := strings.CutPrefix(subject, "Merge pull request #"); ok {
		_, from, ok := strings.Cut(rest, " from ")
		if !ok {
			return ""
		}
		from, _, _ = strings.Cut(from, " ")
		// Drop the fork owner: GitHub writes "owner/branch", and in some
		// merges "owner:branch". Neither an owner nor a branch name can
		// contain ':'.
		i := strings.IndexAny(from, "/:")
		if i < 0 {
			return ""
		}
		return from[i+1:]
	}
	var rest string
	// "Merge remote branch" is what older versions of git wrote for
	// remote-tracking branches.
	for _, prefix := range []string{"Merge branch ", "Merge branches ", "Merge remote-tracking branch ", "Merge remote-tracking branches ", "Merge remote branch "} {
		if r, ok := strings.CutPrefix(subject, prefix); ok {
			rest = r
			break
		}
	}
	// rest is "'a'", "'a' into b" or "'a', 'b' and 'c' of url": read the
	// quoted names up to the first word that is not a separator.
	var names []string
	for rest != "" {
		if !strings.HasPrefix(rest, "'") {
			break
		}
		end := strings.Index(rest[1:], "'")
		if end <= 0 {
			return ""
		}
		names = append(names, rest[1:1+end])
		rest = rest[end+2:]
		switch {
		case strings.HasPrefix(rest, ", "):
			rest = rest[2:]
		case strings.HasPrefix(rest, " and "):
			rest = rest[5:]
		default:
			rest = ""
		}
	}
	return strings.Join(names, ", ")
}

// GetLogEntries returns the n most recent commits reachable from HEAD,
// optionally limited to commits touching paths.
func GetLogEntries(n int, paths ...string) ([]CommitEntry, error) {
	return GetLogPage(0, n, LogFilter{Paths: paths})
}

// GetLogPage returns up to n commits after skipping the newest skip, in the
// same order as GetLogEntries and limited by f. It lets a viewer page through
// history without loading all of it.
func GetLogPage(skip, n int, f LogFilter) ([]CommitEntry, error) {
	if !HasCommits() {
		return nil, nil
	}
	extra := []string{fmt.Sprintf("--max-count=%d", n), fmt.Sprintf("--skip=%d", skip)}
	cmd := exec.Command("git", logArgs(extra, f)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, logError(err, stderr.String())
	}
	var entries []CommitEntry
	for _, line := range strings.Split(string(out), "\n") {
		if e, ok := parseGraphLine(line); ok {
			entries = append(entries, e)
		}
	}
	if f.Graph && len(f.commitArgs()) > 0 {
		if err := markHiddenParents(entries, f); err != nil {
			return nil, err
		}
	}
	return entries, nil
}

// markHiddenParents sets HiddenParents on entries: the parents that f's
// options other than the paths leave out of the list. git log --graph draws
// no line to them either. Without this, each lane to such a parent stayed open
// to the bottom of the list; on git.git with --merges that is one lane per
// merge, over 20,000. With paths, --parents has already moved each parent to
// a commit that touches them, so only the other options are checked.
//
// git evaluates the options on the parents alone (--no-walk), read from
// stdin, so a page costs one more git call however many parents it has.
func markHiddenParents(entries []CommitEntry, f LogFilter) error {
	var parents []string
	seen := map[string]bool{}
	for _, e := range entries {
		for _, p := range e.Parents {
			if !seen[p] {
				seen[p] = true
				parents = append(parents, p)
			}
		}
	}
	if len(parents) == 0 {
		return nil
	}
	args := append([]string{"log", "--no-walk=unsorted", "--stdin", "--format=%H", "--no-show-signature"}, f.commitArgs()...)
	cmd := exec.Command("git", args...)
	cmd.Stdin = strings.NewReader(strings.Join(parents, "\n") + "\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return logError(err, stderr.String())
	}
	listed := map[string]bool{}
	for _, h := range strings.Fields(string(out)) {
		listed[h] = true
	}
	for i, e := range entries {
		for _, p := range e.Parents {
			if !listed[p] {
				entries[i].HiddenParents = append(entries[i].HiddenParents, p)
			}
		}
	}
	return nil
}

// SearchLog walks the whole history reachable from HEAD, limited by f,
// and returns up to limit commits for which match returns true,
// newest first. git's output is streamed, and git is stopped as soon as the
// limit is reached, so searching a huge history for a common term stays cheap.
// Cancelling ctx kills git and returns ctx.Err(); callers use it to abandon a
// search the user has moved on from.
func SearchLog(ctx context.Context, match func(CommitEntry) bool, limit int, f LogFilter) ([]CommitEntry, error) {
	if !HasCommits() || limit <= 0 {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, "git", logArgs(nil, f)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}

	var found []CommitEntry
	stopped := false
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		e, ok := parseGraphLine(sc.Text())
		if !ok || !match(e) {
			continue
		}
		found = append(found, e)
		if len(found) >= limit {
			stopped = true
			_ = cmd.Process.Kill()
			break
		}
	}
	scanErr := sc.Err()
	waitErr := cmd.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if stopped {
		return found, nil // killed on purpose; its exit status is meaningless
	}
	if scanErr != nil {
		return found, fmt.Errorf("git log: %w", scanErr)
	}
	if waitErr != nil {
		return found, logError(waitErr, stderr.String())
	}
	return found, nil
}

// GetParents returns the parents of the commit named by rev, first parent
// first, as recorded in the commit rather than simplified for a path.
func GetParents(rev string) ([]string, error) {
	out, err := exec.Command("git", "show", "-s", "--no-show-signature", "--format=%P", "--end-of-options", rev, "--").Output()
	if err != nil {
		return nil, fmt.Errorf("git show: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// parentDiffArgs compares a commit with one of its parents. Both hashes come
// after --end-of-options so neither can be read as an option.
func parentDiffArgs(parent, hash string) []string {
	return []string{"diff", "--color=always", "--stat", "-p", "--end-of-options", parent, hash}
}

// GetParentDiff shows hash's message followed by its changes against parent,
// the view of a merge commit from one side instead of the combined diff.
func GetParentDiff(hash, parent string) (string, error) {
	head, err := exec.Command("git", "show", "-s", "--color=always", "--end-of-options", hash, "--").Output()
	if err != nil {
		return "", fmt.Errorf("git show: %w", err)
	}
	diff, err := exec.Command("git", parentDiffArgs(parent, hash)...).Output()
	if err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	return string(head) + "\n\n" + string(diff), nil
}

// IsTrackedFile reports whether path (relative to the working directory) is a
// regular file tracked by git. Directories are rejected even though
// `git ls-files` would match files beneath them, and the path is matched
// literally so glob characters cannot widen it.
func IsTrackedFile(path string) bool {
	if path == "" {
		return false
	}
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	return exec.Command("git", "--literal-pathspecs", "ls-files", "--error-unmatch", "--", path).Run() == nil
}

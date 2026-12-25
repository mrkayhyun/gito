package git

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// logFormat emits one commit per line as NUL-separated fields; %s (subject)
// never contains a newline, so lines map 1:1 to commits.
const logFormat = "--pretty=format:%H%x00%h%x00%ad%x00%s%x00%an"

// LogFilter narrows `git log`. The zero value selects every commit.
type LogFilter struct {
	Text   string // -S: commits changing the number of occurrences of this text
	Regex  string // -G: commits whose diff has a line matching this regex
	Author string // --author: regex on "Name <email>"
	Since  string // --since: any date git understands, e.g. "2 weeks ago"
	Until  string // --until
	Paths  []string
}

// args returns the options and, after "--", the pathspecs. Each value is glued
// to its option in a single argument, so a value that starts with "-" is never
// parsed as an option, and neither is a path.
func (f LogFilter) args() []string {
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
	if len(f.Paths) > 0 {
		args = append(args, "--")
		args = append(args, f.Paths...)
	}
	return args
}

// logArgs builds a `git log` invocation for f with extra options.
func logArgs(extra []string, f LogFilter) []string {
	args := append([]string{"log", logFormat, "--date=short"}, extra...)
	return append(args, f.args()...)
}

// logError adds git's own message (e.g. an invalid -G regex) to err.
func logError(err error, stderr string) error {
	if s := strings.TrimSpace(stderr); s != "" {
		return fmt.Errorf("git log: %s", s)
	}
	return fmt.Errorf("git log: %w", err)
}

func parseLogLine(line string) (CommitEntry, bool) {
	parts := strings.SplitN(line, "\x00", 5)
	if len(parts) < 5 {
		return CommitEntry{}, false
	}
	return CommitEntry{
		Hash:    parts[0],
		Short:   parts[1],
		Date:    parts[2],
		Subject: parts[3],
		Author:  parts[4],
	}, true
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
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if e, ok := parseLogLine(line); ok {
			entries = append(entries, e)
		}
	}
	return entries, nil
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
		e, ok := parseLogLine(sc.Text())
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

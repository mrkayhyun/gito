package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// RefKind classifies a ref shown next to a commit in the graph.
type RefKind int

const (
	RefHead   RefKind = iota // a detached HEAD
	RefBranch                // refs/heads/*
	RefRemote                // refs/remotes/*
	RefTag                   // refs/tags/*
)

// Ref is a branch, tag or HEAD pointing at a commit.
type Ref struct {
	Name string
	Kind RefKind
	Head bool // HEAD points here: the checked-out branch, or a detached HEAD
}

// GraphCommit is a commit with what the graph view needs on top of the log
// fields: its parents, for the lane layout, and the refs pointing at it.
type GraphCommit struct {
	CommitEntry
	Parents []string
	Refs    []Ref
}

// graphFormat puts the subject last so that nothing in it can shift the
// fields before it.
const graphFormat = "--pretty=format:%H%x00%h%x00%P%x00%ad%x00%an%x00%D%x00%s"

func parseGraphLine(line string) (GraphCommit, bool) {
	parts := strings.SplitN(line, "\x00", 7)
	if len(parts) < 7 || parts[0] == "" {
		return GraphCommit{}, false
	}
	return GraphCommit{
		CommitEntry: CommitEntry{
			Hash:    parts[0],
			Short:   parts[1],
			Date:    parts[3],
			Author:  parts[4],
			Subject: parts[6],
		},
		Parents: strings.Fields(parts[2]),
		Refs:    parseDecorations(parts[5]),
	}, true
}

// parseDecorations reads %D printed with --decorate=full, for example
// "HEAD -> refs/heads/main, tag: refs/tags/v1, refs/remotes/origin/main".
// Symbolic remote HEADs and refs outside heads, remotes and tags are dropped.
func parseDecorations(s string) []Ref {
	var refs []Ref
	for _, d := range strings.Split(s, ", ") {
		if d == "" {
			continue
		}
		if d == "HEAD" {
			refs = append(refs, Ref{Name: "HEAD", Kind: RefHead, Head: true})
			continue
		}
		head := false
		if rest, ok := strings.CutPrefix(d, "HEAD -> "); ok {
			d, head = rest, true
		}
		d = strings.TrimPrefix(d, "tag: ")
		switch {
		case strings.HasPrefix(d, "refs/heads/"):
			refs = append(refs, Ref{Name: strings.TrimPrefix(d, "refs/heads/"), Kind: RefBranch, Head: head})
		case strings.HasPrefix(d, "refs/tags/"):
			refs = append(refs, Ref{Name: strings.TrimPrefix(d, "refs/tags/"), Kind: RefTag})
		case strings.HasPrefix(d, "refs/remotes/") && !strings.HasSuffix(d, "/HEAD"):
			refs = append(refs, Ref{Name: strings.TrimPrefix(d, "refs/remotes/"), Kind: RefRemote})
		}
	}
	return refs
}

// graphArgs selects HEAD, every local branch and every tag, plus remote
// branches when remotes is true.
func graphArgs(skip, n int, remotes bool) []string {
	args := []string{
		"log", graphFormat, "--date=short", "--topo-order", "--decorate=full",
		"--no-show-signature", "--no-color",
		fmt.Sprintf("--max-count=%d", n), fmt.Sprintf("--skip=%d", skip),
		"--branches", "--tags",
	}
	if remotes {
		args = append(args, "--remotes")
	}
	if HasCommits() {
		args = append(args, "HEAD")
	}
	return append(args, "--")
}

// GetGraphPage returns up to n commits for the graph after skipping the first
// skip, children before parents (--topo-order). Each call walks the history
// again but reads only n commits, so a viewer can load a large history a
// page at a time and keep the lane layout of earlier pages.
func GetGraphPage(skip, n int, remotes bool) ([]GraphCommit, error) {
	cmd := exec.Command("git", graphArgs(skip, n, remotes)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if !HasCommits() && !hasAnyBranch() {
			return nil, nil // empty repository: nothing to draw
		}
		return nil, logError(err, stderr.String())
	}
	var commits []GraphCommit
	for _, line := range strings.Split(string(out), "\n") {
		if c, ok := parseGraphLine(line); ok {
			commits = append(commits, c)
		}
	}
	return commits, nil
}

// hasAnyBranch reports whether any local branch exists, which an unborn HEAD
// does not rule out (e.g. right after `git checkout --orphan`).
func hasAnyBranch() bool {
	out, err := exec.Command("git", "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads/").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

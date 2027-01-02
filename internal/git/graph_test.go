package git

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mrkayhyun/gito/internal/graph"
)

func TestParseDecorations(t *testing.T) {
	got := parseDecorations("HEAD -> refs/heads/main, tag: refs/tags/v1.0, refs/remotes/origin/main, refs/remotes/origin/HEAD, refs/stash, refs/heads/feat/x")
	want := []Ref{
		{Name: "main", Kind: RefBranch, Head: true},
		{Name: "v1.0", Kind: RefTag},
		{Name: "origin/main", Kind: RefRemote},
		{Name: "feat/x", Kind: RefBranch},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("parseDecorations = %v\nwant %v", got, want)
	}
	if got := parseDecorations("HEAD, refs/heads/f"); fmt.Sprint(got) != fmt.Sprint([]Ref{{Name: "HEAD", Kind: RefHead, Head: true}, {Name: "f", Kind: RefBranch}}) {
		t.Errorf("detached HEAD = %v", got)
	}
	if got := parseDecorations(""); got != nil {
		t.Errorf("no decorations = %v, want nil", got)
	}
}

func TestParseGraphLine(t *testing.T) {
	line := strings.Join([]string{"aaaa", "aa", "bbbb cccc", "2026-01-02", "Kim", "HEAD -> refs/heads/main", "subject\x00with nul"}, "\x00")
	c, ok := parseGraphLine(line)
	if !ok {
		t.Fatal("line rejected")
	}
	if c.Hash != "aaaa" || c.Short != "aa" || c.Date != "2026-01-02" || c.Author != "Kim" || c.Subject != "subject\x00with nul" {
		t.Errorf("fields = %+v", c)
	}
	if strings.Join(c.Parents, ",") != "bbbb,cccc" || len(c.Refs) != 1 {
		t.Errorf("parents/refs = %v %v", c.Parents, c.Refs)
	}
	if root, ok := parseGraphLine("r\x00r\x00\x002026-01-01\x00A\x00\x00root"); !ok || len(root.Parents) != 0 {
		t.Errorf("root commit = %+v, %v; want no parents", root, ok)
	}
	if _, ok := parseGraphLine("gpg: signature made"); ok {
		t.Error("a non-commit line (e.g. log.showSignature output) must be skipped")
	}
}

// graphRows lays out commits and renders each row unclipped.
func graphRows(commits []CommitEntry) []string {
	var b graph.Builder
	var rows []string
	for _, c := range commits {
		r := b.Next(graph.Commit{Hash: c.Hash, Parents: c.ListedParents()})
		rows = append(rows, strings.TrimRight(r.Render(0, "*"), " ")+" "+c.Subject)
	}
	return rows
}

// TestGraphPageBranchAndMerge builds a real repository with a merged feature
// branch, an unmerged branch and a tag, and checks the lanes computed from
// the parents git reports.
func TestGraphPageBranchAndMerge(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	run(t, ".", "branch", "-M", "main")
	// Distinct, increasing commit dates keep --topo-order deterministic.
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	commit := func(file, msg string) {
		t.Helper()
		at = at.Add(time.Hour)
		if err := os.WriteFile(file, []byte(msg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, ".", "add", "-A")
		cmd := exec.Command("git", "commit", "-q", "-m", msg)
		d := at.Format(time.RFC3339)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("commit %s: %v\n%s", msg, err, out)
		}
	}
	commit("a.txt", "main 1")
	run(t, ".", "checkout", "-q", "-b", "feature")
	commit("f.txt", "feature 1")
	commit("f.txt", "feature 2")
	run(t, ".", "checkout", "-q", "main")
	commit("a.txt", "main 2")
	at = at.Add(time.Hour)
	merge := exec.Command("git", "merge", "-q", "--no-ff", "-m", "merge feature", "feature")
	d := at.Format(time.RFC3339)
	merge.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
	if out, err := merge.CombinedOutput(); err != nil {
		t.Fatalf("merge: %v\n%s", err, out)
	}
	run(t, ".", "tag", "v1")
	run(t, ".", "checkout", "-q", "-b", "wip", "main~1")
	commit("w.txt", "wip 1")
	run(t, ".", "checkout", "-q", "main")

	commits, err := GetGraphPage(0, 100, false)
	if err != nil {
		t.Fatal(err)
	}
	assertGraph(t, graphRows(commits), []string{
		"* wip 1",
		"│ *─┐ merge feature",
		"│ │ * feature 2",
		"│ │ * feature 1",
		"*─┘ │ main 2",
		"*───┘ main 1",
		"* initial commit",
	})

	refs := map[string][]Ref{}
	for _, c := range commits {
		refs[c.Subject] = c.Refs
	}
	if got := fmt.Sprint(refs["merge feature"]); got != fmt.Sprint([]Ref{{Name: "main", Kind: RefBranch, Head: true}, {Name: "v1", Kind: RefTag}}) {
		t.Errorf("refs on the merge = %s", got)
	}
	if got := fmt.Sprint(refs["wip 1"]); got != fmt.Sprint([]Ref{{Name: "wip", Kind: RefBranch}}) {
		t.Errorf("refs on wip 1 = %s", got)
	}
	if got := fmt.Sprint(refs["feature 2"]); got != fmt.Sprint([]Ref{{Name: "feature", Kind: RefBranch}}) {
		t.Errorf("refs on feature 2 = %s", got)
	}

	// Pages read with skip line up with one full read, so lanes built page by
	// page match.
	first, err1 := GetGraphPage(0, 3, false)
	rest, err2 := GetGraphPage(3, 100, false)
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if got, want := graphRows(append(first, rest...)), graphRows(commits); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("paged graph differs:\n%s", strings.Join(got, "\n"))
	}

	// Remote branches appear only when asked for.
	run(t, ".", "update-ref", "refs/remotes/origin/old", "main~2")
	without, _ := GetGraphPage(0, 100, false)
	with, _ := GetGraphPage(0, 100, true)
	if len(without) != len(commits) || len(with) != len(commits) {
		t.Errorf("origin/old points into history: %d and %d commits, want %d", len(without), len(with), len(commits))
	}
	found := false
	for _, c := range with {
		for _, r := range c.Refs {
			found = found || (r.Kind == RefRemote && r.Name == "origin/old")
		}
	}
	if !found {
		t.Error("remote branch not decorated with remotes on")
	}
}

func TestGraphPageDetachedHeadAndEmptyRepo(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	run(t, ".", "checkout", "-q", "--detach", "HEAD")
	commits, err := GetGraphPage(0, 10, false)
	if err != nil || len(commits) != 1 {
		t.Fatalf("detached: %v, %v", commits, err)
	}
	if r := commits[0].Refs; len(r) == 0 || r[0].Kind != RefHead || !r[0].Head {
		t.Errorf("detached HEAD refs = %v", r)
	}

	// A repository with no commits yet draws nothing and is not an error.
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if commits, err := GetGraphPage(0, 10, false); err != nil || len(commits) != 0 {
		t.Errorf("empty repo: %v, %v", commits, err)
	}
}

func assertGraph(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("graph:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

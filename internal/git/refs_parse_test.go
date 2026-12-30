package git

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestGetBranchesSkipsRemoteHEAD checks that the symbolic origin/HEAD entry,
// which `git branch --all` prints as "remotes/origin/HEAD -> origin/main", is
// not offered as a branch. Selecting it would run `git checkout "HEAD -> ..."`.
func TestGetBranchesSkipsRemoteHEAD(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	bare := newBareRemote(t)
	branch, err := CurrentBranch()
	if err != nil {
		t.Fatal(err)
	}
	run(t, ".", "push", "-q", "origin", branch)
	clone := cloneOf(t, bare) // a fresh clone gets refs/remotes/origin/HEAD
	chdirTemp(t, clone)

	branches, current, err := GetBranches()
	if err != nil {
		t.Fatalf("GetBranches: %v", err)
	}
	if current != branch {
		t.Errorf("current = %q, want %q", current, branch)
	}
	for _, b := range branches {
		if strings.Contains(b, "->") || strings.HasSuffix(b, "/HEAD") {
			t.Errorf("symbolic ref listed as a branch: %q (all: %q)", b, branches)
		}
	}
	if !contains(branches, "remotes/origin/"+branch) {
		t.Errorf("remote-tracking branch missing: %q", branches)
	}
	if !contains(branches, branch) {
		t.Errorf("local branch missing: %q", branches)
	}
}

// TestGetBranchesStripsWorktreeMarker checks that a branch checked out in a
// linked worktree, which `git branch` prefixes with "+ ", is returned by its
// plain name so delete, rename and protection checks see the real name.
func TestGetBranchesStripsWorktreeMarker(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	run(t, ".", "branch", "feat")
	wt := filepath.Join(t.TempDir(), "wt")
	run(t, ".", "worktree", "add", "-q", wt, "feat")

	branches, _, err := GetBranches()
	if err != nil {
		t.Fatalf("GetBranches: %v", err)
	}
	if !contains(branches, "feat") {
		t.Fatalf("branch checked out in a worktree must be listed as %q, got %q", "feat", branches)
	}
	for _, b := range branches {
		if strings.HasPrefix(b, "+") || strings.HasPrefix(b, "*") {
			t.Errorf("marker left on branch name: %q", b)
		}
	}
	// The plain name is usable by the operations the branch screen runs.
	if err := RenameBranch("feat", "feat2"); err != nil {
		t.Errorf("RenameBranch on worktree branch: %v", err)
	}
}

// TestGetTagsTargetHashIsCommit checks that TargetHash is the abbreviated
// hash of the tagged commit for both tag kinds. For annotated tags git fills
// both %(*objectname) (the commit) and %(objectname) (the tag object), so
// concatenating them produced a 14+ character string that matched nothing.
func TestGetTagsTargetHashIsCommit(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	head := gitOut(t, ".", "rev-parse", "HEAD")
	if err := CreateTag("v1.0.0", "annotated release", ""); err != nil {
		t.Fatal(err)
	}
	if err := CreateTag("v0.9.0", "", ""); err != nil {
		t.Fatal(err)
	}
	tags, err := GetTags()
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 {
		t.Fatalf("want 2 tags, got %+v", tags)
	}
	// newest version first
	if tags[0].Name != "v1.0.0" || tags[1].Name != "v0.9.0" {
		t.Errorf("order = %s, %s; want v1.0.0, v0.9.0", tags[0].Name, tags[1].Name)
	}
	date := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	for _, tg := range tags {
		if tg.TargetHash == "" || !strings.HasPrefix(head, tg.TargetHash) {
			t.Errorf("%s: TargetHash %q is not an abbreviation of HEAD %s", tg.Name, tg.TargetHash, head)
		}
		if !date.MatchString(tg.Date) {
			t.Errorf("%s: Date %q is not YYYY-MM-DD", tg.Name, tg.Date)
		}
	}
	if !tags[0].Annotated || tags[0].Subject != "annotated release" {
		t.Errorf("annotated tag parsed as %+v", tags[0])
	}
}

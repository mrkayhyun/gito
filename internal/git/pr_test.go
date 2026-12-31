package git

import (
	"strings"
	"testing"
)

// A branch off main with two commits, compared against main: first locally,
// then against origin/main once the remote has it.
func TestPRBaseCommitsAndDiff(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	run(t, ".", "branch", "-M", "main")
	run(t, ".", "switch", "-q", "-c", "feat/pr")
	addCommit(t, "a.txt", "a\n", "feat: add a")
	addCommit(t, "b.txt", "token = hunter2-secret\n", "fix: add b")

	ref, err := ResolveBaseRef("main")
	if err != nil || ref != "refs/heads/main" {
		t.Fatalf("local base: %q %v", ref, err)
	}
	subjects, err := CommitSubjectsSince(ref)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(subjects, "|") != "feat: add a|fix: add b" {
		t.Errorf("subjects oldest first = %q", subjects)
	}
	diff, err := DiffSince(ref)
	if err != nil || !strings.Contains(diff, "+a") || !strings.Contains(diff, "b.txt") {
		t.Errorf("diff %q err %v", diff, err)
	}

	newBareRemote(t)
	run(t, ".", "push", "-q", "origin", "main")
	if ref, err := ResolveBaseRef("main"); err != nil || ref != "refs/remotes/origin/main" {
		t.Errorf("remote base: %q %v", ref, err)
	}
}

func TestResolveBaseRefRejects(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	for _, base := range []string{"", "-main", "a..b", "nope"} {
		if _, err := ResolveBaseRef(base); err == nil {
			t.Errorf("%q must be rejected", base)
		}
	}
}

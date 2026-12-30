package git

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A rebase or cherry-pick that the user already has in progress must never be
// aborted by gito starting a new one. When git refuses to start ("already in
// progress"), the failure path used to run `git rebase --abort` /
// `git cherry-pick --abort`, which threw away the user's in-progress work.

func headSubject(t *testing.T) string {
	t.Helper()
	return revOut(t, "log", "-1", "--pretty=format:%s")
}

func TestRunInteractiveRebaseKeepsExistingRebase(t *testing.T) {
	skipRebaseOnWindows(t)
	defer setupRepo(t)()
	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")
	commits, base, _, err := RebasePlan()
	if err != nil || len(commits) != 2 {
		t.Fatalf("RebasePlan: %v %+v", err, commits)
	}

	// The user starts their own rebase that stops at the first commit for
	// editing, and amends it. The working tree is clean.
	cmd := exec.Command("git", "rebase", "-i", base)
	cmd.Env = append(os.Environ(), "GIT_SEQUENCE_EDITOR=sed -i.bak 1s/^pick/edit/")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("start user rebase: %v\n%s", err, out)
	}
	run(t, ".", "commit", "-q", "--amend", "-m", "user edit in progress")
	if !rebaseInProgress(t) {
		t.Fatal("setup: the user's rebase should be in progress")
	}

	steps := []RebaseStep{{Hash: commits[0].Hash}, {Hash: commits[1].Hash}}
	_, err = RunInteractiveRebase(base, steps)
	if err == nil {
		t.Fatal("starting a rebase while another is in progress must fail")
	}
	if errors.Is(err, ErrConflictInProgress) {
		t.Errorf("must not hand over to the conflict helper: %v", err)
	}
	if !rebaseInProgress(t) {
		t.Fatal("the user's rebase was aborted")
	}
	if got := headSubject(t); got != "user edit in progress" {
		t.Errorf("HEAD moved away from the user's amended commit: %q", got)
	}
}

func TestRunCherryPickKeepsExistingSequence(t *testing.T) {
	defer setupRepo(t)()
	addCommit(t, "c.txt", "main\n", "main: c")
	run(t, ".", "checkout", "-q", "-b", "feature", "HEAD~1")
	addCommit(t, "c.txt", "feature\n", "feature: c")
	addCommit(t, "d.txt", "d\n", "feature: d")
	addCommit(t, "e.txt", "e\n", "feature: e")
	hashes := strings.Fields(revOut(t, "log", "-3", "--reverse", "--pretty=format:%H"))
	run(t, ".", "checkout", "-q", "-")

	// The user cherry-picks c and d; c conflicts, they resolve and commit it,
	// so the sequence (d still pending) is in progress with a clean tree.
	if err := exec.Command("git", "cherry-pick", hashes[0], hashes[1]).Run(); err == nil {
		t.Fatal("setup: expected a conflict on c.txt")
	}
	writeFile(t, "c.txt", "resolved\n")
	run(t, ".", "add", "c.txt")
	cmd := exec.Command("git", "commit", "-q", "--no-edit")
	cmd.Env = append(os.Environ(), "GIT_EDITOR=true")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit resolution: %v\n%s", err, out)
	}
	resolved := revOut(t, "rev-parse", "HEAD")
	if !gitPathExists("sequencer") {
		t.Fatal("setup: the cherry-pick sequence should still be in progress")
	}

	err := RunCherryPick([]string{hashes[2]})
	if err == nil {
		t.Fatal("cherry-pick while another is in progress must fail")
	}
	if errors.Is(err, ErrConflictInProgress) {
		t.Errorf("must not hand over to the conflict helper: %v", err)
	}
	if got := revOut(t, "rev-parse", "HEAD"); got != resolved {
		t.Errorf("the user's resolved commit was discarded: HEAD %s, want %s", got, resolved)
	}
	if !gitPathExists("sequencer") {
		t.Error("the user's cherry-pick sequence was aborted")
	}
}

func TestRunCherryPickRefusesDuringMerge(t *testing.T) {
	defer setupRepo(t)()
	mergeConflict(t)
	writeFile(t, "f.txt", "resolved\n")
	run(t, ".", "add", "f.txt")
	// The merge is resolved and staged but not committed, so MERGE_HEAD is
	// still present.
	err := RunCherryPick([]string{"HEAD"})
	if err == nil {
		t.Fatal("cherry-pick during a merge must fail")
	}
	if !gitPathExists("MERGE_HEAD") {
		t.Error("the user's merge was aborted")
	}
}

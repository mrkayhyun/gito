package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A reword step whose commit is rejected by a commit-msg hook makes the
// rebase stop without a conflict. RunInteractiveRebase must unwind it: HEAD
// and the branch are back where they were, no rebase state is left, and the
// error says so.
func TestRebaseFailingStepIsAbortedAndRestored(t *testing.T) {
	skipRebaseOnWindows(t)
	defer setupRepo(t)()
	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")
	origHead := revOut(t, "rev-parse", "HEAD")
	branch := strings.TrimSpace(revOut(t, "symbolic-ref", "--short", "HEAD"))

	hooksDir := strings.TrimSpace(revOut(t, "rev-parse", "--git-path", "hooks"))
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(hooksDir, "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho rejected by hook >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	commits, base, _, err := RebasePlan()
	if err != nil || len(commits) != 2 {
		t.Fatalf("RebasePlan: %v %+v", err, commits)
	}
	steps := []RebaseStep{
		{Hash: commits[0].Hash, Action: ActionReword, NewMessage: "renamed a\n"},
		{Hash: commits[1].Hash, Action: ActionPick},
	}
	ref, err := RunInteractiveRebase(base, steps)
	if err == nil {
		t.Fatal("a rejected reword must fail the rebase")
	}
	if !strings.Contains(err.Error(), "restored") || ref != "" {
		t.Errorf("err = %v, ref = %q", err, ref)
	}
	if rebaseInProgress(t) {
		t.Fatal("the failed rebase must be aborted")
	}
	if got := revOut(t, "rev-parse", "HEAD"); got != origHead {
		t.Errorf("HEAD = %s, want %s", got, origHead)
	}
	if got := strings.TrimSpace(revOut(t, "symbolic-ref", "--short", "HEAD")); got != branch {
		t.Errorf("left on %q, want branch %q", got, branch)
	}
	if subs := logSubjects(t, 2); len(subs) != 2 || subs[0] != "add b" || subs[1] != "add a" {
		t.Errorf("history = %v", subs)
	}
	// The temp todo and message files are removed.
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "gito-reword-*"))
	for _, m := range matches {
		if b, _ := os.ReadFile(m); string(b) == "renamed a\n" {
			t.Errorf("reword message file left behind: %s", m)
		}
	}
	// The backup ref named in the error points at the original HEAD.
	out, _ := exec.Command("git", "for-each-ref", "--format=%(objectname)", "refs/gito/rebase-backup/").Output()
	if strings.TrimSpace(string(out)) != origHead {
		t.Errorf("backup ref = %q, want %s", out, origHead)
	}
}

// An unknown commit in the plan is refused by BuildRebaseTodo-level checks
// or by git before anything changes.
func TestRebaseInvalidPlanLeavesHeadAlone(t *testing.T) {
	skipRebaseOnWindows(t)
	defer setupRepo(t)()
	addCommit(t, "a.txt", "a\n", "add a")
	origHead := revOut(t, "rev-parse", "HEAD")
	_, base, _, err := RebasePlan()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunInteractiveRebase(base, nil); err == nil {
		t.Error("an empty plan must be refused")
	}
	if got := revOut(t, "rev-parse", "HEAD"); got != origHead {
		t.Errorf("HEAD moved: %s", got)
	}
	if rebaseInProgress(t) {
		t.Error("no rebase may start for an invalid plan")
	}
}

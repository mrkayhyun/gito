package git

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// chdirTemp moves into dir and restores the previous directory on cleanup.
func chdirTemp(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

// errorPathCalls exercises read-oriented and mutating commands. None may panic,
// whatever state the repository is in.
func errorPathCalls() map[string]func() {
	return map[string]func(){
		"GetStatus":            func() { _, _ = GetStatus() },
		"GetBranches":          func() { _, _, _ = GetBranches() },
		"GetLocalBranches":     func() { _, _, _ = GetLocalBranches() },
		"GetFileStatuses":      func() { _, _ = GetFileStatuses() },
		"GetStashes":           func() { _, _ = GetStashes() },
		"GetTags":              func() { _, _ = GetTags() },
		"GetRemotes":           func() { _, _ = GetRemotes() },
		"GetAheadBehind":       func() { _, _, _ = GetAheadBehind() },
		"GetRefs":              func() { _, _ = GetRefs() },
		"GetReflog":            func() { _, _ = GetReflog(10) },
		"GetLogEntries":        func() { _, _ = GetLogEntries(10) },
		"ListTrackedFiles":     func() { _, _ = ListTrackedFiles() },
		"GetBlame":             func() { _, _ = GetBlame("missing.txt") },
		"GetStagedDiff":        func() { _, _ = GetStagedDiff() },
		"GetWorktrees":         func() { _, _ = GetWorktrees() },
		"GetUndoInfo":          func() { _, _ = GetUndoInfo() },
		"RunUndo":              func() { _ = RunUndo() },
		"RunUndoHard":          func() { _ = RunUndoHard() },
		"RebasePlan":           func() { _, _, _, _ = RebasePlan() },
		"AbortRebase":          func() { _ = AbortRebase() },
		"CherryPickCandidates": func() { _, _ = GetCherryPickCandidates("nope", 10) },
		"RunCherryPick":        func() { _ = RunCherryPick([]string{"deadbeef"}) },
		"StashPop":             func() { _ = StashPop("stash@{0}") },
		"StashShow":            func() { _, _ = StashShow("stash@{0}") },
		"SwitchBranch":         func() { _ = SwitchBranch("nope") },
		"DeleteBranch":         func() { _ = DeleteBranch("nope", false) },
		"DeleteTag":            func() { _ = DeleteTag("nope") },
		"GetFilePatch":         func() { _, _ = GetFilePatch("missing.txt", false) },
		"GetFileDiff":          func() { _, _ = GetFileDiff("missing.txt", false) },
		"GetCommitDetail":      func() { _, _ = GetCommitDetail("deadbeef") },
	}
}

func runNoPanic(t *testing.T) {
	t.Helper()
	for name, fn := range errorPathCalls() {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s panicked: %v", name, r)
				}
			}()
			fn()
		}()
	}
}

func TestNoPanicOutsideRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", dir+"/..")
	chdirTemp(t, dir)
	if IsRepo() {
		t.Skip("temp dir is inside a repository")
	}
	runNoPanic(t)
}

func TestNoPanicOnUnbornRepo(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	chdirTemp(t, dir)
	runNoPanic(t)
}

func TestNoPanicOnPopulatedRepo(t *testing.T) {
	defer setupRepo(t)()
	runNoPanic(t)
}

func TestUndoOnUnbornRepoReturnsError(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	chdirTemp(t, dir)
	if err := RunUndo(); err == nil {
		t.Error("RunUndo on unborn repo: want error")
	}
	if err := RunUndoHard(); err == nil {
		t.Error("RunUndoHard on unborn repo: want error")
	}
	if info, err := GetUndoInfo(); err == nil && info != nil {
		t.Errorf("GetUndoInfo on unborn repo = %+v; want nothing to undo", info)
	}
}

func TestGitFailureSurfacesAsError(t *testing.T) {
	defer setupRepo(t)()
	if err := SwitchBranch("does-not-exist"); err == nil {
		t.Error("SwitchBranch to missing branch: want error")
	}
	if err := DeleteBranch("does-not-exist", false); err == nil {
		t.Error("DeleteBranch of missing branch: want error")
	}
	if err := StashPop("stash@{0}"); err == nil {
		t.Error("StashPop with no stash: want error")
	}
	if err := DeleteTag("does-not-exist"); err == nil {
		t.Error("DeleteTag of missing tag: want error")
	}
	if err := RunCherryPick(nil); err == nil {
		t.Error("RunCherryPick with no hashes: want error")
	}
	if err := RunCherryPick([]string{"deadbeef"}); err == nil {
		t.Error("RunCherryPick with unknown hash: want error")
	}
}

// A conflicting cherry-pick must be aborted automatically so the repository is
// left clean.
func TestCherryPickConflictAutoAborts(t *testing.T) {
	defer setupRepo(t)()
	run(t, ".", "config", "user.email", "test@example.com")
	run(t, ".", "config", "user.name", "Test User")
	run(t, ".", "checkout", "-q", "-b", "feature")
	if err := os.WriteFile("README.md", []byte("feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, ".", "commit", "-q", "-am", "feature change")
	hash, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	run(t, ".", "checkout", "-q", "-")
	if err := os.WriteFile("README.md", []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, ".", "commit", "-q", "-am", "main change")

	err = RunCherryPick([]string{strings.TrimSpace(string(hash))})
	if err == nil {
		t.Fatal("expected conflict error")
	}
	if !strings.Contains(err.Error(), "auto-aborted") {
		t.Errorf("error = %v; want auto-aborted message", err)
	}
	if _, statErr := os.Stat(".git/CHERRY_PICK_HEAD"); statErr == nil {
		t.Error("CHERRY_PICK_HEAD left behind after auto-abort")
	}
	if st, _ := GetStatus(); strings.TrimSpace(st) != "" {
		t.Errorf("working tree not clean after abort: %q", st)
	}
}

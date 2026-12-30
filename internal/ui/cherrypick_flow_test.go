package ui

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// cpRun runs cmd and feeds its message back, the way the runtime does.
func cpRun(t *testing.T, m tea.Model, cmd tea.Cmd) cpModel {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	m, _ = m.Update(cmd())
	return m.(cpModel)
}

// Pick both commits of another branch through the screen; they land oldest
// first on the current branch.
func TestCherryPickScreenAppliesSelectedCommits(t *testing.T) {
	flowRepo(t)
	base := gitText(t, "symbolic-ref", "--short", "HEAD")
	runGit(t, ".", "checkout", "-q", "-b", "source")
	commitFlow(t, "one.txt", "first on source")
	commitFlow(t, "two.txt", "second on source")
	runGit(t, ".", "checkout", "-q", base)

	m := cpRun(t, cpModel{width: 80, height: 24}, cpModel{}.Init())
	if len(m.branches) != 1 || m.branches[0] != "source" || m.currentBranch != base {
		t.Fatalf("branches %v current %q", m.branches, m.currentBranch)
	}
	if v := m.View(); !strings.Contains(v, "source") {
		t.Errorf("branch view:\n%s", v)
	}
	res, cmd := feed(t, m, keyMsg("G"), keyMsg("k"), keyMsg("j"), enterKey())
	m = cpRun(t, res, cmd)
	if m.pane != cpPaneCommit || len(m.commits) != 2 || m.commits[0].Subject != "first on source" {
		t.Fatalf("pane %v commits %+v", m.pane, m.commits)
	}

	// enter with nothing selected stays; a selects all; a again clears; a.
	res, _ = feed(t, m, enterKey())
	if res.(cpModel).pane != cpPaneCommit {
		t.Fatal("enter without a selection must not continue")
	}
	res, _ = feed(t, res, keyMsg("a"), keyMsg("a"))
	for _, s := range res.(cpModel).selected {
		if s {
			t.Fatal("second a must clear the selection")
		}
	}
	res, _ = feed(t, res, keyMsg("a"), enterKey())
	if res.(cpModel).pane != cpPaneConfirm {
		t.Fatal("enter with a selection must ask")
	}
	if v := res.View(); !strings.Contains(v, "first on source") || !strings.Contains(v, "second on source") {
		t.Errorf("confirm view:\n%s", v)
	}
	// Any other key goes back; y runs.
	res, _ = feed(t, res, keyMsg("n"))
	if res.(cpModel).pane != cpPaneCommit {
		t.Fatal("n must go back to the commit list")
	}
	res, cmd = feed(t, res, enterKey(), keyMsg("y"))
	m = cpRun(t, res, cmd)
	if m.pane != cpPaneResult || m.resultErr {
		t.Fatalf("result: %s", m.resultMsg)
	}
	if got := gitText(t, "log", "--format=%s", "-2"); got != "second on source\nfirst on source" {
		t.Errorf("history:\n%s", got)
	}
	if _, cmd := feed(t, m, keyMsg("x")); !isQuit(cmd) {
		t.Error("any key on the result must quit")
	}
}

// Picking only the second commit, which depends on the first, stops on a
// conflict and hands over to the conflict screen with the pick in progress.
func TestCherryPickScreenConflictHandsOver(t *testing.T) {
	flowRepo(t)
	base := gitText(t, "symbolic-ref", "--short", "HEAD")
	runGit(t, ".", "checkout", "-q", "-b", "source")
	if err := os.WriteFile("README.md", []byte("source one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ".", "commit", "-q", "-am", "edit readme")
	if err := os.WriteFile("README.md", []byte("source two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ".", "commit", "-q", "-am", "edit readme again")
	runGit(t, ".", "checkout", "-q", base)

	m := cpRun(t, cpModel{width: 80, height: 24}, cpModel{}.Init())
	res, cmd := feed(t, m, enterKey())
	m = cpRun(t, res, cmd)
	res, _ = feed(t, m, keyMsg("j"), keyMsg(" "), enterKey())
	res, cmd = feed(t, res, keyMsg("y"))
	m = cpRun(t, res, cmd)
	if !m.conflict || !m.resultErr || m.resultMsg != i18n.T("conflict.handover") {
		t.Fatalf("conflict=%v msg=%q", m.conflict, m.resultMsg)
	}
	if _, err := os.Stat(gitText(t, "rev-parse", "--git-path", "CHERRY_PICK_HEAD")); err != nil {
		t.Errorf("the cherry-pick must stay in progress: %v", err)
	}
}

// A branch with nothing new reports so, and a dirty tree is refused.
func TestCherryPickScreenNothingNewAndDirty(t *testing.T) {
	flowRepo(t)
	runGit(t, ".", "branch", "same")
	m := cpRun(t, cpModel{}, cpModel{}.Init())
	res, cmd := feed(t, m, enterKey())
	m = cpRun(t, res, cmd)
	if m.pane != cpPaneResult || m.resultErr || m.resultMsg == "" {
		t.Errorf("nothing new: pane %v msg %q", m.pane, m.resultMsg)
	}

	runGit(t, ".", "checkout", "-q", "same")
	commitFlow(t, "n.txt", "new")
	runGit(t, ".", "checkout", "-q", "-")
	if err := os.WriteFile("README.md", []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = cpRun(t, cpModel{}, cpModel{}.Init())
	res, cmd = feed(t, m, enterKey())
	m = cpRun(t, res, cmd)
	res, cmd = feed(t, m, keyMsg(" "), enterKey(), keyMsg("y"))
	m = cpRun(t, res, cmd)
	if !m.resultErr || m.conflict || !strings.Contains(m.resultMsg, "stash") {
		t.Errorf("dirty tree: err=%v msg=%q", m.resultErr, m.resultMsg)
	}
}

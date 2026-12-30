package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
)

func realBranchModel(t *testing.T) branchModel {
	t.Helper()
	branches, current, err := git.GetBranches()
	if err != nil {
		t.Fatal(err)
	}
	return newBranchModel(branches, current)
}

func branchCursor(t *testing.T, m branchModel, name string) branchModel {
	t.Helper()
	for i, b := range m.filteredBranches() {
		if b == name {
			m.cursor = i
			return m
		}
	}
	t.Fatalf("%s not listed: %v", name, m.filteredBranches())
	return m
}

func ctrlD() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyCtrlD} }
func ctrlX() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyCtrlX} }
func keyY() tea.KeyMsg  { return keyMsg("y") }

// Safe delete refuses an unmerged branch; force delete removes it. A merged
// branch goes with a safe delete.
func TestBranchDeleteFlow(t *testing.T) {
	flowRepo(t)
	base := gitText(t, "symbolic-ref", "--short", "HEAD")
	runGit(t, ".", "branch", "merged")
	runGit(t, ".", "checkout", "-q", "-b", "unmerged")
	commitFlow(t, "u.txt", "unmerged work")
	runGit(t, ".", "checkout", "-q", base)

	m := branchCursor(t, realBranchModel(t), "unmerged")
	res, _ := feed(t, m, ctrlD(), keyY())
	bm := res.(branchModel)
	if bm.err == nil || !strings.Contains(gitText(t, "branch", "--list", "unmerged"), "unmerged") {
		t.Fatalf("safe delete of an unmerged branch: err %v", bm.err)
	}
	bm = branchCursor(t, bm, "unmerged")
	res, _ = feed(t, bm, ctrlX(), keyY())
	bm = res.(branchModel)
	if bm.err != nil || gitText(t, "branch", "--list", "unmerged") != "" {
		t.Fatalf("force delete: err %v", bm.err)
	}
	for _, b := range bm.branches {
		if b == "unmerged" {
			t.Error("the list must reload after a delete")
		}
	}

	bm = branchCursor(t, bm, "merged")
	res, _ = feed(t, bm, ctrlD(), keyY())
	if bm := res.(branchModel); bm.err != nil || gitText(t, "branch", "--list", "merged") != "" {
		t.Errorf("safe delete of a merged branch: err %v", bm.err)
	}
}

// enter switches to a local branch and quits with the result recorded.
func TestBranchSwitchLocal(t *testing.T) {
	flowRepo(t)
	runGit(t, ".", "branch", "feature")
	m := branchCursor(t, realBranchModel(t), "feature")
	res, cmd := feed(t, m, enterKey())
	bm := res.(branchModel)
	if bm.err != nil || !bm.done || bm.switched != "feature" || !isQuit(cmd) {
		t.Fatalf("switch: err %v done %v", bm.err, bm.done)
	}
	if got := gitText(t, "symbolic-ref", "--short", "HEAD"); got != "feature" {
		t.Errorf("HEAD on %q", got)
	}
}

// Switching to an origin branch creates a local tracking branch instead of
// detaching HEAD.
func TestBranchSwitchRemoteOrigin(t *testing.T) {
	flowRepo(t)
	bare := t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "origin", bare)
	runGit(t, ".", "checkout", "-q", "-b", "topic")
	commitFlow(t, "t.txt", "topic")
	runGit(t, ".", "push", "-q", "origin", "topic")
	runGit(t, ".", "checkout", "-q", "-")
	runGit(t, ".", "branch", "-q", "-D", "topic")
	runGit(t, ".", "fetch", "-q", "origin")

	m := branchCursor(t, realBranchModel(t), "remotes/origin/topic")
	res, _ := feed(t, m, enterKey())
	if bm := res.(branchModel); bm.err != nil {
		t.Fatalf("switch: %v", bm.err)
	}
	if got := gitText(t, "symbolic-ref", "--short", "HEAD"); got != "topic" {
		t.Errorf("HEAD on %q, want a local topic branch", got)
	}
	if got := gitText(t, "rev-parse", "--abbrev-ref", "topic@{upstream}"); got != "origin/topic" {
		t.Errorf("upstream = %q", got)
	}
}

// The same holds for a remote not named origin: it must not leave HEAD
// detached at remotes/<remote>/<branch>.
func TestBranchSwitchRemoteOtherThanOrigin(t *testing.T) {
	flowRepo(t)
	bare := t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "up/stream", bare) // a name with a slash
	runGit(t, ".", "checkout", "-q", "-b", "feat/x")
	commitFlow(t, "x.txt", "x")
	runGit(t, ".", "push", "-q", "up/stream", "feat/x")
	runGit(t, ".", "checkout", "-q", "-")
	runGit(t, ".", "branch", "-q", "-D", "feat/x")
	runGit(t, ".", "fetch", "-q", "up/stream")

	m := branchCursor(t, realBranchModel(t), "remotes/up/stream/feat/x")
	res, _ := feed(t, m, enterKey())
	if bm := res.(branchModel); bm.err != nil {
		t.Fatalf("switch: %v", bm.err)
	}
	if got := gitText(t, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/x" {
		t.Errorf("HEAD on %q, want a local feat/x branch", got)
	}
	if got := gitText(t, "rev-parse", "--abbrev-ref", "feat/x@{upstream}"); got != "up/stream/feat/x" {
		t.Errorf("upstream = %q", got)
	}

	// Switching to it again with the local branch present just checks it out.
	runGit(t, ".", "checkout", "-q", "-")
	m = branchCursor(t, realBranchModel(t), "remotes/up/stream/feat/x")
	res, _ = feed(t, m, enterKey())
	if bm := res.(branchModel); bm.err != nil {
		t.Fatalf("second switch: %v", bm.err)
	}
	if got := gitText(t, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/x" {
		t.Errorf("HEAD on %q", got)
	}
}

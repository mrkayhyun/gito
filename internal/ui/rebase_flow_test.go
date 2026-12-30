package ui

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
)

// newRealRebaseModel builds the model the way RunRebase does, from the plan
// of the repository in the current directory.
func newRealRebaseModel(t *testing.T) rebaseModel {
	t.Helper()
	commits, base, hasUpstream, err := git.RebasePlan()
	if err != nil {
		t.Fatal(err)
	}
	orig := make([]string, len(commits))
	for i, c := range commits {
		orig[i] = c.Hash
	}
	return rebaseModel{
		commits: commits, actions: make([]git.RebaseAction, len(commits)),
		newMsgs: make([]string, len(commits)), origHashes: orig,
		base: base, hasUpstream: hasUpstream, input: textinput.New(),
		width: 80, height: 30,
	}
}

func commitFlow(t *testing.T, name, msg string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ".", "add", "--", name)
	runGit(t, ".", "commit", "-q", "-m", msg)
}

// Reword the oldest commit, squash the next into it, move the newest up and
// drop nothing; then check the rewritten history.
func TestRebaseScreenRewritesHistory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("interactive rebase uses a POSIX sequence editor")
	}
	flowRepo(t)
	commitFlow(t, "a.txt", "add a")
	commitFlow(t, "b.txt", "add b")
	commitFlow(t, "c.txt", "add c")

	m := newRealRebaseModel(t)
	// The root commit is the base, so the plan starts at "add a".
	if len(m.commits) != 3 || m.commits[0].Subject != "add a" {
		t.Fatalf("plan = %+v", m.commits)
	}
	if v := m.View(); !strings.Contains(v, "add a") || !strings.Contains(v, "add c") {
		t.Errorf("list view:\n%s", v)
	}

	// cursor 0 = "add a": reword it.
	res, _ := feed(t, m, keyMsg("r"))
	rm := res.(rebaseModel)
	if rm.mode != rebaseModeReword || rm.input.Value() != "add a" {
		t.Fatalf("reword prefill = %q", rm.input.Value())
	}
	if v := rm.View(); !strings.Contains(v, "add a") {
		t.Errorf("reword view:\n%s", v)
	}
	rm.input.SetValue("")
	res, _ = feed(t, rm, keyMsg("feat: files a and b"), enterKey())
	// cursor 1 = "add b": squash into a.
	res, _ = feed(t, res, keyMsg("j"), keyMsg("s"))
	// cursor 2 = "add c": move it above b; the squash moves with b.
	res, _ = feed(t, res, keyMsg("j"), keyMsg("K"))
	rm = res.(rebaseModel)
	if rm.commits[1].Subject != "add c" || rm.actions[2] != git.ActionSquash || rm.cursor != 1 {
		t.Fatalf("after K: %+v %v", rm.commits, rm.actions)
	}
	// Move b back up under a with its squash.
	res, _ = feed(t, rm, keyMsg("j"), keyMsg("K"))
	rm = res.(rebaseModel)
	if rm.commits[1].Subject != "add b" || rm.actions[1] != git.ActionSquash || rm.commits[2].Subject != "add c" {
		t.Fatalf("after second K: %+v %v", rm.commits, rm.actions)
	}

	res, _ = feed(t, rm, enterKey())
	rm = res.(rebaseModel)
	if rm.mode != rebaseModeConfirm {
		t.Fatalf("mode %v err %q", rm.mode, rm.errMsg)
	}
	if v := rm.View(); !strings.Contains(v, "feat: files a and b") {
		t.Errorf("confirm view lacks the new message:\n%s", v)
	}
	res, cmd := feed(t, rm, keyMsg("y"))
	res, _ = res.Update(cmd())
	rm = res.(rebaseModel)
	if !rm.finished || rm.resultErr {
		t.Fatalf("rebase: %s", rm.resultMsg)
	}
	if v := rm.View(); !strings.Contains(v, "refs/gito/rebase-backup/") {
		t.Errorf("result view lacks the backup ref:\n%s", v)
	}
	if got := gitText(t, "log", "--format=%s", "-3"); got != "add c\nfeat: files a and b\ninitial commit" {
		t.Errorf("history:\n%s", got)
	}
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s lost: %v", f, err)
		}
	}
	if _, cmd := feed(t, rm, keyMsg("x")); !isQuit(cmd) {
		t.Error("any key on the result must quit")
	}
}

// The confirmation can be declined; nothing is rewritten.
func TestRebaseScreenDeclineKeepsHistory(t *testing.T) {
	flowRepo(t)
	commitFlow(t, "a.txt", "add a")
	commitFlow(t, "b.txt", "add b")
	head := gitText(t, "rev-parse", "HEAD")
	m := newRealRebaseModel(t)
	res, _ := feed(t, m, keyMsg("G"), keyMsg("d"), enterKey())
	if res.(rebaseModel).mode != rebaseModeConfirm {
		t.Fatalf("err %q", res.(rebaseModel).errMsg)
	}
	res, cmd := feed(t, res, keyMsg("n"))
	if cmd != nil || res.(rebaseModel).mode != rebaseModeList {
		t.Error("n must go back without running")
	}
	if gitText(t, "rev-parse", "HEAD") != head {
		t.Error("HEAD moved")
	}
}

// With an upstream, only unpushed commits are offered and the screen says so.
func TestRebaseScreenUpstreamScope(t *testing.T) {
	flowRepo(t)
	bare := t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "origin", bare)
	branch := gitText(t, "symbolic-ref", "--short", "HEAD")
	runGit(t, ".", "push", "-q", "-u", "origin", branch)
	commitFlow(t, "a.txt", "local only")
	m := newRealRebaseModel(t)
	if !m.hasUpstream || len(m.commits) != 1 || m.commits[0].Subject != "local only" {
		t.Fatalf("upstream=%v commits=%+v", m.hasUpstream, m.commits)
	}
	if v := m.View(); !strings.Contains(v, "@{upstream}") {
		t.Errorf("list view:\n%s", v)
	}
	res, _ := feed(t, m, keyMsg("r"))
	rm := res.(rebaseModel)
	rm.input.SetValue("renamed")
	res, _ = feed(t, rm, enterKey(), enterKey())
	if v := res.View(); !strings.Contains(v, "upstream") {
		t.Errorf("confirm view:\n%s", v)
	}
	// Window size changes are kept for scrolling.
	res, _ = res.Update(tea.WindowSizeMsg{Width: 60, Height: 12})
	if rm := res.(rebaseModel); rm.width != 60 || rm.height != 12 {
		t.Errorf("size = %dx%d", rm.width, rm.height)
	}
}

// Moving through a long plan keeps the cursor visible.
func TestRebaseScreenScrolls(t *testing.T) {
	commits := make([]git.RebaseCommit, 30)
	for i := range commits {
		commits[i] = git.RebaseCommit{Hash: strings.Repeat(string(rune('a'+i%26)), 7), Subject: "c"}
	}
	m := rebaseModel{commits: commits, actions: make([]git.RebaseAction, 30), newMsgs: make([]string, 30), height: 13}
	vis := m.visibleRows()
	res, _ := feed(t, m, keyMsg("G"))
	rm := res.(rebaseModel)
	if rm.cursor != 29 || rm.offset != 29-vis+1 {
		t.Fatalf("G: cursor %d offset %d", rm.cursor, rm.offset)
	}
	for i := 0; i < 29; i++ {
		res, _ = feed(t, res, keyMsg("k"))
	}
	if rm := res.(rebaseModel); rm.cursor != 0 || rm.offset != 0 {
		t.Errorf("k to top: cursor %d offset %d", rm.cursor, rm.offset)
	}
	for i := 0; i < vis; i++ {
		res, _ = feed(t, res, keyMsg("J"))
	}
	if rm := res.(rebaseModel); rm.cursor != vis || rm.offset != 1 {
		t.Errorf("J past the window: cursor %d offset %d", rm.cursor, rm.offset)
	}
	res, _ = feed(t, res, keyMsg("g"))
	for i := 0; i < vis+2; i++ {
		res, _ = feed(t, res, keyMsg("j"))
	}
	res, _ = feed(t, res, keyMsg("K"), keyMsg("K"), keyMsg("K"))
	if rm := res.(rebaseModel); rm.cursor < rm.offset || rm.cursor >= rm.offset+vis {
		t.Errorf("cursor %d not visible at offset %d", rm.cursor, rm.offset)
	}
}

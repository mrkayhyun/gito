package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
)

func sampleConflictState() git.ConflictState {
	return git.ConflictState{
		Op:       git.OpRebase,
		Progress: git.Progress{Current: 2, Total: 5},
		Files: []git.ConflictFile{
			{Path: "a.go", Kind: git.BothModified},
			{Path: "logo.png", Kind: git.BothModified, Binary: true},
			{Path: "gone.txt", Kind: git.DeletedByThem},
			{Path: "bad.txt", Kind: git.BothModified},
		},
	}
}

func sampleConflictLoader(path string) ([]*git.ConflictHunk, error) {
	switch path {
	case "a.go":
		return []*git.ConflictHunk{
			{Ours: [][]byte{[]byte("a := 1\n")}, Theirs: [][]byte{[]byte("a := 2\r\n")}, OursLabel: "HEAD", TheirsLabel: "abc1234"},
			{Ours: [][]byte{[]byte("b\n")}},
		}, nil
	case "bad.txt":
		return nil, git.ErrManualConflict
	}
	return nil, errors.New("unexpected load of " + path)
}

// conflictCalls records the git side effects a test model performed.
type conflictCalls struct {
	log     []string
	choices []git.Choice
	state   git.ConflictState
	failOn  string
}

func (c *conflictCalls) rec(name string) error {
	c.log = append(c.log, name)
	if c.failOn == name {
		return errors.New(name + " failed")
	}
	return nil
}

func (c *conflictCalls) ops() conflictOps {
	return conflictOps{
		load:  sampleConflictLoader,
		state: func() (git.ConflictState, error) { return c.state, nil },
		backup: func() (string, error) {
			return "refs/gito/conflict-backup/1-ab", c.rec("backup")
		},
		resolveHunks: func(path string, cs []git.Choice) error {
			c.choices = cs
			return c.rec("hunks:" + path)
		},
		resolveSide: func(path string, side git.Choice) error {
			return c.rec(fmt.Sprintf("side:%s:%d", path, side))
		},
		resolveDeleted: func(path string, keep bool) error {
			return c.rec(fmt.Sprintf("deleted:%s:%v", path, keep))
		},
		cont:  func(op git.Operation) error { return c.rec("continue") },
		abort: func(op git.Operation) error { return c.rec("abort") },
	}
}

func newConflictTestModel() conflictModel {
	return newConflictModel(sampleConflictState(), (&conflictCalls{}).ops())
}

// pressConflict feeds keys one by one and runs any returned command to completion,
// feeding its result message back, like the Bubble Tea runtime would.
func pressConflict(t *testing.T, m conflictModel, keys ...string) conflictModel {
	t.Helper()
	for _, k := range keys {
		updated, cmd := m.Update(keyMsg(k))
		m = updated.(conflictModel)
		if cmd == nil {
			continue
		}
		if res, ok := cmd().(conflictResultMsg); ok {
			updated, _ = m.Update(res)
			m = updated.(conflictModel)
		}
	}
	return m
}

func TestConflictChooseAndWrite(t *testing.T) {
	calls := &conflictCalls{state: git.ConflictState{Op: git.OpRebase, Files: sampleConflictState().Files[1:]}}
	m := newConflictModel(sampleConflictState(), calls.ops())

	m = pressConflict(t, m, "w")
	if m.errMsg == "" || len(calls.log) != 0 {
		t.Fatalf("write with unresolved hunks must be refused: err=%q calls=%v", m.errMsg, calls.log)
	}
	m = pressConflict(t, m, "o")
	if m.hunk != 1 || m.files[0].hunks[0].Choice != git.Ours {
		t.Fatalf("o should choose ours and advance: hunk=%d", m.hunk)
	}
	m = pressConflict(t, m, "b")
	if m.files[0].hunks[1].Choice != git.Both {
		t.Fatal("b should choose both")
	}
	if !strings.Contains(m.View(), "2/2") {
		t.Errorf("file row should show 2/2 resolved:\n%s", m.View())
	}
	m = pressConflict(t, m, "u")
	if m.files[0].hunks[1].Choice != git.Unresolved {
		t.Fatal("u should clear the choice")
	}
	m = pressConflict(t, m, "t", "p", "t", "w")
	if got := strings.Join(calls.log, ","); got != "backup,hunks:a.go" {
		t.Fatalf("calls = %s", got)
	}
	if len(calls.choices) != 2 || calls.choices[0] != git.Theirs || calls.choices[1] != git.Theirs {
		t.Errorf("choices = %v", calls.choices)
	}
	if len(m.files) != 3 || m.backup == "" || m.errMsg != "" {
		t.Errorf("state should refresh: files=%d backup=%q err=%q", len(m.files), m.backup, m.errMsg)
	}
	if !strings.Contains(m.View(), m.backup) {
		t.Error("view should show the backup ref")
	}
}

func TestConflictWriteErrorShown(t *testing.T) {
	calls := &conflictCalls{failOn: "hunks:a.go"}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "o", "o", "w")
	if !strings.Contains(m.errMsg, "failed") || m.busy {
		t.Errorf("error should be shown and busy cleared: %q busy=%v", m.errMsg, m.busy)
	}
}

func TestConflictBackupFailureStopsAction(t *testing.T) {
	calls := &conflictCalls{failOn: "backup"}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "o", "o", "w")
	if got := strings.Join(calls.log, ","); got != "backup" {
		t.Errorf("nothing may be written when the backup fails: %s", got)
	}
	if m.errMsg == "" {
		t.Error("backup error should be shown")
	}
}

func TestConflictFileSideNeedsConfirmation(t *testing.T) {
	calls := &conflictCalls{state: git.ConflictState{Op: git.OpRebase}}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "T")
	if m.confirm != conflictConfirmTheirs || len(calls.log) != 0 {
		t.Fatalf("T must only ask: confirm=%v calls=%v", m.confirm, calls.log)
	}
	if !strings.Contains(m.View(), "a.go") {
		t.Error("prompt should name the file")
	}
	m = pressConflict(t, m, "n")
	if m.confirm != conflictConfirmNone || len(calls.log) != 0 {
		t.Fatalf("other key must cancel: %v", calls.log)
	}
	m = pressConflict(t, m, "O", "y")
	if got := strings.Join(calls.log, ","); got != "backup,side:a.go:1" {
		t.Errorf("calls = %s", got)
	}
}

func TestConflictDeleteModify(t *testing.T) {
	calls := &conflictCalls{state: git.ConflictState{Op: git.OpRebase}}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "j", "j", "K")
	if got := strings.Join(calls.log, ","); got != "backup,deleted:gone.txt:true" {
		t.Fatalf("keep: %s", got)
	}
	m = newConflictModel(sampleConflictState(), calls.ops())
	calls.log = nil
	m = pressConflict(t, m, "j", "j", "x")
	if m.confirm != conflictConfirmDelete || len(calls.log) != 0 {
		t.Fatalf("x must ask first: %v", calls.log)
	}
	m = pressConflict(t, m, "y")
	if got := strings.Join(calls.log, ","); got != "backup,deleted:gone.txt:false" {
		t.Errorf("delete: %s", got)
	}
}

func TestConflictActionNotApplicable(t *testing.T) {
	m := newConflictTestModel()
	m = pressConflict(t, m, "j") // binary file
	for _, k := range []string{"o", "w", "x", "K"} {
		m.errMsg = ""
		m = pressConflict(t, m, k)
		if m.errMsg == "" {
			t.Errorf("%s on a binary file should report not applicable", k)
		}
	}
	if m.confirm != conflictConfirmNone {
		t.Error("no confirmation expected")
	}
	// O/T are allowed on a binary both-modified file.
	m = pressConflict(t, m, "O")
	if m.confirm != conflictConfirmOurs {
		t.Error("O should be allowed on a binary file")
	}
}

func TestConflictContinue(t *testing.T) {
	calls := &conflictCalls{}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "c")
	if m.confirm != conflictConfirmNone || m.errMsg == "" {
		t.Fatal("continue must be refused while files remain")
	}

	// Rebase stops again on the next commit.
	calls.state = git.ConflictState{Op: git.OpRebase, Files: sampleConflictState().Files[:1]}
	m = newConflictModel(git.ConflictState{Op: git.OpRebase}, calls.ops())
	m = pressConflict(t, m, "c")
	if m.confirm != conflictConfirmContinue || len(calls.log) != 0 {
		t.Fatalf("c must ask first: %v", calls.log)
	}
	m = pressConflict(t, m, "y")
	if len(m.files) != 1 || m.finished != "" || strings.Join(calls.log, ",") != "continue" {
		t.Errorf("rebase should show the next conflict: files=%d finished=%q calls=%v", len(m.files), m.finished, calls.log)
	}

	// Operation finished.
	calls = &conflictCalls{state: git.ConflictState{Op: git.OpNone}}
	m = newConflictModel(git.ConflictState{Op: git.OpMerge}, calls.ops())
	updated, cmd := m.Update(keyMsg("c"))
	m = updated.(conflictModel)
	updated, cmd = m.Update(keyMsg("y"))
	m = updated.(conflictModel)
	updated, quit := m.Update(cmd())
	m = updated.(conflictModel)
	if m.finished == "" || quit == nil {
		t.Errorf("finished operation should quit: finished=%q", m.finished)
	}
}

func TestConflictContinueErrorKeepsScreen(t *testing.T) {
	calls := &conflictCalls{failOn: "continue"}
	m := newConflictModel(git.ConflictState{Op: git.OpMerge}, calls.ops())
	m = pressConflict(t, m, "c", "y")
	if m.finished != "" || !strings.Contains(m.errMsg, "continue failed") {
		t.Errorf("error expected: finished=%q err=%q", m.finished, m.errMsg)
	}
}

func TestConflictAbort(t *testing.T) {
	calls := &conflictCalls{}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "A")
	if m.confirm != conflictConfirmAbort || len(calls.log) != 0 {
		t.Fatalf("A must ask first: %v", calls.log)
	}
	m = pressConflict(t, m, "x") // any other key cancels
	if m.confirm != conflictConfirmNone || len(calls.log) != 0 {
		t.Fatalf("cancel failed: %v", calls.log)
	}
	m = pressConflict(t, m, "A")
	updated, cmd := m.Update(keyMsg("y"))
	m = updated.(conflictModel)
	updated, quit := m.Update(cmd())
	m = updated.(conflictModel)
	if strings.Join(calls.log, ",") != "abort" || m.finished == "" || quit == nil {
		t.Errorf("abort: calls=%v finished=%q", calls.log, m.finished)
	}
}

func TestConflictBusyIgnoresKeys(t *testing.T) {
	m := newConflictTestModel()
	m.busy = true
	if _, cmd := m.Update(keyMsg("q")); cmd != nil {
		t.Error("keys must be ignored while an action runs")
	}
}

func TestConflictKeepsChoicesAcrossRefresh(t *testing.T) {
	calls := &conflictCalls{state: sampleConflictState()}
	m := newConflictModel(sampleConflictState(), calls.ops())
	m = pressConflict(t, m, "t") // a.go hunk 0 chosen, then another file written
	m = pressConflict(t, m, "j", "j", "K")
	if m.files[0].hunks[0].Choice != git.Theirs {
		t.Error("unwritten choice of a.go must survive a refresh")
	}
}

func TestConflictModelClassifiesFiles(t *testing.T) {
	m := newConflictTestModel()
	if len(m.files) != 4 {
		t.Fatalf("files = %d", len(m.files))
	}
	if m.files[0].manual != "" || len(m.files[0].hunks) != 2 {
		t.Errorf("a.go should have 2 hunks: %+v", m.files[0])
	}
	for _, i := range []int{1, 2, 3} {
		if m.files[i].manual == "" {
			t.Errorf("%s should be manual", m.files[i].file.Path)
		}
	}
}

func TestConflictNavigation(t *testing.T) {
	m := newConflictTestModel()
	step := func(k string) {
		updated, _ := m.Update(keyMsg(k))
		m = updated.(conflictModel)
	}
	step("k")
	if m.cursor != 0 {
		t.Errorf("cursor must stay at 0, got %d", m.cursor)
	}
	step("n")
	if m.hunk != 1 {
		t.Errorf("n should move to hunk 1, got %d", m.hunk)
	}
	step("n")
	if m.hunk != 1 {
		t.Errorf("hunk must stop at the last one, got %d", m.hunk)
	}
	step("p")
	if m.hunk != 0 {
		t.Errorf("p should move back, got %d", m.hunk)
	}
	step("j")
	step("j")
	step("j")
	step("j")
	if m.cursor != 3 {
		t.Errorf("cursor must stop at last file, got %d", m.cursor)
	}
	step("k")
	if m.cursor != 2 || m.hunk != 0 {
		t.Errorf("k: cursor=%d hunk=%d", m.cursor, m.hunk)
	}
}

func TestConflictTabSwitchesPane(t *testing.T) {
	m := newConflictTestModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(conflictModel)
	if m.pane != conflictPaneHunks {
		t.Fatal("tab should focus hunks")
	}
	updated, _ = m.Update(keyMsg("j"))
	m = updated.(conflictModel)
	if m.hunk != 1 || m.cursor != 0 {
		t.Errorf("j in hunk pane: cursor=%d hunk=%d", m.cursor, m.hunk)
	}
}

func TestConflictQuitKeys(t *testing.T) {
	if _, cmd := newConflictTestModel().Update(keyMsg("q")); cmd == nil {
		t.Error("q should quit")
	}
	if _, cmd := newConflictTestModel().Update(escKey()); cmd == nil {
		t.Error("esc should quit")
	}
	if _, cmd := newConflictTestModel().Update(ctrlCKey()); cmd == nil {
		t.Error("ctrl+c should quit")
	}
}

func TestConflictViewShowsLabelsAndSides(t *testing.T) {
	out := newConflictTestModel().View()
	for _, want := range []string{"a.go", "a := 1", "a := 2", "HEAD", "abc1234", "1/2", "2/5", "logo.png"} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\r") {
		t.Error("view must strip carriage returns")
	}
}

func TestConflictViewManualFile(t *testing.T) {
	m := newConflictTestModel()
	m.cursor = 1
	out := m.View()
	if !strings.Contains(out, "logo.png") || !strings.Contains(out, m.files[1].manual) {
		t.Errorf("manual file detail missing:\n%s", out)
	}
}

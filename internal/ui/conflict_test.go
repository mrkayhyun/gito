package ui

import (
	"errors"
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

func newConflictTestModel() conflictModel {
	return newConflictModel(sampleConflictState(), sampleConflictLoader)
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

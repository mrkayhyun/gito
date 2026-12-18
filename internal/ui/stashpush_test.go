package ui

import (
	"errors"
	"testing"

	"github.com/mrkayhyun/gito/internal/git"
)

func newStashPushTestModel() stashModel {
	m := newStashTestModel()
	m, _ = stashStep(m, stashFilesMsg{files: []string{"a.go", "b.go"}})
	return m
}

func TestStashPushFilesSelection(t *testing.T) {
	m := newStashPushTestModel()
	if m.pane != stashPaneFiles {
		t.Fatalf("pane = %v, want files", m.pane)
	}
	m, _ = stashStep(m, keyMsg(" "))
	m, _ = stashStep(m, keyMsg("j"))
	m, _ = stashStep(m, keyMsg("j"))
	if m.push.cursor != 1 || !m.push.marked["a.go"] || m.push.marked["b.go"] {
		t.Errorf("cursor=%d marked=%v", m.push.cursor, m.push.marked)
	}
	_, cmd := stashStep(m, enterKey())
	if cmd == nil {
		t.Error("enter should start a push")
	}
	m, _ = stashStep(m, escKey())
	if m.pane != stashPaneList {
		t.Errorf("esc should return to list, pane=%v", m.pane)
	}
}

func TestStashPushStartFromList(t *testing.T) {
	m := newStashTestModel()
	_, cmd := stashStep(m, keyMsg("s"))
	if cmd == nil {
		t.Error("s should load changed files")
	}
}

func TestStashPushErrorsAndDone(t *testing.T) {
	m := newStashTestModel()
	m, _ = stashStep(m, stashFilesMsg{})
	if m.errMsg == "" || m.pane != stashPaneList {
		t.Errorf("empty files: err=%q pane=%v", m.errMsg, m.pane)
	}
	m, _ = stashStep(m, stashPushDoneMsg{err: errors.New("boom")})
	if m.errMsg != "boom" {
		t.Errorf("errMsg = %q", m.errMsg)
	}
	m, cmd := stashStep(m, stashPushDoneMsg{})
	if m.successMsg == "" || cmd == nil {
		t.Errorf("success=%q cmd=%v", m.successMsg, cmd)
	}
}

func TestStashPushHunkSelection(t *testing.T) {
	m := newStashPushTestModel()
	patch := git.FilePatch{Path: "a.go", Hunks: []git.DiffHunk{{Text: "@@ -1 +1 @@\n"}, {Text: "@@ -9 +9 @@\n"}}}
	m, _ = stashStep(m, stashPatchMsg{patch: patch})
	if m.pane != stashPaneHunks {
		t.Fatalf("pane = %v, want hunks", m.pane)
	}
	m, _ = stashStep(m, keyMsg("j"))
	m, _ = stashStep(m, keyMsg(" "))
	if !m.push.hunkMarked[1] || m.push.hunkMarked[0] {
		t.Errorf("hunkMarked = %v", m.push.hunkMarked)
	}
	_ = m.View()
	m, _ = stashStep(m, escKey())
	if m.pane != stashPaneFiles {
		t.Errorf("esc should return to files, pane=%v", m.pane)
	}
	m, _ = stashStep(m, stashPatchMsg{patch: git.FilePatch{Path: "a.go"}})
	if m.errMsg == "" {
		t.Error("view-only patch should show an error")
	}
}

func newStashPushUntrackedModel() stashModel {
	m := newStashTestModel()
	m, _ = stashStep(m, stashFilesMsg{files: []string{"a.go"}, untracked: []string{"new.go"}})
	return m
}

func TestStashPushUntrackedListedAndNoHunks(t *testing.T) {
	m := newStashPushUntrackedModel()
	if len(m.push.files) != 2 || !m.push.untracked["new.go"] || m.push.untracked["a.go"] {
		t.Fatalf("files=%v untracked=%v", m.push.files, m.push.untracked)
	}
	m, _ = stashStep(m, keyMsg("j"))
	m, cmd := stashStep(m, keyMsg("h"))
	if cmd != nil || m.errMsg == "" || m.pane != stashPaneFiles {
		t.Errorf("hunks on a new file: cmd=%v err=%q pane=%v", cmd, m.errMsg, m.pane)
	}
}

func TestStashPushUntrackedOnlyList(t *testing.T) {
	m := newStashTestModel()
	m, _ = stashStep(m, stashFilesMsg{untracked: []string{"n.go"}})
	if m.pane != stashPaneFiles || m.errMsg != "" {
		t.Errorf("pane=%v err=%q", m.pane, m.errMsg)
	}
}

func TestStashPushUntrackedConfirm(t *testing.T) {
	m := newStashPushUntrackedModel()
	// A tracked-only selection pushes without asking.
	if _, cmd := stashStep(m, enterKey()); cmd == nil {
		t.Error("tracked file should push directly")
	}
	m, _ = stashStep(m, keyMsg("j"))
	m, cmd := stashStep(m, enterKey())
	if cmd != nil || m.pane != stashPaneConfirmUntracked {
		t.Fatalf("expected confirm pane, pane=%v cmd=%v", m.pane, cmd)
	}
	if m.View() == "" {
		t.Error("confirm view is empty")
	}
	back, cmd := stashStep(m, keyMsg("n"))
	if cmd != nil || back.pane != stashPaneFiles {
		t.Errorf("n should return to files: pane=%v", back.pane)
	}
	_, cmd = stashStep(m, keyMsg("y"))
	if cmd == nil {
		t.Error("y should start the push")
	}
}

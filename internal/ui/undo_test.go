package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/git"
)

func newUndoInfoModel() undoModel {
	return undoModel{
		pane: undoPaneInfo,
		info: &git.UndoInfo{
			Action:          "commit: add feature",
			CurrentHash:     "aaaaaaa1111111",
			CurrentSubject:  "add feature",
			PreviousHash:    "bbbbbbb2222222",
			PreviousSubject: "initial",
		},
	}
}

func TestUndoInfoKeysSelectMode(t *testing.T) {
	cases := []struct {
		key      string
		wantHard bool
	}{
		{"s", false},
		{"h", true},
	}
	for _, c := range cases {
		u, _ := newUndoInfoModel().Update(keyMsg(c.key))
		m := u.(undoModel)
		if m.pane != undoPaneConfirm {
			t.Errorf("key %q: pane = %v, want confirm", c.key, m.pane)
		}
		if m.useHard != c.wantHard {
			t.Errorf("key %q: useHard = %v, want %v", c.key, m.useHard, c.wantHard)
		}
	}

	u, _ := newUndoInfoModel().Update(enterKey())
	m := u.(undoModel)
	if m.pane != undoPaneConfirm || m.useHard {
		t.Errorf("enter should go to soft confirm, got pane=%v hard=%v", m.pane, m.useHard)
	}
}

func TestUndoInfoCancelKeysQuit(t *testing.T) {
	for _, k := range []string{"q"} {
		_, cmd := newUndoInfoModel().Update(keyMsg(k))
		if !diffUndoWtIsQuit(cmd) {
			t.Errorf("key %q should quit", k)
		}
	}
	_, cmd := newUndoInfoModel().Update(escKey())
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("esc should quit")
	}
	_, cmd = newUndoInfoModel().Update(ctrlCKey())
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("ctrl+c should quit")
	}
}

func TestUndoConfirmAnyOtherKeyCancels(t *testing.T) {
	m := newUndoInfoModel()
	m.pane = undoPaneConfirm
	m.useHard = true

	u, cmd := m.Update(keyMsg("n"))
	m = u.(undoModel)
	if m.pane != undoPaneInfo {
		t.Errorf("non-y key should return to info pane, got %v", m.pane)
	}
	if cmd != nil {
		t.Errorf("cancel should not return a command")
	}
}

func TestUndoConfirmCtrlCQuits(t *testing.T) {
	m := newUndoInfoModel()
	m.pane = undoPaneConfirm
	_, cmd := m.Update(ctrlCKey())
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("ctrl+c in confirm should quit")
	}
}

func TestUndoConfirmYReturnsCommand(t *testing.T) {
	m := newUndoInfoModel()
	m.pane = undoPaneConfirm
	// The command is intentionally not executed: it would run git reset.
	_, cmd := m.Update(keyMsg("y"))
	if cmd == nil {
		t.Errorf("'y' should return the undo command")
	}
}

func TestUndoInfoMsgNilShowsNothingToUndo(t *testing.T) {
	u, _ := undoModel{}.Update(undoInfoMsg{info: nil})
	m := u.(undoModel)
	if m.pane != undoPaneResult || m.resultErr {
		t.Errorf("nil info should show a non-error result, pane=%v err=%v", m.pane, m.resultErr)
	}
	if m.resultMsg == "" {
		t.Errorf("resultMsg should be set")
	}
}

func TestUndoErrMsgShowsError(t *testing.T) {
	u, _ := undoModel{}.Update(undoErrMsg{err: errors.New("no reflog")})
	m := u.(undoModel)
	if m.pane != undoPaneResult || !m.resultErr {
		t.Fatalf("error should land on result pane with resultErr")
	}
	if !strings.Contains(m.View(), "! no reflog") {
		t.Errorf("View should show the error, got %q", m.View())
	}
}

func TestUndoDoneMsg(t *testing.T) {
	u, _ := undoModel{useHard: true}.Update(undoDoneMsg{err: nil})
	m := u.(undoModel)
	if m.pane != undoPaneResult || m.resultErr {
		t.Errorf("success should land on non-error result pane")
	}
	if !strings.Contains(m.resultMsg, "--hard") {
		t.Errorf("hard success message should mention --hard, got %q", m.resultMsg)
	}

	u, _ = undoModel{}.Update(undoDoneMsg{err: nil})
	if !strings.Contains(u.(undoModel).resultMsg, "--soft") {
		t.Errorf("soft success message should mention --soft")
	}

	u, _ = undoModel{}.Update(undoDoneMsg{err: errors.New("reset failed")})
	m = u.(undoModel)
	if !m.resultErr || m.resultMsg != "reset failed" {
		t.Errorf("failure should set resultErr and message, got %v %q", m.resultErr, m.resultMsg)
	}
}

func TestUndoResultPaneAnyKeyQuits(t *testing.T) {
	_, cmd := undoModel{pane: undoPaneResult}.Update(keyMsg("x"))
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("any key on result pane should quit")
	}
}

func TestUndoViews(t *testing.T) {
	m := newUndoInfoModel()
	v := m.View()
	for _, want := range []string{"aaaaaaa", "bbbbbbb", "commit: add feature"} {
		if !strings.Contains(v, want) {
			t.Errorf("info view missing %q", want)
		}
	}

	m.pane = undoPaneConfirm
	m.useHard = true
	if !strings.Contains(m.View(), "bbbbbbb") {
		t.Errorf("confirm view should show the target hash")
	}

	if (undoModel{}).View() == "" {
		t.Errorf("info view with nil info should render a loading line")
	}
}

func TestUndoConfirmStartsOnlyOnce(t *testing.T) {
	m := undoModel{pane: undoPaneConfirm, info: &git.UndoInfo{CurrentHash: strings.Repeat("a", 40), PreviousHash: strings.Repeat("b", 40)}}
	u, cmd := m.Update(keyMsg("y"))
	if cmd == nil {
		t.Fatal("first y must start the undo")
	}
	m = u.(undoModel)
	if _, cmd = m.Update(keyMsg("y")); cmd != nil {
		t.Fatal("a second y while the undo runs must not start another reset")
	}
}

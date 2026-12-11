package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
)

func newWtListModel() wtModel {
	return wtModel{
		pane: wtPaneList,
		trees: []git.WorktreeEntry{
			{Path: "/repo", Branch: "main", Head: "aaaaaaa"},
			{Path: "/repo-feat", Branch: "feat", Head: "bbbbbbb"},
			{Path: "/repo-fix", Branch: "fix", Head: "ccccccc"},
		},
		pathInput:   textinput.New(),
		branchInput: textinput.New(),
	}
}

func TestWtListNavigation(t *testing.T) {
	m := newWtListModel()

	u, _ := m.Update(keyMsg("k"))
	m = u.(wtModel)
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 at top", m.cursor)
	}

	u, _ = m.Update(keyMsg("G"))
	m = u.(wtModel)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2 after G", m.cursor)
	}

	u, _ = m.Update(keyMsg("j"))
	m = u.(wtModel)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2 clamped at bottom", m.cursor)
	}

	u, _ = m.Update(keyMsg("g"))
	m = u.(wtModel)
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 after g", m.cursor)
	}
}

func TestWtListQuitKeys(t *testing.T) {
	_, cmd := newWtListModel().Update(keyMsg("q"))
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("q should quit")
	}
	_, cmd = newWtListModel().Update(escKey())
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("esc should quit")
	}
	_, cmd = newWtListModel().Update(ctrlCKey())
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("ctrl+c should quit")
	}
}

func TestWtDeleteMainWorktreeIsBlocked(t *testing.T) {
	u, _ := newWtListModel().Update(keyMsg("D"))
	if u.(wtModel).confirmRemove {
		t.Errorf("D on the main worktree (cursor 0) must not ask for confirmation")
	}
}

func TestWtDeleteConfirmAndCancel(t *testing.T) {
	m := newWtListModel()
	m.cursor = 1

	u, _ := m.Update(keyMsg("D"))
	m = u.(wtModel)
	if !m.confirmRemove {
		t.Fatalf("D on a linked worktree should ask for confirmation")
	}
	if !strings.Contains(m.View(), "/repo-feat") {
		t.Errorf("confirmation view should show the worktree path")
	}

	// Any key other than y cancels without touching git.
	u, cmd := m.Update(keyMsg("n"))
	m = u.(wtModel)
	if m.confirmRemove {
		t.Errorf("non-y key should cancel the confirmation")
	}
	if cmd != nil {
		t.Errorf("cancel should not return a command")
	}
	if m.successMsg != "" || m.errMsg != "" {
		t.Errorf("cancel should not set messages")
	}
}

func TestWtAddFormOpenAndCancel(t *testing.T) {
	for _, c := range []struct {
		key       string
		newBranch bool
	}{{"a", false}, {"n", true}} {
		u, _ := newWtListModel().Update(keyMsg(c.key))
		m := u.(wtModel)
		if m.pane != wtPaneAdd {
			t.Fatalf("key %q should open the add pane", c.key)
		}
		if m.newBranch != c.newBranch {
			t.Errorf("key %q: newBranch = %v, want %v", c.key, m.newBranch, c.newBranch)
		}
		if m.addIdx != 0 {
			t.Errorf("key %q: addIdx = %d, want 0", c.key, m.addIdx)
		}

		u, _ = m.Update(escKey())
		m = u.(wtModel)
		if m.pane != wtPaneList {
			t.Errorf("esc should return to the list pane")
		}
	}
}

func TestWtAddFormFieldNavigation(t *testing.T) {
	u, _ := newWtListModel().Update(keyMsg("a"))
	m := u.(wtModel)

	u, _ = m.Update(enterKey()) // path -> branch
	m = u.(wtModel)
	if m.addIdx != 1 {
		t.Errorf("enter on path should move to branch, addIdx = %d", m.addIdx)
	}

	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = u.(wtModel)
	if m.addIdx != 0 {
		t.Errorf("tab should wrap to path, addIdx = %d", m.addIdx)
	}
}

func TestWtAddFormRequiresPathAndBranch(t *testing.T) {
	u, _ := newWtListModel().Update(keyMsg("a"))
	m := u.(wtModel)
	m.addIdx = 1

	// Both fields are empty, so this must be rejected before any git call.
	u, cmd := m.Update(enterKey())
	m = u.(wtModel)
	if m.errMsg != "path and branch are required" {
		t.Errorf("errMsg = %q", m.errMsg)
	}
	if m.pane != wtPaneAdd {
		t.Errorf("pane should remain add")
	}
	if cmd != nil {
		t.Errorf("validation failure should not return a command")
	}
	if !strings.Contains(m.View(), "! path and branch are required") {
		t.Errorf("add view should display the error")
	}
}

func TestWtErrAndListMsgs(t *testing.T) {
	u, _ := newWtListModel().Update(wtErrMsg{err: errors.New("not a repo")})
	m := u.(wtModel)
	if m.errMsg != "not a repo" {
		t.Errorf("errMsg = %q", m.errMsg)
	}
	if !strings.Contains(m.View(), "! not a repo") {
		t.Errorf("list view should show the error")
	}

	// Cursor is clamped when the list shrinks.
	m = newWtListModel()
	m.cursor = 2
	u, _ = m.Update(wtListMsg{trees: m.trees[:1]})
	if u.(wtModel).cursor != 0 {
		t.Errorf("cursor should clamp to the last entry")
	}
}

func TestWtViewListEmptyAndRows(t *testing.T) {
	if !strings.Contains(wtModel{}.View(), "No worktrees found.") {
		t.Errorf("empty list should show the placeholder")
	}
	v := newWtListModel().View()
	for _, want := range []string{"/repo-feat", "feat", "bbbbbbb"} {
		if !strings.Contains(v, want) {
			t.Errorf("list view missing %q", want)
		}
	}
}

func TestWtResultPaneAnyKeyQuits(t *testing.T) {
	m := newWtListModel()
	m.pane = wtPaneResult
	m.successMsg = "done"
	if !strings.Contains(m.View(), "done") {
		t.Errorf("result view should show the success message")
	}
	_, cmd := m.Update(keyMsg("x"))
	if !diffUndoWtIsQuit(cmd) {
		t.Errorf("any key on result pane should quit")
	}
}

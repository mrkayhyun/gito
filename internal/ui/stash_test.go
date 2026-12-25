package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func newStashTestModel() stashModel {
	return stashModel{
		stashes: []git.StashEntry{
			{Ref: "stash@{0}", Branch: "main", Subject: "wip one"},
			{Ref: "stash@{1}", Branch: "dev", Subject: "wip two"},
			{Ref: "stash@{2}", Branch: "dev", Subject: "wip three"},
		},
	}
}

func stashStep(m stashModel, msg tea.Msg) (stashModel, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(stashModel), cmd
}

func TestStashNavigationBounds(t *testing.T) {
	m := newStashTestModel()
	m, _ = stashStep(m, keyMsg("k"))
	if m.cursor != 0 {
		t.Errorf("k at top should stay at 0, got %d", m.cursor)
	}
	for i := 0; i < 10; i++ {
		m, _ = stashStep(m, keyMsg("j"))
	}
	if m.cursor != 2 {
		t.Errorf("j should stop at last entry (2), got %d", m.cursor)
	}
	m, _ = stashStep(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 1 {
		t.Errorf("up should move to 1, got %d", m.cursor)
	}
	m, _ = stashStep(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.cursor != 2 {
		t.Errorf("down should move to 2, got %d", m.cursor)
	}
}

func TestStashQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		_, cmd := stashStep(newStashTestModel(), k)
		if !isQuitCmd(cmd) {
			t.Errorf("%q should quit", k.String())
		}
	}
}

func TestStashDropConfirmArmAndCancel(t *testing.T) {
	m := newStashTestModel()
	m, _ = stashStep(m, keyMsg("D"))
	if !m.confirmDrop {
		t.Fatal("D should arm drop confirmation")
	}
	if !strings.Contains(m.View(), "stash@{0}") {
		t.Error("confirmation prompt should name the stash ref")
	}
	m, cmd := stashStep(m, keyMsg("n"))
	if m.confirmDrop || cmd != nil {
		t.Errorf("n should cancel without a command, confirm=%v", m.confirmDrop)
	}
	if m.errMsg != "" || m.successMsg != "" {
		t.Errorf("cancel should not set messages, err=%q success=%q", m.errMsg, m.successMsg)
	}
}

func TestStashDropConfirmQuitKeyDoesNotQuit(t *testing.T) {
	m := newStashTestModel()
	m.confirmDrop = true
	m, cmd := stashStep(m, keyMsg("q"))
	if m.confirmDrop || cmd != nil {
		t.Error("q during confirmation should only cancel the prompt")
	}
}

func TestStashDropOnEmptyListDoesNothing(t *testing.T) {
	m, _ := stashStep(stashModel{}, keyMsg("D"))
	if m.confirmDrop {
		t.Error("D on an empty list should not arm confirmation")
	}
}

func TestStashShowPaneOpenAndClose(t *testing.T) {
	m := newStashTestModel()
	m.cursor = 1
	m, _ = stashStep(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, cmd := stashStep(m, keyMsg("d"))
	if m.pane != stashPaneShow || cmd == nil {
		t.Fatalf("d should open the show pane with a load command, pane=%v", m.pane)
	}
	if !strings.Contains(m.View(), i18n.T("common.loading")) {
		t.Error("show pane should display loading until content arrives")
	}

	m, _ = stashStep(m, stashShowMsg{content: "diff body"})
	if !m.vpReady {
		t.Fatal("stashShowMsg should ready the viewport")
	}
	if !strings.Contains(m.View(), "diff body") {
		t.Error("show pane should render the content")
	}

	m, cmd = stashStep(m, escKey())
	if m.pane != stashPaneList || m.vpReady || cmd != nil {
		t.Errorf("esc should return to the list, pane=%v ready=%v", m.pane, m.vpReady)
	}
}

func TestStashShowPaneQReturnsToList(t *testing.T) {
	m := newStashTestModel()
	m.pane = stashPaneShow
	m, cmd := stashStep(m, keyMsg("q"))
	if m.pane != stashPaneList || cmd != nil {
		t.Error("q in the show pane should return to the list, not quit")
	}
}

func TestStashListMsgClampsCursor(t *testing.T) {
	m := newStashTestModel()
	m.cursor = 2
	m, _ = stashStep(m, stashListMsg{stashes: []git.StashEntry{{Ref: "stash@{0}", Subject: "only"}}})
	if m.cursor != 0 || len(m.stashes) != 1 {
		t.Errorf("cursor should clamp to 0, got cursor=%d len=%d", m.cursor, len(m.stashes))
	}
}

func TestStashErrMsgShownInView(t *testing.T) {
	m, _ := stashStep(newStashTestModel(), stashErrMsg{err: errors.New("stash exploded")})
	if m.errMsg != "stash exploded" {
		t.Errorf("errMsg = %q", m.errMsg)
	}
	if !strings.Contains(m.View(), "stash exploded") {
		t.Error("View should render the error")
	}
}

func TestStashKeyPressClearsMessages(t *testing.T) {
	m := newStashTestModel()
	m.errMsg = "old error"
	m.successMsg = "old success"
	m, _ = stashStep(m, keyMsg("j"))
	if m.errMsg != "" || m.successMsg != "" {
		t.Errorf("a key press should clear messages, err=%q success=%q", m.errMsg, m.successMsg)
	}
}

func TestStashViewListAndEmpty(t *testing.T) {
	v := newStashTestModel().View()
	for _, want := range []string{"stash@{0}", "wip two", "3 entries"} {
		if !strings.Contains(v, want) {
			t.Errorf("View missing %q", want)
		}
	}
	if !strings.Contains(stashModel{}.View(), i18n.T("stash.none")) {
		t.Error("empty View should show the none message")
	}
}

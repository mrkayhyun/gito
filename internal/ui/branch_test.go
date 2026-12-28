package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func newBranchTestModel() branchModel {
	return newBranchModel([]string{"main", "feature/a", "feature/b", "remotes/origin/main"}, "main")
}

func branchStep(m branchModel, msg tea.Msg) (branchModel, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(branchModel), cmd
}

func isQuitCmd(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestBranchNavigationBounds(t *testing.T) {
	m := newBranchTestModel()
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Errorf("up at top should stay at 0, got %d", m.cursor)
	}
	for i := 0; i < 10; i++ {
		m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if m.cursor != 3 {
		t.Errorf("down should stop at last entry (3), got %d", m.cursor)
	}
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 2 {
		t.Errorf("up should move to 2, got %d", m.cursor)
	}
}

func TestBranchQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{escKey(), ctrlCKey()} {
		_, cmd := branchStep(newBranchTestModel(), k)
		if !isQuitCmd(cmd) {
			t.Errorf("%q should quit", k.String())
		}
	}
}

func TestBranchEnterOnCurrentQuitsWithoutSwitch(t *testing.T) {
	m, cmd := branchStep(newBranchTestModel(), enterKey())
	if !isQuitCmd(cmd) {
		t.Error("enter on the current branch should quit")
	}
	if m.done || m.switched != "" || m.err != nil {
		t.Errorf("no switch expected, got done=%v switched=%q err=%v", m.done, m.switched, m.err)
	}
}

func TestBranchEnterWithNoMatchesDoesNothing(t *testing.T) {
	m := newBranchModel(nil, "")
	m, cmd := branchStep(m, enterKey())
	if cmd != nil || m.done {
		t.Error("enter on an empty list should be a no-op")
	}
}

func TestBranchFilterNarrowsListAndResetsCursor(t *testing.T) {
	m := newBranchTestModel()
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyDown})
	for _, r := range "feature" {
		m, _ = branchStep(m, keyMsg(string(r)))
	}
	got := m.filteredBranches()
	if len(got) != 2 {
		t.Fatalf("filter %q should match 2 branches, got %v", m.filter.Value(), got)
	}
	if m.cursor != 0 {
		t.Errorf("changing the filter should reset the cursor, got %d", m.cursor)
	}
}

func TestBranchDeleteGuards(t *testing.T) {
	// ctrl+d on the current branch is rejected without arming confirmation.
	m, _ := branchStep(newBranchTestModel(), tea.KeyMsg{Type: tea.KeyCtrlD})
	if m.confirm || m.err == nil {
		t.Errorf("deleting the current branch should error, confirm=%v err=%v", m.confirm, m.err)
	}
	if !strings.Contains(m.View(), i18n.T("branch.err_cur")) {
		t.Error("View should show the current-branch error")
	}

	// ctrl+x on a remote branch is rejected.
	m = newBranchTestModel()
	m.cursor = 3
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.confirm || m.err == nil {
		t.Errorf("deleting a remote branch should error, confirm=%v err=%v", m.confirm, m.err)
	}
}

func TestBranchDeleteConfirmArmAndCancel(t *testing.T) {
	m := newBranchTestModel()
	m.cursor = 1
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyCtrlD})
	if !m.confirm || m.confirmForce {
		t.Fatalf("ctrl+d should arm safe delete, confirm=%v force=%v", m.confirm, m.confirmForce)
	}
	if !strings.Contains(m.View(), "feature/a") {
		t.Error("confirmation prompt should name the target branch")
	}
	m, cmd := branchStep(m, keyMsg("n"))
	if m.confirm || cmd != nil || m.err != nil || m.msg != "" {
		t.Errorf("n should cancel quietly, confirm=%v err=%v msg=%q", m.confirm, m.err, m.msg)
	}

	m.cursor = 1
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyCtrlX})
	if !m.confirm || !m.confirmForce {
		t.Errorf("ctrl+x should arm force delete, confirm=%v force=%v", m.confirm, m.confirmForce)
	}
}

func TestBranchCreateModeFlow(t *testing.T) {
	m, _ := branchStep(newBranchTestModel(), tea.KeyMsg{Type: tea.KeyCtrlB})
	if m.mode != branchModeCreate {
		t.Fatal("ctrl+b should open the create prompt")
	}
	if !strings.Contains(m.View(), "create") {
		t.Error("create view should mention create")
	}

	// Empty name stays in the prompt with an error shown in View.
	m, _ = branchStep(m, enterKey())
	if m.mode != branchModeCreate || m.err == nil {
		t.Errorf("empty name should keep the prompt with an error, mode=%v err=%v", m.mode, m.err)
	}
	if !strings.Contains(m.View(), i18n.T("branch.err_name_required")) {
		t.Error("View should show the name-required error")
	}

	// Esc returns to the list without quitting.
	m, cmd := branchStep(m, escKey())
	if m.mode != branchModeList || cmd != nil {
		t.Errorf("esc should return to list without quitting, mode=%v", m.mode)
	}
}

func TestBranchRenameModePrefillsName(t *testing.T) {
	m := newBranchTestModel()
	m.cursor = 1
	m, _ = branchStep(m, tea.KeyMsg{Type: tea.KeyCtrlR})
	if m.mode != branchModeRename {
		t.Fatal("ctrl+r should open the rename prompt")
	}
	if m.input.Value() != "feature/a" {
		t.Errorf("rename input should be prefilled, got %q", m.input.Value())
	}
	if !strings.Contains(m.View(), "rename") {
		t.Error("rename view should mention rename")
	}
}

func TestBranchViewShowsErrorAndMessage(t *testing.T) {
	m := newBranchTestModel()
	m.err = errors.New("boom failure")
	m.msg = "all good"
	v := m.View()
	if !strings.Contains(v, "boom failure") {
		t.Error("View should render the error")
	}
	if !strings.Contains(v, "all good") {
		t.Error("View should render the status message")
	}
}

func TestBranchViewEmptyList(t *testing.T) {
	v := newBranchModel(nil, "").View()
	if !strings.Contains(v, i18n.T("branch.no_branches")) {
		t.Error("empty list should show the no-branches message")
	}
}

func TestBranchProtectedCannotBeDeleted(t *testing.T) {
	cfg := config.Config{ProtectedBranches: []string{"feature/*"}}
	for _, k := range []tea.KeyType{tea.KeyCtrlD, tea.KeyCtrlX} {
		m := newBranchTestModel()
		m.protectedBy = cfg.ProtectedBy
		m.cursor = 1 // feature/a
		m, cmd := branchStep(m, tea.KeyMsg{Type: k})
		if m.confirm || cmd != nil {
			t.Errorf("%v: a protected branch must not reach the confirmation", k)
		}
		if !strings.Contains(m.View(), i18n.Tf("branch.err_protected", "feature/a", "feature/*")) {
			t.Errorf("%v: view should say why:\n%s", k, m.View())
		}
	}
}

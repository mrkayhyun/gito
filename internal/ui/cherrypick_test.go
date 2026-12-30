package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func newCpBranchTestModel() cpModel {
	return cpModel{
		pane:          cpPaneBranch,
		branches:      []string{"feature-a", "feature-b", "feature-c"},
		currentBranch: "main",
	}
}

func newCpCommitTestModel() cpModel {
	return cpModel{
		pane:     cpPaneCommit,
		branches: []string{"feature-a"},
		commits: []git.CherryPickCommit{
			{Hash: "aaaa000000000000000000000000000000000001", Short: "aaaa000", Subject: "one"},
			{Hash: "bbbb000000000000000000000000000000000002", Short: "bbbb000", Subject: "two"},
			{Hash: "cccc000000000000000000000000000000000003", Short: "cccc000", Subject: "three"},
		},
		selected: make([]bool, 3),
	}
}

func cpStep(m cpModel, msg tea.Msg) cpModel {
	updated, _ := m.Update(msg)
	return updated.(cpModel)
}

func TestCpBranchMsgFiltersCurrentBranch(t *testing.T) {
	m := cpStep(cpModel{}, cpBranchMsg{branches: []string{"main", "dev", "topic"}, current: "main"})
	if len(m.branches) != 2 || m.branches[0] != "dev" || m.branches[1] != "topic" {
		t.Errorf("current branch should be filtered out, got %v", m.branches)
	}
	if m.currentBranch != "main" {
		t.Errorf("currentBranch = %q, want main", m.currentBranch)
	}
}

func TestCpBranchNavigationBounds(t *testing.T) {
	m := newCpBranchTestModel()
	m = cpStep(m, keyMsg("k"))
	if m.branchCursor != 0 {
		t.Errorf("k at top should stay at 0, got %d", m.branchCursor)
	}
	m = cpStep(m, keyMsg("G"))
	if m.branchCursor != 2 {
		t.Errorf("G should jump to last branch, got %d", m.branchCursor)
	}
	m = cpStep(m, keyMsg("j"))
	if m.branchCursor != 2 {
		t.Errorf("j at bottom should stay at 2, got %d", m.branchCursor)
	}
	m = cpStep(m, keyMsg("g"))
	if m.branchCursor != 0 {
		t.Errorf("g should jump to top, got %d", m.branchCursor)
	}
}

func TestCpBranchEnterLoadsCommits(t *testing.T) {
	_, cmd := newCpBranchTestModel().Update(enterKey())
	if cmd == nil {
		t.Error("enter on a branch should start loading commits")
	}
	_, cmd = cpModel{pane: cpPaneBranch}.Update(enterKey())
	if cmd != nil {
		t.Error("enter with no branches should do nothing")
	}
}

func TestCpBranchQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		_, cmd := newCpBranchTestModel().Update(k)
		if cmd == nil {
			t.Fatalf("%q should quit", k.String())
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%q should return tea.Quit", k.String())
		}
	}
}

func TestCpBranchViewEmptyShowsNotice(t *testing.T) {
	out := cpModel{pane: cpPaneBranch, currentBranch: "main"}.View()
	if !strings.Contains(out, "main") {
		t.Error("view should show the current branch")
	}
	if !strings.Contains(out, "다른 로컬 브랜치가 없습니다.") {
		t.Error("view should show the empty-branches notice")
	}
}

func TestCpCommitsMsgSwitchesPane(t *testing.T) {
	commits := newCpCommitTestModel().commits
	m := cpStep(newCpBranchTestModel(), cpCommitsMsg{commits: commits})
	if m.pane != cpPaneCommit || len(m.selected) != len(commits) {
		t.Errorf("commits should open commit pane, pane=%v selected=%d", m.pane, len(m.selected))
	}

	empty := cpStep(newCpBranchTestModel(), cpCommitsMsg{})
	if empty.pane != cpPaneResult || empty.resultErr || empty.resultMsg == "" {
		t.Errorf("no commits should show an info result, got %+v", empty)
	}
}

func TestCpCommitSelectionAndToggleAll(t *testing.T) {
	m := newCpCommitTestModel()
	m = cpStep(m, keyMsg(" "))
	if !m.selected[0] {
		t.Error("space should select the commit under the cursor")
	}
	m = cpStep(m, keyMsg(" "))
	if m.selected[0] {
		t.Error("space again should deselect")
	}
	m = cpStep(m, keyMsg("a"))
	for i, s := range m.selected {
		if !s {
			t.Errorf("a should select all, index %d not selected", i)
		}
	}
	m = cpStep(m, keyMsg("a"))
	for i, s := range m.selected {
		if s {
			t.Errorf("a again should deselect all, index %d still selected", i)
		}
	}
}

func TestCpCommitNavigationBounds(t *testing.T) {
	m := newCpCommitTestModel()
	m = cpStep(m, keyMsg("k"))
	if m.commitCursor != 0 {
		t.Errorf("k at top should stay at 0, got %d", m.commitCursor)
	}
	m = cpStep(m, keyMsg("G"))
	if m.commitCursor != 2 {
		t.Errorf("G should jump to last commit, got %d", m.commitCursor)
	}
	m = cpStep(m, keyMsg("j"))
	if m.commitCursor != 2 {
		t.Errorf("j at bottom should stay at 2, got %d", m.commitCursor)
	}
	m = cpStep(m, keyMsg("g"))
	if m.commitCursor != 0 || m.offset != 0 {
		t.Errorf("g should jump to top, got cursor=%d offset=%d", m.commitCursor, m.offset)
	}
}

func TestCpCommitEnterRequiresSelection(t *testing.T) {
	m := cpStep(newCpCommitTestModel(), enterKey())
	if m.pane != cpPaneCommit {
		t.Errorf("enter with nothing selected should stay, got pane %v", m.pane)
	}
	m = cpStep(m, keyMsg(" "))
	m = cpStep(m, enterKey())
	if m.pane != cpPaneConfirm {
		t.Errorf("enter with a selection should open confirm, got pane %v", m.pane)
	}
}

func TestCpConfirmCancelAndRun(t *testing.T) {
	m := newCpCommitTestModel()
	m = cpStep(m, keyMsg(" "))
	m = cpStep(m, enterKey())
	if !strings.Contains(m.View(), "aaaa000") {
		t.Error("confirm view should list the selected commit")
	}

	back := cpStep(m, keyMsg("n"))
	if back.pane != cpPaneCommit {
		t.Errorf("n should return to the commit pane, got %v", back.pane)
	}

	_, cmd := m.Update(keyMsg("y"))
	if cmd == nil {
		t.Error("y should start the cherry-pick command")
	}
}

func TestCpCommitQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		_, cmd := newCpCommitTestModel().Update(k)
		if cmd == nil {
			t.Fatalf("%q should quit", k.String())
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%q should return tea.Quit", k.String())
		}
	}
}

func TestCpDoneAndErrMessagesShowResult(t *testing.T) {
	ok := cpStep(newCpCommitTestModel(), cpDoneMsg{count: 2})
	if ok.pane != cpPaneResult || ok.resultErr || !strings.Contains(ok.resultMsg, "2") {
		t.Errorf("success result not recorded: %+v", ok)
	}

	fail := cpStep(newCpCommitTestModel(), cpDoneMsg{err: errors.New("conflict")})
	if fail.pane != cpPaneResult || !fail.resultErr || fail.resultMsg != "conflict" {
		t.Errorf("failure result not recorded: %+v", fail)
	}
	if !strings.Contains(fail.View(), "conflict") {
		t.Error("result view should show the error")
	}

	loadErr := cpStep(newCpBranchTestModel(), cpErrMsg{err: errors.New("no branches")})
	if loadErr.pane != cpPaneResult || !loadErr.resultErr {
		t.Errorf("load error should show result pane with error, got %+v", loadErr)
	}
}

func TestCpResultAnyKeyQuits(t *testing.T) {
	_, cmd := cpModel{pane: cpPaneResult}.Update(keyMsg("x"))
	if cmd == nil {
		t.Fatal("any key in result pane should quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("expected tea.Quit")
	}
}

func TestCpConflictHandsOverToConflictScreen(t *testing.T) {
	err := fmt.Errorf("%w: cherry-pick stopped", git.ErrConflictInProgress)
	m := cpStep(newCpCommitTestModel(), cpDoneMsg{err: err, count: 1})
	if m.pane != cpPaneResult || !m.resultErr || !m.conflict {
		t.Errorf("conflict result not recorded: %+v", m)
	}
	if m.resultMsg != i18n.T("conflict.handover") {
		t.Errorf("resultMsg = %q, want the handover message", m.resultMsg)
	}
	if !strings.Contains(m.View(), i18n.T("conflict.handover_hint")) {
		t.Error("result view should point to the conflict screen")
	}

	plain := cpStep(newCpCommitTestModel(), cpDoneMsg{err: errors.New("boom")})
	if plain.conflict {
		t.Error("a plain error must not hand over to the conflict screen")
	}
}

func TestCpConfirmStartsOnlyOnce(t *testing.T) {
	m := newCpCommitTestModel()
	m.selected[0] = true
	m.pane = cpPaneConfirm
	u, cmd := m.Update(keyMsg("y"))
	if cmd == nil {
		t.Fatal("first y must start the cherry-pick")
	}
	m = u.(cpModel)
	for _, k := range []string{"y", "n", "esc"} {
		u, cmd = m.Update(keyMsg(k))
		m = u.(cpModel)
		if cmd != nil {
			t.Fatalf("key %q while the cherry-pick runs returned a command", k)
		}
	}
}

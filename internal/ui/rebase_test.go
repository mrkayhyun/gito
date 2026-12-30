package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func newRebaseTestModel() rebaseModel {
	commits := []git.RebaseCommit{
		{Hash: "aaaa000000000000000000000000000000000001", Short: "aaaa000", Subject: "first"},
		{Hash: "bbbb000000000000000000000000000000000002", Short: "bbbb000", Subject: "second"},
		{Hash: "cccc000000000000000000000000000000000003", Short: "cccc000", Subject: "third"},
	}
	orig := make([]string, len(commits))
	for i, c := range commits {
		orig[i] = c.Hash
	}
	return rebaseModel{
		commits:    commits,
		actions:    make([]git.RebaseAction, len(commits)),
		newMsgs:    make([]string, len(commits)),
		origHashes: orig,
		base:       "base",
		input:      textinput.New(),
	}
}

func rebaseStep(m rebaseModel, msg tea.Msg) rebaseModel {
	updated, _ := m.Update(msg)
	return updated.(rebaseModel)
}

func TestRebaseNavigationBounds(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("k"))
	if m.cursor != 0 {
		t.Errorf("k at top should stay at 0, got %d", m.cursor)
	}
	m = rebaseStep(m, keyMsg("G"))
	if m.cursor != 2 {
		t.Errorf("G should jump to last commit, got %d", m.cursor)
	}
	m = rebaseStep(m, keyMsg("j"))
	if m.cursor != 2 {
		t.Errorf("j at bottom should stay at 2, got %d", m.cursor)
	}
	m = rebaseStep(m, keyMsg("g"))
	if m.cursor != 0 || m.offset != 0 {
		t.Errorf("g should jump to top, got cursor=%d offset=%d", m.cursor, m.offset)
	}
}

func TestRebaseActionKeys(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("j"))
	cases := map[string]git.RebaseAction{
		"s": git.ActionSquash,
		"f": git.ActionFixup,
		"d": git.ActionDrop,
		"p": git.ActionPick,
	}
	for k, want := range cases {
		m = rebaseStep(m, keyMsg(k))
		if m.actions[1] != want {
			t.Errorf("%q should set action %v, got %v", k, want, m.actions[1])
		}
	}
}

func TestRebaseMoveReordersCommits(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("J"))
	if m.commits[0].Short != "bbbb000" || m.commits[1].Short != "aaaa000" || m.cursor != 1 {
		t.Errorf("J should swap first two commits and follow cursor, got %v cursor=%d", m.commits, m.cursor)
	}
	if !m.changed() {
		t.Error("reordering should count as a change")
	}
	m = rebaseStep(m, keyMsg("K"))
	if m.commits[0].Short != "aaaa000" || m.cursor != 0 {
		t.Errorf("K should restore order, got %v cursor=%d", m.commits, m.cursor)
	}
	if m.changed() {
		t.Error("original order with all picks should not count as a change")
	}
}

func TestRebaseEnterWithoutChangesShowsNotice(t *testing.T) {
	m := rebaseStep(newRebaseTestModel(), enterKey())
	if m.mode != rebaseModeList {
		t.Errorf("no-op plan should stay in list mode, got %v", m.mode)
	}
	if m.successMsg == "" {
		t.Error("no-op plan should set a notice")
	}
}

func TestRebaseEnterWithInvalidPlanShowsError(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("s")) // squash the oldest kept commit is invalid
	m = rebaseStep(m, enterKey())
	if m.mode != rebaseModeList {
		t.Errorf("invalid plan should stay in list mode, got %v", m.mode)
	}
	if m.errMsg == "" {
		t.Fatal("invalid plan should set errMsg")
	}
	if !strings.Contains(m.View(), m.errMsg) {
		t.Error("view should display the error message")
	}
}

func TestRebaseConfirmFlow(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("j"))
	m = rebaseStep(m, keyMsg("d"))
	m = rebaseStep(m, enterKey())
	if m.mode != rebaseModeConfirm {
		t.Fatalf("valid change should enter confirm mode, got %v", m.mode)
	}
	// any key other than y returns to the list
	m = rebaseStep(m, keyMsg("n"))
	if m.mode != rebaseModeList {
		t.Errorf("n should cancel confirm, got mode %v", m.mode)
	}
	m = rebaseStep(m, enterKey())
	_, cmd := m.Update(keyMsg("y"))
	if cmd == nil {
		t.Error("y in confirm should start the rebase command")
	}
}

func TestRebaseRewordEmptyMessageShowsError(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("r"))
	if m.mode != rebaseModeReword {
		t.Fatalf("r should enter reword mode, got %v", m.mode)
	}
	m.input.SetValue("   ")
	m = rebaseStep(m, enterKey())
	if m.mode != rebaseModeReword || m.errMsg == "" {
		t.Errorf("empty message should keep reword mode with error, mode=%v err=%q", m.mode, m.errMsg)
	}
	if m.actions[0] != git.ActionPick {
		t.Errorf("empty reword must not change the action, got %v", m.actions[0])
	}
}

func TestRebaseRewordSaveAndCancel(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("r"))
	m.input.SetValue("renamed")
	m = rebaseStep(m, enterKey())
	if m.mode != rebaseModeList || m.actions[0] != git.ActionReword || m.newMsgs[0] != "renamed" {
		t.Errorf("enter should save reword, mode=%v action=%v msg=%q", m.mode, m.actions[0], m.newMsgs[0])
	}

	m = rebaseStep(m, keyMsg("j"))
	m = rebaseStep(m, keyMsg("r"))
	m = rebaseStep(m, escKey())
	if m.mode != rebaseModeList || m.actions[1] != git.ActionPick {
		t.Errorf("esc should cancel reword, mode=%v action=%v", m.mode, m.actions[1])
	}
}

func TestRebaseQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		_, cmd := newRebaseTestModel().Update(k)
		if cmd == nil {
			t.Fatalf("%q should quit", k.String())
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%q should return tea.Quit", k.String())
		}
	}
}

func TestRebaseDoneMsgShowsResult(t *testing.T) {
	m := rebaseStep(newRebaseTestModel(), rebaseDoneMsg{err: errors.New("boom")})
	if !m.finished || !m.resultErr || m.resultMsg != "boom" {
		t.Errorf("error result not recorded: %+v", m)
	}
	if !strings.Contains(m.View(), "boom") {
		t.Error("result view should show the error")
	}

	ok := rebaseStep(newRebaseTestModel(), rebaseDoneMsg{backupRef: "gito-backup/x"})
	if !ok.finished || ok.resultErr || !strings.Contains(ok.resultMsg, "gito-backup/x") {
		t.Errorf("success result not recorded: %+v", ok)
	}

	_, cmd := ok.Update(keyMsg("x"))
	if cmd == nil {
		t.Fatal("any key after finish should quit")
	}
	if _, isQuit := cmd().(tea.QuitMsg); !isQuit {
		t.Error("expected tea.Quit after finish")
	}
}

func TestRebaseConflictHandsOverToConflictScreen(t *testing.T) {
	err := fmt.Errorf("%w: rebase stopped", git.ErrConflictInProgress)
	m := rebaseStep(newRebaseTestModel(), rebaseDoneMsg{backupRef: "refs/gito/x", err: err})
	if !m.finished || !m.resultErr || !m.conflict {
		t.Errorf("conflict result not recorded: %+v", m)
	}
	if m.resultMsg != i18n.T("conflict.handover") {
		t.Errorf("resultMsg = %q, want the handover message", m.resultMsg)
	}
	if !strings.Contains(m.View(), i18n.T("conflict.handover_hint")) {
		t.Error("result view should point to the conflict screen")
	}

	plain := rebaseStep(newRebaseTestModel(), rebaseDoneMsg{err: errors.New("boom")})
	if plain.conflict {
		t.Error("a plain error must not hand over to the conflict screen")
	}
}

// A second "y" (key repeat, impatient user) while the rebase runs must not
// start a second rebase on the same repository.
func TestRebaseConfirmStartsOnlyOnce(t *testing.T) {
	m := newRebaseTestModel()
	m = rebaseStep(m, keyMsg("d"))
	m = rebaseStep(m, enterKey())
	u, cmd := m.Update(keyMsg("y"))
	if cmd == nil {
		t.Fatal("first y must start the rebase")
	}
	m = u.(rebaseModel)
	for _, k := range []string{"y", "Y", "n", "esc", "q"} {
		u, cmd = m.Update(keyMsg(k))
		m = u.(rebaseModel)
		if cmd != nil {
			t.Fatalf("key %q while the rebase runs returned a command", k)
		}
	}
	if !strings.Contains(m.View(), "…") && !strings.Contains(m.View(), "...") {
		t.Errorf("running state is not shown:\n%s", m.View())
	}
}

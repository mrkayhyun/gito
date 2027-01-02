package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/gh"
	"github.com/mrkayhyun/gito/internal/git"
)

// TestDestructiveActionsAskFirst pins docs/destructive-actions.md: the key
// that starts a destructive action must only change the screen, never return a
// command, and esc must bring back the screen as it was. None of the models
// here has a repository behind it, so running git would also surface as an
// error in the view. Add a row when a screen gains a destructive action.
func TestDestructiveActionsAskFirst(t *testing.T) {
	t.Chdir(t.TempDir())

	branch := newBranchTestModel()
	branch.cursor = 1
	worktree := newWtListModel()
	worktree.cursor = 1
	picked := newCpCommitTestModel()
	picked.selected[0] = true
	rebase := rebaseStep(rebaseStep(newRebaseTestModel(), keyMsg("j")), keyMsg("d"))
	finished := newConflictModel(git.ConflictState{Op: git.OpRebase}, (&conflictCalls{}).ops())
	deleted := newConflictTestModel()
	deleted.cursor = 2 // gone.txt, a delete/modify conflict
	prList := prModel{loaded: true, client: &gh.Client{}, branch: "main", view: prViewMine}
	prList.listOK[prViewMine] = true
	prList.lists[prViewMine] = []gh.PR{{Number: 7, Title: "fix", State: "OPEN", HeadRef: "fix/y"}}
	prForm := newPRModel()
	prForm.loaded, prForm.client, prForm.branch = true, &gh.Client{}, "feat/x"
	prForm.form.open, prForm.form.hasUpstream = true, true
	prForm.form.title.SetValue("feat: x")
	prForm.form.base.SetValue("main")

	cases := []struct {
		name  string
		model tea.Model
		key   tea.KeyMsg
	}{
		{"branch delete", branch, tea.KeyMsg{Type: tea.KeyCtrlD}},
		{"branch force delete", branch, tea.KeyMsg{Type: tea.KeyCtrlX}},
		{"status discard", statusModel{entries: []statusEntry{{file: git.FileStatus{Path: "a.txt"}, section: secUnstaged}}}, keyMsg("D")},
		{"stash drop", newStashTestModel(), keyMsg("D")},
		{"tag delete", newTagListModel(), keyMsg("D")},
		{"tag delete on origin", newTagListModel(), keyMsg("P")},
		{"worktree remove", worktree, keyMsg("D")},
		{"undo soft", newUndoInfoModel(), keyMsg("s")},
		{"undo hard", newUndoInfoModel(), keyMsg("h")},
		{"commit amend", driveToConfirm(t), keyMsg("a")},
		{"rebase", rebase, enterKey()},
		{"cherry-pick", picked, enterKey()},
		{"conflict first side", newConflictTestModel(), keyMsg("O")},
		{"conflict second side", newConflictTestModel(), keyMsg("T")},
		{"conflict delete file", deleted, keyMsg("x")},
		{"conflict continue", finished, keyMsg("c")},
		{"conflict abort", newConflictTestModel(), keyMsg("A")},
		{"sync push", newSyncTestModel(syncState{branch: "main", hasUpstream: true, ahead: 1}), keyMsg("p")},
		{"sync force push", newDivergedSyncModel("feature", 1, "theirs"), keyMsg("P")},
		{"pr checkout", prList, enterKey()},
		{"pr create", prForm, tea.KeyMsg{Type: tea.KeyCtrlS}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.model.View()
			asked, cmd := tc.model.Update(tc.key)
			if cmd != nil {
				t.Fatalf("%q returned a command instead of asking", tc.key.String())
			}
			if asked.View() == before {
				t.Fatalf("%q shows no confirmation", tc.key.String())
			}
			back, cmd := asked.Update(escKey())
			if cmd != nil {
				t.Error("esc should cancel without a command")
			}
			if got := back.View(); strings.TrimSpace(got) != strings.TrimSpace(before) {
				t.Errorf("esc should restore the screen\nbefore:\n%s\nafter:\n%s", before, got)
			}
		})
	}
}

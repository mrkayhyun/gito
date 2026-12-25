package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func newSyncTestModel(st syncState) syncModel {
	st.hasCommits = true
	if st.remotes == nil {
		st.remotes = []string{"fork", "origin"}
	}
	if st.hasUpstream {
		st.upstream, st.tracking = "origin/"+st.branch, "origin"
	}
	updated, _ := syncModel{}.Update(syncStateMsg{state: st})
	return updated.(syncModel)
}

func syncStep(m syncModel, msg tea.Msg) (syncModel, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(syncModel), cmd
}

func TestSyncPushAsksFirstAndCancels(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "main", hasUpstream: true, ahead: 2})
	m, cmd := syncStep(m, keyMsg("p"))
	if !m.confirmPush || cmd != nil {
		t.Fatal("p should ask before running git")
	}
	if !strings.Contains(m.View(), i18n.Tf("sync.confirm_push", 2, "main", "origin/main")) {
		t.Error("prompt should name the commit count, branch and upstream")
	}
	for _, k := range []tea.KeyMsg{keyMsg("n"), escKey(), keyMsg("q")} {
		got, cmd := syncStep(m, k)
		if got.confirmPush || got.running != "" || cmd != nil {
			t.Errorf("%q should only cancel the push", k.String())
		}
	}
	m, cmd = syncStep(m, keyMsg("y"))
	if cmd == nil || m.running != "push" {
		t.Error("y should start the push")
	}
}

func TestSyncPublishTargetsChosenRemote(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "feature"})
	if m.pushRemote() != "origin" {
		t.Fatalf("default publish remote = %q, want origin", m.pushRemote())
	}
	m, _ = syncStep(m, tea.KeyMsg{Type: tea.KeyTab})
	m, _ = syncStep(m, syncStateMsg{state: m.state}) // a refresh keeps the choice
	m, _ = syncStep(m, keyMsg("p"))
	if !m.confirmPush || !strings.Contains(m.View(), i18n.Tf("sync.confirm_push_new", "feature", "fork")) {
		t.Errorf("prompt should name the chosen remote:\n%s", m.View())
	}
}

func TestSyncGuardsRunNothing(t *testing.T) {
	cases := []struct {
		name, key string
		st        syncState
		want      string
	}{
		{"push detached", "p", syncState{}, i18n.T("sync.detached")},
		{"pull detached", "l", syncState{}, i18n.T("sync.detached")},
		{"push behind", "p", syncState{branch: "main", hasUpstream: true, behind: 3}, i18n.Tf("sync.pull_first", 3)},
		{"push diverged", "p", syncState{branch: "main", hasUpstream: true, ahead: 1, behind: 3}, i18n.Tf("sync.diverged", 1, 3)},
		{"pull diverged", "l", syncState{branch: "main", hasUpstream: true, ahead: 1, behind: 3}, i18n.Tf("sync.diverged", 1, 3)},
		{"push nothing", "p", syncState{branch: "main", hasUpstream: true}, i18n.T("sync.nothing_to_push")},
		{"pull no upstream", "l", syncState{branch: "main"}, i18n.T("sync.pull_needs_upstream")},
		{"push no remote", "p", syncState{branch: "main", remotes: []string{}}, strings.TrimSpace(i18n.T("remote.none"))},
		{"fetch no remote", "f", syncState{branch: "main", remotes: []string{}}, strings.TrimSpace(i18n.T("remote.none"))},
	}
	for _, tc := range cases {
		m, cmd := syncStep(newSyncTestModel(tc.st), keyMsg(tc.key))
		if cmd != nil || m.confirmPush || m.running != "" {
			t.Errorf("%s: nothing should run", tc.name)
		}
		if m.errMsg+m.okMsg != tc.want {
			t.Errorf("%s: message = %q, want %q", tc.name, m.errMsg+m.okMsg, tc.want)
		}
	}

	m := newSyncTestModel(syncState{branch: "main"})
	m.state.hasCommits = false
	if m, _ = syncStep(m, keyMsg("p")); m.confirmPush || m.errMsg != i18n.T("sync.no_commits") {
		t.Errorf("push on an unborn branch: %q", m.errMsg)
	}
}

func TestSyncDivergedHintShownOnce(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "main", hasUpstream: true, ahead: 1, behind: 1})
	hint := i18n.Tf("sync.diverged", 1, 1)
	if n := strings.Count(m.View(), hint); n != 1 {
		t.Errorf("hint shown %d times before a key press, want 1", n)
	}
	m, _ = syncStep(m, keyMsg("p"))
	if n := strings.Count(m.View(), hint); n != 1 {
		t.Errorf("hint shown %d times after p, want 1", n)
	}
}

func TestSyncOneOperationAtATime(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "main", hasUpstream: true, ahead: 1})
	m, cmd := syncStep(m, keyMsg("f"))
	if cmd == nil || m.running != "fetch" {
		t.Fatal("f should start a fetch")
	}
	for _, k := range []string{"f", "l", "p", "r"} {
		if got, cmd := syncStep(m, keyMsg(k)); cmd != nil || got.confirmPush {
			t.Errorf("%q must be ignored while git runs", k)
		}
	}
	if _, cmd = syncStep(m, keyMsg("q")); !isQuitCmd(cmd) {
		t.Error("q should still quit while git runs")
	}
}

func TestSyncDoneReportsAndReloads(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "main", hasUpstream: true})
	m.running = "pull"
	ok, cmd := syncStep(m, syncDoneMsg{op: "pull", output: "Fast-forward"})
	if ok.running != "" || cmd == nil {
		t.Fatal("finishing should clear running and reload the counts")
	}
	if v := ok.View(); !strings.Contains(v, i18n.Tf("sync.done", "pull")) || !strings.Contains(v, "Fast-forward") {
		t.Errorf("result missing from view:\n%s", v)
	}
	bad, cmd := syncStep(m, syncDoneMsg{op: "pull", err: errors.New("fatal: nope")})
	if cmd == nil || !strings.Contains(bad.View(), "fatal: nope") {
		t.Error("an error should be shown and the counts reloaded")
	}
	// The reload must not wipe the error.
	if bad, _ = syncStep(bad, syncStateMsg{state: bad.state}); bad.errMsg == "" {
		t.Error("reload cleared the error")
	}
}

func TestSyncViewFitsTerminal(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "main", hasUpstream: true})
	m, _ = syncStep(m, tea.WindowSizeMsg{Width: 40, Height: 12})
	m, _ = syncStep(m, syncDoneMsg{op: "pull", output: strings.Repeat(strings.Repeat("x", 90)+"\n", 50) + "summary"})
	v := m.View()
	if n := strings.Count(v, "\n") + 1; n > 12 {
		t.Errorf("view is %d lines, terminal has 12", n)
	}
	if !strings.Contains(v, "summary") {
		t.Error("the last output line should stay visible")
	}
}

func TestSyncQuitAndLoading(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		if _, cmd := syncStep(syncModel{}, k); !isQuitCmd(cmd) {
			t.Errorf("%q should quit", k.String())
		}
	}
	if _, cmd := syncStep(syncModel{}, keyMsg("f")); cmd != nil {
		t.Error("keys must wait for the first load")
	}
	m, _ := syncStep(syncModel{}, syncStateMsg{err: errors.New("boom")})
	if !strings.Contains(m.View(), "boom") {
		t.Error("a load error should be shown")
	}
}

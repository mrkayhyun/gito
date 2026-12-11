package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func newRemoteTestModel() remoteModel {
	return remoteModel{
		remotes: []git.RemoteEntry{
			{Name: "origin", FetchURL: "https://example.com/a.git"},
			{Name: "upstream", FetchURL: "https://example.com/b.git"},
		},
	}
}

func remoteStep(m remoteModel, msg tea.Msg) (remoteModel, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(remoteModel), cmd
}

func TestRemoteNavigationBounds(t *testing.T) {
	m := newRemoteTestModel()
	m, _ = remoteStep(m, keyMsg("k"))
	if m.cursor != 0 {
		t.Errorf("k at top should stay at 0, got %d", m.cursor)
	}
	for i := 0; i < 5; i++ {
		m, _ = remoteStep(m, keyMsg("j"))
	}
	if m.cursor != 1 {
		t.Errorf("j should stop at last entry (1), got %d", m.cursor)
	}
	m, _ = remoteStep(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Errorf("up should move to 0, got %d", m.cursor)
	}
	m, _ = remoteStep(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.cursor != 1 {
		t.Errorf("down should move to 1, got %d", m.cursor)
	}
}

func TestRemoteQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		_, cmd := remoteStep(newRemoteTestModel(), k)
		if !isQuitCmd(cmd) {
			t.Errorf("%q should quit", k.String())
		}
	}
}

func TestRemoteFetchKeysStartLoading(t *testing.T) {
	for _, k := range []string{"f", "F"} {
		m := newRemoteTestModel()
		m.successMsg = "stale"
		m, cmd := remoteStep(m, keyMsg(k))
		if !m.loading || cmd == nil {
			t.Errorf("%q should start a fetch, loading=%v cmd nil=%v", k, m.loading, cmd == nil)
		}
		if m.successMsg != "" {
			t.Errorf("%q should clear the previous success message", k)
		}
		if !strings.Contains(m.View(), i18n.T("remote.fetching")) {
			t.Errorf("%q: View should show the fetching label", k)
		}
	}
}

func TestRemoteFetchSelectedWithNoRemotesIsNoop(t *testing.T) {
	m, cmd := remoteStep(remoteModel{}, keyMsg("f"))
	if m.loading || cmd != nil {
		t.Error("f with no remotes should do nothing")
	}
}

func TestRemoteRefreshReturnsCommand(t *testing.T) {
	_, cmd := remoteStep(newRemoteTestModel(), keyMsg("r"))
	if cmd == nil {
		t.Error("r should return a reload command")
	}
}

func TestRemoteErrMsgShownInViewAndClearedByKey(t *testing.T) {
	m := newRemoteTestModel()
	m.loading = true
	m, _ = remoteStep(m, remoteErrMsg{err: errors.New("fetch failed hard")})
	if m.errMsg != "fetch failed hard" || m.loading {
		t.Errorf("error should be recorded and loading cleared, err=%q loading=%v", m.errMsg, m.loading)
	}
	if !strings.Contains(m.View(), "fetch failed hard") {
		t.Error("View should render the error")
	}
	m, _ = remoteStep(m, keyMsg("j"))
	if m.errMsg != "" {
		t.Errorf("a key press should clear the error, got %q", m.errMsg)
	}
}

func TestRemoteFetchResultOpensOutputPaneAndEscCloses(t *testing.T) {
	m := newRemoteTestModel()
	m.loading = true
	m, _ = remoteStep(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, cmd := remoteStep(m, remoteFetchMsg{output: "From origin\n * new branch"})
	if m.pane != remotePaneOutput || !m.vpReady || m.loading {
		t.Fatalf("fetch result should open output pane, pane=%v ready=%v loading=%v", m.pane, m.vpReady, m.loading)
	}
	if cmd == nil {
		t.Error("fetch result should trigger a reload")
	}
	if !strings.Contains(m.View(), "new branch") {
		t.Error("output pane should render fetch output")
	}

	m, cmd = remoteStep(m, escKey())
	if m.pane != remotePaneList || m.vpReady || cmd != nil {
		t.Errorf("esc should return to list without quitting, pane=%v ready=%v", m.pane, m.vpReady)
	}
}

func TestRemoteOutputPaneQReturnsToList(t *testing.T) {
	m := newRemoteTestModel()
	m.pane = remotePaneOutput
	m, cmd := remoteStep(m, keyMsg("q"))
	if m.pane != remotePaneList || cmd != nil {
		t.Error("q in the output pane should return to the list, not quit")
	}
}

func TestRemoteListMsgUpdatesStateAndClampsCursor(t *testing.T) {
	m := newRemoteTestModel()
	m.cursor = 1
	m.loading = true
	m, _ = remoteStep(m, remoteListMsg{
		remotes:     []git.RemoteEntry{{Name: "origin", FetchURL: "u"}},
		ahead:       2,
		behind:      1,
		hasUpstream: true,
	})
	if m.cursor != 0 || m.loading {
		t.Errorf("cursor should clamp and loading clear, cursor=%d loading=%v", m.cursor, m.loading)
	}
	if m.ahead != 2 || m.behind != 1 || !m.hasUpstream {
		t.Errorf("ahead/behind not stored: %d %d %v", m.ahead, m.behind, m.hasUpstream)
	}
	v := m.View()
	if !strings.Contains(v, "↑2") || !strings.Contains(v, "↓1") {
		t.Error("View should show ahead/behind counts")
	}
}

func TestRemoteViewNoUpstreamAndEmpty(t *testing.T) {
	v := newRemoteTestModel().View()
	if !strings.Contains(v, i18n.T("remote.no_upstream")) {
		t.Error("View without upstream should show the no-upstream message")
	}
	for _, want := range []string{"origin", "https://example.com/b.git", "2 remotes"} {
		if !strings.Contains(v, want) {
			t.Errorf("View missing %q", want)
		}
	}
	if !strings.Contains(remoteModel{}.View(), i18n.T("remote.none")) {
		t.Error("empty View should show the none message")
	}
}

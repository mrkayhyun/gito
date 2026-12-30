package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// syncRun feeds the result of cmd and the reload it triggers back into m.
func syncRun(t *testing.T, m tea.Model, cmd tea.Cmd) syncModel {
	t.Helper()
	for i := 0; cmd != nil && i < 3; i++ {
		m, cmd = m.Update(cmd())
	}
	return m.(syncModel)
}

// Publish a new branch, then fetch and fast-forward a commit pushed from
// another clone, then push a local commit; all through the sync screen.
func TestSyncScreenPublishFetchPullPush(t *testing.T) {
	flowRepo(t)
	bare := t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "origin", bare)
	branch := gitText(t, "symbolic-ref", "--short", "HEAD")

	m := syncRun(t, syncModel{width: 80, height: 30}, syncModel{}.Init())
	if m.state.hasUpstream || m.pushRemote() != "origin" {
		t.Fatalf("state %+v", m.state)
	}
	res, cmd := feed(t, m, keyMsg("p"))
	if !res.(syncModel).confirmPush || cmd != nil {
		t.Fatal("publishing must ask first")
	}
	res, cmd = feed(t, res, keyMsg("y"))
	if v := res.View(); !strings.Contains(v, i18n.Tf("sync.running", "push")) {
		t.Errorf("running view:\n%s", v)
	}
	m = syncRun(t, res, cmd)
	if m.errMsg != "" || !m.state.hasUpstream {
		t.Fatalf("publish: err %q state %+v", m.errMsg, m.state)
	}
	if got := gitText(t, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/"+branch {
		t.Errorf("upstream = %q", got)
	}

	// Another clone pushes a commit.
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, ".", "clone", "-q", bare, other)
	runGit(t, other, "config", "user.email", "o@example.com")
	runGit(t, other, "config", "user.name", "Other")
	runGit(t, other, "commit", "-q", "--allow-empty", "-m", "from other clone")
	runGit(t, other, "push", "-q", "origin", "HEAD")

	res, cmd = feed(t, m, keyMsg("f"))
	m = syncRun(t, res, cmd)
	if m.errMsg != "" || m.state.behind != 1 || m.state.ahead != 0 {
		t.Fatalf("after fetch: err %q ahead %d behind %d", m.errMsg, m.state.ahead, m.state.behind)
	}
	res, cmd = feed(t, m, keyMsg("l"))
	m = syncRun(t, res, cmd)
	if m.errMsg != "" || m.state.behind != 0 {
		t.Fatalf("after pull: err %q behind %d", m.errMsg, m.state.behind)
	}
	if got := gitText(t, "log", "-1", "--format=%s"); got != "from other clone" {
		t.Errorf("HEAD = %q", got)
	}

	commitFlow(t, "local.txt", "local work")
	m = syncRun(t, m, doSyncLoad)
	if m.state.ahead != 1 {
		t.Fatalf("ahead = %d", m.state.ahead)
	}
	res, cmd = feed(t, m, keyMsg("p"), keyMsg("y"))
	m = syncRun(t, res, cmd)
	if m.errMsg != "" || m.state.ahead != 0 {
		t.Fatalf("push: err %q ahead %d", m.errMsg, m.state.ahead)
	}
	if got := gitText(t, "--git-dir", bare, "log", "-1", "--format=%s", branch); got != "local work" {
		t.Errorf("remote head = %q", got)
	}
}

// Diverged history is explained instead of running a pull that git refuses.
func TestSyncScreenDivergedPullRefused(t *testing.T) {
	flowRepo(t)
	bare := t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "origin", bare)
	runGit(t, ".", "push", "-q", "-u", "origin", "HEAD")
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, ".", "clone", "-q", bare, other)
	runGit(t, other, "config", "user.email", "o@example.com")
	runGit(t, other, "config", "user.name", "Other")
	runGit(t, other, "commit", "-q", "--allow-empty", "-m", "theirs")
	runGit(t, other, "push", "-q", "origin", "HEAD")
	commitFlow(t, "mine.txt", "mine")
	runGit(t, ".", "fetch", "-q")

	m := syncRun(t, syncModel{}, syncModel{}.Init())
	if !m.diverged() {
		t.Fatalf("state %+v", m.state)
	}
	res, cmd := feed(t, m, keyMsg("l"))
	if cmd != nil || res.(syncModel).errMsg != i18n.Tf("sync.diverged", 1, 1) {
		t.Errorf("diverged pull: err %q", res.(syncModel).errMsg)
	}
}

// Outside a repository the load error is shown.
func TestSyncScreenOutsideRepo(t *testing.T) {
	isolateUIEnv(t)
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(mustGetwd(t)))
	m := syncRun(t, syncModel{}, syncModel{}.Init())
	if m.errMsg == "" {
		t.Error("expected an error outside a repository")
	}
}

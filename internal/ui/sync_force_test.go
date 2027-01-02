package ui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

const testLease = "0123456789abcdef0123456789abcdef01234567"

// newDivergedSyncModel is a sync screen whose branch is one commit ahead of and
// count commits behind origin/<branch>, with the force push target loaded.
func newDivergedSyncModel(branch string, count int, subjects ...string) syncModel {
	target := &git.ForcePushTarget{
		Remote: "origin", Branch: branch, RemoteRef: "refs/heads/" + branch,
		Expected: testLease, Count: count,
	}
	for i, s := range subjects {
		target.Commits = append(target.Commits, git.CommitEntry{Short: "c0ffee" + string(rune('0'+i)), Subject: s, Author: "Other"})
	}
	return newSyncTestModel(syncState{
		branch: branch, hasUpstream: true, ahead: 1, behind: count,
		force: target, mainline: []string{"main", "master"},
	})
}

func typeSync(m syncModel, s string) syncModel {
	for _, r := range s {
		m, _ = syncStep(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func TestSyncForcePushShowsWhatIsReplaced(t *testing.T) {
	m := newDivergedSyncModel("feature", 3, "theirs 2", "theirs 1")
	if v := m.View(); !strings.Contains(v, i18n.Tf("sync.force_offer", testLease[:12], "origin/feature")) {
		t.Errorf("diverged view should offer the force push with the remote hash:\n%s", v)
	}
	m, cmd := syncStep(m, keyMsg("P"))
	if cmd != nil || m.forceStage != forceTyping {
		t.Fatalf("P must ask first (stage %d, cmd %v)", m.forceStage, cmd != nil)
	}
	v := m.View()
	for _, want := range []string{
		i18n.Tf("sync.force_title", "feature", "origin", 3),
		"theirs 2", "theirs 1",
		i18n.Tf("sync.force_more", 1),
		i18n.Tf("sync.force_lease", testLease, "origin/feature"),
		i18n.Tf("sync.force_type", "feature"),
	} {
		if !strings.Contains(v, want) {
			t.Errorf("confirmation lacks %q:\n%s", want, v)
		}
	}
}

// Typing the wrong name runs nothing; q and other letters are typed, not keys.
func TestSyncForcePushNeedsExactName(t *testing.T) {
	m, _ := syncStep(newDivergedSyncModel("feature", 1, "theirs"), keyMsg("P"))
	for _, typed := range []string{"", "featur", "Feature", "feature ", "q"} {
		got := typeSync(m, typed)
		got, cmd := syncStep(got, enterKey())
		if cmd != nil || got.running != "" {
			t.Errorf("%q started git", typed)
		}
		if got.forceStage != forceTyping || got.forceErr != i18n.Tf("sync.force_mismatch", "feature") {
			t.Errorf("%q: stage %d err %q", typed, got.forceStage, got.forceErr)
		}
		if got.forceInput.Value() != "" {
			t.Errorf("%q: input should be cleared after a mismatch", typed)
		}
	}
	back, cmd := syncStep(typeSync(m, "feat"), escKey())
	if cmd != nil || back.forceStage != forceNone {
		t.Error("esc should cancel the force push")
	}

	got, cmd := syncStep(typeSync(m, "feature"), enterKey())
	if cmd == nil || got.running != forceOp || got.forceStage != forceNone {
		t.Fatalf("the exact name should start the push (running %q)", got.running)
	}
}

// main, master and the default branch get a second question.
func TestSyncForcePushWarnsAgainOnMainline(t *testing.T) {
	m, _ := syncStep(newDivergedSyncModel("main", 1, "theirs"), keyMsg("P"))
	m, cmd := syncStep(typeSync(m, "main"), enterKey())
	if cmd != nil || m.forceStage != forceMainline {
		t.Fatalf("main needs a second confirmation (stage %d)", m.forceStage)
	}
	if v := m.View(); !strings.Contains(v, i18n.Tf("sync.force_mainline", "main")) {
		t.Errorf("warning missing:\n%s", v)
	}
	for _, k := range []tea.KeyMsg{keyMsg("n"), escKey(), enterKey()} {
		if got, cmd := syncStep(m, k); cmd != nil || got.forceStage != forceNone || got.running != "" {
			t.Errorf("%q should cancel", k.String())
		}
	}
	if got, cmd := syncStep(m, keyMsg("y")); cmd == nil || got.running != forceOp {
		t.Error("y should start the push")
	}

	// A branch named like the remote's default branch is warned about too.
	d := newDivergedSyncModel("develop", 1, "theirs")
	d.state.mainline = append(d.state.mainline, "develop")
	d, _ = syncStep(d, keyMsg("P"))
	if d, _ = syncStep(typeSync(d, "develop"), enterKey()); d.forceStage != forceMainline {
		t.Error("the remote default branch needs a second confirmation")
	}
}

func TestSyncForcePushRefusedForProtectedBranch(t *testing.T) {
	m := newDivergedSyncModel("release/1", 1, "theirs")
	m.protectedBy = func(b string) (string, bool) { return "release/*", strings.HasPrefix(b, "release/") }
	m, cmd := syncStep(m, keyMsg("P"))
	if cmd != nil || m.forceStage != forceNone {
		t.Fatal("a protected branch must not reach the confirmation")
	}
	if m.errMsg != i18n.Tf("sync.force_protected", "release/1", "release/*") {
		t.Errorf("err = %q", m.errMsg)
	}
}

func TestSyncForcePushGuards(t *testing.T) {
	cases := []struct {
		name string
		m    syncModel
		want string
	}{
		{"ahead only", newSyncTestModel(syncState{branch: "f", hasUpstream: true, ahead: 1}), i18n.T("sync.force_not_diverged")},
		{"behind only", newSyncTestModel(syncState{branch: "f", hasUpstream: true, behind: 1}), i18n.T("sync.force_not_diverged")},
		{"no upstream", newSyncTestModel(syncState{branch: "f"}), i18n.T("sync.force_not_diverged")},
		{"detached", newSyncTestModel(syncState{}), i18n.T("sync.detached")},
		{"target unreadable", newSyncTestModel(syncState{branch: "f", hasUpstream: true, ahead: 1, behind: 1, forceLoadErr: "boom"}), i18n.Tf("sync.force_no_target", "boom")},
	}
	for _, tc := range cases {
		m, cmd := syncStep(tc.m, keyMsg("P"))
		if cmd != nil || m.forceStage != forceNone || m.errMsg != tc.want {
			t.Errorf("%s: cmd %v stage %d err %q, want %q", tc.name, cmd != nil, m.forceStage, m.errMsg, tc.want)
		}
	}
}

// Commit subjects and authors come from the remote: control sequences are
// stripped before they reach the terminal.
func TestSyncForcePushStripsControlSequences(t *testing.T) {
	m := newDivergedSyncModel("feature", 1, "evil \x1b]0;title\x07\x1b[31mred")
	m.state.force.Commits[0].Author = "a\x1b[2Jb"
	m, _ = syncStep(m, keyMsg("P"))
	v := m.View()
	if strings.Contains(v, "\x1b]") || strings.Contains(v, "\x1b[2J") || strings.Contains(v, "\x1b[31m") {
		t.Errorf("view keeps control sequences: %q", v)
	}
	if !strings.Contains(v, "evil") || !strings.Contains(v, "red") {
		t.Errorf("subject text should remain:\n%s", v)
	}
}

// A rejected push explains how to get to the force push.
func TestSyncRejectedPushSuggestsForce(t *testing.T) {
	m := newSyncTestModel(syncState{branch: "feature", hasUpstream: true, ahead: 1})
	m, _ = syncStep(m, syncDoneMsg{op: "push", err: errors.New(" ! [rejected]        feature -> feature (fetch first)")})
	m, _ = syncStep(m, syncStateMsg{state: m.state})
	if v := m.View(); !strings.Contains(v, i18n.T("sync.force_fetch_first")) {
		t.Errorf("rejected push should point at fetch and P:\n%s", v)
	}
	other := newSyncTestModel(syncState{branch: "feature", hasUpstream: true, ahead: 1})
	other, _ = syncStep(other, syncDoneMsg{op: "push", err: errors.New("fatal: unable to access")})
	if strings.Contains(other.View(), i18n.T("sync.force_fetch_first")) {
		t.Error("other push errors must not suggest a force push")
	}
}

// flowDiverged publishes a feature branch to a bare remote, lets another clone
// push a commit, and adds one local commit. It returns the bare remote, the
// other clone and the branch.
func flowDiverged(t *testing.T) (bare, other, branch string) {
	t.Helper()
	flowRepo(t)
	bare = t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "origin", bare)
	branch = "feature"
	runGit(t, ".", "checkout", "-q", "-b", branch)
	runGit(t, ".", "push", "-q", "-u", "origin", branch)
	other = filepath.Join(t.TempDir(), "other")
	runGit(t, ".", "clone", "-q", "-b", branch, bare, other)
	runGit(t, other, "config", "user.email", "o@example.com")
	runGit(t, other, "config", "user.name", "Other")
	runGit(t, other, "commit", "-q", "--allow-empty", "-m", "theirs")
	runGit(t, other, "push", "-q", "origin", "HEAD")
	commitFlow(t, "mine.txt", "mine")
	return bare, other, branch
}

// Push is rejected, fetch shows the divergence, and the typed name force
// pushes with the lease the screen showed.
func TestSyncScreenForcePushAfterRejection(t *testing.T) {
	bare, _, branch := flowDiverged(t)
	m := syncRun(t, syncModel{}, syncModel{}.Init())
	res, cmd := feed(t, m, keyMsg("p"), keyMsg("y"))
	m = syncRun(t, res, cmd)
	if !git.IsPushRejected(errors.New(m.errMsg)) || !strings.Contains(m.View(), i18n.T("sync.force_fetch_first")) {
		t.Fatalf("push should be rejected with a hint, err %q", m.errMsg)
	}
	res, cmd = feed(t, m, keyMsg("f"))
	m = syncRun(t, res, cmd)
	if !m.diverged() || m.state.force == nil {
		t.Fatalf("after fetch: state %+v", m.state)
	}
	shown := gitText(t, "--git-dir", bare, "rev-parse", branch)
	if m.state.force.Expected != shown {
		t.Fatalf("lease %s, remote %s", m.state.force.Expected, shown)
	}

	m, _ = syncStep(m, keyMsg("P"))
	if !strings.Contains(m.View(), "theirs") {
		t.Errorf("confirmation should list the remote commit:\n%s", m.View())
	}
	res, cmd = syncStep(typeSync(m, branch), enterKey())
	m = syncRun(t, res, cmd)
	if m.errMsg != "" {
		t.Fatalf("force push: %s", m.errMsg)
	}
	if got, want := gitText(t, "--git-dir", bare, "rev-parse", branch), gitText(t, "rev-parse", "HEAD"); got != want {
		t.Errorf("remote = %s, want %s", got, want)
	}
	if m.diverged() || m.state.ahead != 0 {
		t.Errorf("after force push ahead %d behind %d", m.state.ahead, m.state.behind)
	}
}

// If the remote moves while the confirmation is open, git refuses and the
// newer remote commit survives.
func TestSyncScreenForcePushLeaseFails(t *testing.T) {
	bare, other, branch := flowDiverged(t)
	runGit(t, ".", "fetch", "-q")
	m := syncRun(t, syncModel{}, syncModel{}.Init())
	m, _ = syncStep(m, keyMsg("P"))
	m = typeSync(m, branch)

	runGit(t, other, "commit", "-q", "--allow-empty", "-m", "while the screen was open")
	runGit(t, other, "push", "-q", "origin", "HEAD")
	moved := gitText(t, "--git-dir", bare, "rev-parse", branch)

	res, cmd := syncStep(m, enterKey())
	m = syncRun(t, res, cmd)
	if m.errMsg == "" {
		t.Fatal("the lease should fail")
	}
	if got := gitText(t, "--git-dir", bare, "rev-parse", branch); got != moved {
		t.Errorf("remote = %s, want %s kept", got, moved)
	}
}

// A wrong name leaves the remote alone.
func TestSyncScreenForcePushMismatchRunsNothing(t *testing.T) {
	bare, _, branch := flowDiverged(t)
	runGit(t, ".", "fetch", "-q")
	before := gitText(t, "--git-dir", bare, "rev-parse", branch)
	m := syncRun(t, syncModel{}, syncModel{}.Init())
	m, _ = syncStep(m, keyMsg("P"))
	res, cmd := syncStep(typeSync(m, "main"), enterKey())
	if cmd != nil {
		t.Fatal("a mismatched name must not run git")
	}
	if res.forceErr == "" {
		t.Error("mismatch should be explained")
	}
	if got := gitText(t, "--git-dir", bare, "rev-parse", branch); got != before {
		t.Errorf("remote moved to %s", got)
	}
}

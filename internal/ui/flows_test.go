package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/ai"
	"github.com/mrkayhyun/gito/internal/git"
)

// isolateUIEnv keeps the developer's own gito config and AI credentials out
// of a test: HOME points at an empty directory and every AI variable is empty.
func isolateUIEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	for _, k := range []string{
		"GITO_AI_PROVIDER", "GITO_AI_BASE_URL", "GITO_AI_MODEL", "GITO_AI_API_KEY",
		"ORCAROUTER_API_KEY", "ORCAROUTER_BASE_URL", "GITO_AI_FULL_DIFF",
	} {
		t.Setenv(k, "")
	}
}

// flowRepo creates a repository with one commit, chdirs into it and isolates
// the environment. It returns the repository path.
func flowRepo(t *testing.T) string {
	t.Helper()
	isolateUIEnv(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test User")
	runGit(t, dir, "config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "initial commit")
	t.Chdir(dir)
	return dir
}

func gitText(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func stageFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ".", "add", "--", name)
}

// feed feeds keys to a model one at a time and returns the final model and
// the command produced by the last key.
func feed(t *testing.T, m tea.Model, keys ...tea.KeyMsg) (tea.Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		m, cmd = m.Update(k)
	}
	return m, cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// ── commit ────────────────────────────────────────────────────────────────────

func TestCommitFlowWritesConventionalCommit(t *testing.T) {
	flowRepo(t)
	stageFile(t, "a.txt", "a\n")

	m := newCommitModel()
	if len(m.typeKeys) < 2 {
		t.Fatalf("need at least two commit types, got %v", m.typeKeys)
	}
	wantType := m.typeKeys[1]
	res, cmd := feed(t, m,
		keyMsg("j"), enterKey(), // second type
		keyMsg("ui"), enterKey(), // scope
		keyMsg("add flow"), enterKey(), // subject
		keyMsg("more detail"), enterKey(), // body
		keyMsg("y"),
	)
	cm := res.(commitModel)
	if !cm.done || cm.err != nil || cm.amend {
		t.Fatalf("done=%v err=%v amend=%v", cm.done, cm.err, cm.amend)
	}
	if !isQuit(cmd) {
		t.Error("confirming must quit the program")
	}
	want := wantType + "(ui): add flow\n\nmore detail"
	if got := gitText(t, "log", "-1", "--pretty=%B"); got != want {
		t.Errorf("commit message = %q, want %q", got, want)
	}
	if got := gitText(t, "rev-list", "--count", "HEAD"); got != "2" {
		t.Errorf("commit count = %s, want 2", got)
	}
}

func TestCommitFlowWithoutScopeOrBody(t *testing.T) {
	flowRepo(t)
	stageFile(t, "a.txt", "a\n")
	m := newCommitModel()
	res, _ := feed(t, m, enterKey(), enterKey(), keyMsg("plain"), enterKey(), enterKey(), enterKey())
	if cm := res.(commitModel); !cm.done || cm.err != nil {
		t.Fatalf("done=%v err=%v", cm.done, cm.err)
	}
	if got := gitText(t, "log", "-1", "--pretty=%B"); got != m.typeKeys[0]+": plain" {
		t.Errorf("message = %q", got)
	}
}

func TestCommitFlowNothingStagedReportsError(t *testing.T) {
	flowRepo(t)
	res, _ := feed(t, newCommitModel(), enterKey(), enterKey(), keyMsg("x"), enterKey(), enterKey(), keyMsg("y"))
	cm := res.(commitModel)
	if !cm.done || cm.err == nil {
		t.Fatalf("want a git error with nothing staged, got done=%v err=%v", cm.done, cm.err)
	}
	if got := gitText(t, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("a commit was created: count %s", got)
	}
}

func TestCommitFlowAmendAndCancel(t *testing.T) {
	flowRepo(t)
	toConfirm := func() tea.Model {
		res, _ := feed(t, newCommitModel(), enterKey(), enterKey(), keyMsg("reworded"), enterKey(), enterKey())
		if res.(commitModel).step != stepConfirm {
			t.Fatal("did not reach the confirm step")
		}
		return res
	}

	// "a" asks first; anything but y cancels and keeps the confirm screen.
	res, cmd := feed(t, toConfirm(), keyMsg("a"))
	if !res.(commitModel).confirmAmend || cmd != nil {
		t.Fatal("a must open the amend confirmation")
	}
	res, cmd = feed(t, res, keyMsg("n"))
	if cm := res.(commitModel); cm.confirmAmend || cm.done || cmd != nil {
		t.Fatalf("n must cancel the amend, got %+v", cm)
	}
	if got := gitText(t, "log", "-1", "--pretty=%s"); got != "initial commit" {
		t.Fatalf("cancelled amend changed HEAD: %q", got)
	}

	res, cmd = feed(t, toConfirm(), keyMsg("a"), keyMsg("y"))
	cm := res.(commitModel)
	if !cm.done || !cm.amend || cm.err != nil || !isQuit(cmd) {
		t.Fatalf("amend: done=%v amend=%v err=%v", cm.done, cm.amend, cm.err)
	}
	if got := gitText(t, "log", "-1", "--pretty=%s"); got != cm.typeKeys[0]+": reworded" {
		t.Errorf("subject after amend = %q", got)
	}
	if got := gitText(t, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("amend must not add a commit: count %s", got)
	}
}

func TestCommitConfirmEditAndQuit(t *testing.T) {
	isolateUIEnv(t)
	t.Chdir(t.TempDir())
	res, _ := feed(t, newCommitModel(), enterKey(), enterKey(), keyMsg("s"), enterKey(), enterKey())
	edited, _ := feed(t, res, keyMsg("e"))
	if edited.(commitModel).step != stepSubject {
		t.Error("e must return to the subject")
	}
	_, cmd := feed(t, res, keyMsg("n"))
	if !isQuit(cmd) {
		t.Error("n must quit without committing")
	}
	// Without a provider, a and r are ignored.
	if m := newCommitModel(); m.aiAvailable {
		t.Fatal("AI must be unavailable in an isolated environment")
	}
	if _, cmd := feed(t, newCommitModel(), keyMsg("a")); cmd != nil {
		t.Error("a without a provider must do nothing")
	}
}

func TestApplyAISuggestion(t *testing.T) {
	isolateUIEnv(t)
	t.Chdir(t.TempDir())
	m := newCommitModel()
	idx := func(key string) int {
		for i, k := range m.typeKeys {
			if k == key {
				return i
			}
		}
		t.Fatalf("type %q not among defaults %v", key, m.typeKeys)
		return -1
	}

	m.applyAISuggestion(ai.Suggestion{Type: "fix", Scope: " api ", Subject: "handle\nnil  input", Body: "line one\n\nline two"})
	if m.typeIdx != idx("fix") || m.cursor != m.typeIdx {
		t.Errorf("type index = %d, want fix", m.typeIdx)
	}
	if m.scope.Value() != "api" || m.subject.Value() != "handle nil input" || m.body.Value() != "line one line two" {
		t.Errorf("fields = %q / %q / %q", m.scope.Value(), m.subject.Value(), m.body.Value())
	}

	// Unknown types fall back to chore.
	m.applyAISuggestion(ai.Suggestion{Type: "yolo", Subject: "x"})
	if m.typeIdx != idx("chore") {
		t.Errorf("unknown type -> index %d, want chore", m.typeIdx)
	}

	// Without a chore type, the first type is used.
	m.typeKeys = []string{"feat", "fix"}
	m.applyAISuggestion(ai.Suggestion{Type: "yolo", Subject: "x"})
	if m.typeIdx != 0 {
		t.Errorf("no chore -> index %d, want 0", m.typeIdx)
	}
}

func TestClampSingleLine(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"  a \t b\r\nc  ", 50, "a b c"},
		{"abcdef", 3, "abc"},
		{"가나다라마", 3, "가나다"}, // runes, not bytes
		{"", 5, ""},
	}
	for _, c := range cases {
		if got := clampSingleLine(c.in, c.max); got != c.want {
			t.Errorf("clampSingleLine(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

// fakeAI is an OpenAI-compatible endpoint that records what it was sent.
type fakeAI struct {
	mu     sync.Mutex
	hits   int
	bodies []string
	status int
	reply  string
}

func (f *fakeAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.hits++
	f.bodies = append(f.bodies, string(b))
	f.mu.Unlock()
	if f.status != 0 && f.status != http.StatusOK {
		http.Error(w, "boom", f.status)
		return
	}
	resp := map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": f.reply}}}}
	_ = json.NewEncoder(w).Encode(resp)
}

func useFakeAI(t *testing.T, f *fakeAI) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_BASE_URL", srv.URL)
	t.Setenv("GITO_AI_MODEL", "test-model")
}

// The whole AI path: the staged diff is redacted before it leaves the
// machine, keys are ignored while waiting, and the suggestion is committed.
func TestCommitAIEndToEnd(t *testing.T) {
	flowRepo(t)
	const ghToken = "gh" + "p_" + "abcdefghijklmnopqrstuvwxyz0123456789" // split so secret scanners stay quiet
	stageFile(t, "settings.env", "api_key = "+"hun"+"ter2hun"+"ter2\nGITHUB="+ghToken+"\n")
	f := &fakeAI{reply: "```json\n{\"type\":\"FEAT\",\"scope\":\"cfg\",\"subject\":\"add settings\",\"body\":\"why\"}\n```"}
	useFakeAI(t, f)

	m := newCommitModel()
	if !m.aiAvailable || m.aiName != "test-model" {
		t.Fatalf("AI not available: %v %q", m.aiAvailable, m.aiName)
	}
	res, cmd := feed(t, m, keyMsg("a"))
	if !res.(commitModel).aiLoading || cmd == nil {
		t.Fatal("a must start loading")
	}
	// Keys other than ctrl+c are swallowed while loading.
	if r2, c2 := feed(t, res, keyMsg("q")); c2 != nil || r2.(commitModel).step != stepType {
		t.Error("q during loading must be ignored")
	}

	msg := cmd()
	sug, ok := msg.(aiSuggestionMsg)
	if !ok {
		t.Fatalf("want aiSuggestionMsg, got %#v", msg)
	}
	res, _ = res.Update(sug)
	cm := res.(commitModel)
	if cm.aiLoading || cm.step != stepConfirm || cm.typeKeys[cm.typeIdx] != "feat" || cm.subject.Value() != "add settings" {
		t.Fatalf("suggestion not applied: %+v", cm)
	}

	if f.hits != 1 {
		t.Fatalf("AI endpoint hit %d times, want 1", f.hits)
	}
	if body := f.bodies[0]; strings.Contains(body, "hunter2hunter2") || strings.Contains(body, ghToken) {
		t.Errorf("secret sent to the AI provider: %s", body)
	} else if !strings.Contains(body, ai.RedactionMarker) || !strings.Contains(body, "settings.env") {
		t.Errorf("request is missing the redacted diff: %s", body)
	}

	res, _ = feed(t, res, keyMsg("y"))
	if cm := res.(commitModel); cm.err != nil {
		t.Fatal(cm.err)
	}
	if got := gitText(t, "log", "-1", "--pretty=%B"); got != "feat(cfg): add settings\n\nwhy" {
		t.Errorf("committed message = %q", got)
	}
}

func TestCommitAIErrors(t *testing.T) {
	flowRepo(t)
	f := &fakeAI{status: http.StatusInternalServerError}
	useFakeAI(t, f)

	// Nothing staged: no request is made.
	m := newCommitModel()
	_, cmd := feed(t, m, keyMsg("a"))
	if _, ok := cmd().(aiErrorMsg); !ok || f.hits != 0 {
		t.Fatalf("empty diff: want aiErrorMsg and no request, hits=%d", f.hits)
	}

	stageFile(t, "a.txt", "a\n")
	res, cmd := feed(t, newCommitModel(), keyMsg("a"))
	msg := cmd()
	if _, ok := msg.(aiErrorMsg); !ok {
		t.Fatalf("server error: want aiErrorMsg, got %#v", msg)
	}
	res, _ = res.Update(msg)
	cm := res.(commitModel)
	if cm.aiLoading || cm.aiErr == nil || cm.step != stepType {
		t.Errorf("after error: loading=%v err=%v step=%v", cm.aiLoading, cm.aiErr, cm.step)
	}
	if !strings.Contains(cm.View(), "500") {
		t.Error("view should show the provider error")
	}
	if f.hits != 1 {
		t.Errorf("hits = %d, want 1", f.hits)
	}
}

// ── tag ───────────────────────────────────────────────────────────────────────

func newTagFormModel() tagModel {
	return tagModel{nameInput: textinput.New(), msgInput: textinput.New(), width: 80, height: 24}
}

func TestTagCreateShowFlow(t *testing.T) {
	flowRepo(t)
	m := tea.Model(newTagFormModel())

	m, _ = feed(t, m, keyMsg("c"))
	if m.(tagModel).pane != tagPaneCreate {
		t.Fatal("c must open the create form")
	}
	// Empty name is refused on submit.
	m, _ = feed(t, m, enterKey(), enterKey())
	if tm := m.(tagModel); tm.errMsg == "" || tm.pane != tagPaneCreate {
		t.Fatalf("empty name: err %q pane %v", tm.errMsg, tm.pane)
	}
	// An invalid ref name is refused by validation, not by git.
	m, _ = feed(t, m, tea.KeyMsg{Type: tea.KeyTab}, keyMsg("bad name"), tea.KeyMsg{Type: tea.KeyTab}, enterKey())
	if tm := m.(tagModel); tm.errMsg == "" || tm.pane != tagPaneCreate {
		t.Fatalf("invalid name: err %q pane %v", tm.errMsg, tm.pane)
	}
	if got := gitText(t, "tag", "--list"); got != "" {
		t.Fatalf("tags created by invalid input: %q", got)
	}

	m, _ = feed(t, m, escKey(), keyMsg("c"), keyMsg("v2.0.0"), enterKey(), keyMsg("release two"))
	m, cmd := feed(t, m, enterKey())
	tm := m.(tagModel)
	if tm.errMsg != "" || tm.successMsg == "" || tm.pane != tagPaneList || cmd == nil {
		t.Fatalf("create: err %q success %q pane %v", tm.errMsg, tm.successMsg, tm.pane)
	}
	if got := gitText(t, "for-each-ref", "--format=%(objecttype) %(contents:subject)", "refs/tags/v2.0.0"); got != "tag release two" {
		t.Errorf("tag object = %q, want an annotated tag with the message", got)
	}

	m, _ = m.Update(cmd()) // reload
	tm = m.(tagModel)
	if len(tm.tags) != 1 || tm.tags[0].Name != "v2.0.0" || !tm.tags[0].Annotated {
		t.Fatalf("reloaded tags = %+v", tm.tags)
	}
	head := gitText(t, "rev-parse", "HEAD")
	if !strings.HasPrefix(head, tm.tags[0].TargetHash) {
		t.Errorf("listed hash %q is not HEAD %s", tm.tags[0].TargetHash, head)
	}
	if !strings.Contains(tm.View(), "v2.0.0") {
		t.Error("list view does not show the new tag")
	}

	m, cmd = feed(t, m, enterKey())
	if m.(tagModel).pane != tagPaneShow || cmd == nil {
		t.Fatal("enter must open the tag detail")
	}
	m, _ = m.Update(cmd())
	if tm := m.(tagModel); !tm.vpReady || !strings.Contains(tm.View(), "release two") {
		t.Errorf("detail view missing the annotation: %q", tm.View())
	}
	m, _ = feed(t, m, keyMsg("q"))
	if m.(tagModel).pane != tagPaneList {
		t.Error("q must return to the list")
	}
}

func TestTagCreateLightweightAndDuplicate(t *testing.T) {
	flowRepo(t)
	// An error from an earlier attempt must not linger after a success.
	m, _ := feed(t, newTagFormModel(), keyMsg("c"), enterKey(), enterKey())
	if m.(tagModel).errMsg == "" {
		t.Fatal("empty name must be refused")
	}
	m, _ = feed(t, m, tea.KeyMsg{Type: tea.KeyTab}, keyMsg("v0.1.0"), tea.KeyMsg{Type: tea.KeyTab}, enterKey())
	if tm := m.(tagModel); tm.errMsg != "" || tm.successMsg == "" || tm.pane != tagPaneList {
		t.Errorf("after success: err %q success %q pane %v", tm.errMsg, tm.successMsg, tm.pane)
	}

	m, _ = feed(t, newTagFormModel(), keyMsg("c"), keyMsg("v1.0.0"), enterKey(), enterKey())
	if tm := m.(tagModel); tm.errMsg != "" {
		t.Fatalf("create: %s", tm.errMsg)
	}
	if got := gitText(t, "cat-file", "-t", "v1.0.0"); got != "commit" {
		t.Errorf("empty message must create a lightweight tag, got %s", got)
	}
	m, _ = feed(t, newTagFormModel(), keyMsg("c"), keyMsg("v1.0.0"), enterKey(), enterKey())
	if tm := m.(tagModel); tm.errMsg == "" || tm.pane != tagPaneCreate {
		t.Errorf("duplicate tag: err %q pane %v", tm.errMsg, tm.pane)
	}
}

// ── branch ────────────────────────────────────────────────────────────────────

func branchIndex(t *testing.T, m branchModel, name string) int {
	t.Helper()
	for i, b := range m.filteredBranches() {
		if b == name {
			return i
		}
	}
	t.Fatalf("branch %q not listed: %q", name, m.filteredBranches())
	return -1
}

func loadedBranchModel(t *testing.T) branchModel {
	t.Helper()
	branches, current, err := git.GetBranches()
	if err != nil {
		t.Fatal(err)
	}
	return newBranchModel(branches, current)
}

func TestBranchCreateAndRenameFlow(t *testing.T) {
	flowRepo(t)
	m, _ := feed(t, loadedBranchModel(t), tea.KeyMsg{Type: tea.KeyCtrlB}, enterKey())
	if bm := m.(branchModel); bm.err == nil || bm.mode != branchModeCreate {
		t.Fatalf("empty name: err %v mode %v", bm.err, bm.mode)
	}
	m, _ = feed(t, m, keyMsg("feature/x"), enterKey())
	bm := m.(branchModel)
	if bm.err != nil || bm.mode != branchModeList || bm.current != "feature/x" {
		t.Fatalf("create: err %v mode %v current %q", bm.err, bm.mode, bm.current)
	}
	if got := gitText(t, "symbolic-ref", "--short", "HEAD"); got != "feature/x" {
		t.Errorf("HEAD = %q, want feature/x", got)
	}

	bm.cursor = branchIndex(t, bm, "feature/x")
	m, _ = feed(t, bm, tea.KeyMsg{Type: tea.KeyCtrlR})
	bm = m.(branchModel)
	if bm.mode != branchModeRename || bm.input.Value() != "feature/x" {
		t.Fatalf("rename form: mode %v value %q", bm.mode, bm.input.Value())
	}
	bm.input.SetValue("feature/y")
	m, _ = feed(t, bm, enterKey())
	if bm := m.(branchModel); bm.err != nil || bm.current != "feature/y" {
		t.Fatalf("rename: err %v current %q", bm.err, bm.current)
	}
}

// From a linked worktree, the main worktree's branch is listed with git's
// "+ " marker. The protected-branch check must still see the real name.
func TestBranchProtectionFromLinkedWorktree(t *testing.T) {
	flowRepo(t)
	mainBranch := gitText(t, "symbolic-ref", "--short", "HEAD")
	wt := filepath.Join(t.TempDir(), "wt")
	runGit(t, ".", "worktree", "add", "-q", "-b", "side", wt)
	t.Chdir(wt)

	m := loadedBranchModel(t)
	m.protectedBy = func(b string) (string, bool) { return mainBranch, b == mainBranch }
	m.cursor = branchIndex(t, m, mainBranch)
	res, _ := feed(t, m, tea.KeyMsg{Type: tea.KeyCtrlX})
	bm := res.(branchModel)
	if bm.confirm {
		t.Fatal("force-delete confirmation opened for a protected branch")
	}
	if bm.err == nil || !strings.Contains(bm.err.Error(), mainBranch) {
		t.Errorf("want a protection error naming %q, got %v", mainBranch, bm.err)
	}
}

// ── worktree ──────────────────────────────────────────────────────────────────

func TestWorktreeAddAndRemoveFlow(t *testing.T) {
	flowRepo(t)
	target := filepath.Join(t.TempDir(), "linked")
	m := tea.Model(wtModel{pathInput: textinput.New(), branchInput: textinput.New(), width: 80, height: 24})

	// "n" adds with a new branch. Submitting without a branch is refused.
	m, _ = feed(t, m, keyMsg("n"), keyMsg(target), enterKey(), enterKey())
	if wm := m.(wtModel); wm.errMsg == "" || wm.pane != wtPaneAdd {
		t.Fatalf("missing branch: err %q pane %v", wm.errMsg, wm.pane)
	}
	m, cmd := feed(t, m, keyMsg("wt-branch"), enterKey())
	wm := m.(wtModel)
	if wm.errMsg != "" || wm.successMsg == "" || wm.pane != wtPaneList || cmd == nil {
		t.Fatalf("add: err %q success %q pane %v", wm.errMsg, wm.successMsg, wm.pane)
	}
	if got := gitText(t, "-C", target, "symbolic-ref", "--short", "HEAD"); got != "wt-branch" {
		t.Errorf("linked worktree HEAD = %q", got)
	}

	m, _ = m.Update(cmd())
	wm = m.(wtModel)
	if len(wm.trees) != 2 || wm.trees[1].Branch != "wt-branch" {
		t.Fatalf("worktrees = %+v", wm.trees)
	}

	// The main worktree (index 0) cannot be removed; the linked one can.
	m, _ = feed(t, m, keyMsg("D"))
	if m.(wtModel).confirmRemove {
		t.Fatal("main worktree must not be removable")
	}
	m, _ = feed(t, m, keyMsg("j"), keyMsg("D"))
	if !m.(wtModel).confirmRemove {
		t.Fatal("D on the linked worktree must ask first")
	}
	m, cmd = feed(t, m, keyMsg("y"))
	if wm := m.(wtModel); wm.errMsg != "" || wm.successMsg == "" {
		t.Fatalf("remove: err %q success %q", wm.errMsg, wm.successMsg)
	}
	m, _ = m.Update(cmd())
	if wm := m.(wtModel); len(wm.trees) != 1 {
		t.Errorf("worktrees after remove = %+v", wm.trees)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("worktree directory still exists: %v", err)
	}
}

// ── reflog ────────────────────────────────────────────────────────────────────

func TestReflogRecoverClearsEarlierError(t *testing.T) {
	flowRepo(t)
	entries, err := git.GetReflog(10)
	if err != nil || len(entries) == 0 {
		t.Fatalf("reflog: %v %v", entries, err)
	}
	m := tea.Model(reflogModel{entries: entries, input: textinput.New(), width: 80, height: 24})
	m, _ = feed(t, m, keyMsg("b"), enterKey())
	if m.(reflogModel).errMsg == "" {
		t.Fatal("empty name must be refused")
	}
	m, _ = feed(t, m, keyMsg("rescue"), enterKey())
	rm := m.(reflogModel)
	if rm.errMsg != "" || rm.successMsg == "" || rm.mode != reflogModeList {
		t.Errorf("after success: err %q success %q mode %v", rm.errMsg, rm.successMsg, rm.mode)
	}
	if got := gitText(t, "rev-parse", "rescue"); got != gitText(t, "rev-parse", "HEAD") {
		t.Errorf("rescue branch at %s, want HEAD", got)
	}
}

// ── status ────────────────────────────────────────────────────────────────────

// loadStatus runs the status loader and applies its result.
func loadStatus(t *testing.T, m tea.Model) statusModel {
	t.Helper()
	m, _ = m.Update(doStatusLoad()())
	return m.(statusModel)
}

func statusIndex(t *testing.T, m statusModel, path string, sec statusSection) int {
	t.Helper()
	for i, e := range m.entries {
		if e.file.Path == path && e.section == sec {
			return i
		}
	}
	t.Fatalf("%s not in section %v: %+v", path, sec, m.entries)
	return -1
}

func TestStatusStageUnstageDiscardFlow(t *testing.T) {
	flowRepo(t)
	if err := os.WriteFile("README.md", []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("new.txt", []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := loadStatus(t, statusModel{width: 80, height: 24})
	if len(m.entries) != 2 {
		t.Fatalf("entries = %+v", m.entries)
	}

	// space stages an untracked file ...
	m.cursor = statusIndex(t, m, "new.txt", secUntracked)
	res, cmd := feed(t, m, keyMsg(" "))
	m = loadStatus(t, res)
	if cmd == nil || m.errMsg != "" {
		t.Fatalf("stage: err %q", m.errMsg)
	}
	// ... and unstages a staged one.
	m.cursor = statusIndex(t, m, "new.txt", secStaged)
	res, _ = feed(t, m, keyMsg(" "))
	m = loadStatus(t, res)
	statusIndex(t, m, "new.txt", secUntracked)

	// D asks only for unstaged changes, and y restores the file.
	m.cursor = statusIndex(t, m, "new.txt", secUntracked)
	if res, _ := feed(t, m, keyMsg("D")); res.(statusModel).confirmDiscard {
		t.Fatal("untracked files must not offer discard")
	}
	m.cursor = statusIndex(t, m, "README.md", secUnstaged)
	res, _ = feed(t, m, keyMsg("D"))
	if !res.(statusModel).confirmDiscard || !strings.Contains(res.View(), "README.md") {
		t.Fatal("D must ask before discarding")
	}
	res, _ = feed(t, res, keyMsg("n"))
	if data, _ := os.ReadFile("README.md"); string(data) != "changed\n" {
		t.Fatal("n must keep the change")
	}
	res, _ = feed(t, res, keyMsg("D"), keyMsg("y"))
	m = loadStatus(t, res)
	if data, _ := os.ReadFile("README.md"); string(data) != "hello\n" {
		t.Errorf("README.md after discard = %q", data)
	}

	// a stages everything.
	res, _ = feed(t, m, keyMsg("a"))
	m = loadStatus(t, res)
	if len(m.entries) != 1 || m.entries[0].section != secStaged {
		t.Errorf("after stage all: %+v", m.entries)
	}
}

// In a repository without commits `git restore --staged` cannot resolve
// HEAD, so unstaging a newly added file used to fail.
func TestStatusUnstageInRepoWithoutCommits(t *testing.T) {
	isolateUIEnv(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	t.Chdir(dir)
	stageFile(t, "first.txt", "1\n")
	m := loadStatus(t, statusModel{width: 80, height: 24})
	m.cursor = statusIndex(t, m, "first.txt", secStaged)
	res, _ := feed(t, m, keyMsg(" "))
	if em := res.(statusModel).errMsg; em != "" {
		t.Fatalf("unstage failed: %s", em)
	}
	m = loadStatus(t, res)
	statusIndex(t, m, "first.txt", secUntracked)
	if data, _ := os.ReadFile("first.txt"); string(data) != "1\n" {
		t.Errorf("working tree file changed: %q", data)
	}
}

// An error from one key must not stay on screen after a later success.
func TestStatusErrorClearsOnNextAction(t *testing.T) {
	flowRepo(t)
	if err := os.WriteFile("new.txt", []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := loadStatus(t, statusModel{width: 80, height: 24})
	m.errMsg = "earlier failure"
	m.cursor = statusIndex(t, m, "new.txt", secUntracked)
	res, _ := feed(t, m, keyMsg(" "))
	if em := res.(statusModel).errMsg; em != "" {
		t.Errorf("stale error after a successful stage: %q", em)
	}
}

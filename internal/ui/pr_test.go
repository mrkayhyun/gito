package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/gh/ghfake"
	"github.com/mrkayhyun/gito/internal/i18n"
)

var ghAuthOK = ghfake.Rule{Args: []string{"auth", "status"}, Stdout: "Logged in to github.com"}

var ghNoPR = ghfake.Rule{Args: []string{"pr", "view"}, Stderr: `no pull requests found for branch "x"`, Exit: 1}

// prRun feeds cmd's message into m and follows the commands it returns, up
// to a few steps. Blink and other ticking commands are not followed.
func prRun(t *testing.T, m tea.Model, cmd tea.Cmd) prModel {
	t.Helper()
	for i := 0; cmd != nil && i < 4; i++ {
		msg := cmd()
		switch msg.(type) {
		case prSetupMsg, prCurrentMsg, prListMsg, prCheckoutMsg, prFormMsg, prDraftMsg, prCreatedMsg:
		default:
			return m.(prModel) // a textinput blink, not a gh result
		}
		m, cmd = m.Update(msg)
	}
	return m.(prModel)
}

func ctrlKey(t tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: t} }

func TestPRScreenWithoutGh(t *testing.T) {
	flowRepo(t)
	ghfake.HidePATH(t)
	m := prRun(t, newPRModel(), prModel{}.Init())
	if v := m.View(); !strings.Contains(v, "cli.github.com") {
		t.Errorf("view:\n%s", v)
	}
	// Nothing but quitting does anything.
	res, cmd := feed(t, m, keyMsg("n"))
	if cmd != nil || res.(prModel).running != "" {
		t.Error("n must do nothing without gh")
	}
	if _, cmd := feed(t, m, keyMsg("q")); !isQuit(cmd) {
		t.Error("q must quit")
	}
}

func TestPRScreenNotLoggedIn(t *testing.T) {
	flowRepo(t)
	ghfake.Install(t, ghfake.Rule{Args: []string{"auth", "status"}, Stderr: "You are not logged into any GitHub hosts.", Exit: 1})
	m := prRun(t, newPRModel(), prModel{}.Init())
	v := m.View()
	if !strings.Contains(v, "gh auth login") || !strings.Contains(v, "not logged into") {
		t.Errorf("view:\n%s", v)
	}
}

const prViewJSON = `{"number":42,"title":"feat: PR \u001b]0;pwned\u0007screen","body":"first\n\u001b[2Jsecond",
"state":"OPEN","url":"https://github.com/o/r/pull/42","headRefName":"feat/x","baseRefName":"main",
"author":{"login":"alice"},"reviewDecision":"APPROVED","statusCheckRollup":[
{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"},
{"__typename":"CheckRun","status":"COMPLETED","conclusion":"FAILURE"},
{"__typename":"CheckRun","status":"QUEUED"}]}`

func TestPRScreenStatusListsAndCheckout(t *testing.T) {
	flowRepo(t)
	calls := ghfake.Install(t, ghAuthOK,
		ghfake.Rule{Args: []string{"pr", "view"}, Stdout: prViewJSON},
		ghfake.Rule{Args: []string{"pr", "checkout", "7"}, Stdout: "Switched to branch 'fix/y'"},
		ghfake.Rule{Args: []string{"pr", "list", "--state", "open", "--limit", "50", "--json"}, Stdout: `[
{"number":7,"title":"fix: y","state":"OPEN","isDraft":true,"headRefName":"fix/y","author":{"login":"bob"}},
{"number":8,"title":"docs: z","state":"OPEN","headRefName":"docs/z"}]`},
	)
	m := prRun(t, newPRModel(), prModel{}.Init())
	m.width = 120
	if m.current == nil || m.current.Number != 42 {
		t.Fatalf("current %+v err %q", m.current, m.errMsg)
	}
	v := m.View()
	for _, want := range []string{"#42", "feat: PR screen", i18n.T("pr.review_approved"), "✓1", "✗1", "●1", "@alice", "second"} {
		if !strings.Contains(v, want) {
			t.Errorf("current view lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "pwned") || strings.Contains(v, "\x1b]") || strings.Contains(v, "\x1b[2J") {
		t.Errorf("control sequences from gh reached the view: %q", v)
	}

	// Switching views returns a command; gh runs only when it executes.
	before := len(calls())
	res, cmd := feed(t, m, keyMsg("2"))
	if cmd == nil || len(calls()) != before {
		t.Fatal("the list must load asynchronously")
	}
	m = prRun(t, res, cmd)
	v = m.View()
	if !strings.Contains(v, "#7") || !strings.Contains(v, "DRAFT") || !strings.Contains(v, "docs: z") {
		t.Errorf("mine view:\n%s", v)
	}
	m = prKey(t, m, keyMsg("3"))
	got := calls()
	if a := strings.Join(got[len(got)-2].Args, " "); !strings.Contains(a, "--author @me") {
		t.Errorf("mine args %q", a)
	}
	if a := strings.Join(got[len(got)-1].Args, " "); !strings.Contains(a, "review-requested:@me") {
		t.Errorf("review args %q", a)
	}

	// Checkout asks first; any other key cancels.
	res, cmd = feed(t, m, enterKey())
	if !res.(prModel).confirmCheckout || cmd != nil {
		t.Fatal("checkout must ask first")
	}
	if !strings.Contains(res.View(), i18n.Tf("pr.confirm_checkout", 7, "fix/y")) {
		t.Errorf("confirm view:\n%s", res.View())
	}
	if res, cmd = feed(t, res, keyMsg("n")); res.(prModel).confirmCheckout || cmd != nil {
		t.Fatal("n must cancel")
	}
	res, _ = feed(t, res, keyMsg("c"))
	res, cmd = feed(t, res, keyMsg("y"))
	if res.(prModel).running == "" || cmd == nil {
		t.Fatal("y must start the checkout")
	}
	m = prRun(t, res, cmd)
	if m.errMsg != "" || m.okMsg != i18n.Tf("pr.checked_out", 7) || m.view != prViewCurrent {
		t.Errorf("after checkout: err %q ok %q view %d", m.errMsg, m.okMsg, m.view)
	}
	found := false
	for _, c := range calls() {
		found = found || strings.Join(c.Args, " ") == "pr checkout 7"
	}
	if !found {
		t.Error("gh pr checkout 7 was not run")
	}
}

// prKey presses k and follows the gh commands it starts.
func prKey(t *testing.T, m tea.Model, k tea.KeyMsg) prModel {
	t.Helper()
	res, cmd := feed(t, m, k)
	return prRun(t, res, cmd)
}

// prFeatureRepo makes main on a bare origin and a pushed feature branch
// with two commits.
func prFeatureRepo(t *testing.T, push bool) {
	t.Helper()
	flowRepo(t)
	runGit(t, ".", "branch", "-M", "main")
	bare := t.TempDir()
	runGit(t, bare, "init", "--bare", "-q")
	runGit(t, ".", "remote", "add", "origin", bare)
	runGit(t, ".", "push", "-q", "origin", "main")
	runGit(t, ".", "switch", "-q", "-c", "feat/x")
	stageFile(t, "a.txt", "a\n")
	runGit(t, ".", "commit", "-q", "-m", "feat: add a")
	stageFile(t, "b.txt", "password = "+"hun"+"ter2hunter2\n")
	runGit(t, ".", "commit", "-q", "-m", "fix: add b")
	if push {
		runGit(t, ".", "push", "-q", "-u", "origin", "feat/x")
	}
}

func TestPRScreenCreateWithCommitListBody(t *testing.T) {
	prFeatureRepo(t, true)
	calls := ghfake.Install(t, ghAuthOK, ghNoPR,
		ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "main\n"},
		ghfake.Rule{Args: []string{"pr", "create"}, Stdout: "https://github.com/o/r/pull/9\n"},
	)
	m := prRun(t, newPRModel(), prModel{}.Init())
	if m.current != nil || !strings.Contains(m.View(), i18n.Tf("pr.none_current", "feat/x")) {
		t.Fatalf("view:\n%s", m.View())
	}
	m = prKey(t, m, keyMsg("n"))
	if !m.form.open || m.errMsg != "" {
		t.Fatalf("form open %v err %q", m.form.open, m.errMsg)
	}
	if m.form.title.Value() != "feat/x" || m.form.body.Value() != "- feat: add a\n- fix: add b" || m.form.base.Value() != "main" {
		t.Errorf("defaults: %q %q %q", m.form.title.Value(), m.form.body.Value(), m.form.base.Value())
	}
	if v := m.View(); !strings.Contains(v, i18n.Tf("pr.form_commits", 2, "origin/main")) || !strings.Contains(v, i18n.T("pr.form_no_ai")) {
		t.Errorf("form view:\n%s", v)
	}

	// Edit the title, then create.
	m.form.title.SetValue("feat: add a and b")
	res, cmd := feed(t, m, ctrlKey(tea.KeyCtrlS))
	if !res.(prModel).form.confirm || cmd != nil {
		t.Fatalf("ctrl+s must ask first (err %q)", res.(prModel).errMsg)
	}
	res, cmd = feed(t, res, keyMsg("y"))
	m = prRun(t, res, cmd)
	if m.form.open || m.okMsg != i18n.Tf("pr.created", "https://github.com/o/r/pull/9") {
		t.Fatalf("after create: open %v ok %q err %q", m.form.open, m.okMsg, m.errMsg)
	}
	var create *ghfake.Call
	for _, c := range calls() {
		if len(c.Args) > 1 && c.Args[1] == "create" {
			create = &c
		}
	}
	if create == nil {
		t.Fatal("gh pr create was not run")
	}
	if a := strings.Join(create.Args, " "); a != "pr create --title=feat: add a and b --base=main --body-file -" {
		t.Errorf("args %q", a)
	}
	if create.Stdin != "- feat: add a\n- fix: add b" {
		t.Errorf("body %q", create.Stdin)
	}
}

func TestPRScreenCreateGuards(t *testing.T) {
	prFeatureRepo(t, false)
	ghfake.Install(t, ghAuthOK, ghNoPR, ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "main\n"})
	m := prRun(t, newPRModel(), prModel{}.Init())
	m = prKey(t, m, keyMsg("n"))

	check := func(want string) {
		t.Helper()
		res, cmd := feed(t, m, ctrlKey(tea.KeyCtrlS))
		if got := res.(prModel); got.form.confirm || cmd != nil || got.errMsg != want {
			t.Errorf("err %q, want %q", got.errMsg, want)
		}
	}
	check(i18n.T("pr.needs_push")) // not pushed
	m.form.base.SetValue("feat/x")
	check(i18n.T("pr.same_branch"))
	m.form.title.SetValue("  ")
	check(i18n.T("pr.title_required"))

	// esc leaves the form without running anything.
	res, cmd := feed(t, m, escKey())
	if res.(prModel).form.open || cmd != nil {
		t.Error("esc must close the form")
	}
}

func TestPRScreenRefusesSecondPR(t *testing.T) {
	flowRepo(t)
	ghfake.Install(t, ghAuthOK, ghfake.Rule{Args: []string{"pr", "view"}, Stdout: prViewJSON})
	m := prRun(t, newPRModel(), prModel{}.Init())
	res, cmd := feed(t, m, keyMsg("n"))
	if res.(prModel).errMsg != i18n.Tf("pr.exists", 42) || cmd != nil {
		t.Errorf("err %q", res.(prModel).errMsg)
	}
}

func TestPRScreenAIDraftIsMasked(t *testing.T) {
	prFeatureRepo(t, true)
	ghfake.Install(t, ghAuthOK, ghNoPR, ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "main\n"})
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		content := `{"title":"feat: add a \u001b]0;x\u0007and b","body":"## Summary\n\u001b[31m- adds a and b"}`
		resp, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
		_, _ = w.Write(resp)
	}))
	defer srv.Close()
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_BASE_URL", srv.URL)
	t.Setenv("GITO_AI_MODEL", "test-model")

	m := prRun(t, newPRModel(), prModel{}.Init())
	m = prKey(t, m, keyMsg("n"))
	if v := m.View(); !strings.Contains(v, i18n.Tf("pr.form_ai", "test-model")) {
		t.Errorf("form view:\n%s", v)
	}
	res, cmd := feed(t, m, ctrlKey(tea.KeyCtrlG))
	if res.(prModel).running == "" || cmd == nil || !strings.Contains(res.View(), i18n.T("pr.drafting")) {
		t.Fatal("ctrl+g must draft asynchronously")
	}
	m = prRun(t, res, cmd)
	if m.errMsg != "" {
		t.Fatal(m.errMsg)
	}
	if m.form.title.Value() != "feat: add a and b" || m.form.body.Value() != "## Summary\n- adds a and b" {
		t.Errorf("draft %q %q", m.form.title.Value(), m.form.body.Value())
	}
	if !strings.Contains(sent, "fix: add b") || !strings.Contains(sent, "a.txt") {
		t.Errorf("request lacks commits or diff: %s", sent)
	}
	if strings.Contains(sent, "hunter2hunter2") || !strings.Contains(sent, "[REDACTED]") {
		t.Errorf("secret not masked: %s", sent)
	}
}

func TestPRScreenDraftWithoutAIRebuildsBody(t *testing.T) {
	prFeatureRepo(t, true)
	ghfake.Install(t, ghAuthOK, ghNoPR, ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "main\n"})
	m := prRun(t, newPRModel(), prModel{}.Init())
	m = prKey(t, m, keyMsg("n"))
	m.form.title.SetValue("my title")
	m.form.body.SetValue("scratch")
	m = prKey(t, m, ctrlKey(tea.KeyCtrlG))
	if m.form.title.Value() != "my title" || m.form.body.Value() != "- feat: add a\n- fix: add b" {
		t.Errorf("draft %q %q (err %q)", m.form.title.Value(), m.form.body.Value(), m.errMsg)
	}
}

func TestPRScreenFormKeys(t *testing.T) {
	prFeatureRepo(t, true)
	ghfake.Install(t, ghAuthOK, ghNoPR, ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "main\n"})
	m := prRun(t, newPRModel(), prModel{}.Init())
	m = prKey(t, m, keyMsg("n"))
	res, _ := feed(t, m, enterKey())
	if res.(prModel).form.focus != 1 {
		t.Error("enter on the title moves to the base")
	}
	res, _ = feed(t, res, ctrlKey(tea.KeyTab))
	if res.(prModel).form.focus != 2 {
		t.Error("tab moves to the body")
	}
	res, _ = feed(t, res, enterKey(), keyMsg("z"))
	if got := res.(prModel).form.body.Value(); !strings.HasSuffix(got, "\nz") {
		t.Errorf("enter in the body inserts a newline: %q", got)
	}
	res, _ = feed(t, res, tea.KeyMsg{Type: tea.KeyShiftTab})
	if res.(prModel).form.focus != 1 {
		t.Error("shift+tab moves back")
	}
}

func TestPRScreenDetached(t *testing.T) {
	flowRepo(t)
	runGit(t, ".", "checkout", "-q", "--detach")
	ghfake.Install(t, ghAuthOK)
	m := prRun(t, newPRModel(), prModel{}.Init())
	if !strings.Contains(m.View(), i18n.T("pr.detached")) {
		t.Errorf("view:\n%s", m.View())
	}
	res, cmd := feed(t, m, keyMsg("n"))
	if res.(prModel).errMsg != i18n.T("pr.detached") || cmd != nil {
		t.Error("n on a detached HEAD must explain")
	}
}

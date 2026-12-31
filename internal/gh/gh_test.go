package gh

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/gh/ghfake"
)

func TestMain(m *testing.M) {
	ghfake.Main()
	code := m.Run()
	ghfake.Cleanup()
	os.Exit(code)
}

const viewJSON = `{"number":42,"title":"feat: add \u001b]0;pwned\u0007PR screen","body":"line one\n\u001b[2Jline two",
"state":"OPEN","isDraft":false,"url":"https://github.com/o/r/pull/42","headRefName":"feat/pr","baseRefName":"main",
"author":{"login":"alice"},"reviewDecision":"CHANGES_REQUESTED","statusCheckRollup":[
{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"},
{"__typename":"CheckRun","status":"COMPLETED","conclusion":"FAILURE"},
{"__typename":"CheckRun","status":"IN_PROGRESS","conclusion":""},
{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SKIPPED"},
{"__typename":"StatusContext","state":"SUCCESS"},
{"__typename":"StatusContext","state":"PENDING"},
{"__typename":"StatusContext","state":"ERROR"}]}`

func TestParsePRSanitizesAndSummarizes(t *testing.T) {
	pr, err := parsePR([]byte(viewJSON))
	if err != nil {
		t.Fatal(err)
	}
	if pr.Number != 42 || pr.Author != "alice" || pr.HeadRef != "feat/pr" || pr.BaseRef != "main" {
		t.Errorf("fields: %+v", pr)
	}
	if strings.ContainsAny(pr.Title, "\x1b\x07") || pr.Title != "feat: add PR screen" {
		t.Errorf("title not sanitized: %q", pr.Title)
	}
	if strings.Contains(pr.Body, "\x1b") || pr.Body != "line one\nline two" {
		t.Errorf("body not sanitized: %q", pr.Body)
	}
	want := Checks{Passed: 2, Failed: 2, Pending: 2, Skipped: 1}
	if pr.Checks != want {
		t.Errorf("checks = %+v, want %+v", pr.Checks, want)
	}
	if pr.Review != ReviewChangesRequested || pr.DisplayState() != "OPEN" {
		t.Errorf("review %q state %q", pr.Review, pr.DisplayState())
	}
}

func TestParsePRTitleIsOneLine(t *testing.T) {
	pr, err := parsePR([]byte(`{"number":1,"title":"a\nb\r\tc","state":"open","isDraft":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if pr.Title != "a b c" {
		t.Errorf("title %q", pr.Title)
	}
	if pr.DisplayState() != "DRAFT" {
		t.Errorf("draft open PR shows %q", pr.DisplayState())
	}
}

func TestParsePRList(t *testing.T) {
	prs, err := parsePRList([]byte(`[{"number":1,"title":"one","state":"OPEN"},{"number":2,"title":"two","state":"MERGED"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 2 || prs[1].Number != 2 || prs[1].DisplayState() != "MERGED" {
		t.Errorf("list %+v", prs)
	}
	if _, err := parsePRList([]byte(`not json`)); err == nil {
		t.Error("bad JSON must fail")
	}
}

func TestFindWithoutGh(t *testing.T) {
	ghfake.HidePATH(t)
	if _, err := Find(); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("err = %v, want ErrNotInstalled", err)
	}
}

func find(t *testing.T, rules ...ghfake.Rule) (*Client, func() []ghfake.Call) {
	t.Helper()
	calls := ghfake.Install(t, rules...)
	c, err := Find()
	if err != nil {
		t.Fatal(err)
	}
	return c, calls
}

func TestAuthStatus(t *testing.T) {
	c, calls := find(t, ghfake.Rule{Args: []string{"auth", "status"}, Stderr: "You are not logged into any GitHub hosts.", Exit: 1})
	err := c.AuthStatus(context.Background())
	if !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("err = %v", err)
	}
	got := calls()
	if len(got) != 1 {
		t.Fatalf("calls %+v", got)
	}
	env := strings.Join(got[0].Env, " ")
	for _, want := range []string{"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1"} {
		if !strings.Contains(env, want) {
			t.Errorf("env %q lacks %s", env, want)
		}
	}

	c, _ = find(t, ghfake.Rule{Args: []string{"auth", "status"}, Stdout: "Logged in"})
	if err := c.AuthStatus(context.Background()); err != nil {
		t.Fatalf("logged in: %v", err)
	}
}

func TestCurrentPR(t *testing.T) {
	c, calls := find(t, ghfake.Rule{Args: []string{"pr", "view"}, Stdout: viewJSON})
	pr, err := c.CurrentPR(context.Background())
	if err != nil || pr.Number != 42 {
		t.Fatalf("pr %+v err %v", pr, err)
	}
	args := calls()[0].Args
	if strings.Join(args[:3], " ") != "pr view --json" || !strings.Contains(args[3], "statusCheckRollup") {
		t.Errorf("args %q", args)
	}
}

func TestCurrentPRNone(t *testing.T) {
	c, _ := find(t, ghfake.Rule{Args: []string{"pr", "view"}, Stderr: `no pull requests found for branch "x"`, Exit: 1})
	if _, err := c.CurrentPR(context.Background()); !errors.Is(err, ErrNoPR) {
		t.Fatalf("err = %v, want ErrNoPR", err)
	}
}

func TestCurrentPRErrorIsSanitized(t *testing.T) {
	c, _ := find(t, ghfake.Rule{Args: []string{"pr", "view"}, Stderr: "HTTP 502\x1b]52;c;ZXZpbA==\x07 bad gateway\n", Exit: 1})
	_, err := c.CurrentPR(context.Background())
	if err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("err = %q", err)
	}
}

func TestListKinds(t *testing.T) {
	c, calls := find(t, ghfake.Rule{Args: []string{"pr", "list"}, Stdout: `[{"number":7,"title":"x","state":"OPEN"}]`})
	for _, kind := range []ListKind{ListMine, ListReviewRequested} {
		prs, err := c.List(context.Background(), kind)
		if err != nil || len(prs) != 1 || prs[0].Number != 7 {
			t.Fatalf("%v: %+v %v", kind, prs, err)
		}
	}
	got := calls()
	mine, review := strings.Join(got[0].Args, " "), strings.Join(got[1].Args, " ")
	if !strings.Contains(mine, "--author @me") || !strings.Contains(mine, "--state open") {
		t.Errorf("mine args %q", mine)
	}
	if !strings.Contains(review, "--search review-requested:@me") {
		t.Errorf("review args %q", review)
	}
}

func TestCheckout(t *testing.T) {
	c, calls := find(t, ghfake.Rule{Args: []string{"pr", "checkout", "42"}, Stdout: "Switched to branch 'feat/pr'\n"})
	out, err := c.Checkout(context.Background(), 42)
	if err != nil || !strings.Contains(out, "feat/pr") {
		t.Fatalf("out %q err %v", out, err)
	}
	if a := calls()[0].Args; strings.Join(a, " ") != "pr checkout 42" {
		t.Errorf("args %q", a)
	}
	if _, err := c.Checkout(context.Background(), 0); err == nil {
		t.Error("PR number 0 must be rejected")
	}
}

func TestCreate(t *testing.T) {
	c, calls := find(t, ghfake.Rule{Args: []string{"pr", "create"}, Stdout: "Warning: 1 uncommitted change\nhttps://github.com/o/r/pull/43\n"})
	url, err := c.Create(context.Background(), CreateInput{Title: "-x title", Body: "body\nwith lines", Base: "main"})
	if err != nil || url != "https://github.com/o/r/pull/43" {
		t.Fatalf("url %q err %v", url, err)
	}
	got := calls()[0]
	want := "pr create --title=-x title --base=main --body-file -"
	if strings.Join(got.Args, " ") != want {
		t.Errorf("args %q, want %q", strings.Join(got.Args, " "), want)
	}
	if got.Stdin != "body\nwith lines" {
		t.Errorf("stdin %q", got.Stdin)
	}
}

func TestCreateValidates(t *testing.T) {
	c, calls := find(t)
	for _, in := range []CreateInput{
		{Title: "", Base: "main"},
		{Title: "two\nlines", Base: "main"},
		{Title: "ok", Base: ""},
		{Title: "ok", Base: "-main"},
		{Title: "ok", Base: "a..b"},
	} {
		if _, err := c.Create(context.Background(), in); err == nil {
			t.Errorf("%+v must be rejected", in)
		}
	}
	if n := len(calls()); n != 0 {
		t.Errorf("gh ran %d times for invalid input", n)
	}
}

func TestDefaultBranch(t *testing.T) {
	c, _ := find(t, ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "develop\n"})
	b, err := c.DefaultBranch(context.Background())
	if err != nil || b != "develop" {
		t.Fatalf("%q %v", b, err)
	}
	c, _ = find(t, ghfake.Rule{Args: []string{"repo", "view"}, Stdout: "-bad\n"})
	if _, err := c.DefaultBranch(context.Background()); err == nil {
		t.Error("an invalid branch name from gh must be rejected")
	}
}

func TestDefaultDraft(t *testing.T) {
	title, body := DefaultDraft("feat/pr-screen", []string{"feat: add PR screen"})
	if title != "feat: add PR screen" || body != "- feat: add PR screen" {
		t.Errorf("one commit: %q %q", title, body)
	}
	title, body = DefaultDraft("feat/pr-screen", []string{"feat: a", "fix: b"})
	if title != "feat/pr-screen" || body != "- feat: a\n- fix: b" {
		t.Errorf("two commits: %q %q", title, body)
	}
	title, body = DefaultDraft("x", nil)
	if title != "x" || body != "" {
		t.Errorf("none: %q %q", title, body)
	}
}

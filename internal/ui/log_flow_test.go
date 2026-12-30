package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// Against a real repository: a committed search walks the history through
// git, enter opens the commit detail, and paging appends the next page.
func TestLogScreenSearchDetailAndPaging(t *testing.T) {
	flowRepo(t)
	commitFlow(t, "a.txt", "feat: alpha")
	commitFlow(t, "b.txt", "fix: beta")
	commitFlow(t, "c.txt", "docs: gamma")

	entries, err := git.GetLogPage(0, 2, git.LogFilter{})
	if err != nil || len(entries) != 2 {
		t.Fatalf("first page: %v %+v", err, entries)
	}
	m := newLogModel(entries)
	m.truncated = true // pretend history is longer than what was loaded
	res, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// "alpha" is not on the loaded page; enter searches the full history.
	res, _ = feed(t, res, keyMsg("/"), keyMsg("alpha"))
	if got := res.(logModel).filtered(); len(got) != 0 {
		t.Fatalf("local filter found %+v", got)
	}
	res, cmd := feed(t, res, enterKey())
	if cmd == nil {
		t.Fatal("enter on a truncated list must search the history")
	}
	res, _ = res.Update(cmd())
	lm := res.(logModel)
	got := lm.filtered()
	if lm.deepErr != nil || len(got) != 1 || got[0].Subject != "feat: alpha" {
		t.Fatalf("history search = %+v, err %v", got, lm.deepErr)
	}
	if v := lm.View(); !strings.Contains(v, "feat: alpha") || !strings.Contains(v, i18n.T("log.full_history")) {
		t.Errorf("list view:\n%s", v)
	}

	// enter shows the detail from git show.
	res, cmd = feed(t, lm, enterKey())
	if res.(logModel).pane != paneDetail {
		t.Fatal("enter must open the detail")
	}
	res, _ = res.Update(cmd())
	res, _ = res.Update(tea.WindowSizeMsg{Width: 90, Height: 25})
	if v := res.View(); !strings.Contains(v, "a.txt") || !strings.Contains(v, "feat: alpha") {
		t.Errorf("detail view:\n%s", v)
	}
	res, _ = feed(t, res, tea.KeyMsg{Type: tea.KeyDown}, keyMsg("q"))
	if res.(logModel).pane != paneList {
		t.Fatal("q in the detail must go back to the list")
	}

	// esc clears the filter; G at the end loads the next page.
	res, _ = feed(t, res, escKey())
	res, cmd = feed(t, res, keyMsg("G"))
	if cmd == nil {
		t.Fatal("reaching the end of a truncated list must load more")
	}
	if v := res.View(); !strings.Contains(v, i18n.T("log.loading_more")) {
		t.Errorf("loading view:\n%s", v)
	}
	res, _ = res.Update(cmd())
	lm = res.(logModel)
	if len(lm.commits) != 4 || lm.truncated {
		t.Errorf("after paging: %d commits, truncated %v", len(lm.commits), lm.truncated)
	}
	if lm.Init() != nil {
		t.Error("the log model loads before the program starts")
	}
}

// A detail for a commit git cannot show reports the error in the pane.
func TestLogDetailErrorShown(t *testing.T) {
	flowRepo(t)
	msg := fetchDetail("0000000000000000000000000000000000000000")()
	if c := msg.(detailReadyMsg).content; !strings.HasPrefix(c, "Error loading detail: ") {
		t.Errorf("content = %q", c)
	}
}

// A path filter limits both the first page and the history search.
func TestLogPathFilterSearch(t *testing.T) {
	flowRepo(t)
	commitFlow(t, "a.txt", "touch a")
	commitFlow(t, "b.txt", "touch b")
	f := git.LogFilter{Paths: []string{"b.txt"}}
	msg := searchHistory(t.Context(), "touch", f)().(deepSearchMsg)
	if msg.err != nil || len(msg.results) != 1 || msg.results[0].Subject != "touch b" {
		t.Errorf("search with path filter = %+v, err %v", msg.results, msg.err)
	}
	page := loadPage(0, f)().(logPageMsg)
	if page.err != nil || len(page.entries) != 1 {
		t.Errorf("page with path filter = %+v, err %v", page.entries, page.err)
	}
}

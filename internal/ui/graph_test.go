package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mrkayhyun/gito/internal/git"
)

// gc builds a graph commit with a short hash equal to its hash.
func gc(hash, subject string, parents ...string) git.GraphCommit {
	return git.GraphCommit{
		CommitEntry: git.CommitEntry{Hash: hash, Short: hash, Date: "2026-01-02", Subject: subject, Author: "Kim"},
		Parents:     parents,
	}
}

func sizedGraph(commits []git.GraphCommit, w, h int) graphModel {
	m := newGraphModel(false)
	m = m.addPage(0, commits)
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(graphModel)
}

// plainLines strips styling from a view and returns its lines.
func plainLines(view string) []string {
	return strings.Split(stripANSI(view), "\n")
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func mergeHistory() []git.GraphCommit {
	m := gc("m0", "merge feature", "b0", "f0")
	m.Refs = []git.Ref{{Name: "main", Kind: git.RefBranch, Head: true}, {Name: "v1", Kind: git.RefTag}, {Name: "origin/main", Kind: git.RefRemote}}
	f := gc("f0", "feature work", "a0")
	f.Refs = []git.Ref{{Name: "feature", Kind: git.RefBranch}}
	return []git.GraphCommit{m, gc("b0", "main work", "a0"), f, gc("a0", "root")}
}

func TestGraphViewDrawsLanesAndRefs(t *testing.T) {
	m := sizedGraph(mergeHistory(), 100, 20)
	lines := plainLines(m.View())
	rows := lines[3:]
	want := []string{
		"▶ ◉─┐ m0 (HEAD → main, tag: v1, origin/main) merge feature",
		"  ● │ b0 main work",
		"  │ ● f0 (feature) feature work",
		"  ●─┘ a0 root",
	}
	if len(rows) != len(want) {
		t.Fatalf("rows:\n%s", strings.Join(rows, "\n"))
	}
	for i, w := range want {
		if !strings.HasPrefix(rows[i], w) {
			t.Errorf("row %d = %q\nwant prefix %q", i, rows[i], w)
		}
	}
	if !strings.Contains(rows[0], "Kim") || !strings.Contains(rows[0], "2026-01-02") {
		t.Errorf("wide rows show author and date: %q", rows[0])
	}
}

func TestGraphLaneLimitFollowsWidth(t *testing.T) {
	for _, tc := range []struct{ width, lanes int }{
		{0, 13}, {80, 13}, {200, 33}, {40, 5}, {30, 1}, {10, 1},
	} {
		if got := graphLaneLimit(tc.width); got != tc.lanes {
			t.Errorf("graphLaneLimit(%d) = %d, want %d", tc.width, got, tc.lanes)
		}
	}
}

func TestGraphNarrowTerminalClipsLanesAndFitsWidth(t *testing.T) {
	// Eight branch tips off one root need eight lanes.
	var commits []git.GraphCommit
	for i := 0; i < 8; i++ {
		commits = append(commits, gc(fmt.Sprintf("t%d", i), "브랜치 작업 한글 제목이 아주 깁니다", "r0"))
	}
	commits = append(commits, gc("r0", "root"))

	wide := sizedGraph(commits, 120, 30)
	narrow := sizedGraph(commits, 36, 30)
	if !strings.Contains(stripANSI(wide.View()), "●─┴─┴─┴─┴─┴─┴─┘") {
		t.Errorf("wide view should draw all 8 lanes:\n%s", stripANSI(wide.View()))
	}
	for i, line := range plainLines(narrow.View()) {
		if w := lipgloss.Width(line); w > 36 {
			t.Errorf("line %d is %d columns wide on a 36-column terminal: %q", i, w, line)
		}
	}
	last := plainLines(narrow.View())[3+8]
	if !strings.Contains(last, "…") {
		t.Errorf("hidden lanes should be marked: %q", last)
	}
}

func TestFitWidthCountsEastAsianCharacters(t *testing.T) {
	for _, tc := range []struct {
		in    string
		width int
		want  string
	}{
		{"한글제목입니다", 7, "한글제…"},
		{"한글제목입니다", 8, "한글제…"},
		{"한글", 4, "한글"},
		{"abc한글", 5, "abc…"},
		{"日本語のコミット", 9, "日本語の…"},
		{"plain", 10, "plain"},
		{"anything", 0, ""},
		{"한", 1, "…"},
	} {
		got := fitWidth(tc.in, tc.width)
		if got != tc.want {
			t.Errorf("fitWidth(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
		if lipgloss.Width(got) > tc.width {
			t.Errorf("fitWidth(%q, %d) = %q is %d wide", tc.in, tc.width, got, lipgloss.Width(got))
		}
	}
}

func TestGraphKoreanRowsFitTheTerminal(t *testing.T) {
	c := gc("k0", strings.Repeat("한글 커밋 메시지 ", 20))
	c.Author = "김개발"
	c.Refs = []git.Ref{{Name: "기능/브랜치", Kind: git.RefBranch, Head: true}}
	for _, w := range []int{40, 61, 80, 100} {
		m := sizedGraph([]git.GraphCommit{c}, w, 10)
		row := plainLines(m.View())[3]
		if got := lipgloss.Width(row); got > w || got < w-1 {
			t.Errorf("width %d: row is %d columns: %q", w, got, row)
		}
	}
}

func TestGraphStripsControlSequencesFromRepositoryText(t *testing.T) {
	esc := "\x1b"
	c := gc("e0", "evil "+esc+"]52;c;Zm9v\x07subject"+esc+"[2J\ttab", "")
	c.Parents = nil
	c.Author = "bad" + esc + "[31mauthor"
	c.Refs = []git.Ref{{Name: "br" + esc + "]0;title\x07anch", Kind: git.RefBranch}}
	m := sizedGraph([]git.GraphCommit{c}, 120, 10)
	got := m.commits[0]
	for _, s := range []string{got.Subject, got.Author, got.Refs[0].Name} {
		if strings.ContainsAny(s, esc+"\x07\t") {
			t.Errorf("control characters kept: %q", s)
		}
	}
	if got.Subject != "evil subject tab" || got.Author != "badauthor" || got.Refs[0].Name != "branch" {
		t.Errorf("sanitized = %q, %q, %q", got.Subject, got.Author, got.Refs[0].Name)
	}
	if strings.Contains(m.View(), esc+"]") {
		t.Error("view contains an OSC sequence")
	}
}

func TestGraphNavigationAndDetail(t *testing.T) {
	m := sizedGraph(mergeHistory(), 100, 20)
	next, _ := m.Update(keyMsg("j"))
	next, _ = next.Update(keyMsg("j"))
	m = next.(graphModel)
	if m.cursor != 2 {
		t.Fatalf("cursor = %d, want 2", m.cursor)
	}

	next, cmd := m.Update(enterKey())
	m = next.(graphModel)
	if m.detail == nil || m.detail.detail.Hash != "f0" || cmd == nil {
		t.Fatalf("enter should open the log detail screen for f0, got %+v", m.detail)
	}
	if !strings.Contains(m.View(), "detail") {
		t.Errorf("detail view: %q", m.View())
	}
	next, _ = m.Update(detailReadyMsg{content: "diff --git a/f b/f"})
	m = next.(graphModel)
	if !strings.Contains(m.View(), "diff --git") {
		t.Errorf("detail content not shown: %q", m.View())
	}
	next, _ = m.Update(escKey())
	m = next.(graphModel)
	if m.detail != nil || m.cursor != 2 {
		t.Errorf("esc should return to the graph at the same commit, detail=%v cursor=%d", m.detail, m.cursor)
	}

	next, _ = m.Update(keyMsg("G"))
	if c := next.(graphModel).cursor; c != 3 {
		t.Errorf("G: cursor %d, want 3", c)
	}
	next, _ = next.Update(keyMsg("g"))
	if c := next.(graphModel).cursor; c != 0 {
		t.Errorf("g: cursor %d, want 0", c)
	}
	if _, cmd := next.Update(keyMsg("q")); cmd == nil {
		t.Error("q should quit")
	}
}

func TestGraphLoadsNextPageNearTheEnd(t *testing.T) {
	var first []git.GraphCommit
	for i := 0; i < graphPage; i++ {
		first = append(first, gc(fmt.Sprintf("c%d", i), "work", fmt.Sprintf("c%d", i+1)))
	}
	m := sizedGraph(first, 80, 20)
	if !m.more {
		t.Fatal("a full first page means more history may follow")
	}

	// Far from the end nothing is loaded.
	if _, cmd := m.Update(keyMsg("j")); cmd != nil {
		t.Error("loaded too early")
	}
	next, cmd := m.Update(keyMsg("G"))
	m = next.(graphModel)
	if cmd == nil || !m.loading {
		t.Fatal("reaching the end should load the next page")
	}
	// Another key while loading does not start a second load.
	if _, cmd := m.Update(keyMsg("j")); cmd != nil {
		t.Error("second load started while one is running")
	}

	// A stale page (from before a reload) is ignored.
	next, _ = m.Update(graphPageMsg{gen: m.gen + 1, skip: graphPage, commits: []git.GraphCommit{gc("x", "stale")}})
	if len(next.(graphModel).commits) != graphPage {
		t.Error("stale page applied")
	}

	page := []git.GraphCommit{gc(fmt.Sprintf("c%d", graphPage), "last")}
	next, _ = m.Update(graphPageMsg{gen: m.gen, skip: graphPage, commits: page})
	m = next.(graphModel)
	if len(m.commits) != graphPage+1 || len(m.rows) != graphPage+1 || m.more || m.loading {
		t.Errorf("after the last page: %d commits, %d rows, more=%v loading=%v", len(m.commits), len(m.rows), m.more, m.loading)
	}
	if m.rows[graphPage].Col != 0 {
		t.Errorf("the lane of the next page continues from the last one, got col %d", m.rows[graphPage].Col)
	}

	next, _ = m.Update(graphPageMsg{gen: m.gen, skip: len(m.commits), err: fmt.Errorf("boom")})
	if !strings.Contains(stripANSI(next.(graphModel).View()), "boom") {
		t.Error("page error not shown")
	}
}

func TestGraphToggleRemotesReloads(t *testing.T) {
	m := sizedGraph(mergeHistory(), 100, 20)
	m.cursor = 2
	next, cmd := m.Update(keyMsg("a"))
	m = next.(graphModel)
	if !m.remotes || cmd == nil || !m.loading || len(m.commits) != 0 || m.cursor != 0 {
		t.Fatalf("a should reload with remote branches: remotes=%v loading=%v commits=%d cursor=%d", m.remotes, m.loading, len(m.commits), m.cursor)
	}
	next, _ = m.Update(graphPageMsg{gen: m.gen, skip: 0, commits: mergeHistory()})
	view := stripANSI(next.(graphModel).View())
	if !strings.Contains(view, "◉─┐") || !strings.Contains(view, "with remote branches") {
		t.Errorf("reloaded view:\n%s", view)
	}
}

// TestGraphOnRealRepository drives the screen from a real repository with a
// merged branch and an unmerged branch.
func TestGraphOnRealRepository(t *testing.T) {
	flowRepo(t)
	runGit(t, ".", "branch", "-M", "main")
	commit := func(file, msg string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(msg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, ".", "add", "-A")
		runGit(t, ".", "commit", "-q", "-m", msg)
	}
	runGit(t, ".", "checkout", "-q", "-b", "feature")
	commit("f.txt", "기능 추가")
	runGit(t, ".", "checkout", "-q", "main")
	commit("m.txt", "main change")
	runGit(t, ".", "merge", "-q", "--no-ff", "-m", "merge feature", "feature")

	commits, err := git.GetGraphPage(0, graphPage, false)
	if err != nil {
		t.Fatal(err)
	}
	m := sizedGraph(commits, 100, 20)
	rows := plainLines(m.View())[3:]
	if len(rows) != 4 {
		t.Fatalf("rows:\n%s", strings.Join(rows, "\n"))
	}
	// The merge opens a second lane, its two parents sit in one lane each
	// (in either order: both commits share a timestamp), and the fork closes
	// at the initial commit.
	if !strings.HasPrefix(rows[0], "▶ ◉─┐") || !strings.HasPrefix(rows[3], "  ●─┘ ") || !strings.Contains(rows[3], "initial commit") {
		t.Errorf("merge and fork rows:\n%s", strings.Join(rows, "\n"))
	}
	if !strings.Contains(rows[0], "(HEAD → main) merge feature") {
		t.Errorf("HEAD row: %q", rows[0])
	}
	middle := []string{rows[1], rows[2]}
	if strings.Contains(rows[2], "기능 추가") {
		middle = []string{rows[2], rows[1]}
	}
	if !strings.HasPrefix(middle[0], "  ") || !strings.Contains(middle[0], "(feature) 기능 추가") || !strings.Contains(middle[1], "main change") {
		t.Errorf("parent rows:\n%s", strings.Join(rows, "\n"))
	}
	if a, b := strings.Index(rows[1], "●"), strings.Index(rows[2], "●"); a == b {
		t.Errorf("both parents drawn in the same lane:\n%s", strings.Join(rows, "\n"))
	}
}

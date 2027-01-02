package ui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
)

func sampleCommits() []git.CommitEntry {
	return []git.CommitEntry{
		{Hash: "aaaa1111", Short: "aaaa111", Subject: "feat(log): add search", Author: "Alice"},
		{Hash: "bbbb2222", Short: "bbbb222", Subject: "fix: crash on empty repo", Author: "Bob"},
		{Hash: "cccc3333", Short: "cccc333", Subject: "docs: README", Author: "Alice"},
	}
}

func TestMatchCommit(t *testing.T) {
	c := sampleCommits()[0]
	cases := []struct {
		query string
		want  bool
	}{
		{"", true},
		{"SEARCH", true},       // case-insensitive subject
		{"alice", true},        // author
		{"aaaa1", true},        // hash prefix
		{"1111", false},        // hash is prefix-only, not substring
		{"feat alice", true},   // all terms must match
		{"feat bob", false},    // one term misses
		{"  log   add ", true}, // extra whitespace ignored
	}
	for _, tc := range cases {
		if got := matchCommit(c, tc.query); got != tc.want {
			t.Errorf("matchCommit(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
}

func typeInto(t *testing.T, m logModel, s string) logModel {
	t.Helper()
	for _, r := range s {
		updated, _ := m.Update(keyMsg(string(r)))
		m = updated.(logModel)
	}
	return m
}

func TestLogSearchFiltersAndResetsCursor(t *testing.T) {
	m := newLogModel(sampleCommits())
	updated, _ := m.Update(keyMsg("j"))
	m = updated.(logModel)
	if m.cursor != 1 {
		t.Fatalf("precondition: cursor = %d, want 1", m.cursor)
	}

	updated, _ = m.Update(keyMsg("/"))
	m = updated.(logModel)
	if !m.searching {
		t.Fatal("/ should focus the search input")
	}
	// j/k must be typed into the query, not move the cursor.
	m = typeInto(t, m, "alice")
	if got := len(m.filtered()); got != 2 {
		t.Fatalf("filter 'alice' matched %d commits, want 2", got)
	}
	if m.cursor != 0 {
		t.Errorf("cursor should reset to 0 when the query changes, got %d", m.cursor)
	}

	// enter keeps the filter and returns to navigation.
	updated, _ = m.Update(enterKey())
	m = updated.(logModel)
	if m.searching || m.search.Value() != "alice" {
		t.Fatalf("enter should keep filter and leave search mode: searching=%v value=%q", m.searching, m.search.Value())
	}
	updated, _ = m.Update(keyMsg("j"))
	m = updated.(logModel)
	if m.cursor != 1 {
		t.Errorf("j should move within filtered list, cursor = %d", m.cursor)
	}
	updated, _ = m.Update(keyMsg("j"))
	m = updated.(logModel)
	if m.cursor != 1 {
		t.Errorf("cursor should stop at the last filtered row, got %d", m.cursor)
	}

	// enter opens the detail of the filtered selection, not the unfiltered row.
	updated, cmd := m.Update(enterKey())
	m = updated.(logModel)
	if m.pane != paneDetail || cmd == nil {
		t.Fatal("enter should open detail pane")
	}
	if got := m.filtered()[m.cursor].Hash; got != "cccc3333" {
		t.Errorf("detail target = %s, want cccc3333", got)
	}
}

func TestLogEscClearsFilterBeforeQuitting(t *testing.T) {
	m := newLogModel(sampleCommits())
	updated, _ := m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "bob")
	updated, _ = m.Update(enterKey())
	m = updated.(logModel)

	updated, cmd := m.Update(escKey())
	m = updated.(logModel)
	if cmd != nil {
		t.Fatal("first esc with an active filter should not quit")
	}
	if m.search.Value() != "" || len(m.filtered()) != 3 {
		t.Fatalf("esc should clear the filter, value=%q matched=%d", m.search.Value(), len(m.filtered()))
	}

	_, cmd = m.Update(escKey())
	if cmd == nil {
		t.Fatal("esc without a filter should quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("esc without a filter should return tea.Quit")
	}
}

func TestLogEscInSearchModeClears(t *testing.T) {
	m := newLogModel(sampleCommits())
	updated, _ := m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "zzz")
	if len(m.filtered()) != 0 {
		t.Fatal("precondition: 'zzz' should match nothing")
	}
	// enter on an empty result must not panic or open detail.
	updated, _ = m.Update(enterKey())
	m = updated.(logModel)
	updated, _ = m.Update(enterKey())
	if updated.(logModel).pane != paneList {
		t.Fatal("enter with no matches should stay on the list")
	}
	updated, _ = m.Update(keyMsg("/"))
	updated, _ = updated.(logModel).Update(escKey())
	m = updated.(logModel)
	if m.searching || m.search.Value() != "" {
		t.Errorf("esc in search mode should clear and blur: searching=%v value=%q", m.searching, m.search.Value())
	}
}

func TestLogViewEmptyMatch(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.search.SetValue("nothing-matches")
	m.cursor = 0
	_ = m.View() // must not index out of range
	updated, _ := m.Update(keyMsg("G"))
	if c := updated.(logModel).cursor; c != 0 {
		t.Errorf("G on empty result should keep cursor at 0, got %d", c)
	}
}

func TestLogDeepSearchOnlyWhenTruncated(t *testing.T) {
	m := newLogModel(sampleCommits())
	updated, _ := m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "alice")
	_, cmd := m.Update(enterKey())
	if cmd != nil {
		t.Error("enter should not search history when everything is already loaded")
	}
}

func TestLogDeepSearchAppliesAndExpires(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.truncated = true
	updated, _ := m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "old")
	updated, cmd := m.Update(enterKey())
	m = updated.(logModel)
	if cmd == nil || m.deepQuery != "old" || !m.deepPending() {
		t.Fatalf("enter on a truncated log should start a history search: cmd=%v query=%q", cmd != nil, m.deepQuery)
	}
	if !strings.Contains(m.View(), i18n.T("log.searching_history")) {
		t.Error("view should show that the history search is running")
	}

	// A stale result for a different query is ignored.
	updated, _ = m.Update(deepSearchMsg{query: "other", results: sampleCommits()})
	m = updated.(logModel)
	if !m.deepPending() {
		t.Fatal("a stale result must not complete the current search")
	}

	old := git.CommitEntry{Hash: "dddd4444", Short: "dddd444", Subject: "old commit beyond the first page", Author: "Carol"}
	updated, _ = m.Update(deepSearchMsg{query: "old", results: []git.CommitEntry{old}})
	m = updated.(logModel)
	if got := m.filtered(); len(got) != 1 || got[0].Hash != old.Hash {
		t.Fatalf("filtered should show full-history results, got %+v", got)
	}

	// Editing the query drops back to local filtering over loaded commits.
	updated, _ = m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "x")
	if got := len(m.filtered()); got != 0 {
		t.Errorf("after editing the query, local filter should apply; got %d results", got)
	}
}

func TestLogDetailKeepsCommitWhenResultsChange(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.truncated = true
	m.deepQuery = "alice" // a search is in flight
	m.search.SetValue("alice")
	updated, _ := m.Update(enterKey())
	m = updated.(logModel)
	want := m.detail.Hash
	if m.pane != paneDetail || want == "" {
		t.Fatal("precondition: detail pane open")
	}
	updated, _ = m.Update(deepSearchMsg{query: "alice", results: nil})
	m = updated.(logModel)
	if m.detail.Hash != want {
		t.Errorf("detail commit changed under the user: %s -> %s", want, m.detail.Hash)
	}
	_ = m.View() // must not index into the (now empty) result list
}

func manyCommits(n, from int) []git.CommitEntry {
	out := make([]git.CommitEntry, n)
	for i := range out {
		h := fmt.Sprintf("%08x", from+i)
		out[i] = git.CommitEntry{Hash: h, Short: h[:7], Subject: fmt.Sprintf("c%d", from+i), Author: "A"}
	}
	return out
}

func TestLogEditingQueryCancelsPendingSearch(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.truncated = true
	updated, _ := m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "old")
	updated, _ = m.Update(enterKey())
	m = updated.(logModel)
	if m.deepCancel == nil {
		t.Fatal("precondition: a history search should be running")
	}
	cancelled := false
	m.deepCancel = func() { cancelled = true }

	updated, _ = m.Update(keyMsg("/"))
	m = typeInto(t, updated.(logModel), "x")
	if !cancelled || m.deepCancel != nil || m.deepQuery != "" {
		t.Errorf("editing the query should cancel the search: cancelled=%v query=%q", cancelled, m.deepQuery)
	}
}

func TestLogQuitCancelsPendingSearch(t *testing.T) {
	m := newLogModel(sampleCommits())
	cancelled := false
	m.deepQuery, m.deepCancel = "q", func() { cancelled = true }
	if _, cmd := m.Update(keyMsg("q")); cmd == nil || !cancelled {
		t.Error("quitting should cancel a running history search")
	}
}

func TestLogNewSearchCancelsPrevious(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.truncated = true
	first := false
	m.deepQuery, m.deepCancel = "first", func() { first = true }
	m.search.SetValue("second")
	m.searching = true
	updated, cmd := m.Update(enterKey())
	m = updated.(logModel)
	if !first || cmd == nil || m.deepQuery != "second" {
		t.Errorf("a new search should cancel the old one and start: cancelled=%v query=%q", first, m.deepQuery)
	}
	m.cancelDeep() // don't leak the real search started above
}

func TestLogCancelledResultIgnored(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.deepQuery = "q"
	updated, _ := m.Update(deepSearchMsg{query: "q", err: context.Canceled})
	if updated.(logModel).deepDone {
		t.Error("a cancelled search must not be shown as finished")
	}
}

func TestLogLoadsNextPageAtEnd(t *testing.T) {
	m := newLogModel(manyCommits(logLimit, 0))
	m.truncated = true
	updated, cmd := m.Update(keyMsg("G"))
	m = updated.(logModel)
	if cmd == nil || !m.loadingMore {
		t.Fatal("reaching the last loaded commit should load the next page")
	}
	// Further keys at the end must not queue duplicate loads.
	if _, cmd := m.Update(keyMsg("j")); cmd != nil {
		t.Error("only one page load may be in flight")
	}
	// A stale page (wrong offset) is ignored.
	updated, _ = m.Update(logPageMsg{skip: 123, entries: manyCommits(3, 9000)})
	if len(updated.(logModel).commits) != logLimit {
		t.Fatal("a page for the wrong offset must be ignored")
	}
	updated, _ = m.Update(logPageMsg{skip: logLimit, entries: manyCommits(10, logLimit)})
	m = updated.(logModel)
	if len(m.commits) != logLimit+10 || m.truncated || m.loadingMore {
		t.Fatalf("after a short last page: len=%d truncated=%v loading=%v", len(m.commits), m.truncated, m.loadingMore)
	}
	updated, _ = m.Update(keyMsg("j"))
	if c := updated.(logModel).cursor; c != logLimit {
		t.Errorf("j should continue into the new page, cursor=%d", c)
	}
}

func TestLogNoPagingWhileFiltered(t *testing.T) {
	m := newLogModel(manyCommits(logLimit, 0))
	m.truncated = true
	m.search.SetValue("c1")
	if _, cmd := m.Update(keyMsg("G")); cmd != nil {
		t.Error("paging must not run while a filter is active (enter searches history instead)")
	}
}

func TestLogPageErrorStopsPaging(t *testing.T) {
	m := newLogModel(manyCommits(logLimit, 0))
	m.truncated, m.loadingMore = true, true
	updated, _ := m.Update(logPageMsg{skip: logLimit, err: errors.New("boom")})
	m = updated.(logModel)
	if m.truncated || m.loadingMore || !strings.Contains(m.View(), "boom") {
		t.Error("a page error should stop paging and be shown")
	}
}

func TestLogViewFitsTerminalHeight(t *testing.T) {
	for _, filtered := range []bool{false, true} {
		m := newLogModel(manyCommits(50, 0))
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
		m = updated.(logModel)
		if filtered {
			m.search.SetValue("c")
		}
		if lines := strings.Count(m.View(), "\n") + 1; lines > 12 {
			t.Errorf("filtered=%v: view is %d lines in a 12-line terminal; the title scrolls off", filtered, lines)
		}
	}
}

func TestParseLogArgs(t *testing.T) {
	cases := []struct {
		args []string
		want git.LogFilter
	}{
		{nil, git.LogFilter{}},
		{[]string{"src/", "a.go"}, git.LogFilter{Paths: []string{"src/", "a.go"}}},
		{[]string{"-S", "retry"}, git.LogFilter{Text: "retry"}},
		{[]string{"-Sretry"}, git.LogFilter{Text: "retry"}},
		{[]string{"-S", "--flag"}, git.LogFilter{Text: "--flag"}},
		{[]string{"-G", "a.*b", "--author=kim", "x.go"}, git.LogFilter{Regex: "a.*b", Author: "kim", Paths: []string{"x.go"}}},
		{[]string{"x.go", "--since", "2 weeks ago", "--until=yesterday"}, git.LogFilter{Since: "2 weeks ago", Until: "yesterday", Paths: []string{"x.go"}}},
		{[]string{"--", "-S", "--author"}, git.LogFilter{Paths: []string{"-S", "--author"}}},
		{[]string{"--merges"}, git.LogFilter{Merges: git.OnlyMerges}},
		{[]string{"src/", "--no-merges", "--author=kim"}, git.LogFilter{Merges: git.NoMerges, Author: "kim", Paths: []string{"src/"}}},
		{[]string{"--", "--merges"}, git.LogFilter{Paths: []string{"--merges"}}},
	}
	for _, tc := range cases {
		got, err := parseLogArgs(tc.args)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseLogArgs(%q) = %+v, %v; want %+v", tc.args, got, err, tc.want)
		}
	}
	for _, args := range [][]string{{"-S"}, {"--author="}, {"--authors=x"}, {"--all"}, {"-x"}, {"-S", "a", "-G", "b"}, {"--merges", "--no-merges"}, {"--merges=x"}, {"--mergesx"}} {
		if got, err := parseLogArgs(args); err == nil {
			t.Errorf("parseLogArgs(%q) = %+v, want an error", args, got)
		}
	}
}

func TestLogTitleShowsFilter(t *testing.T) {
	m := newLogModel(sampleCommits())
	m.filter = git.LogFilter{Text: "retry", Author: "kim", Paths: []string{"src/"}}
	if v := m.View(); !strings.Contains(v, "-S retry --author=kim src/") {
		t.Errorf("title should show the filter:\n%s", strings.SplitN(v, "\n", 2)[0])
	}
}

func TestLogTitleShowsMergeFilter(t *testing.T) {
	for f, want := range map[git.MergeFilter]string{git.OnlyMerges: "--merges", git.NoMerges: "--no-merges"} {
		if got := describeFilter(git.LogFilter{Merges: f, Paths: []string{"a"}}); got != want+" a" {
			t.Errorf("describeFilter = %q, want %q", got, want+" a")
		}
	}
}

// mergeLog is a merge of feature into main with decorations, as git log
// returns it children first.
func mergeLog() []git.CommitEntry {
	return []git.CommitEntry{
		{Hash: "m0", Short: "m0", Date: "2026-01-03", Subject: "Merge branch 'feature'", Author: "Kim", Parents: []string{"b0", "f0"},
			Refs: []git.Ref{{Name: "main", Kind: git.RefBranch, Head: true}, {Name: "v1", Kind: git.RefTag}}},
		{Hash: "f0", Short: "f0", Date: "2026-01-02", Subject: "feature work", Author: "Kim", Parents: []string{"a0"},
			Refs: []git.Ref{{Name: "feature", Kind: git.RefBranch}}},
		{Hash: "b0", Short: "b0", Date: "2026-01-02", Subject: "main work", Author: "Kim", Parents: []string{"a0"}},
		{Hash: "a0", Short: "a0", Date: "2026-01-01", Subject: "root", Author: "Kim"},
	}
}

func sizedLog(m logModel, w, h int) logModel {
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(logModel)
}

func TestLogRowsShowMergeBadgeAndDecorations(t *testing.T) {
	m := sizedLog(newLogModel(mergeLog()), 120, 20)
	rows := plainLines(m.View())[3:]
	badge := "[" + i18n.Tf("log.merge_badge", 2) + " ← feature]"
	if !strings.HasPrefix(rows[0], "▶ m0 2026-01-03 "+badge+" (HEAD → main, tag: v1) Merge branch 'feature'") {
		t.Errorf("merge row = %q", rows[0])
	}
	if !strings.HasPrefix(rows[1], "  f0 2026-01-02 (feature) feature work") || !strings.Contains(rows[1], "(Kim)") {
		t.Errorf("decorated row = %q", rows[1])
	}
	if strings.Contains(rows[2], "[") || strings.Contains(rows[3], "[") {
		t.Errorf("only merges carry a badge:\n%s", strings.Join(rows, "\n"))
	}

	// A merge whose subject names no branch shows the count alone.
	c := mergeLog()[0]
	c.Subject = "custom merge message"
	c.Parents = []string{"b0", "f0", "x0"}
	row := plainLines(sizedLog(newLogModel([]git.CommitEntry{c}), 120, 10).View())[3]
	if !strings.Contains(row, "["+i18n.Tf("log.merge_badge", 3)+"] ") || strings.Contains(row, "←") {
		t.Errorf("octopus row without a branch name = %q", row)
	}
}

func TestLogStripsControlSequencesFromBadgeAndRefs(t *testing.T) {
	esc := "\x1b"
	c := mergeLog()[0]
	c.Subject = "Merge branch 'evil" + esc + "]52;c;Zm9v\x07name'"
	c.Refs = []git.Ref{{Name: "br" + esc + "]0;title\x07x", Kind: git.RefBranch}}
	c.Author = "a\tb"
	m := sizedLog(newLogModel([]git.CommitEntry{c}), 200, 10)
	got := m.commits[0]
	for _, s := range []string{got.Subject, got.Author, got.Refs[0].Name} {
		if strings.ContainsAny(s, esc+"\x07\t") {
			t.Errorf("control characters kept: %q", s)
		}
	}
	if v := m.View(); strings.Contains(v, "]52;") || strings.Contains(v, "]0;") || strings.Contains(v, "\x07") {
		t.Errorf("view leaks control sequences: %q", v)
	}
}

func TestLogNarrowAndKoreanRowsFit(t *testing.T) {
	c := mergeLog()[0]
	c.Subject = "Merge branch '기능/로그인' " + strings.Repeat("한글 병합 메시지 ", 10)
	c.Author = "김개발"
	for _, graphOn := range []bool{false, true} {
		for _, w := range []int{30, 40, 61, 80, 100} {
			m := newLogModel(nil)
			m.filter.Graph = graphOn
			m = sizedLog(m.appendCommits(append([]git.CommitEntry{c}, mergeLog()[1:]...)), w, 10)
			for i, line := range plainLines(m.View()) {
				if i == 0 || i == 2 {
					continue // the title is not cut, as before; line 2 is blank
				}
				if lw := lipgloss.Width(line); lw > w {
					t.Errorf("graph=%v width %d: line %d is %d columns: %q", graphOn, w, i, lw, line)
				}
			}
		}
	}
}

func TestLogMergeFilterKeyCyclesAndReloads(t *testing.T) {
	m := newLogModel(mergeLog())
	m.truncated = true
	m.filter.Author = "kim"
	want := []git.MergeFilter{git.OnlyMerges, git.NoMerges, git.AllCommits}
	for _, w := range want {
		gen := m.gen
		next, cmd := m.Update(keyMsg("m"))
		m = next.(logModel)
		if m.filter.Merges != w || m.filter.Author != "kim" {
			t.Fatalf("after m: filter = %+v, want merges %v and the author kept", m.filter, w)
		}
		if cmd == nil || m.gen == gen || len(m.commits) != 0 || !m.loadingMore {
			t.Fatalf("m must reload from the first page: cmd %v gen %d→%d commits %d", cmd != nil, gen, m.gen, len(m.commits))
		}
		if v := m.View(); !strings.Contains(v, i18n.T("log.loading_more")) || strings.Contains(v, i18n.T("log.no_match")) {
			t.Errorf("reloading view:\n%s", v)
		}
		// A page from the load before the switch is dropped.
		next, _ = m.Update(logPageMsg{gen: gen, skip: 0, entries: sampleCommits()})
		if len(next.(logModel).commits) != 0 {
			t.Fatal("a page from the previous filter must be ignored")
		}
		next, _ = m.Update(logPageMsg{gen: m.gen, skip: 0, entries: mergeLog()[:1]})
		m = next.(logModel)
		if len(m.commits) != 1 || m.loadingMore || m.truncated {
			t.Fatalf("after reload: %d commits, loading %v, truncated %v", len(m.commits), m.loadingMore, m.truncated)
		}
	}
	// An empty result after a switch says so instead of loading forever.
	next, _ := m.Update(keyMsg("m"))
	next, _ = next.Update(logPageMsg{gen: next.(logModel).gen, skip: 0})
	if v := next.View(); !strings.Contains(v, i18n.T("log.none_filter")) {
		t.Errorf("empty result view:\n%s", v)
	}
}

func TestLogMergeFilterKeyIsTextWhileSearching(t *testing.T) {
	m := newLogModel(mergeLog())
	m = typeInto(t, m, "/m")
	if m.filter.Merges != git.AllCommits || m.search.Value() != "m" {
		t.Errorf("m in the search input must be typed: filter %+v, query %q", m.filter, m.search.Value())
	}
}

func TestLogGraphToggleDrawsLanes(t *testing.T) {
	m := sizedLog(newLogModel(mergeLog()), 100, 20)
	if strings.Contains(m.View(), "─┐") {
		t.Fatal("the graph is off by default")
	}
	next, cmd := m.Update(keyMsg("t"))
	m = next.(logModel)
	if !m.filter.Graph || cmd == nil || len(m.commits) != 0 {
		t.Fatalf("t must turn the graph on and reload: graph %v cmd %v", m.filter.Graph, cmd != nil)
	}
	next, _ = m.Update(logPageMsg{gen: m.gen, skip: 0, entries: mergeLog()})
	m = next.(logModel)
	rows := plainLines(m.View())[3:]
	want := []string{
		"▶ ◉─┐ m0 ",
		"  │ ● f0 ",
		"  ● │ b0 ",
		"  ●─┘ a0 ",
	}
	for i, w := range want {
		if !strings.HasPrefix(rows[i], w) {
			t.Errorf("row %d = %q, want prefix %q", i, rows[i], w)
		}
	}
	if !strings.Contains(rows[0], i18n.Tf("log.merge_badge", 2)) {
		t.Errorf("the badge stays with the graph on: %q", rows[0])
	}
	if v := m.View(); !strings.Contains(strings.SplitN(v, "\n", 2)[0], i18n.T("log.graph_on")) {
		t.Errorf("the title should say the graph is on:\n%s", v)
	}

	// Pages keep extending the same layout.
	if len(m.rows) != len(m.commits) {
		t.Fatalf("rows %d for %d commits", len(m.rows), len(m.commits))
	}

	// A search shows a subset, where lanes would be wrong, so they hide.
	searched := typeInto(t, m, "/feature")
	if v := stripANSI(searched.View()); strings.Contains(v, "●") || !strings.Contains(v, "feature work") {
		t.Errorf("lanes should hide while searching:\n%s", v)
	}

	next, cmd = m.Update(keyMsg("t"))
	m = next.(logModel)
	if m.filter.Graph || cmd == nil || m.rows != nil {
		t.Errorf("t again must turn the graph off and reload")
	}
}

func TestLogGraphPagesContinueLanes(t *testing.T) {
	m := newLogModel(nil)
	m.filter.Graph = true
	all := mergeLog()
	m = m.appendCommits(all[:2])
	next, _ := m.Update(logPageMsg{gen: m.gen, skip: 2, entries: all[2:]})
	m = next.(logModel)
	one := newLogModel(nil)
	one.filter.Graph = true
	one = one.appendCommits(all)
	for i := range all {
		if a, b := m.rows[i].Render(0, "*"), one.rows[i].Render(0, "*"); a != b {
			t.Errorf("row %d paged %q, whole %q", i, a, b)
		}
	}
}

// TestLogGraphSkipsHiddenParents lists only the merge, as m does: its
// parents are hidden, so no lane leads down from it, while the badge still
// counts both parents.
func TestLogGraphSkipsHiddenParents(t *testing.T) {
	merge := mergeLog()[0]
	merge.HiddenParents = merge.Parents
	m := newLogModel(nil)
	m.filter.Graph = true
	m = sizedLog(m.appendCommits([]git.CommitEntry{merge}), 120, 10)
	if m.builder.Width() != 0 {
		t.Errorf("%d lanes open after a merge whose parents are hidden", m.builder.Width())
	}
	row := plainLines(m.View())[3]
	if !strings.Contains(row, "["+i18n.Tf("log.merge_badge", 2)) || strings.ContainsAny(row, "┐│") {
		t.Errorf("row = %q, want the badge and no lane to the parents", row)
	}
}

func TestLogDetailPicksParentOfMerge(t *testing.T) {
	m := sizedLog(newLogModel(mergeLog()), 100, 20)
	next, cmd := m.Update(enterKey())
	m = next.(logModel)
	if cmd == nil || m.pane != paneDetail {
		t.Fatal("enter opens the detail")
	}
	next, _ = m.Update(detailReadyMsg{hash: "m0", content: "combined", parents: []string{"b0", "f0"}})
	m = next.(logModel)
	if v := stripANSI(m.View()); !strings.Contains(v, i18n.T("log.diff_combined")) || !strings.Contains(v, "combined") {
		t.Errorf("a merge opens on the combined diff:\n%s", v)
	}
	for n := 1; n <= 2; n++ {
		next, cmd = m.Update(keyMsg("p"))
		m = next.(logModel)
		if cmd == nil || m.detailParent != n || m.vpReady {
			t.Fatalf("p #%d: parent %d, cmd %v", n, m.detailParent, cmd != nil)
		}
		// The diff of the previous choice arrives late and is dropped.
		next, _ = m.Update(detailReadyMsg{hash: "m0", parent: n - 1, content: "stale"})
		if next.(logModel).vpReady {
			t.Fatal("a diff for another parent must be ignored")
		}
		next, _ = m.Update(detailReadyMsg{hash: "m0", parent: n, content: "against parent"})
		m = next.(logModel)
		v := stripANSI(m.View())
		if !strings.Contains(v, i18n.Tf("log.diff_parent", n, 2, m.detailParents[n-1])) || !strings.Contains(v, "against parent") {
			t.Errorf("parent %d view:\n%s", n, v)
		}
	}
	next, cmd = m.Update(keyMsg("p"))
	if m = next.(logModel); m.detailParent != 0 || cmd == nil {
		t.Errorf("p after the last parent returns to the combined diff")
	}

	// q goes back; the next detail starts on the combined diff again.
	next, _ = m.Update(keyMsg("q"))
	next, _ = next.Update(keyMsg("j"))
	next, _ = next.Update(enterKey())
	m = next.(logModel)
	if m.detailParent != 0 || m.detailParents != nil {
		t.Errorf("a new detail must reset the parent choice: %d %v", m.detailParent, m.detailParents)
	}
	next, _ = m.Update(detailReadyMsg{hash: "f0", content: "plain", parents: []string{"a0"}})
	next, cmd = next.Update(keyMsg("p"))
	if m = next.(logModel); cmd != nil || m.detailParent != 0 || strings.Contains(stripANSI(m.View()), i18n.T("log.diff_combined")) {
		t.Errorf("p does nothing on a commit with one parent")
	}
}

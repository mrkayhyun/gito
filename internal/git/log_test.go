package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestGetLogEntriesPaths(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")
	addCommit(t, "a.txt", "a2\n", "edit a")

	entries, err := GetLogEntries(10, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Subject)
	}
	if strings.Join(got, ",") != "edit a,add a" {
		t.Errorf("log a.txt = %v, want [edit a add a]", got)
	}

	// A path that looks like an option is still a pathspec after "--".
	if entries, err := GetLogEntries(10, "--all"); err != nil || len(entries) != 0 {
		t.Errorf("log -- --all = %v, %v; want no commits and no error", entries, err)
	}
}

func TestSearchLog(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	for _, f := range []string{"x1", "x2", "x3", "y1"} {
		addCommit(t, f+".txt", f, "touch "+f)
	}
	match := func(c CommitEntry) bool { return strings.Contains(c.Subject, "x") }

	all, err := SearchLog(context.Background(), match, 100, LogFilter{})
	if err != nil || len(all) != 3 {
		t.Fatalf("SearchLog = %d results, %v; want 3", len(all), err)
	}
	if all[0].Subject != "touch x3" {
		t.Errorf("results should be newest first, got %q", all[0].Subject)
	}

	// Stopping early at the limit must not surface git's kill as an error.
	two, err := SearchLog(context.Background(), match, 2, LogFilter{})
	if err != nil || len(two) != 2 {
		t.Errorf("SearchLog(limit 2) = %d results, %v; want 2, nil", len(two), err)
	}

	scoped, err := SearchLog(context.Background(), func(CommitEntry) bool { return true }, 100, LogFilter{Paths: []string{"y1.txt"}})
	if err != nil || len(scoped) != 1 || scoped[0].Subject != "touch y1" {
		t.Errorf("SearchLog scoped to y1.txt = %+v, %v", scoped, err)
	}

	if none, err := SearchLog(context.Background(), match, 0, LogFilter{}); err != nil || none != nil {
		t.Errorf("limit 0 should return nothing, got %v, %v", none, err)
	}
}

func TestIsTrackedFile(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	if err := os.MkdirAll("dir", 0o755); err != nil {
		t.Fatal(err)
	}
	addCommit(t, "dir/in.txt", "in\n", "add dir")
	if err := os.WriteFile("untracked.txt", []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	globName := runtime.GOOS != "windows" // '*' is not a legal Windows filename
	if globName {
		if err := os.WriteFile("*.md", []byte("glob\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cases := map[string]bool{
		"README.md":     true,
		"dir/in.txt":    true,
		"./README.md":   true,
		"dir":           false, // directory, even though it contains tracked files
		"untracked.txt": false,
		"missing.txt":   false,
		"*.md":          false, // untracked file named like a glob must not match README.md
		"":              false,
	}
	if !globName {
		delete(cases, "*.md")
	}
	for path, want := range cases {
		if got := IsTrackedFile(path); got != want {
			t.Errorf("IsTrackedFile(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestSearchLogCancel(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	addCommit(t, "a.txt", "a", "a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := SearchLog(ctx, func(CommitEntry) bool { return true }, 100, LogFilter{})
	if !errors.Is(err, context.Canceled) || res != nil {
		t.Errorf("cancelled search = %v, %v; want nil, context.Canceled", res, err)
	}
}

func TestGetLogPage(t *testing.T) {
	cleanup := setupRepo(t) // "initial commit"
	defer cleanup()
	for _, f := range []string{"1", "2", "3", "4"} {
		addCommit(t, f+".txt", f, "c"+f)
	}
	first, err := GetLogPage(0, 2, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := GetLogPage(2, 2, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	last, err := GetLogPage(4, 2, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range append(append(first, second...), last...) {
		got = append(got, e.Subject)
	}
	if strings.Join(got, ",") != "c4,c3,c2,c1,initial commit" {
		t.Errorf("pages = %v", got)
	}
}

func TestLogFilter(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	commit := func(file, content, msg, author, date string) {
		t.Helper()
		t.Setenv("GIT_AUTHOR_DATE", date)
		t.Setenv("GIT_COMMITTER_DATE", date)
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, ".", "add", "-A")
		run(t, ".", "commit", "-q", "-m", msg, "--author", author)
	}
	ann, bob := "Ann <ann@example.com>", "Bob <bob@example.com>"
	commit("a.go", "retry(3)\n", "add", ann, "2030-01-01T12:00:00Z")
	commit("a.go", "retry(5)\n", "tune", bob, "2030-02-01T12:00:00Z") // same number of "retry"
	commit("b.go", "other\n", "other", bob, "2030-03-01T12:00:00Z")
	commit("a.go", "--all\n", "remove", ann, "2030-04-01T12:00:00Z")

	cases := []struct {
		name string
		f    LogFilter
		want string
	}{
		{"-S counts occurrences", LogFilter{Text: "retry"}, "remove,add"},
		{"-G matches changed lines", LogFilter{Regex: `retry\([0-9]`}, "remove,tune,add"},
		{"author", LogFilter{Author: "bob@"}, "other,tune"},
		{"since", LogFilter{Since: "2030-02-15"}, "remove,other"},
		{"since and until", LogFilter{Since: "2030-01-15", Until: "2030-03-15"}, "other,tune"},
		{"author and path", LogFilter{Author: "Bob", Paths: []string{"a.go"}}, "tune"},
		{"value that looks like an option", LogFilter{Text: "--all"}, "remove"},
	}
	for _, tc := range cases {
		page, err := GetLogPage(0, 100, tc.f)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		found, err := SearchLog(context.Background(), func(CommitEntry) bool { return true }, 100, tc.f)
		if err != nil {
			t.Errorf("%s: SearchLog: %v", tc.name, err)
		}
		for how, entries := range map[string][]CommitEntry{"GetLogPage": page, "SearchLog": found} {
			var got []string
			for _, e := range entries {
				got = append(got, e.Subject)
			}
			if strings.Join(got, ",") != tc.want {
				t.Errorf("%s: %s = %v, want %s", tc.name, how, got, tc.want)
			}
		}
	}

	if _, err := GetLogPage(0, 10, LogFilter{Regex: "("}); err == nil || !strings.Contains(err.Error(), "fatal") {
		t.Errorf("an invalid regex should report git's message, got %v", err)
	}
}

func TestMergedBranch(t *testing.T) {
	cases := map[string]string{
		"Merge branch 'feature'":                           "feature",
		"Merge branch 'feat/x' into main":                  "feat/x",
		"Merge branch 'fix' of github.com:o/r":             "fix",
		"Merge remote-tracking branch 'origin/dev'":        "origin/dev",
		"Merge branches 'a' and 'b'":                       "a, b",
		"Merge branches 'a', 'b' and 'c' into main":        "a, b, c",
		"Merge pull request #12 from owner/feat/login":     "feat/login",
		"Merge pull request #7 from owner/fix-1 [skip ci]": "fix-1",
		"Merge pull request #44322 from owner:fix_cache":   "fix_cache",
		"Merge remote branch 'origin/x' into y":            "origin/x",
		"Merge pull request #6 from owner:":                "",
		"Merge tag 'v1.0'":                                 "",
		"Merge commit 'abc123'":                            "",
		"merge feature":                                    "",
		"Merge branch 'unterminated":                       "",
		"Merge branch ''":                                  "",
		`Revert "Merge branch 'x'"`:                        "",
		"Merge pull request #3 from noslash":               "",
		"":                                                 "",
	}
	for subject, want := range cases {
		if got := MergedBranch(subject); got != want {
			t.Errorf("MergedBranch(%q) = %q, want %q", subject, got, want)
		}
	}
}

func TestIsMerge(t *testing.T) {
	if (CommitEntry{Parents: []string{"a"}}).IsMerge() || (CommitEntry{}).IsMerge() {
		t.Error("a commit with one or no parent is not a merge")
	}
	if !(CommitEntry{Parents: []string{"a", "b"}}).IsMerge() {
		t.Error("a commit with two parents is a merge")
	}
}

func TestLogFilterMergeArgs(t *testing.T) {
	if got := (LogFilter{Merges: OnlyMerges}).args(); !reflect.DeepEqual(got, []string{"--merges"}) {
		t.Errorf("OnlyMerges args = %q", got)
	}
	if got := (LogFilter{Merges: NoMerges}).args(); !reflect.DeepEqual(got, []string{"--no-merges"}) {
		t.Errorf("NoMerges args = %q", got)
	}
	if got := (LogFilter{Merges: NoMerges, Author: "a", Paths: []string{"p"}}).args(); !reflect.DeepEqual(got, []string{"--author=a", "--no-merges", "--", "p"}) {
		t.Errorf("combined args = %q", got)
	}
	if got := (LogFilter{}).args(); got != nil {
		t.Errorf("zero filter args = %q, want none", got)
	}
}

func TestLogArgsGraphOrderAndParents(t *testing.T) {
	has := func(args []string, s string) bool {
		for _, a := range args {
			if a == s {
				return true
			}
		}
		return false
	}
	plain := logArgs(nil, LogFilter{Paths: []string{"a"}})
	if has(plain, "--topo-order") || has(plain, "--parents") {
		t.Errorf("graph off must keep git's default order and real parents: %q", plain)
	}
	if !has(plain, "--decorate=full") {
		t.Errorf("decorations need --decorate=full: %q", plain)
	}
	lanes := logArgs(nil, LogFilter{Graph: true})
	if !has(lanes, "--topo-order") || has(lanes, "--parents") {
		t.Errorf("graph without paths = %q, want --topo-order only", lanes)
	}
	scoped := logArgs(nil, LogFilter{Graph: true, Paths: []string{"a", "-b"}})
	if !has(scoped, "--topo-order") || !has(scoped, "--parents") {
		t.Errorf("graph with paths = %q, want --topo-order and --parents", scoped)
	}
	if tail := scoped[len(scoped)-3:]; !reflect.DeepEqual(tail, []string{"--", "a", "-b"}) {
		t.Errorf("paths must stay after --: %q", scoped)
	}
}

func TestParentDiffArgs(t *testing.T) {
	want := []string{"diff", "--color=always", "--stat", "-p", "--end-of-options", "p1", "c1"}
	if got := parentDiffArgs("p1", "c1"); !reflect.DeepEqual(got, want) {
		t.Errorf("parentDiffArgs = %q, want %q", got, want)
	}
}

// mergeRepo builds main with a merged feature branch, a tag on the merge and
// distinct commit dates so --topo-order is deterministic:
//
//	main 1 ── main 2 ───── merge (HEAD -> main, tag v1)
//	     └── feature 1 ── feature 2 ┘
func mergeRepo(t *testing.T) func() {
	t.Helper()
	cleanup := setupRepo(t)
	run(t, ".", "branch", "-M", "main")
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	gitAt := func(args ...string) {
		t.Helper()
		at = at.Add(time.Hour)
		cmd := exec.Command("git", args...)
		d := at.Format(time.RFC3339)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit := func(file, msg string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(msg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, ".", "add", "-A")
		gitAt("commit", "-q", "-m", msg)
	}
	commit("a.txt", "main 1")
	run(t, ".", "checkout", "-q", "-b", "feature")
	commit("f.txt", "feature 1")
	commit("f.txt", "feature 2")
	run(t, ".", "checkout", "-q", "main")
	commit("a.txt", "main 2")
	gitAt("merge", "-q", "--no-ff", "-m", "Merge branch 'feature'", "feature")
	run(t, ".", "tag", "v1")
	return cleanup
}

func subjects(entries []CommitEntry) string {
	var s []string
	for _, e := range entries {
		s = append(s, e.Subject)
	}
	return strings.Join(s, ",")
}

func TestLogShowsMergesAndDecorations(t *testing.T) {
	defer mergeRepo(t)()

	all, err := GetLogPage(0, 100, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 6 {
		t.Fatalf("log = %s", subjects(all))
	}
	merge := all[0]
	if merge.Subject != "Merge branch 'feature'" || !merge.IsMerge() || len(merge.Parents) != 2 {
		t.Fatalf("first entry = %+v, want the merge with two parents", merge)
	}
	if got := MergedBranch(merge.Subject); got != "feature" {
		t.Errorf("merged branch = %q", got)
	}
	wantRefs := []Ref{{Name: "main", Kind: RefBranch, Head: true}, {Name: "v1", Kind: RefTag}}
	if !reflect.DeepEqual(merge.Refs, wantRefs) {
		t.Errorf("merge refs = %v, want %v", merge.Refs, wantRefs)
	}
	for _, e := range all[1:] {
		if e.IsMerge() {
			t.Errorf("%q is not a merge: parents %v", e.Subject, e.Parents)
		}
		if e.Subject == "feature 2" && !reflect.DeepEqual(e.Refs, []Ref{{Name: "feature", Kind: RefBranch}}) {
			t.Errorf("feature 2 refs = %v", e.Refs)
		}
	}

	only, err := GetLogPage(0, 100, LogFilter{Merges: OnlyMerges})
	if err != nil || subjects(only) != "Merge branch 'feature'" {
		t.Errorf("--merges = %s, %v", subjects(only), err)
	}
	none, err := GetLogPage(0, 100, LogFilter{Merges: NoMerges})
	if err != nil || len(none) != 5 || strings.Contains(subjects(none), "Merge") {
		t.Errorf("--no-merges = %s, %v", subjects(none), err)
	}
	// The merge filter combines with the other filters and with paging.
	page, err := GetLogPage(1, 2, LogFilter{Merges: NoMerges, Paths: []string{"f.txt"}})
	if err != nil || subjects(page) != "feature 1" {
		t.Errorf("--no-merges page 2 of f.txt = %s, %v", subjects(page), err)
	}
}

func TestLogGraphLanesReuseGraphLayout(t *testing.T) {
	defer mergeRepo(t)()

	commits, err := GetLogPage(0, 100, LogFilter{Graph: true})
	if err != nil {
		t.Fatal(err)
	}
	assertGraph(t, graphRows(commits), []string{
		"*─┐ Merge branch 'feature'",
		"│ * feature 2",
		"│ * feature 1",
		"* │ main 2",
		"*─┘ main 1",
		"* initial commit",
	})
	// Pages read with skip line up with one read, so lanes built page by page
	// match.
	first, err1 := GetLogPage(0, 2, LogFilter{Graph: true})
	rest, err2 := GetLogPage(2, 100, LogFilter{Graph: true})
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if got, want := graphRows(append(first, rest...)), graphRows(commits); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("paged lanes differ:\n%s", strings.Join(got, "\n"))
	}
}

// TestLogGraphWithPathUsesSimplifiedParents pins why a path filter adds
// --parents: without it %P names the real parents, which the filtered list
// does not contain, and every such lane would stay open to the bottom.
func TestLogGraphWithPathUsesSimplifiedParents(t *testing.T) {
	defer mergeRepo(t)()
	f := LogFilter{Paths: []string{"f.txt"}}

	real, err := GetLogPage(0, 100, f)
	if err != nil || subjects(real) != "feature 2,feature 1" {
		t.Fatalf("log f.txt = %s, %v", subjects(real), err)
	}
	if len(real[1].Parents) != 1 {
		t.Fatalf("feature 1 real parents = %v, want main 1", real[1].Parents)
	}

	f.Graph = true
	simplified, err := GetLogPage(0, 100, f)
	if err != nil || subjects(simplified) != "feature 2,feature 1" {
		t.Fatalf("graph log f.txt = %s, %v", subjects(simplified), err)
	}
	listed := map[string]bool{}
	for _, c := range simplified {
		listed[c.Hash] = true
	}
	for _, c := range simplified {
		for _, p := range c.Parents {
			if !listed[p] {
				t.Errorf("%q has parent %s outside the filtered list", c.Subject, p)
			}
		}
	}
	assertGraph(t, graphRows(simplified), []string{"* feature 2", "* feature 1"})
}

// TestLogGraphLeavesOutParentsTheFilterHides checks that with the lanes on,
// a filter that hides commits reports the parents it hides, so no lane waits
// for a commit that never comes, as git log --graph does. Parents keeps the
// recorded parents for the merge badge.
func TestLogGraphLeavesOutParentsTheFilterHides(t *testing.T) {
	defer mergeRepo(t)()
	all, err := GetLogPage(0, 100, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	hash := map[string]string{}
	for _, c := range all {
		hash[c.Subject] = c.Hash
	}

	merges, err := GetLogPage(0, 100, LogFilter{Graph: true, Merges: OnlyMerges})
	if err != nil || len(merges) != 1 {
		t.Fatalf("--merges = %s, %v", subjects(merges), err)
	}
	if m := merges[0]; len(m.Parents) != 2 || !m.IsMerge() || len(m.ListedParents()) != 0 {
		t.Errorf("merge parents %v, listed %v; want both recorded and none listed", m.Parents, m.ListedParents())
	}
	assertGraph(t, graphRows(merges), []string{"* Merge branch 'feature'"})

	// -S "feature 1" lists feature 2 (removes it) and feature 1 (adds it).
	text, err := GetLogPage(0, 100, LogFilter{Graph: true, Text: "feature 1"})
	if err != nil || subjects(text) != "feature 2,feature 1" {
		t.Fatalf("-S = %s, %v", subjects(text), err)
	}
	if got := text[0].ListedParents(); len(got) != 1 || got[0] != hash["feature 1"] {
		t.Errorf("feature 2 listed parents = %v, want feature 1", got)
	}
	if got := text[1].HiddenParents; len(got) != 1 || got[0] != hash["main 1"] {
		t.Errorf("feature 1 hidden parents = %v, want main 1", got)
	}

	none, err := GetLogPage(0, 100, LogFilter{Graph: true, Merges: NoMerges})
	if err != nil {
		t.Fatal(err)
	}
	assertGraph(t, graphRows(none), []string{
		"* feature 2",
		"* feature 1",
		"│ * main 2",
		"*─┘ main 1",
		"* initial commit",
	})

	// Without the lanes nothing is checked, and a path alone needs no check:
	// --parents already points at listed commits.
	for _, f := range []LogFilter{{Merges: OnlyMerges}, {Graph: true, Paths: []string{"f.txt"}}} {
		page, err := GetLogPage(0, 100, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range page {
			if c.HiddenParents != nil {
				t.Errorf("%+v: %q has hidden parents %v", f, c.Subject, c.HiddenParents)
			}
		}
	}
}

func TestParentDiffOfMerge(t *testing.T) {
	defer mergeRepo(t)()
	all, err := GetLogPage(0, 1, LogFilter{})
	if err != nil || len(all) != 1 {
		t.Fatal(err)
	}
	merge := all[0]
	parents, err := GetParents(merge.Hash)
	if err != nil || !reflect.DeepEqual(parents, merge.Parents) {
		t.Fatalf("GetParents = %v, %v; want %v", parents, err, merge.Parents)
	}

	first, err := GetParentDiff(merge.Hash, parents[0])
	if err != nil {
		t.Fatal(err)
	}
	plain := stripColor(first)
	if !strings.Contains(plain, "Merge branch 'feature'") || !strings.Contains(plain, "f.txt") || strings.Contains(plain, "a.txt") {
		t.Errorf("diff against the first parent should show the commit and the feature's f.txt only:\n%s", plain)
	}
	second, err := GetParentDiff(merge.Hash, parents[1])
	if err != nil {
		t.Fatal(err)
	}
	plain = stripColor(second)
	if !strings.Contains(plain, "a.txt") || strings.Contains(plain, "f.txt") {
		t.Errorf("diff against the second parent should show main's a.txt only:\n%s", plain)
	}

	root, err := GetParents(all[0].Parents[0] + "~1~1") // "initial commit"
	if err != nil || len(root) != 0 {
		t.Errorf("root parents = %v, %v; want none", root, err)
	}
}

// stripColor removes SGR sequences from git's colored output.
func stripColor(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

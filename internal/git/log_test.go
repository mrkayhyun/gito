package git

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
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

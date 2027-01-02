package git

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mrkayhyun/gito/internal/graph"
)

// largeRepo creates a synthetic repository of n commits with git fast-import
// and chdirs into it. Every 40th main-line commit starts a 5-commit side
// branch that is merged back, and every 500th leaves an unmerged branch, so
// the graph has merges, forks and several open lanes.
func largeRepo(tb testing.TB, n int) {
	tb.Helper()
	dir := tb.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		tb.Fatalf("git init: %v\n%s", err, out)
	}

	var sb strings.Builder
	mark, at := 0, int64(1767225600) // 2026-01-01, one second per commit
	commit := func(ref string, from int, merge int, msg string) int {
		mark++
		at++
		fmt.Fprintf(&sb, "commit %s\nmark :%d\ncommitter Synthetic <synthetic@example.com> %d +0000\n", ref, mark, at)
		fmt.Fprintf(&sb, "data %d\n%s\n", len(msg), msg)
		if from > 0 {
			fmt.Fprintf(&sb, "from :%d\n", from)
		}
		if merge > 0 {
			fmt.Fprintf(&sb, "merge :%d\n", merge)
		}
		body := fmt.Sprintf("%d\n", mark)
		fmt.Fprintf(&sb, "M 644 inline f%d.txt\ndata %d\n%s\n", mark%50, len(body), body)
		return mark
	}

	tip := commit("refs/heads/main", 0, 0, "root")
	for i := 1; mark < n; i++ {
		switch {
		case i%500 == 0 && mark+2 <= n:
			commit(fmt.Sprintf("refs/heads/stale-%d", i), tip, 0, fmt.Sprintf("stale %d", i))
		case i%40 == 0 && mark+7 <= n:
			side := tip
			for k := 0; k < 5; k++ {
				side = commit(fmt.Sprintf("refs/heads/side-%d", i), side, 0, fmt.Sprintf("side %d.%d", i, k))
			}
			tip = commit("refs/heads/main", tip, 0, fmt.Sprintf("main %d", i))
			tip = commit("refs/heads/main", tip, side, fmt.Sprintf("merge side %d", i))
			continue
		}
		tip = commit("refs/heads/main", tip, 0, fmt.Sprintf("main %d", i))
	}

	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(sb.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("fast-import: %v\n%s", err, out)
	}
	for _, args := range [][]string{{"symbolic-ref", "HEAD", "refs/heads/main"}, {"tag", "v1", "main~100"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			tb.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	orig, err := os.Getwd()
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = os.Chdir(orig) })
}

// TestGraphTenThousandCommits loads a 10,000-commit history the way the
// graph screen does, page by page, and lays out every lane. It logs the time
// for the first page and for the whole history. The bounds are loose so a
// slow CI runner passes; they only catch a layout or paging that has become
// quadratic in the history size.
func TestGraphTenThousandCommits(t *testing.T) {
	const n, page = 10000, 500
	largeRepo(t, n)

	start := time.Now()
	first, err := GetGraphPage(0, page, false)
	if err != nil || len(first) != page {
		t.Fatalf("first page: %d commits, %v", len(first), err)
	}
	var b graph.Builder
	for _, c := range first {
		b.Next(graph.Commit{Hash: c.Hash, Parents: c.Parents})
	}
	firstPage := time.Since(start)

	total, widest := len(first), 0
	seen := map[string]bool{}
	for _, c := range first {
		seen[c.Hash] = true
	}
	for {
		commits, err := GetGraphPage(total, page, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range commits {
			if seen[c.Hash] {
				t.Fatalf("commit %s appears on two pages", c.Short)
			}
			seen[c.Hash] = true
			r := b.Next(graph.Commit{Hash: c.Hash, Parents: c.Parents})
			widest = max(widest, r.Lanes())
		}
		total += len(commits)
		if len(commits) < page {
			break
		}
	}
	all := time.Since(start)
	t.Logf("10k commits: first page %v, full history %v (%d pages), widest row %d lanes", firstPage, all, (total+page-1)/page, widest)

	if total != n {
		t.Errorf("loaded %d commits, want %d", total, n)
	}
	if b.Width() != 0 {
		t.Errorf("%d lanes still open after the root commit", b.Width())
	}
	if widest < 2 || widest > 40 {
		t.Errorf("widest row %d lanes; side and stale branches should open a second lane, not hundreds", widest)
	}
	if firstPage > 10*time.Second || all > 60*time.Second {
		t.Errorf("too slow: first page %v, full history %v", firstPage, all)
	}
}

// BenchmarkGraphFirstPage measures what opening the graph screen costs on a
// 10,000-commit repository: reading the first page and laying it out.
func BenchmarkGraphFirstPage(b *testing.B) {
	largeRepo(b, 10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		commits, err := GetGraphPage(0, 500, false)
		if err != nil {
			b.Fatal(err)
		}
		var g graph.Builder
		for _, c := range commits {
			g.Next(graph.Commit{Hash: c.Hash, Parents: c.Parents})
		}
	}
}

// BenchmarkGraphLayout measures the lane layout alone over 10,000 commits.
func BenchmarkGraphLayout(b *testing.B) {
	largeRepo(b, 10000)
	commits, err := GetGraphPage(0, 10000, false)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var g graph.Builder
		for _, c := range commits {
			g.Next(graph.Commit{Hash: c.Hash, Parents: c.Parents})
		}
	}
}

// TestLogGraphFilteredTenThousandCommits turns on the lanes of `gito log`
// with filters that hide commits (m and --author) on a 10,000-commit history.
// A lane to a parent the filter hides would stay open to the bottom of the
// list, one more per merge, so the rows would grow wider with every page.
func TestLogGraphFilteredTenThousandCommits(t *testing.T) {
	largeRepo(t, 10000)
	for _, f := range []LogFilter{
		{Graph: true, Merges: OnlyMerges},
		{Graph: true, Merges: NoMerges},
		{Graph: true, Author: "Synthetic", Since: "2000-01-01"},
	} {
		var b graph.Builder
		total, widest := 0, 0
		for {
			commits, err := GetLogPage(total, 500, f)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range commits {
				r := b.Next(graph.Commit{Hash: c.Hash, Parents: c.ListedParents()})
				widest = max(widest, r.Lanes())
			}
			total += len(commits)
			if len(commits) < 500 {
				break
			}
		}
		if total == 0 {
			t.Fatalf("%+v listed nothing", f)
		}
		if b.Width() != 0 || widest > 40 {
			t.Errorf("%+v: %d commits, widest row %d lanes, %d still open at the end; lanes to hidden commits must not open", f, total, widest, b.Width())
		}
	}
}

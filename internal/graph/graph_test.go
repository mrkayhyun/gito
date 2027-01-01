package graph

import (
	"strings"
	"testing"
)

// c builds a commit from its hash and parent hashes.
func c(hash string, parents ...string) Commit { return Commit{Hash: hash, Parents: parents} }

// render runs commits through a fresh Builder and renders every row with no
// lane limit, trimming the right padding so expectations stay readable.
func render(commits ...Commit) []string {
	var b Builder
	out := make([]string, 0, len(commits))
	for _, cm := range commits {
		out = append(out, strings.TrimRight(b.Next(cm).Render(0, "●"), " "))
	}
	return out
}

func assertRows(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("graph rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestLinearHistoryStaysInOneLane(t *testing.T) {
	assertRows(t, render(c("C", "B"), c("B", "A"), c("A")), []string{"●", "●", "●"})
}

func TestBranchAndMerge(t *testing.T) {
	// M merges F (feature) into B (main); both forked from A.
	got := render(c("M", "B", "F"), c("B", "A"), c("F", "A"), c("A"))
	assertRows(t, got, []string{
		"●─┐",
		"● │",
		"│ ●",
		"●─┘",
	})
}

func TestRowColumnsAndLanes(t *testing.T) {
	var b Builder
	rows := []Row{b.Next(c("M", "B", "F")), b.Next(c("B", "A")), b.Next(c("F", "A")), b.Next(c("A"))}
	wantCol := []int{0, 0, 1, 0}
	wantLanes := []int{2, 2, 2, 2}
	for i, r := range rows {
		if r.Col != wantCol[i] || r.Lanes() != wantLanes[i] {
			t.Errorf("row %d: col %d lanes %d, want col %d lanes %d", i, r.Col, r.Lanes(), wantCol[i], wantLanes[i])
		}
	}
	if n := b.Width(); n != 0 {
		t.Errorf("after the root every lane is closed, got %d open", n)
	}
}

func TestTwoBranchTipsForkFromOneCommit(t *testing.T) {
	// Two unmerged branches (X and Y) fork from A; the fork closes at A.
	got := render(c("X", "A"), c("Y", "A"), c("A"))
	assertRows(t, got, []string{
		"●",
		"│ ●",
		"●─┘",
	})
}

func TestOctopusMerge(t *testing.T) {
	got := render(c("O", "A", "B", "C"), c("A", "R"), c("B", "R"), c("C", "R"), c("R"))
	assertRows(t, got, []string{
		"●─┬─┐",
		"● │ │",
		"│ ● │",
		"│ │ ●",
		"●─┴─┘",
	})
}

func TestMergeIntoExistingLaneToTheLeft(t *testing.T) {
	// T is a branch tip whose parent X is also M's second parent, so M's merge
	// line joins T's lane instead of opening a new one.
	got := render(c("T", "X"), c("M", "B", "X"), c("B", "X"), c("X"))
	assertRows(t, got, []string{
		"●",
		"├─●",
		"│ ●",
		"●─┘",
	})
}

func TestMergeLineCrossesAPassingLane(t *testing.T) {
	// Lane 1 (Q) passes straight down while M's second parent, already
	// expected by lane 2, is joined from lane 0.
	got := render(c("T", "Z"), c("Q", "Y"), c("M", "P", "Z"), c("P", "Y"), c("Y", "Z"), c("Z"))
	assertRows(t, got, []string{
		"●",
		"│ ●",
		"├─┼─●",
		"│ │ ●",
		"│ ●─┘",
		"●─┘",
	})
}

func TestFreedLaneIsNotReusedInTheSameRow(t *testing.T) {
	// At M, lane 1 ends (it also waited for M) while M opens a lane for its
	// second parent. Reusing lane 1 would read as a line passing through.
	got := render(c("M2", "M"), c("K", "M"), c("M", "P", "Q"), c("P"), c("Q"))
	assertRows(t, got, []string{
		"●",
		"│ ●",
		"●─┴─┐",
		"●   │",
		"    ●",
	})
}

func TestNewLaneFillsAGapBeforeAppending(t *testing.T) {
	// X closes lane 1 while lane 2 is still open; the next branch tip D takes
	// the free lane 1 instead of opening lane 3.
	var b Builder
	commits := []Commit{c("A", "R"), c("B", "X"), c("C", "R"), c("X"), c("D", "R"), c("R")}
	var got []string
	var cols []int
	for _, cm := range commits {
		r := b.Next(cm)
		got = append(got, strings.TrimRight(r.Render(0, "●"), " "))
		cols = append(cols, r.Col)
	}
	assertRows(t, got, []string{
		"●",
		"│ ●",
		"│ │ ●",
		"│ ● │",
		"│ ● │",
		"●─┴─┘",
	})
	if cols[4] != 1 {
		t.Errorf("D went to lane %d, want the free lane 1", cols[4])
	}
}

func TestUnrelatedRootsAndParentlessCommits(t *testing.T) {
	// An orphan branch: two separate histories in one repository.
	got := render(c("A2", "A1"), c("B2", "B1"), c("A1"), c("B1"))
	assertRows(t, got, []string{
		"●",
		"│ ●",
		"● │",
		"  ●",
	})
}

func TestNarrowRenderClipsLanes(t *testing.T) {
	var b Builder
	var rows []Row
	// Five unmerged branch tips off one root, then the root.
	for _, h := range []string{"a", "b", "c", "d", "e"} {
		rows = append(rows, b.Next(c(h, "R")))
	}
	rows = append(rows, b.Next(c("R")))

	// With 3 visible lanes every row fits in 2*3-1 = 5 cells, and the node of
	// a commit beyond the limit is drawn in the last visible lane.
	for i, r := range rows {
		s := r.Render(3, "●")
		if w := len([]rune(s)); w > 5 || w != r.Pad(3) {
			t.Errorf("row %d = %q: %d cells, want Pad(3) = %d <= 5", i, s, w, r.Pad(3))
		}
		if !strings.Contains(s, "●") {
			t.Errorf("row %d = %q hides its commit", i, s)
		}
	}
	if got := rows[4].Render(3, "●"); got != "│ │ ●" {
		t.Errorf("commit in lane 4 with 3 lanes = %q, want %q", got, "│ │ ●")
	}
	// A commit inside the visible lanes marks the hidden ones with an ellipsis.
	if got := rows[5].Render(3, "●"); got != "●─┴─…" {
		t.Errorf("root with hidden lanes = %q, want %q", got, "●─┴─…")
	}
	// No limit, or a limit wider than the row, draws everything.
	if got := rows[5].Render(0, "●"); got != "●─┴─┴─┴─┘" {
		t.Errorf("unclipped root = %q", got)
	}
	if got := rows[5].Render(1, "●"); got != "●" {
		t.Errorf("one lane = %q, want the node only", got)
	}
}

func TestRenderCustomNodeAndWidth(t *testing.T) {
	var b Builder
	r := b.Next(c("M", "A", "B"))
	if got := r.Render(0, "◉"); got != "◉─┐" {
		t.Errorf("custom node glyph: %q", got)
	}
	if got := r.Pad(0); got != 3 {
		t.Errorf("Pad = %d, want 3 cells", got)
	}
	if got := r.Pad(1); got != 1 {
		t.Errorf("Pad(1) = %d, want 1", got)
	}
}

func TestDuplicateParentIsIgnored(t *testing.T) {
	// A malformed merge listing the same parent twice must not open a lane
	// that never closes.
	var b Builder
	b.Next(c("M", "A", "A"))
	b.Next(c("A"))
	if n := b.Width(); n != 0 {
		t.Errorf("open lanes = %d, want 0", n)
	}
}

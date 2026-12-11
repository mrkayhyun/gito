package git

import (
	"errors"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string, size int) []Segment {
	t.Helper()
	segs, err := ParseConflicts([]byte(s), size)
	if err != nil {
		t.Fatalf("ParseConflicts: %v", err)
	}
	return segs
}

func hunks(segs []Segment) []*ConflictHunk {
	var hs []*ConflictHunk
	for _, s := range segs {
		if s.Hunk != nil {
			hs = append(hs, s.Hunk)
		}
	}
	return hs
}

func TestParseConflictsSingle(t *testing.T) {
	in := "a\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> feat\nz\n"
	segs := mustParse(t, in, 7)
	if len(segs) != 3 {
		t.Fatalf("segments = %d", len(segs))
	}
	h := segs[1].Hunk
	if h == nil || string(h.Ours[0]) != "ours\n" || string(h.Theirs[0]) != "theirs\n" {
		t.Fatalf("bad hunk: %+v", h)
	}
	if h.OursLabel != "HEAD" || h.TheirsLabel != "feat" || h.StartLine != 2 || h.EndLine != 6 {
		t.Errorf("labels/lines: %+v", h)
	}
	if string(Render(segs)) != in {
		t.Errorf("unresolved render changed content")
	}
}

func TestParseConflictsMultipleAndResolve(t *testing.T) {
	in := "<<<<<<< a\n1\n=======\n2\n>>>>>>> b\nmid\n<<<<<<< a\n3\n=======\n4\n>>>>>>> b\n"
	segs := mustParse(t, in, 7)
	hs := hunks(segs)
	if len(hs) != 2 {
		t.Fatalf("hunks = %d", len(hs))
	}
	hs[0].Choice = Ours
	hs[1].Choice = Theirs
	got, err := RenderResolved(segs)
	if err != nil || string(got) != "1\nmid\n4\n" {
		t.Errorf("got %q err %v", got, err)
	}
}

func TestParseConflictsDiff3(t *testing.T) {
	in := "<<<<<<< HEAD\no\n||||||| base\nb\n=======\nt\n>>>>>>> x\n"
	h := hunks(mustParse(t, in, 7))[0]
	if len(h.Base) != 1 || string(h.Base[0]) != "b\n" || len(h.Ours) != 1 || len(h.Theirs) != 1 {
		t.Errorf("hunk: %+v", h)
	}
}

func TestParseConflictsCRLFRoundTrip(t *testing.T) {
	in := "a\r\n<<<<<<< HEAD\r\nours\r\n=======\r\ntheirs\r\n>>>>>>> br\r\nz\r\n"
	segs := mustParse(t, in, 7)
	if string(Render(segs)) != in {
		t.Errorf("unresolved CRLF round trip differs")
	}
	h := hunks(segs)[0]
	if h.OursLabel != "HEAD" || h.TheirsLabel != "br" {
		t.Errorf("labels: %q %q", h.OursLabel, h.TheirsLabel)
	}
	h.Choice = Both
	got, err := RenderResolved(segs)
	if err != nil || string(got) != "a\r\nours\r\ntheirs\r\nz\r\n" {
		t.Errorf("got %q err %v", got, err)
	}
}

func TestParseConflictsErrors(t *testing.T) {
	cases := map[string]string{
		"unclosed":     "<<<<<<< a\nx\n=======\ny\n",
		"no separator": "<<<<<<< a\nx\n>>>>>>> b\n",
		"stray close":  "x\n>>>>>>> b\n",
		"nested":       "<<<<<<< a\n<<<<<<< c\n=======\n>>>>>>> d\n=======\n>>>>>>> b\n",
		"double sep":   "<<<<<<< a\n=======\n=======\n>>>>>>> b\n",
		"base after =": "<<<<<<< a\n=======\n||||||| x\n>>>>>>> b\n",
	}
	for name, in := range cases {
		if _, err := ParseConflicts([]byte(in), 7); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestParseConflictsMarkerSize(t *testing.T) {
	in := "<<<<<<<<< a\nx\n=========\ny\n>>>>>>>>> b\n"
	if len(hunks(mustParse(t, in, 9))) != 1 {
		t.Errorf("size 9 should parse")
	}
	// With size 7 the 9-char markers are not markers at all.
	segs := mustParse(t, in, 7)
	if len(hunks(segs)) != 0 || HasMarkers([]byte(in), 7) {
		t.Errorf("size 7 must ignore 9-char markers")
	}
	if !HasMarkers([]byte(in), 9) {
		t.Errorf("HasMarkers size 9")
	}
}

func TestParseConflictsEmptySidesAndNoTrailingNewline(t *testing.T) {
	in := "<<<<<<< HEAD\n=======\nt\n>>>>>>> b"
	segs := mustParse(t, in, 7)
	h := hunks(segs)[0]
	if len(h.Ours) != 0 || len(h.Theirs) != 1 {
		t.Fatalf("hunk: %+v", h)
	}
	if string(Render(segs)) != in {
		t.Errorf("round trip differs")
	}
	h.Choice = Ours
	got, err := RenderResolved(segs)
	if err != nil || len(got) != 0 {
		t.Errorf("got %q err %v", got, err)
	}
	h.Choice = Theirs
	got, _ = RenderResolved(segs)
	if string(got) != "t\n" {
		t.Errorf("got %q", got)
	}
}

func TestRenderResolvedUnresolved(t *testing.T) {
	segs := mustParse(t, "<<<<<<< a\nx\n=======\ny\n>>>>>>> b\n", 7)
	_, err := RenderResolved(segs)
	if !errors.Is(err, ErrUnresolved) {
		t.Errorf("err = %v", err)
	}
}

func TestBothOrdering(t *testing.T) {
	segs := mustParse(t, "<<<<<<< a\nOURS\n=======\nTHEIRS\n>>>>>>> b\n", 7)
	hunks(segs)[0].Choice = Both
	got, _ := RenderResolved(segs)
	if !strings.HasPrefix(string(got), "OURS") || string(got) != "OURS\nTHEIRS\n" {
		t.Errorf("got %q", got)
	}
}

func TestParseConflictsPlainSeparatorIgnored(t *testing.T) {
	in := "Title\n=======\ntext\n"
	segs := mustParse(t, in, 7)
	if len(segs) != 1 || segs[0].Hunk != nil || string(Render(segs)) != in {
		t.Errorf("segs: %+v", segs)
	}
}

func TestConflictMarkerSizeDefault(t *testing.T) {
	if n := ConflictMarkerSize("definitely/not/a/file.txt"); n != 7 {
		t.Errorf("size = %d", n)
	}
}

package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// DefaultConflictMarkerSize is git's default marker length.
const DefaultConflictMarkerSize = 7

// Choice is the resolution picked for a conflict hunk.
type Choice int

const (
	Unresolved Choice = iota
	Ours
	Theirs
	Both // ours followed by theirs (stage 2 then stage 3)
)

// ConflictHunk is one <<<<<<< ... >>>>>>> region. Side slices hold whole lines
// with their original line endings preserved.
type ConflictHunk struct {
	Ours, Base, Theirs     [][]byte
	OursLabel, TheirsLabel string
	StartLine, EndLine     int // 1-based line numbers of the opening and closing markers
	Choice                 Choice

	// Raw marker lines are kept so an unresolved hunk can be rendered unchanged.
	raw []byte
}

// Segment is either plain text (Hunk == nil) or a conflict hunk.
type Segment struct {
	Text []byte
	Hunk *ConflictHunk
}

// ConflictMarkerSize returns the conflict-marker-size attribute for path,
// defaulting to 7 when unset or unparsable.
func ConflictMarkerSize(path string) int {
	out, err := exec.Command("git", "check-attr", "conflict-marker-size", "--", path).Output()
	if err != nil {
		return DefaultConflictMarkerSize
	}
	s := strings.TrimSpace(string(out))
	i := strings.LastIndex(s, ": ")
	if i < 0 {
		return DefaultConflictMarkerSize
	}
	n, err := strconv.Atoi(strings.TrimSpace(s[i+2:]))
	if err != nil || n < 1 {
		return DefaultConflictMarkerSize
	}
	return n
}

func splitLines(b []byte) [][]byte {
	var lines [][]byte
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			lines = append(lines, b)
			break
		}
		lines = append(lines, b[:i+1])
		b = b[i+1:]
	}
	return lines
}

// markerLabel reports whether line is a marker of kind c with exactly size
// characters, followed by a space or end of line. It returns the label.
func markerLabel(line []byte, c byte, size int) (string, bool) {
	if len(line) < size {
		return "", false
	}
	for i := 0; i < size; i++ {
		if line[i] != c {
			return "", false
		}
	}
	rest := line[size:]
	if len(rest) > 0 && rest[0] != ' ' && rest[0] != '\n' && rest[0] != '\r' {
		return "", false
	}
	if len(rest) > 0 && rest[0] == '\r' && !(len(rest) == 2 && rest[1] == '\n') && len(rest) != 1 {
		return "", false
	}
	return strings.TrimSpace(string(rest)), true
}

// HasMarkers reports whether content contains a conflict opening or closing
// marker line for the given marker size.
func HasMarkers(content []byte, markerSize int) bool {
	for _, l := range splitLines(content) {
		if _, ok := markerLabel(l, '<', markerSize); ok {
			return true
		}
		if _, ok := markerLabel(l, '>', markerSize); ok {
			return true
		}
	}
	return false
}

type parseState int

const (
	stPlain parseState = iota
	stOurs
	stBase
	stTheirs
)

// ParseConflicts splits content into plain and conflict segments. Unmatched or
// nested markers return an error; nothing is guessed.
func ParseConflicts(content []byte, markerSize int) ([]Segment, error) {
	if markerSize < 1 {
		markerSize = DefaultConflictMarkerSize
	}
	var segs []Segment
	var plain []byte
	var h *ConflictHunk
	state := stPlain

	flushPlain := func() {
		if len(plain) > 0 {
			segs = append(segs, Segment{Text: plain})
			plain = nil
		}
	}

	for n, line := range splitLines(content) {
		ln := n + 1
		if state == stPlain {
			if label, ok := markerLabel(line, '<', markerSize); ok {
				flushPlain()
				h = &ConflictHunk{OursLabel: label, StartLine: ln}
				h.raw = append(h.raw, line...)
				state = stOurs
				continue
			}
			if _, ok := markerLabel(line, '>', markerSize); ok {
				return nil, fmt.Errorf("line %d: closing marker without opening marker", ln)
			}
			plain = append(plain, line...)
			continue
		}

		h.raw = append(h.raw, line...)
		if _, ok := markerLabel(line, '<', markerSize); ok {
			return nil, fmt.Errorf("line %d: nested conflict marker (hunk opened at line %d)", ln, h.StartLine)
		}
		if _, ok := markerLabel(line, '|', markerSize); ok {
			if state != stOurs {
				return nil, fmt.Errorf("line %d: unexpected base marker", ln)
			}
			state = stBase
			continue
		}
		if _, ok := markerLabel(line, '=', markerSize); ok {
			if state != stOurs && state != stBase {
				return nil, fmt.Errorf("line %d: duplicate separator marker", ln)
			}
			state = stTheirs
			continue
		}
		if label, ok := markerLabel(line, '>', markerSize); ok {
			if state != stTheirs {
				return nil, fmt.Errorf("line %d: closing marker before separator", ln)
			}
			h.TheirsLabel = label
			h.EndLine = ln
			segs = append(segs, Segment{Hunk: h})
			h = nil
			state = stPlain
			continue
		}
		switch state {
		case stOurs:
			h.Ours = append(h.Ours, line)
		case stBase:
			h.Base = append(h.Base, line)
		case stTheirs:
			h.Theirs = append(h.Theirs, line)
		}
	}
	if state != stPlain {
		return nil, fmt.Errorf("conflict opened at line %d is never closed", h.StartLine)
	}
	flushPlain()
	return segs, nil
}

// ErrUnresolved is returned by RenderResolved when a hunk has no choice.
var ErrUnresolved = errors.New("unresolved conflict hunk")

// RenderResolved substitutes every hunk by its Choice and returns the bytes.
// It fails if any hunk is Unresolved.
func RenderResolved(segs []Segment) ([]byte, error) {
	var out []byte
	for _, s := range segs {
		if s.Hunk == nil {
			out = append(out, s.Text...)
			continue
		}
		var sides [][][]byte
		switch s.Hunk.Choice {
		case Ours:
			sides = [][][]byte{s.Hunk.Ours}
		case Theirs:
			sides = [][][]byte{s.Hunk.Theirs}
		case Both:
			sides = [][][]byte{s.Hunk.Ours, s.Hunk.Theirs}
		default:
			return nil, fmt.Errorf("%w at line %d", ErrUnresolved, s.Hunk.StartLine)
		}
		for _, side := range sides {
			for _, l := range side {
				out = append(out, l...)
			}
		}
	}
	return out, nil
}

// Render reproduces the file with unresolved hunks left as their original
// marker text, so Render(ParseConflicts(x)) == x when nothing is resolved.
func Render(segs []Segment) []byte {
	var out []byte
	for _, s := range segs {
		switch {
		case s.Hunk == nil:
			out = append(out, s.Text...)
		case s.Hunk.Choice == Unresolved:
			out = append(out, s.Hunk.raw...)
		default:
			b, _ := RenderResolved([]Segment{s})
			out = append(out, b...)
		}
	}
	return out
}

// Package termsafe removes terminal control sequences from text before it is
// written to the terminal. Repository content (commit messages, author names,
// branch names, file contents in diffs) is attacker controlled in a cloned
// repository, and an escape sequence in it could rewrite the screen, change
// the window title, or write to the clipboard through OSC 52.
package termsafe

import (
	"strings"
	"unicode/utf8"
)

// Strip removes every escape sequence and every control character except tab
// and newline. Invalid UTF-8 bytes are kept as they are.
func Strip(s string) string { return clean(s, false) }

// KeepSGR is Strip but keeps SGR color and style sequences (ESC [ params m),
// so colored git output (--color=always) and lipgloss styling still render.
// Every other sequence, including OSC, DCS, cursor movement and private
// modes, is removed. It is idempotent.
func KeepSGR(s string) string { return clean(s, true) }

func clean(s string, keepSGR bool) string {
	if isPlain(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c == 0x1b {
			end, sgr := skipEscape(s, i)
			if keepSGR && sgr {
				b.WriteString(s[i:end])
			}
			i = end
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteByte(c)
			i++
			continue
		}
		i += size
		if r == '\t' || r == '\n' {
			b.WriteRune(r)
			continue
		}
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isPlain reports whether s has no ESC, no C0 control other than tab and
// newline, no DEL and no C1 control (U+0080-U+009F, encoded as C2 80-9F).
func isPlain(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\t' || c == '\n':
		case c < 0x20 || c == 0x7f:
			return false
		case c == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f:
			return false
		}
	}
	return true
}

// skipEscape returns the index after the escape sequence that starts at s[i]
// (an ESC byte), and whether the sequence is a plain SGR (ESC [ [0-9;:]* m).
// An unterminated sequence runs to the end of s.
func skipEscape(s string, i int) (int, bool) {
	i++ // ESC
	if i >= len(s) {
		return i, false
	}
	switch s[i] {
	case '[': // CSI: parameter bytes 0x30-0x3f, intermediates 0x20-0x2f, final 0x40-0x7e
		i++
		sgr := true
		for i < len(s) {
			c := s[i]
			i++
			if c >= 0x40 && c <= 0x7e {
				return i, sgr && c == 'm'
			}
			if !(c >= '0' && c <= '9') && c != ';' && c != ':' {
				sgr = false
			}
		}
		return i, false
	case ']', 'P', 'X', '^', '_': // OSC, DCS, SOS, PM, APC: until BEL or ST
		i++
		for i < len(s) {
			if s[i] == 0x07 {
				return i + 1, false
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2, false
			}
			i++
		}
		return i, false
	}
	return i + 1, false // two-byte sequence such as ESC 7
}

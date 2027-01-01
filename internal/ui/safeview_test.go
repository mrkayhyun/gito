package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
)

// A commit subject from a hostile repository must not reach the terminal
// with its escape sequences: OSC 52 writes the clipboard, ESC [2J clears
// the screen. Color from lipgloss must survive.
func TestSafeModelStripsEscapesFromRepositoryContent(t *testing.T) {
	evil := "fix\x1b]52;c;cm0gLXJmIH4=\x07 bug\x1b[2J\x1b]0;pwned\x07"
	m := newLogModel([]git.CommitEntry{{Hash: strings.Repeat("a", 40), Short: "aaaaaaa", Date: "2026-01-01"}})
	// The log also cleans what it loads; set the payload past that so this
	// test still covers the output filter on its own.
	m.commits[0].Subject, m.commits[0].Author = evil, "x\x1b[8m"
	m.width, m.height = 120, 20
	if raw := m.View(); !strings.Contains(raw, "\x1b]52") {
		t.Fatalf("test setup: the raw view should contain the payload: %q", raw)
	}
	got := safeModel{m}.View()
	for _, bad := range []string{"\x1b]", "\x1b[2J", "\x07"} {
		if strings.Contains(got, bad) {
			t.Errorf("filtered view still contains %q: %q", bad, got)
		}
	}
	if !strings.Contains(got, "fix bug") {
		t.Errorf("subject text lost: %q", got)
	}
}

func TestSafeModelUpdateKeepsWrapping(t *testing.T) {
	var m tea.Model = safeModel{newLogModel(nil)}
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	w, ok := m.(safeModel)
	if !ok {
		t.Fatalf("Update returned %T, want safeModel", m)
	}
	if lm, ok := w.Model.(logModel); !ok || lm.width != 80 {
		t.Fatalf("inner model not updated: %#v", w.Model)
	}
}

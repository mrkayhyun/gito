package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// diffUndoWtIsQuit reports whether cmd, when run, yields tea.QuitMsg.
func diffUndoWtIsQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func newDiffPickModel() diffModel {
	return diffModel{refs: []string{"main", "dev", "v1.0.0"}}
}

func TestDiffPickNavigationClamps(t *testing.T) {
	m := newDiffPickModel()

	u, _ := m.Update(keyMsg("k"))
	m = u.(diffModel)
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 after 'k' at top", m.cursor)
	}

	for i := 0; i < 5; i++ {
		u, _ = m.Update(keyMsg("j"))
		m = u.(diffModel)
	}
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2 after clamped 'j'", m.cursor)
	}

	u, _ = m.Update(keyMsg("k"))
	m = u.(diffModel)
	if m.cursor != 1 {
		t.Errorf("cursor = %d, want 1 after 'k'", m.cursor)
	}
}

func TestDiffSelectBaseThenEscStepsBack(t *testing.T) {
	m := newDiffPickModel()

	u, cmd := m.Update(enterKey())
	m = u.(diffModel)
	if m.base != "main" {
		t.Errorf("base = %q, want %q", m.base, "main")
	}
	if cmd != nil {
		t.Errorf("selecting base should not return a command")
	}
	if !strings.Contains(m.View(), "base: ") {
		t.Errorf("View should show the selected base, got %q", m.View())
	}

	u, cmd = m.Update(escKey())
	m = u.(diffModel)
	if m.base != "" {
		t.Errorf("esc should clear base, got %q", m.base)
	}
	if diffUndoWtIsQuit(cmd) {
		t.Errorf("esc with a base selected should step back, not quit")
	}
}

func TestDiffSameRefShowsError(t *testing.T) {
	m := newDiffPickModel()

	u, _ := m.Update(enterKey()) // base = main
	m = u.(diffModel)
	u, cmd := m.Update(enterKey()) // target = main
	m = u.(diffModel)

	if cmd != nil {
		t.Errorf("same base and target should not start a diff")
	}
	if m.errMsg != i18n.T("diff.same") {
		t.Errorf("errMsg = %q, want %q", m.errMsg, i18n.T("diff.same"))
	}
	if m.pane != diffPanePick {
		t.Errorf("pane should stay on the picker")
	}
	if !strings.Contains(m.View(), "! "+m.errMsg) {
		t.Errorf("View should display the error")
	}
}

func TestDiffQuitKeysOnPicker(t *testing.T) {
	for _, k := range []tea.KeyMsg{keyMsg("q"), escKey(), ctrlCKey()} {
		_, cmd := newDiffPickModel().Update(k)
		if !diffUndoWtIsQuit(cmd) {
			t.Errorf("key %q should quit from the picker", k.String())
		}
	}
}

func TestDiffEnterWithNoRefsIsNoop(t *testing.T) {
	m := diffModel{}
	u, cmd := m.Update(enterKey())
	if cmd != nil {
		t.Errorf("enter with no refs should return no command")
	}
	if u.(diffModel).base != "" {
		t.Errorf("base should remain empty")
	}
	if !strings.Contains(m.View(), i18n.T("diff.no_refs")) {
		t.Errorf("View should show the no-refs message")
	}
}

func TestDiffContentMsgFillsViewport(t *testing.T) {
	m := diffModel{pane: diffPaneView, base: "main", target: "dev", width: 80, height: 24}

	u, _ := m.Update(diffContentMsg{content: "Error: boom"})
	m = u.(diffModel)
	if !m.vpReady {
		t.Fatalf("vpReady should be true after diffContentMsg")
	}
	if !strings.Contains(m.View(), "Error: boom") {
		t.Errorf("View should display diff content/error text, got %q", m.View())
	}
}

func TestDiffViewPaneLoadingAndBack(t *testing.T) {
	m := diffModel{pane: diffPaneView, base: "main", target: "dev"}
	if !strings.Contains(m.View(), i18n.T("common.loading")) {
		t.Errorf("View should show loading before content arrives")
	}

	u, cmd := m.Update(keyMsg("q"))
	m = u.(diffModel)
	if m.pane != diffPanePick {
		t.Errorf("q in view pane should return to picker")
	}
	if m.base != "" || m.target != "" || m.vpReady {
		t.Errorf("q in view pane should reset selection state")
	}
	if diffUndoWtIsQuit(cmd) {
		t.Errorf("q in view pane should not quit the program")
	}
}

func TestDiffWindowSizeResizesViewport(t *testing.T) {
	m := diffModel{pane: diffPaneView, width: 80, height: 24}
	u, _ := m.Update(diffContentMsg{content: "x"})
	m = u.(diffModel)

	u, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = u.(diffModel)
	if m.vp.Width != 100 || m.vp.Height != 26 {
		t.Errorf("viewport = %dx%d, want 100x26", m.vp.Width, m.vp.Height)
	}
}

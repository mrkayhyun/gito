package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// conflictMaxLines caps how many lines of each side are drawn per hunk.
const conflictMaxLines = 8

type conflictPane int

const (
	conflictPaneFiles conflictPane = iota
	conflictPaneHunks
)

// conflictFileView is the display state of one unmerged file.
type conflictFileView struct {
	file   git.ConflictFile
	hunks  []*git.ConflictHunk
	manual string // non-empty: reason the hunks cannot be shown
}

// conflictModel is the read-only conflict screen: a file list plus the
// hunks of the selected file, labelled by what each side means for the
// current operation.
type conflictModel struct {
	state git.ConflictState
	files []conflictFileView
	pane  conflictPane

	cursor int // selected file
	hunk   int // selected hunk of the selected file

	width, height int
}

// newConflictModel builds the model. load reads the hunks of one file; it is a
// parameter so tests do not need a real conflicted repository.
func newConflictModel(state git.ConflictState, load func(path string) ([]*git.ConflictHunk, error)) conflictModel {
	m := conflictModel{state: state}
	for _, f := range state.Files {
		v := conflictFileView{file: f}
		switch {
		case f.Binary:
			v.manual = i18n.T("conflict.manual_binary")
		case f.Kind != git.BothModified && f.Kind != git.BothAdded:
			v.manual = i18n.T("conflict.manual_nomarkers")
		default:
			hunks, err := load(f.Path)
			switch {
			case errors.Is(err, git.ErrManualConflict):
				v.manual = i18n.T("conflict.manual_unparsable")
			case err != nil:
				v.manual = err.Error()
			case len(hunks) == 0:
				v.manual = i18n.T("conflict.manual_nomarkers")
			default:
				v.hunks = hunks
			}
		}
		m.files = append(m.files, v)
	}
	return m
}

func (m conflictModel) Init() tea.Cmd { return nil }

func (m conflictModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	return m, nil
}

func (m conflictModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit
	case "tab":
		if m.pane == conflictPaneFiles {
			m.pane = conflictPaneHunks
		} else {
			m.pane = conflictPaneFiles
		}
	case "up", "k":
		if m.pane == conflictPaneHunks {
			m = m.moveHunk(-1)
		} else {
			m = m.moveFile(-1)
		}
	case "down", "j":
		if m.pane == conflictPaneHunks {
			m = m.moveHunk(1)
		} else {
			m = m.moveFile(1)
		}
	case "n":
		m = m.moveHunk(1)
	case "p":
		m = m.moveHunk(-1)
	}
	return m, nil
}

func (m conflictModel) moveFile(d int) conflictModel {
	n := m.cursor + d
	if n >= 0 && n < len(m.files) {
		m.cursor = n
		m.hunk = 0
	}
	return m
}

func (m conflictModel) moveHunk(d int) conflictModel {
	if m.cursor >= len(m.files) {
		return m
	}
	n := m.hunk + d
	if n >= 0 && n < len(m.files[m.cursor].hunks) {
		m.hunk = n
	}
	return m
}

func conflictSideLabel(id string) string {
	if id == "" {
		return ""
	}
	return i18n.T("conflict.side." + id)
}

func (m conflictModel) View() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render(i18n.T("conflict.title")))
	sb.WriteString(style.Dimmed.Render("  "+m.opLine()) + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("conflict.hint")) + "\n\n")

	for i, f := range m.files {
		mark, st := "✗", style.Failure
		if f.manual != "" {
			mark = "!"
		}
		row := st.Render(mark) + " " + f.file.Path +
			style.Dimmed.Render("  "+i18n.T("conflict.kind."+f.file.Kind.String()))
		if len(f.hunks) > 0 {
			row += style.Dimmed.Render(fmt.Sprintf("  (%d)", len(f.hunks)))
		}
		if i == m.cursor {
			sb.WriteString(cursorGlyp.Render("▶") + " " + row + "\n")
		} else {
			sb.WriteString("  " + row + "\n")
		}
	}
	sb.WriteString("\n")

	if m.cursor < len(m.files) {
		sb.WriteString(m.viewDetail(m.files[m.cursor]))
	}
	return sb.String()
}

func (m conflictModel) opLine() string {
	line := i18n.T("conflict.op." + m.state.Op.String())
	if p := m.state.Progress; p.Total > 0 {
		line += fmt.Sprintf(" %d/%d", p.Current, p.Total)
	}
	return line
}

func (m conflictModel) viewDetail(f conflictFileView) string {
	var sb strings.Builder
	if f.manual != "" {
		sb.WriteString(style.Label.Render(f.file.Path) + "\n")
		sb.WriteString(style.Dimmed.Render(f.manual) + "\n")
		return sb.String()
	}
	if m.hunk >= len(f.hunks) {
		return ""
	}
	h := f.hunks[m.hunk]
	oursID, theirsID := git.SideLabels(m.state.Op)
	sb.WriteString(style.Label.Render(fmt.Sprintf("%s  %s %d/%d",
		f.file.Path, i18n.T("conflict.hunk"), m.hunk+1, len(f.hunks))) + "\n\n")
	sb.WriteString(conflictSide(conflictSideLabel(oursID), h.OursLabel, h.Ours))
	if len(h.Base) > 0 {
		sb.WriteString(conflictSide(i18n.T("conflict.side.common"), "", h.Base))
	}
	sb.WriteString(conflictSide(conflictSideLabel(theirsID), h.TheirsLabel, h.Theirs))
	return sb.String()
}

// conflictSide renders one side of a hunk: a heading and up to
// conflictMaxLines lines with line endings stripped.
func conflictSide(label, marker string, lines [][]byte) string {
	var sb strings.Builder
	head := label
	if marker != "" {
		head += " (" + marker + ")"
	}
	sb.WriteString(style.Success.Render(head) + "\n")
	if len(lines) == 0 {
		sb.WriteString(style.Dimmed.Render("  "+i18n.T("conflict.empty_side")) + "\n")
	}
	for i, l := range lines {
		if i == conflictMaxLines {
			sb.WriteString(style.Dimmed.Render(fmt.Sprintf("  … +%d", len(lines)-i)) + "\n")
			break
		}
		sb.WriteString("  " + strings.TrimRight(string(l), "\r\n") + "\n")
	}
	sb.WriteString("\n")
	return sb.String()
}

// RunConflict opens the read-only conflict screen.
func RunConflict() {
	state, err := git.GetConflictState()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if state.Op == git.OpNone && len(state.Files) == 0 {
		fmt.Println(i18n.T("conflict.none"))
		return
	}
	if len(state.Files) == 0 {
		fmt.Println(i18n.T("conflict.no_files"))
		return
	}
	m := newConflictModel(state, git.LoadConflictHunks)
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

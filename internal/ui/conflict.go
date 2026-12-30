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
	"github.com/mrkayhyun/gito/internal/termsafe"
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

// conflictConfirm is the pending confirmation, if any.
type conflictConfirm int

const (
	conflictConfirmNone conflictConfirm = iota
	conflictConfirmContinue
	conflictConfirmAbort
	conflictConfirmOurs
	conflictConfirmTheirs
	conflictConfirmDelete
)

// conflictOps is every git side effect the screen performs. It is a struct of
// functions so tests can drive the model without a conflicted repository.
type conflictOps struct {
	load           func(path string) ([]*git.ConflictHunk, error)
	state          func() (git.ConflictState, error)
	backup         func() (string, error)
	resolveHunks   func(path string, choices []git.Choice) error
	resolveSide    func(path string, side git.Choice) error
	resolveDeleted func(path string, keep bool) error
	cont           func(op git.Operation) error
	abort          func(op git.Operation) error
}

func gitConflictOps() conflictOps {
	return conflictOps{
		load:           git.LoadConflictHunks,
		state:          git.GetConflictState,
		backup:         git.CreateConflictBackupRef,
		resolveHunks:   git.ResolveFileHunks,
		resolveSide:    git.ResolveFileSide,
		resolveDeleted: git.ResolveDeleted,
		cont:           git.ContinueOperation,
		abort:          git.AbortOperation,
	}
}

// conflictModel is the conflict screen: a file list plus the hunks of the
// selected file, labelled by what each side means for the current operation.
// Hunks are resolved in memory and written only on an explicit write.
type conflictModel struct {
	state git.ConflictState
	files []conflictFileView
	pane  conflictPane
	ops   conflictOps

	cursor int // selected file
	hunk   int // selected hunk of the selected file

	confirm conflictConfirm
	busy    bool
	backup  string // backup ref created before the first change
	info    string
	errMsg  string
	// finished is set when the operation ended (continued or aborted) and the
	// screen is about to quit.
	finished string

	width, height int
}

// conflictResultMsg reports the outcome of a git action run off the UI loop.
type conflictResultMsg struct {
	err      error
	state    git.ConflictState
	backup   string
	info     string
	finished string
}

// newConflictModel builds the model. ops.load reads the hunks of one file; it
// is a parameter so tests do not need a real conflicted repository.
func newConflictModel(state git.ConflictState, ops conflictOps) conflictModel {
	m := conflictModel{ops: ops}
	m.setState(state)
	return m
}

// setState rebuilds the file views from state and clamps the cursor.
func (m *conflictModel) setState(state git.ConflictState) {
	load := m.ops.load
	// Keep unwritten choices of files that are still conflicted.
	prev := map[string][]git.Choice{}
	for _, f := range m.files {
		if len(f.hunks) == 0 {
			continue
		}
		cs := make([]git.Choice, len(f.hunks))
		for i, h := range f.hunks {
			cs[i] = h.Choice
		}
		prev[f.file.Path] = cs
	}
	m.state = state
	m.files = nil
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
				if cs := prev[f.Path]; len(cs) == len(hunks) {
					for i, h := range hunks {
						h.Choice = cs[i]
					}
				}
			}
		}
		m.files = append(m.files, v)
	}
	if m.cursor >= len(m.files) {
		m.cursor = max(len(m.files)-1, 0)
	}
	m.hunk = 0
}

func (m conflictModel) Init() tea.Cmd { return nil }

func (m conflictModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case conflictResultMsg:
		return m.applyResult(msg)
	case tea.KeyMsg:
		if m.busy {
			return m, nil
		}
		if m.confirm != conflictConfirmNone {
			return m.updateConfirm(msg)
		}
		return m.updateKey(msg)
	}
	return m, nil
}

func (m conflictModel) applyResult(msg conflictResultMsg) (tea.Model, tea.Cmd) {
	m.busy = false
	if msg.backup != "" {
		m.backup = msg.backup
	}
	if msg.err != nil {
		m.errMsg = msg.err.Error()
		return m, nil
	}
	m.errMsg = ""
	m.info = msg.info
	if msg.finished != "" {
		m.finished = msg.finished
		return m, tea.Quit
	}
	m.setState(msg.state)
	return m, nil
}

// updateConfirm handles the y/N prompt for destructive or irreversible actions.
func (m conflictModel) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	what := m.confirm
	m.confirm = conflictConfirmNone
	if k := msg.String(); k != "y" && k != "Y" {
		return m, nil
	}
	f := m.currentFile()
	switch what {
	case conflictConfirmContinue:
		return m.run(m.continueCmd())
	case conflictConfirmAbort:
		return m.run(m.abortCmd())
	case conflictConfirmOurs:
		return m.run(m.sideCmd(f.file.Path, git.Ours))
	case conflictConfirmTheirs:
		return m.run(m.sideCmd(f.file.Path, git.Theirs))
	case conflictConfirmDelete:
		return m.run(m.deleteCmd(f.file.Path, false))
	}
	return m, nil
}

func (m conflictModel) run(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	m.busy = true
	m.errMsg = ""
	m.info = ""
	return m, cmd
}

func (m conflictModel) currentFile() conflictFileView {
	if m.cursor < len(m.files) {
		return m.files[m.cursor]
	}
	return conflictFileView{}
}

func (m conflictModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := m.currentFile()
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
	case "o":
		m = m.choose(git.Ours)
	case "t":
		m = m.choose(git.Theirs)
	case "b":
		m = m.choose(git.Both)
	case "u":
		m = m.choose(git.Unresolved)
	case "w":
		return m.writeFile(f)
	case "O":
		m = m.askFileSide(f, conflictConfirmOurs)
	case "T":
		m = m.askFileSide(f, conflictConfirmTheirs)
	case "K":
		if !conflictDeletable(f.file.Kind) || f.file.Kind == git.BothDeleted {
			m.errMsg = i18n.T("conflict.err_not_applicable")
			break
		}
		m.errMsg = ""
		return m.run(m.deleteCmd(f.file.Path, true))
	case "x":
		if !conflictDeletable(f.file.Kind) {
			m.errMsg = i18n.T("conflict.err_not_applicable")
			break
		}
		m.errMsg = ""
		m.confirm = conflictConfirmDelete
	case "c":
		m.errMsg = ""
		if len(m.files) > 0 {
			m.errMsg = i18n.Tf("conflict.err_remaining", len(m.files))
			break
		}
		m.confirm = conflictConfirmContinue
	case "A":
		m.errMsg = ""
		m.confirm = conflictConfirmAbort
	}
	return m, nil
}

// conflictDeletable reports whether a kind is a delete/modify or add-only
// conflict that is resolved by keeping or removing the path.
func conflictDeletable(k git.ConflictKind) bool {
	switch k {
	case git.BothDeleted, git.DeletedByUs, git.DeletedByThem, git.AddedByUs, git.AddedByThem:
		return true
	}
	return false
}

// choose records a hunk resolution in memory and moves to the next hunk.
func (m conflictModel) choose(c git.Choice) conflictModel {
	f := m.currentFile()
	if m.cursor >= len(m.files) || m.hunk >= len(f.hunks) {
		m.errMsg = i18n.T("conflict.err_not_applicable")
		return m
	}
	m.errMsg = ""
	m.info = ""
	f.hunks[m.hunk].Choice = c
	if c != git.Unresolved && m.hunk+1 < len(f.hunks) {
		m.hunk++
	}
	return m
}

func (m conflictModel) askFileSide(f conflictFileView, c conflictConfirm) conflictModel {
	if m.cursor >= len(m.files) || (f.file.Kind != git.BothModified && f.file.Kind != git.BothAdded) {
		m.errMsg = i18n.T("conflict.err_not_applicable")
		return m
	}
	m.errMsg = ""
	m.confirm = c
	return m
}

func (m conflictModel) writeFile(f conflictFileView) (tea.Model, tea.Cmd) {
	if m.cursor >= len(m.files) || len(f.hunks) == 0 {
		m.errMsg = i18n.T("conflict.err_not_applicable")
		return m, nil
	}
	choices := make([]git.Choice, len(f.hunks))
	for i, h := range f.hunks {
		if h.Choice == git.Unresolved {
			m.errMsg = i18n.Tf("conflict.err_unresolved", i+1)
			return m, nil
		}
		choices[i] = h.Choice
	}
	path := f.file.Path
	return m.run(m.action(func() error { return m.ops.resolveHunks(path, choices) }, i18n.Tf("conflict.written", path)))
}

func (m conflictModel) sideCmd(path string, side git.Choice) tea.Cmd {
	return m.action(func() error { return m.ops.resolveSide(path, side) }, i18n.Tf("conflict.written", path))
}

func (m conflictModel) deleteCmd(path string, keep bool) tea.Cmd {
	return m.action(func() error { return m.ops.resolveDeleted(path, keep) }, i18n.Tf("conflict.written", path))
}

// action runs fn after making sure a backup ref exists, then reloads the
// conflict state. The model is captured by value, so the command is safe to
// run concurrently with the UI loop.
func (m conflictModel) action(fn func() error, info string) tea.Cmd {
	ops, backup := m.ops, m.backup
	return func() tea.Msg {
		res := conflictResultMsg{info: info}
		if backup == "" {
			ref, err := ops.backup()
			if err != nil {
				res.err = err
				return res
			}
			res.backup = ref
		}
		if err := fn(); err != nil {
			res.err = err
			return res
		}
		st, err := ops.state()
		if err != nil {
			res.err = err
			return res
		}
		res.state = st
		return res
	}
}

func (m conflictModel) continueCmd() tea.Cmd {
	ops, op := m.ops, m.state.Op
	return func() tea.Msg {
		if err := ops.cont(op); err != nil {
			return conflictResultMsg{err: err}
		}
		st, err := ops.state()
		if err != nil {
			return conflictResultMsg{err: err}
		}
		if st.Op == git.OpNone {
			return conflictResultMsg{finished: i18n.T("conflict.done_continue")}
		}
		// A rebase can stop again on the next commit.
		return conflictResultMsg{state: st, info: i18n.T("conflict.continued")}
	}
}

func (m conflictModel) abortCmd() tea.Cmd {
	ops, op := m.ops, m.state.Op
	return func() tea.Msg {
		if err := ops.abort(op); err != nil {
			return conflictResultMsg{err: err}
		}
		return conflictResultMsg{finished: i18n.T("conflict.done_abort")}
	}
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
	sb.WriteString(style.Dimmed.Render(i18n.T("conflict.hint")) + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("conflict.hint2")) + "\n\n")
	if m.confirm != conflictConfirmNone {
		sb.WriteString(style.Failure.Render(m.confirmText()) + "\n")
		sb.WriteString(style.Label.Render(i18n.T("common.confirm_yn")) + "\n\n")
	}
	if m.errMsg != "" {
		sb.WriteString(style.Failure.Render("! "+m.errMsg) + "\n\n")
	}
	if m.info != "" {
		sb.WriteString(style.Success.Render(m.info) + "\n\n")
	}
	if m.backup != "" {
		sb.WriteString(style.Dimmed.Render(i18n.Tf("conflict.backup", m.backup)) + "\n\n")
	}
	if len(m.files) == 0 && m.state.Op != git.OpNone {
		sb.WriteString(style.Success.Render(i18n.T("conflict.all_resolved")) + "\n\n")
	}

	for i, f := range m.files {
		mark, st := "✗", style.Failure
		if f.manual != "" {
			mark = "!"
		}
		row := st.Render(mark) + " " + f.file.Path +
			style.Dimmed.Render("  "+i18n.T("conflict.kind."+f.file.Kind.String()))
		if len(f.hunks) > 0 {
			row += style.Dimmed.Render(fmt.Sprintf("  (%d/%d)", conflictChosen(f.hunks), len(f.hunks)))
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

// conflictChosen counts the hunks that have a resolution.
func conflictChosen(hunks []*git.ConflictHunk) int {
	n := 0
	for _, h := range hunks {
		if h.Choice != git.Unresolved {
			n++
		}
	}
	return n
}

func (m conflictModel) confirmText() string {
	path := m.currentFile().file.Path
	switch m.confirm {
	case conflictConfirmContinue:
		return i18n.T("conflict.confirm_continue")
	case conflictConfirmAbort:
		return i18n.Tf("conflict.confirm_abort", i18n.T("conflict.op."+m.state.Op.String()))
	case conflictConfirmOurs:
		oursID, _ := git.SideLabels(m.state.Op)
		return i18n.Tf("conflict.confirm_side", path, conflictSideLabel(oursID))
	case conflictConfirmTheirs:
		_, theirsID := git.SideLabels(m.state.Op)
		return i18n.Tf("conflict.confirm_side", path, conflictSideLabel(theirsID))
	case conflictConfirmDelete:
		return i18n.Tf("conflict.confirm_delete", path)
	}
	return ""
}

func (m conflictModel) choiceLabel(c git.Choice) string {
	oursID, theirsID := git.SideLabels(m.state.Op)
	switch c {
	case git.Ours:
		return conflictSideLabel(oursID)
	case git.Theirs:
		return conflictSideLabel(theirsID)
	case git.Both:
		return i18n.T("conflict.choice.both")
	}
	return i18n.T("conflict.choice.unresolved")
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
		if conflictDeletable(f.file.Kind) {
			sb.WriteString(style.Dimmed.Render(i18n.T("conflict.hint_deleted")) + "\n")
		}
		return sb.String()
	}
	if m.hunk >= len(f.hunks) {
		return ""
	}
	h := f.hunks[m.hunk]
	oursID, theirsID := git.SideLabels(m.state.Op)
	sb.WriteString(style.Label.Render(fmt.Sprintf("%s  %s %d/%d  [%s]",
		f.file.Path, i18n.T("conflict.hunk"), m.hunk+1, len(f.hunks), m.choiceLabel(h.Choice))) + "\n\n")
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

// RunConflict opens the conflict screen.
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
	m := newConflictModel(state, gitConflictOps())
	p := newProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if fm, ok := final.(conflictModel); ok && fm.finished != "" {
		fmt.Println(termsafe.Strip(fm.finished))
	}
}

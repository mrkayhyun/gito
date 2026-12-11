package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// stashPushState holds the interactive "stash push" selection: first files,
// then optionally the hunks of one file.
type stashPushState struct {
	files  []string
	marked map[string]bool
	cursor int

	patch      git.FilePatch
	hunkCursor int
	hunkMarked map[int]bool
}

type stashFilesMsg struct {
	files []string
	err   error
}
type stashPatchMsg struct {
	patch git.FilePatch
	err   error
}
type stashPushDoneMsg struct{ err error }

func doStashFiles() tea.Cmd {
	return func() tea.Msg {
		files, err := git.StashChangedFiles()
		return stashFilesMsg{files, err}
	}
}

func doStashPatch(path string) tea.Cmd {
	return func() tea.Msg {
		patch, err := git.GetHeadPatch(path)
		return stashPatchMsg{patch, err}
	}
}

func doStashPushPaths(paths []string) tea.Cmd {
	return func() tea.Msg { return stashPushDoneMsg{git.StashPushPaths("", paths)} }
}

func doStashPushHunks(patch git.FilePatch, hunks []int) tea.Cmd {
	return func() tea.Msg { return stashPushDoneMsg{git.StashPushHunks(patch, hunks, "")} }
}

// handleStashPushMsg handles the async results; ok is false for other messages.
func (m stashModel) handleStashPushMsg(msg tea.Msg) (stashModel, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case stashFilesMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil, true
		}
		if len(msg.files) == 0 {
			m.errMsg = i18n.T("stash.push_none")
			return m, nil, true
		}
		m.push = stashPushState{files: msg.files, marked: map[string]bool{}}
		m.pane = stashPaneFiles
	case stashPatchMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil, true
		}
		if len(msg.patch.Hunks) == 0 {
			m.errMsg = i18n.T("stash.push_no_hunks")
			return m, nil, true
		}
		m.push.patch = msg.patch
		m.push.hunkCursor = 0
		m.push.hunkMarked = map[int]bool{}
		m.pane = stashPaneHunks
	case stashPushDoneMsg:
		m.pane = stashPaneList
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil, true
		}
		m.successMsg = i18n.T("stash.pushed")
		return m, doStashLoad(), true
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m stashModel) updatePushFiles(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.errMsg = ""
	p := &m.push
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "q", "esc":
		m.pane = stashPaneList
	case "up", "k":
		if p.cursor > 0 {
			p.cursor--
		}
	case "down", "j":
		if p.cursor < len(p.files)-1 {
			p.cursor++
		}
	case " ", "space":
		f := p.files[p.cursor]
		if p.marked[f] {
			delete(p.marked, f)
		} else {
			p.marked[f] = true
		}
	case "h":
		return m, doStashPatch(p.files[p.cursor])
	case "enter":
		var paths []string
		for _, f := range p.files {
			if p.marked[f] {
				paths = append(paths, f)
			}
		}
		if len(paths) == 0 {
			paths = []string{p.files[p.cursor]}
		}
		return m, doStashPushPaths(paths)
	}
	return m, nil
}

func (m stashModel) updatePushHunks(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.errMsg = ""
	p := &m.push
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "q", "esc":
		m.pane = stashPaneFiles
	case "up", "k":
		if p.hunkCursor > 0 {
			p.hunkCursor--
		}
	case "down", "j":
		if p.hunkCursor < len(p.patch.Hunks)-1 {
			p.hunkCursor++
		}
	case " ", "space":
		if p.hunkMarked[p.hunkCursor] {
			delete(p.hunkMarked, p.hunkCursor)
		} else {
			p.hunkMarked[p.hunkCursor] = true
		}
	case "enter":
		var hunks []int
		for i := range p.patch.Hunks {
			if p.hunkMarked[i] {
				hunks = append(hunks, i)
			}
		}
		if len(hunks) == 0 {
			hunks = []int{p.hunkCursor}
		}
		return m, doStashPushHunks(p.patch, hunks)
	}
	return m, nil
}

func (m stashModel) viewPushFiles() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito stash  ›  push") + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("stash.push_hint_files")) + "\n\n")
	if m.errMsg != "" {
		sb.WriteString(style.Failure.Render("! "+m.errMsg) + "\n\n")
	}
	for i, f := range m.push.files {
		box := "[ ] "
		if m.push.marked[f] {
			box = "[x] "
		}
		cursor := "  "
		if i == m.push.cursor {
			cursor = cursorGlyp.Render("▶") + " "
		}
		sb.WriteString(cursor + box + f + "\n")
	}
	return sb.String()
}

func (m stashModel) viewPushHunks() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito stash  ›  push  ›  "+m.push.patch.Path) + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("stash.push_hint_hunks")) + "\n\n")
	if m.errMsg != "" {
		sb.WriteString(style.Failure.Render("! "+m.errMsg) + "\n\n")
	}
	for i, h := range m.push.patch.Hunks {
		box := "[ ] "
		if m.push.hunkMarked[i] {
			box = "[x] "
		}
		cursor := "  "
		if i == m.push.hunkCursor {
			cursor = cursorGlyp.Render("▶") + " "
		}
		head, _, _ := strings.Cut(h.Text, "\n")
		sb.WriteString(cursor + box + head + "\n")
		if i == m.push.hunkCursor {
			sb.WriteString(style.Dimmed.Render(h.Text) + "\n")
		}
	}
	return sb.String()
}

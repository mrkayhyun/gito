package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/termsafe"
)

// safeModel wraps a screen so everything it draws passes through
// termsafe.KeepSGR. Screens render repository content (commit messages,
// author and branch names, colored git diffs) that a hostile repository
// controls; only color/style sequences may reach the terminal, so an
// embedded OSC 52 clipboard write, title change or cursor movement cannot.
type safeModel struct{ tea.Model }

func (s safeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := s.Model.Update(msg)
	return safeModel{m}, cmd
}

func (s safeModel) View() string { return termsafe.KeepSGR(s.Model.View()) }

// safeProgram is a tea.Program running a safeModel. Run returns the wrapped
// screen's final model, so callers can type-assert it as before.
type safeProgram struct{ p *tea.Program }

// newProgram is tea.NewProgram with the output filter of safeModel. Every
// screen must be started through it.
func newProgram(m tea.Model, opts ...tea.ProgramOption) safeProgram {
	return safeProgram{tea.NewProgram(safeModel{m}, opts...)}
}

func (s safeProgram) Run() (tea.Model, error) {
	m, err := s.p.Run()
	if w, ok := m.(safeModel); ok {
		return w.Model, err
	}
	return m, err
}

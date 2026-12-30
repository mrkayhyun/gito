package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/hooks"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// The hooks screens are thin: loading, trust, command resolution and
// execution all live in internal/hooks. hooksDeps lets tests replace them so
// no real process or trust file is touched.
type hooksDeps struct {
	load    func() hooks.LoadResult
	trust   func(hooks.LoadResult) error
	untrust func() error
	prepare func(hooks.LoadedHook) (hooks.Plan, error)
	execute func(context.Context, hooks.Plan) (hooks.Result, error)
	command func(hooks.Plan) (*exec.Cmd, error) // output "terminal" hooks
}

type hooksPane int

const (
	hooksPaneList hooksPane = iota
	hooksPaneConfirm
	hooksPaneTrust
	hooksPaneRunning
	hooksPaneResult
)

type hooksModel struct {
	deps   hooksDeps
	res    hooks.LoadResult
	pane   hooksPane
	cursor int
	direct bool    // started by `gito run <name>`: leaving the result quits
	start  tea.Cmd // command to run on Init (a hook that needs no confirmation)

	plan   hooks.Plan
	cancel context.CancelFunc

	notice    string
	noticeErr bool

	result    hooks.Result
	lines     []string
	cut       bool
	resultErr string
	scroll    int

	width, height int
}

type hookDoneMsg struct {
	res hooks.Result
	err error
}

// ── construction ──────────────────────────────────────────────────────────────

func newHooksModel(deps hooksDeps, direct bool) hooksModel {
	return hooksModel{deps: deps, res: deps.load(), direct: direct}
}

// startByName is used by `gito run <name>`. It opens the confirmation (or
// trust) screen for the named hook, or an error result.
func (m hooksModel) startByName(name string) (hooksModel, tea.Cmd) {
	h, ok := hooks.FindHook(m.res, name)
	if !ok {
		return m.fail(i18n.Tf("hooks.not_found", name)), nil
	}
	for i, x := range m.res.Hooks {
		if x.Hook.Name == h.Hook.Name && x.Source == h.Source {
			m.cursor = i
		}
	}
	return m.activate()
}

func (m hooksModel) fail(msg string) hooksModel {
	m.pane, m.resultErr, m.lines, m.scroll = hooksPaneResult, msg, nil, 0
	return m
}

func (m hooksModel) Init() tea.Cmd { return m.start }

// ── update ────────────────────────────────────────────────────────────────────

func (m hooksModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case hookDoneMsg:
		return m.finish(msg), nil
	case tea.KeyMsg:
		switch m.pane {
		case hooksPaneList:
			return m.updateList(msg)
		case hooksPaneConfirm:
			return m.updateConfirm(msg)
		case hooksPaneTrust:
			return m.updateTrust(msg)
		case hooksPaneRunning:
			if k := msg.String(); k == "esc" || k == "ctrl+c" {
				if m.cancel != nil {
					m.cancel()
				}
			}
		case hooksPaneResult:
			return m.updateResult(msg)
		}
	}
	return m, nil
}

func (m hooksModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.res.Hooks)-1 {
			m.cursor++
		}
	case "enter":
		if len(m.res.Hooks) > 0 {
			return m.activate()
		}
	case "t":
		m.notice = ""
		if len(hooks.RepoHooks(m.res)) == 0 {
			m.notice, m.noticeErr = i18n.T("hooks.trust.none"), true
		} else {
			m.pane = hooksPaneTrust
		}
	case "u":
		if err := m.deps.untrust(); err != nil {
			m.notice, m.noticeErr = err.Error(), true
		} else {
			m.notice, m.noticeErr = i18n.T("hooks.untrust.done"), false
			m.reload()
		}
	}
	return m, nil
}

// activate handles enter on the hook under the cursor.
func (m hooksModel) activate() (hooksModel, tea.Cmd) {
	h := m.res.Hooks[m.cursor]
	m.notice = ""
	switch hooks.StatusOf(h) {
	case hooks.StatusNeedsTrust:
		m.pane = hooksPaneTrust
		return m, nil
	case hooks.StatusDisabled:
		return m.refuse(i18n.Tf("hooks.not_runnable", hooks.SanitizeDisplay(h.Reason))), nil
	}
	plan, err := m.deps.prepare(h)
	if err != nil {
		return m.refuse(prepareError(err)), nil
	}
	m.plan = plan
	if hooks.NeedsConfirm(h) {
		m.pane = hooksPaneConfirm
		return m, nil
	}
	return m.run()
}

// refuse reports why a hook cannot run: as a result screen for `gito run`,
// as a notice line in the list otherwise. The prepared plan is dropped and the
// model leaves the confirmation pane, so a second "y" cannot run the hook.
func (m hooksModel) refuse(msg string) hooksModel {
	m.plan = hooks.Plan{}
	if m.direct {
		return m.fail(msg)
	}
	m.pane = hooksPaneList
	m.notice, m.noticeErr = msg, true
	return m
}

func prepareError(err error) string {
	return i18n.Tf("hooks.not_runnable", hooks.SanitizeDisplay(err.Error()))
}

func (m hooksModel) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		return m.run()
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n", "N", "q":
		if m.direct {
			return m, tea.Quit
		}
		m.pane = hooksPaneList
	}
	return m, nil
}

func (m hooksModel) updateTrust(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		if err := m.deps.trust(m.res); err != nil {
			m.notice, m.noticeErr = trustError(err), true
		} else {
			m.notice, m.noticeErr = i18n.T("hooks.trust.done"), false
			m.reload()
		}
		m.pane = hooksPaneList
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n", "N", "q":
		if m.direct {
			return m, tea.Quit
		}
		m.pane = hooksPaneList
	}
	return m, nil
}

func trustError(err error) string {
	switch {
	case errors.Is(err, hooks.ErrRepoHooksDisabled):
		return i18n.T("hooks.trust.disabled")
	case errors.Is(err, hooks.ErrNoRepoHooks):
		return i18n.T("hooks.trust.none")
	}
	return hooks.SanitizeDisplay(err.Error())
}

func (m *hooksModel) reload() {
	m.res = m.deps.load()
	if m.cursor >= len(m.res.Hooks) {
		m.cursor = max(0, len(m.res.Hooks)-1)
	}
}

func (m hooksModel) run() (hooksModel, tea.Cmd) {
	if m.plan.Terminal() {
		return m.runTerminal()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.pane = hooksPaneRunning
	plan, exec := m.plan, m.deps.execute
	return m, func() tea.Msg {
		r, err := exec(ctx, plan)
		return hookDoneMsg{r, err}
	}
}

// runTerminal hands the terminal to the hook with tea.ExecProcess. There is
// no timeout: the user interacts with the hook directly. The result screen
// shows only the exit code because no output is captured.
func (m hooksModel) runTerminal() (hooksModel, tea.Cmd) {
	cmd, err := m.deps.command(m.plan)
	if err != nil {
		return m.refuse(prepareError(err)), nil
	}
	m.pane = hooksPaneRunning
	start := time.Now()
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		r, err := hooks.TerminalResult(err, time.Since(start))
		return hookDoneMsg{r, err}
	})
}

func (m hooksModel) finish(msg hookDoneMsg) hooksModel {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.pane, m.scroll = hooksPaneResult, 0
	m.result, m.resultErr, m.lines, m.cut = msg.res, "", nil, false
	switch {
	case errors.Is(msg.err, hooks.ErrBusy):
		m.resultErr = i18n.T("hooks.busy")
	case msg.err != nil:
		m.resultErr = i18n.Tf("hooks.not_runnable", hooks.SanitizeDisplay(msg.err.Error()))
	default:
		out, cut := hooks.TruncateOutput(msg.res.Display(), hooks.MaxDisplayLines)
		if out != "" {
			m.lines = strings.Split(out, "\n")
		}
		m.cut = cut || msg.res.Truncated
	}
	return m
}

func (m hooksModel) visibleLines() int {
	if m.height <= 0 {
		return 20
	}
	return max(5, m.height-9)
}

func (m hooksModel) updateResult(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxScroll := max(0, len(m.lines)-m.visibleLines())
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		m.scroll = max(0, m.scroll-1)
	case "down", "j":
		m.scroll = min(maxScroll, m.scroll+1)
	case "pgup":
		m.scroll = max(0, m.scroll-m.visibleLines())
	case "pgdown":
		m.scroll = min(maxScroll, m.scroll+m.visibleLines())
	case "q", "esc", "enter":
		if m.direct {
			return m, tea.Quit
		}
		m.pane, m.resultErr = hooksPaneList, ""
	}
	return m, nil
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m hooksModel) View() string {
	switch m.pane {
	case hooksPaneConfirm:
		return m.viewConfirm()
	case hooksPaneTrust:
		return m.viewTrust()
	case hooksPaneRunning:
		return m.viewRunning()
	case hooksPaneResult:
		return m.viewResult()
	}
	return m.viewList()
}

func sourceLabel(s config.Source) string {
	if s == config.SourceRepo {
		return i18n.T("hooks.source.repo")
	}
	return i18n.T("hooks.source.user")
}

func statusLabel(h hooks.LoadedHook) string {
	switch hooks.StatusOf(h) {
	case hooks.StatusReady:
		return style.Success.Render(i18n.T("hooks.status.ready"))
	case hooks.StatusNeedsTrust:
		return style.Failure.Render(i18n.T("hooks.status.trust"))
	}
	return style.Failure.Render(i18n.T("hooks.status.disabled"))
}

func (m hooksModel) viewList() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render(i18n.T("hooks.title")) + "\n\n")
	for _, w := range m.res.Warnings {
		sb.WriteString(style.Failure.Render(i18n.Tf("hooks.warning", hooks.SanitizeDisplay(w))) + "\n")
	}
	if len(m.res.Hooks) == 0 {
		sb.WriteString(style.Dimmed.Render(i18n.T("hooks.empty")) + "\n")
	}
	for i, h := range m.res.Hooks {
		cur := "  "
		if i == m.cursor {
			cur = "▶ "
		}
		sb.WriteString(fmt.Sprintf("%s%-16s %s  %s  %s\n", cur, hooks.SanitizeDisplay(h.Hook.Name),
			hooks.Title(h.Hook), style.Dimmed.Render(sourceLabel(h.Source)), statusLabel(h)))
		if h.Disabled && h.Reason != "" && i == m.cursor {
			sb.WriteString("    " + style.Dimmed.Render(hooks.SanitizeDisplay(h.Reason)) + "\n")
		}
	}
	if m.notice != "" {
		st := style.Success
		if m.noticeErr {
			st = style.Failure
		}
		sb.WriteString("\n" + st.Render(m.notice) + "\n")
	}
	sb.WriteString("\n" + style.Dimmed.Render(i18n.T("hooks.list_help")) + "\n")
	return sb.String()
}

func (m hooksModel) viewConfirm() string {
	h := m.plan.Hook
	var sb strings.Builder
	sb.WriteString(style.Title.Render(i18n.T("hooks.confirm.title")+": "+hooks.Title(h.Hook)) + "\n\n")
	sb.WriteString(style.Label.Render(i18n.T("hooks.field.command")+":") + " " + m.plan.CommandLine + "\n")
	sb.WriteString(style.Label.Render(i18n.T("hooks.field.cwd")+":") + " " + hooks.SanitizeDisplay(m.plan.Spec.Dir) + "\n")
	if env := hooks.EnvLine(h.Hook.Env); env != "" {
		sb.WriteString(style.Label.Render(i18n.T("hooks.field.env")+":") + " " + env + "\n")
	}
	sb.WriteString(style.Label.Render(i18n.T("hooks.field.source")+":") + " " + sourceLabel(h.Source) + "\n")
	sb.WriteString(style.Label.Render(i18n.T("hooks.field.status")+":") + " " + statusLabel(h) + "\n")
	sb.WriteString("\n" + style.Dimmed.Render(i18n.T("hooks.confirm_help")) + "\n")
	return sb.String()
}

func (m hooksModel) viewTrust() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render(i18n.T("hooks.trust.title")) + "\n\n")
	sb.WriteString(style.Label.Render(i18n.T("hooks.trust.hash")+":") + " " + m.res.RepoHash + "\n\n")
	sb.WriteString(style.Label.Render(i18n.T("hooks.trust.defs")) + "\n")
	for _, h := range hooks.RepoHooks(m.res) {
		sb.WriteString("  " + hooks.SanitizeDisplay(h.Hook.Name) + ": " +
			hooks.SanitizeDisplay(hooks.CommandLine(h.Hook.Command, h.Hook.Args)) + "\n")
		if h.Hook.Cwd != "" {
			sb.WriteString("    " + style.Dimmed.Render(i18n.T("hooks.field.cwd")+": ") + hooks.SanitizeDisplay(h.Hook.Cwd) + "\n")
		}
		if env := hooks.EnvLine(h.Hook.Env); env != "" {
			sb.WriteString("    " + style.Dimmed.Render(i18n.T("hooks.field.env")+": ") + env + "\n")
		}
	}
	sb.WriteString("\n" + style.Failure.Render(i18n.T("hooks.trust.scope")) + "\n")
	sb.WriteString("\n" + style.Dimmed.Render(i18n.T("hooks.trust_help")) + "\n")
	return sb.String()
}

func (m hooksModel) viewRunning() string {
	return style.Title.Render(i18n.T("hooks.running")) + "  " + m.plan.CommandLine + "\n\n" +
		style.Dimmed.Render(i18n.T("hooks.running_help")) + "\n"
}

func (m hooksModel) viewResult() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render(i18n.T("hooks.result.title")) + "\n\n")
	if m.resultErr != "" {
		sb.WriteString(style.Failure.Render(m.resultErr) + "\n")
		sb.WriteString("\n" + style.Dimmed.Render(i18n.T("hooks.result_help")) + "\n")
		return sb.String()
	}
	if len(m.lines) == 0 {
		sb.WriteString(style.Dimmed.Render(i18n.T("hooks.result.none")) + "\n")
	}
	end := min(len(m.lines), m.scroll+m.visibleLines())
	for _, l := range m.lines[min(m.scroll, end):end] {
		sb.WriteString(l + "\n")
	}
	sb.WriteString("\n")
	sb.WriteString(m.summary() + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("hooks.result_help")) + "\n")
	return sb.String()
}

func (m hooksModel) summary() string {
	parts := []string{i18n.Tf("hooks.result.exit", m.result.ExitCode),
		i18n.Tf("hooks.result.duration", m.result.Duration.Round(time.Millisecond))}
	if m.result.TimedOut {
		parts = append(parts, i18n.T("hooks.result.timeout"))
	}
	if m.result.Canceled {
		parts = append(parts, i18n.T("hooks.result.canceled"))
	}
	if m.cut {
		parts = append(parts, i18n.T("hooks.result.truncated"))
	}
	st := style.Success
	if m.result.ExitCode != 0 || m.result.TimedOut || m.result.Canceled {
		st = style.Failure
	}
	return st.Render(strings.Join(parts, "  |  "))
}

// ── entry points ──────────────────────────────────────────────────────────────

func newHooksDeps() (hooksDeps, error) {
	root, err := git.RepoRoot()
	if err != nil {
		return hooksDeps{}, err
	}
	trustPath, err := hooks.TrustPath()
	if err != nil {
		return hooksDeps{}, err
	}
	s := hooks.Session{
		RepoRoot: root, UserCfg: hooks.UserConfigPath(), TrustPath: trustPath,
		Branch: git.CurrentBranchName(), Head: git.HeadHash(),
	}
	return hooksDeps{
		load:    s.Load,
		trust:   func(res hooks.LoadResult) error { return hooks.TrustRepo(s, res) },
		untrust: func() error { return hooks.UntrustRepo(s) },
		prepare: func(h hooks.LoadedHook) (hooks.Plan, error) { return hooks.Prepare(h, s, os.Environ()) },
		execute: hooks.Execute,
		command: hooks.Command,
	}, nil
}

func runHooksProgram(m hooksModel) {
	p := newProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// RunHooks opens `gito hooks`: the hook list with trust management.
func RunHooks() {
	deps, err := newHooksDeps()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	runHooksProgram(newHooksModel(deps, false))
}

// RunHook opens `gito run <name>`.
func RunHook(args []string) {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, style.Failure.Render(i18n.T("err.run_usage")))
		os.Exit(1)
	}
	deps, err := newHooksDeps()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	m, cmd := newHooksModel(deps, true).startByName(args[0])
	m.start = cmd
	runHooksProgram(m)
}

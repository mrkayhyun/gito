package ui

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
	"github.com/mrkayhyun/gito/internal/termsafe"
)

// forceOp names the force push in the running and done messages.
const forceOp = "push --force-with-lease"

// forceListLimit is how many of the remote commits a force push would drop
// the confirmation lists.
const forceListLimit = 10

type forceStage int

const (
	forceNone     forceStage = iota
	forceTyping              // waiting for the branch name
	forceMainline            // name typed; main or default branch, asks again
)

// syncState is what the screen knows about the current branch.
type syncState struct {
	branch      string // "" when HEAD is detached
	upstream    string // e.g. "origin/main"; "" when none
	tracking    string // remote the branch tracks; "" when none
	remotes     []string
	ahead       int
	behind      int
	hasUpstream bool
	hasCommits  bool

	// force is what a force push would replace, loaded only when the branch
	// and its upstream have diverged; forceLoadErr says why it is missing.
	force        *git.ForcePushTarget
	forceLoadErr string
	mainline     []string // branch names a force push warns about twice
}

type syncModel struct {
	state  syncState
	target int // index into state.remotes, used when there is no upstream

	running     string // "fetch", "pull" or "push" while git runs
	loaded      bool   // false until the first state arrives
	confirmPush bool

	// Force push with lease. forceTarget is the state.force the prompt was
	// opened with, so the lease is the hash the screen showed.
	forceStage   forceStage
	forceTarget  git.ForcePushTarget
	forceInput   textinput.Model
	forceErr     string // a mismatched name, shown inside the prompt
	pushRejected bool   // the last push was rejected as non-fast-forward

	// protectedBy reports the protected_branches entry covering a branch;
	// nil means nothing is protected.
	protectedBy func(branch string) (string, bool)

	errMsg string
	okMsg  string
	output string // what the last successful command printed

	width, height int
}

type syncStateMsg struct {
	state syncState
	err   error
}

type syncDoneMsg struct {
	op     string
	output string
	err    error
}

func doSyncLoad() tea.Msg {
	remotes, err := git.GetRemotes()
	if err != nil {
		return syncStateMsg{err: err}
	}
	var st syncState
	for _, r := range remotes {
		st.remotes = append(st.remotes, r.Name)
	}
	// ErrDetachedHead leaves branch empty, which the screen explains.
	st.branch, _ = git.CurrentBranch()
	st.upstream, _ = git.Upstream()
	st.tracking = git.UpstreamRemote()
	st.ahead, st.behind, st.hasUpstream = git.GetAheadBehind()
	st.hasCommits = git.HasCommits()
	if st.hasUpstream && st.ahead > 0 && st.behind > 0 {
		if target, err := git.LoadForcePushTarget(forceListLimit); err != nil {
			st.forceLoadErr = err.Error()
		} else {
			st.force = &target
		}
		st.mainline = git.MainlineBranches(st.tracking)
	}
	return syncStateMsg{state: st}
}

// start runs one git operation. Only one runs at a time.
func (m syncModel) start(op string, run func() (string, error)) (tea.Model, tea.Cmd) {
	m.running = op
	m.output = ""
	return m, func() tea.Msg {
		out, err := run()
		return syncDoneMsg{op: op, output: out, err: err}
	}
}

// pushRemote is the remote a branch without upstream would be published to.
func (m syncModel) pushRemote() string {
	if m.target < len(m.state.remotes) {
		return m.state.remotes[m.target]
	}
	return ""
}

func (m syncModel) diverged() bool { return m.state.ahead > 0 && m.state.behind > 0 }

func (m syncModel) Init() tea.Cmd { return doSyncLoad }

func (m syncModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

	case syncStateMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		if !m.loaded {
			// Publish to origin unless the user picks another remote.
			for i, r := range msg.state.remotes {
				if r == "origin" {
					m.target = i
				}
			}
		}
		m.loaded = true
		m.state = msg.state
		if m.target >= len(m.state.remotes) {
			m.target = 0
		}

	case syncDoneMsg:
		m.running = ""
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.pushRejected = msg.op == "push" && git.IsPushRejected(msg.err)
		} else {
			m.okMsg = i18n.Tf("sync.done", msg.op)
			m.output = msg.output
		}
		// A failed pull or push may still have updated remote-tracking refs.
		return m, doSyncLoad

	case tea.KeyMsg:
		return m.updateKeys(msg)
	}
	return m, nil
}

func (m syncModel) updateKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.forceStage != forceNone {
		return m.updateForce(msg)
	}
	if m.confirmPush {
		m.confirmPush = false
		if key == "y" || key == "Y" {
			remote := m.pushRemote()
			return m.start("push", func() (string, error) { return git.Push(remote) })
		}
		return m, nil
	}
	if key == "q" || key == "esc" {
		return m, tea.Quit
	}
	if m.running != "" || !m.loaded {
		return m, nil
	}

	m.errMsg, m.okMsg = "", ""
	m.pushRejected = false
	switch key {
	case "f":
		if len(m.state.remotes) == 0 {
			m.errMsg = strings.TrimSpace(i18n.T("remote.none"))
			return m, nil
		}
		remote := m.state.tracking
		if remote == "" {
			remote = m.pushRemote()
		}
		return m.start("fetch", func() (string, error) { return git.Fetch(remote) })
	case "l":
		return m.pull()
	case "p":
		return m.askPush(), nil
	case "P":
		return m.askForcePush(), nil
	case "r":
		m.output = ""
		return m, doSyncLoad
	case "tab":
		if !m.state.hasUpstream && len(m.state.remotes) > 1 {
			m.target = (m.target + 1) % len(m.state.remotes)
		}
	}
	return m, nil
}

func (m syncModel) pull() (tea.Model, tea.Cmd) {
	switch {
	case m.state.branch == "":
		m.errMsg = i18n.T("sync.detached")
	case !m.state.hasUpstream:
		m.errMsg = i18n.T("sync.pull_needs_upstream")
	case m.diverged():
		// git would refuse the fast-forward; say what to do instead.
		m.errMsg = i18n.Tf("sync.diverged", m.state.ahead, m.state.behind)
	default:
		return m.start("pull", git.Pull)
	}
	return m, nil
}

func (m syncModel) askPush() syncModel {
	st := m.state
	switch {
	case st.branch == "":
		m.errMsg = i18n.T("sync.detached")
	case !st.hasCommits:
		m.errMsg = i18n.T("sync.no_commits")
	case !st.hasUpstream && len(st.remotes) == 0:
		m.errMsg = strings.TrimSpace(i18n.T("remote.none"))
	case m.diverged():
		m.errMsg = i18n.Tf("sync.diverged", st.ahead, st.behind)
	case st.behind > 0:
		m.errMsg = i18n.Tf("sync.pull_first", st.behind)
	case st.hasUpstream && st.ahead == 0:
		m.okMsg = i18n.T("sync.nothing_to_push")
	default:
		m.confirmPush = true
	}
	return m
}

// askForcePush opens the typed confirmation for a force push with lease. It
// is offered only when the branch and its upstream have diverged, so there is
// a remote commit to name as the expected value.
func (m syncModel) askForcePush() syncModel {
	st := m.state
	switch {
	case st.branch == "":
		m.errMsg = i18n.T("sync.detached")
		return m
	case !st.hasUpstream || !m.diverged():
		m.errMsg = i18n.T("sync.force_not_diverged")
		return m
	case st.force == nil:
		m.errMsg = i18n.Tf("sync.force_no_target", termsafe.Strip(st.forceLoadErr))
		return m
	}
	t := *st.force
	if m.protectedBy != nil {
		for _, b := range []string{t.Branch, t.RemoteBranch()} {
			if pattern, ok := m.protectedBy(b); ok {
				m.errMsg = i18n.Tf("sync.force_protected", b, pattern)
				return m
			}
		}
	}
	m.forceTarget = t
	m.forceErr = ""
	m.forceInput = textinput.New()
	m.forceInput.Prompt = "> "
	m.forceInput.CharLimit = 256
	m.forceInput.Focus()
	m.forceStage = forceTyping
	return m
}

func (m syncModel) isMainline() bool {
	t := m.forceTarget
	return slices.Contains(m.state.mainline, t.Branch) || slices.Contains(m.state.mainline, t.RemoteBranch())
}

func (m syncModel) updateForce(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key := msg.String(); {
	case key == "ctrl+c":
		return m, tea.Quit
	case m.forceStage == forceMainline:
		m.forceStage = forceNone
		if key == "y" || key == "Y" {
			return m.runForce()
		}
		return m, nil
	case key == "esc":
		m.forceStage, m.forceErr = forceNone, ""
		return m, nil
	case key == "enter":
		if m.forceInput.Value() != m.forceTarget.RemoteBranch() {
			m.forceErr = i18n.Tf("sync.force_mismatch", m.forceTarget.RemoteBranch())
			m.forceInput.SetValue("")
			return m, nil
		}
		if m.isMainline() {
			m.forceStage = forceMainline
			return m, nil
		}
		m.forceStage = forceNone
		return m.runForce()
	}
	var cmd tea.Cmd
	m.forceInput, cmd = m.forceInput.Update(msg)
	return m, cmd
}

func (m syncModel) runForce() (tea.Model, tea.Cmd) {
	m.forceErr = ""
	target := m.forceTarget
	return m.start(forceOp, func() (string, error) { return git.ForcePushWithLease(target) })
}

// viewForce renders the force push confirmation: what the remote loses, the
// lease, and the name to type.
func (m syncModel) viewForce() string {
	t := m.forceTarget
	upstream := termsafe.Strip(t.Remote + "/" + t.RemoteBranch())
	var sb strings.Builder
	sb.WriteString(m.wrap(style.Failure.Render(i18n.Tf("sync.force_title", termsafe.Strip(t.RemoteBranch()), termsafe.Strip(t.Remote), t.Count))) + "\n")
	for _, c := range t.Commits {
		line := "  " + termsafe.Strip(c.Short) + " " + termsafe.Strip(c.Subject)
		if c.Author != "" {
			line += style.Dimmed.Render("(" + termsafe.Strip(c.Author) + ")")
		}
		sb.WriteString(lipgloss.NewStyle().MaxWidth(m.width).Render(line) + "\n")
	}
	if more := t.Count - len(t.Commits); more > 0 {
		sb.WriteString(style.Dimmed.Render("  "+i18n.Tf("sync.force_more", more)) + "\n")
	}
	sb.WriteString(m.wrap(style.Dimmed.Render(i18n.Tf("sync.force_lease", t.Expected, upstream))) + "\n\n")
	if m.forceStage == forceMainline {
		sb.WriteString(m.wrap(style.Failure.Render(i18n.Tf("sync.force_mainline", termsafe.Strip(t.RemoteBranch())))) + "\n")
		sb.WriteString(style.Label.Render(i18n.T("common.confirm_yn")) + "\n\n")
		return sb.String()
	}
	sb.WriteString(m.wrap(style.Label.Render(i18n.Tf("sync.force_type", termsafe.Strip(t.RemoteBranch())))) + "\n")
	sb.WriteString(m.forceInput.View() + "\n")
	if m.forceErr != "" {
		sb.WriteString(m.wrap(style.Failure.Render("! "+m.forceErr)) + "\n")
	}
	return sb.String() + "\n"
}

func (m syncModel) View() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito sync") + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("sync.hint")) + "\n\n")

	if !m.loaded {
		if m.errMsg != "" {
			sb.WriteString(m.wrap(style.Failure.Render("! " + m.errMsg)))
		} else {
			sb.WriteString(style.Dimmed.Render(i18n.T("common.loading")))
		}
		return sb.String()
	}

	st := m.state
	switch {
	case st.branch == "":
		sb.WriteString(m.wrap(style.Failure.Render(i18n.T("sync.detached"))) + "\n\n")
	case st.hasUpstream:
		sb.WriteString(style.Label.Render(i18n.T("sync.branch")) + remoteNameStyle.Render(st.branch))
		sb.WriteString(style.Dimmed.Render("  →  ") + remoteURLStyle.Render(st.upstream) + "  ")
		sb.WriteString(aheadStyle.Render(fmt.Sprintf("↑%d", st.ahead)) + " ")
		sb.WriteString(behindStyle.Render(fmt.Sprintf("↓%d", st.behind)))
		if st.ahead == 0 && st.behind == 0 {
			sb.WriteString(style.Success.Render(i18n.T("remote.up_to_date")))
		}
		sb.WriteString("\n\n")
		if hint := i18n.Tf("sync.diverged", st.ahead, st.behind); m.diverged() && m.errMsg != hint {
			sb.WriteString(m.wrap(style.Dimmed.Render(hint)) + "\n\n")
		}
		if m.diverged() && st.force != nil && m.forceStage == forceNone {
			offer := i18n.Tf("sync.force_offer", st.force.Expected[:12], termsafe.Strip(st.upstream))
			sb.WriteString(m.wrap(style.Dimmed.Render(offer)) + "\n\n")
		}
		if m.pushRejected && !m.diverged() {
			sb.WriteString(m.wrap(style.Dimmed.Render(i18n.T("sync.force_fetch_first"))) + "\n\n")
		}
	default:
		sb.WriteString(style.Label.Render(i18n.T("sync.branch")) + remoteNameStyle.Render(st.branch) + "\n")
		if len(st.remotes) == 0 {
			sb.WriteString(style.Dimmed.Render(i18n.T("remote.none")) + "\n\n")
			break
		}
		sb.WriteString(style.Dimmed.Render(i18n.Tf("sync.no_upstream", m.pushRemote())) + "\n")
		if len(st.remotes) > 1 {
			sb.WriteString(style.Dimmed.Render(i18n.T("sync.hint_remote")) + "\n")
		}
		sb.WriteString("\n")
	}

	if m.confirmPush {
		q := i18n.Tf("sync.confirm_push", st.ahead, st.branch, st.upstream)
		if !st.hasUpstream {
			q = i18n.Tf("sync.confirm_push_new", st.branch, m.pushRemote())
		}
		sb.WriteString(m.wrap(style.Failure.Render(q)) + "\n")
		sb.WriteString(style.Label.Render(i18n.T("common.confirm_yn")) + "\n\n")
	}
	if m.forceStage != forceNone {
		sb.WriteString(m.viewForce())
	}
	if m.running != "" {
		sb.WriteString(style.Label.Render(i18n.Tf("sync.running", m.running)) + "\n\n")
	}
	if m.errMsg != "" {
		sb.WriteString(m.wrap(style.Failure.Render("! "+m.errMsg)) + "\n\n")
	}
	if m.okMsg != "" {
		sb.WriteString(style.Success.Render("✓ "+m.okMsg) + "\n\n")
	}
	if m.output != "" {
		sb.WriteString(m.outputTail(strings.Count(sb.String(), "\n")))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// wrap folds long messages to the terminal width instead of cutting them.
func (m syncModel) wrap(s string) string {
	if m.width <= 0 {
		return s
	}
	return lipgloss.NewStyle().Width(m.width).Render(s)
}

// outputTail renders the end of the last command's output in the rows left
// below used lines. The summary git prints last is the useful part.
func (m syncModel) outputTail(used int) string {
	lines := strings.Split(m.output, "\n")
	if room := m.height - used; m.height > 0 && len(lines) > room {
		keep := room - 1 // one row for the ellipsis
		if keep < 1 {
			keep = 1
		}
		lines = append([]string{"…"}, lines[len(lines)-keep:]...)
	}
	for i, l := range lines {
		// MaxWidth(0) means no limit.
		lines[i] = style.Dimmed.MaxWidth(m.width).Render(l)
	}
	return strings.Join(lines, "\n")
}

// RunSync opens the fetch/pull/push screen for the current branch.
func RunSync() {
	m := syncModel{protectedBy: config.Load().ProtectedBy}
	if _, err := newProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

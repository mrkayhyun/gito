package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mrkayhyun/gito/internal/ai"
	"github.com/mrkayhyun/gito/internal/gh"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
	"github.com/mrkayhyun/gito/internal/termsafe"
)

var (
	prNumberStyle = lipgloss.NewStyle().Foreground(style.Yellow).Bold(true)
	prTitleStyle  = lipgloss.NewStyle().Foreground(style.Text).Bold(true)
	prBranchStyle = lipgloss.NewStyle().Foreground(style.Green)
	prPassStyle   = lipgloss.NewStyle().Foreground(style.GreenOK).Bold(true)
	prFailStyle   = lipgloss.NewStyle().Foreground(style.Red).Bold(true)
	prPendStyle   = lipgloss.NewStyle().Foreground(style.Yellow).Bold(true)
	prStateStyles = map[string]lipgloss.Style{
		"OPEN":   lipgloss.NewStyle().Foreground(style.GreenOK).Bold(true),
		"DRAFT":  lipgloss.NewStyle().Foreground(style.Muted).Bold(true),
		"MERGED": lipgloss.NewStyle().Foreground(style.Purple).Bold(true),
		"CLOSED": lipgloss.NewStyle().Foreground(style.Red).Bold(true),
	}
)

// prView is one of the screen's three views.
type prView int

const (
	prViewCurrent prView = iota
	prViewMine
	prViewReview
	prViewCount
)

// prBodyLines is how much of the current PR's body the status view shows.
const prBodyLines = 8

// prDraftTimeout bounds the AI call for a pull request draft.
const prDraftTimeout = 60 * time.Second

// prForm is the new pull request form.
type prForm struct {
	open        bool
	title       textinput.Model
	base        textinput.Model
	body        textarea.Model
	focus       int // 0 title, 1 base, 2 body
	commits     int
	baseRef     string
	hasUpstream bool
	unpushed    int
	confirm     bool
}

type prModel struct {
	client   *gh.Client
	setupErr error // gh missing or not logged in
	loaded   bool  // setup finished
	branch   string

	view    prView
	current *gh.PR // nil: none (or not loaded yet)
	curDone bool
	lists   [prViewCount][]gh.PR
	listOK  [prViewCount]bool
	cursor  [prViewCount]int

	running         string // gh operation in flight; keys wait for it
	confirmCheckout bool
	form            prForm

	aiName      string
	aiAvailable bool

	errMsg, okMsg string
	width, height int
}

// ── messages ──────────────────────────────────────────────────────────────────

type prSetupMsg struct {
	client *gh.Client
	branch string
	err    error
}

type prCurrentMsg struct {
	pr  *gh.PR
	err error
}

type prListMsg struct {
	view prView
	prs  []gh.PR
	err  error
}

type prCheckoutMsg struct {
	number int
	err    error
}

type prFormMsg struct {
	base, baseRef, title, body string
	commits                    int
	hasUpstream                bool
	unpushed                   int
	err                        error
}

type prDraftMsg struct {
	title, body string // title is "" when only the body changes
	err         error
}

type prCreatedMsg struct {
	url string
	err error
}

// ── commands (every gh and AI call runs off the UI goroutine) ─────────────────

func prSetup() tea.Msg {
	c, err := gh.Find()
	if err != nil {
		return prSetupMsg{err: err}
	}
	if err := c.AuthStatus(context.Background()); err != nil {
		return prSetupMsg{err: err}
	}
	branch, _ := git.CurrentBranch() // "" when detached
	return prSetupMsg{client: c, branch: branch}
}

func prLoadCurrent(c *gh.Client) tea.Cmd {
	return func() tea.Msg {
		pr, err := c.CurrentPR(context.Background())
		if errors.Is(err, gh.ErrNoPR) {
			return prCurrentMsg{}
		}
		if err != nil {
			return prCurrentMsg{err: err}
		}
		return prCurrentMsg{pr: &pr}
	}
}

func prLoadList(c *gh.Client, v prView) tea.Cmd {
	kind := gh.ListMine
	if v == prViewReview {
		kind = gh.ListReviewRequested
	}
	return func() tea.Msg {
		prs, err := c.List(context.Background(), kind)
		return prListMsg{view: v, prs: prs, err: err}
	}
}

func prCheckout(c *gh.Client, number int) tea.Cmd {
	return func() tea.Msg {
		_, err := c.Checkout(context.Background(), number)
		return prCheckoutMsg{number: number, err: err}
	}
}

// prPrepareForm fills the new pull request form: the default branch from
// GitHub, and a title and body from the commits since it.
func prPrepareForm(c *gh.Client, branch string) tea.Cmd {
	return func() tea.Msg {
		msg := prFormMsg{}
		_, msg.hasUpstream = git.Upstream()
		if msg.hasUpstream {
			msg.unpushed, _, _ = git.GetAheadBehind()
		}
		base, err := c.DefaultBranch(context.Background())
		if err != nil {
			msg.err = err
			msg.title = branch
			return msg
		}
		msg.base = base
		subjects, ref, err := prCommits(base)
		if err != nil {
			msg.err = err
			msg.title = branch
			return msg
		}
		msg.baseRef, msg.commits = ref, len(subjects)
		msg.title, msg.body = gh.DefaultDraft(branch, subjects)
		return msg
	}
}

func prCommits(base string) (subjects []string, ref string, err error) {
	ref, err = git.ResolveBaseRef(base)
	if err != nil {
		return nil, "", err
	}
	subjects, err = git.CommitSubjectsSince(ref)
	return subjects, ref, err
}

// prDraft rebuilds the draft for base. With an AI provider it sends the
// commit subjects and the diff, masked by the provider exactly like the
// commit message path; without one it lists the commit subjects.
func prDraft(base, branch string, useAI bool) tea.Cmd {
	return func() tea.Msg {
		subjects, ref, err := prCommits(base)
		if err != nil {
			return prDraftMsg{err: err}
		}
		if !useAI {
			_, body := gh.DefaultDraft(branch, subjects)
			return prDraftMsg{body: body}
		}
		diff, err := git.DiffSince(ref)
		if err != nil {
			return prDraftMsg{err: err}
		}
		d, err := ai.NewPRDrafterFromEnv()
		if err != nil {
			return prDraftMsg{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), prDraftTimeout)
		defer cancel()
		draft, err := d.GeneratePRDraft(ctx, subjects, diff)
		if err != nil {
			return prDraftMsg{err: err}
		}
		// The reply goes into the form and then to GitHub: no control codes.
		return prDraftMsg{
			title: clampSingleLine(termsafe.Strip(draft.Title), prTitleLimit),
			body:  termsafe.Strip(draft.Body),
		}
	}
}

func prCreate(c *gh.Client, in gh.CreateInput) tea.Cmd {
	return func() tea.Msg {
		url, err := c.Create(context.Background(), in)
		return prCreatedMsg{url: url, err: err}
	}
}

// ── model ─────────────────────────────────────────────────────────────────────

const (
	prTitleLimit = 256
	prBodyLimit  = 20000
)

func newPRModel() prModel {
	title := textinput.New()
	title.CharLimit = prTitleLimit
	base := textinput.New()
	base.CharLimit = 200
	body := textarea.New()
	body.CharLimit = prBodyLimit
	body.ShowLineNumbers = false
	body.SetHeight(10)
	aiName, aiOK := ai.Available()
	return prModel{
		form:        prForm{title: title, base: base, body: body},
		aiName:      aiName,
		aiAvailable: aiOK,
	}
}

func (m prModel) Init() tea.Cmd { return prSetup }

func (m prModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeForm()

	case prSetupMsg:
		m.loaded = true
		m.setupErr = msg.err
		if msg.err != nil {
			return m, nil
		}
		m.client, m.branch = msg.client, msg.branch
		m.current, m.curDone = nil, m.branch == ""
		if m.branch == "" {
			return m, nil
		}
		return m, prLoadCurrent(m.client)

	case prCurrentMsg:
		m.curDone = true
		m.current = msg.pr
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		}

	case prListMsg:
		m.listOK[msg.view] = true
		m.lists[msg.view] = msg.prs
		if m.cursor[msg.view] >= len(msg.prs) {
			m.cursor[msg.view] = max(0, len(msg.prs)-1)
		}
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		}

	case prCheckoutMsg:
		m.running = ""
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.okMsg = i18n.Tf("pr.checked_out", msg.number)
		m.view = prViewCurrent
		return m, prSetup // the branch changed

	case prFormMsg:
		m.running = ""
		f := &m.form
		f.open, f.focus, f.confirm = true, 0, false
		f.hasUpstream, f.unpushed = msg.hasUpstream, msg.unpushed
		f.baseRef, f.commits = msg.baseRef, msg.commits
		f.title.SetValue(msg.title)
		f.base.SetValue(msg.base)
		f.body.SetValue(msg.body)
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		}
		m.resizeForm()
		return m, m.focusForm()

	case prDraftMsg:
		m.running = ""
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		if msg.title != "" {
			m.form.title.SetValue(msg.title)
		}
		m.form.body.SetValue(msg.body)

	case prCreatedMsg:
		m.running = ""
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.form.open = false
		m.okMsg = i18n.Tf("pr.created", msg.url)
		m.view = prViewCurrent
		m.listOK[prViewMine] = false
		return m, prLoadCurrent(m.client)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.running != "" {
			return m, nil
		}
		if m.form.open {
			return m.updateForm(msg)
		}
		return m.updateMain(msg)
	}

	// Cursor blink and other textarea/textinput messages.
	if m.form.open {
		return m.updateFormInputs(msg)
	}
	return m, nil
}

// switchView shows v and loads its list the first time.
func (m prModel) switchView(v prView) (tea.Model, tea.Cmd) {
	m.view = v
	if v != prViewCurrent && !m.listOK[v] {
		return m, prLoadList(m.client, v)
	}
	return m, nil
}

func (m prModel) updateMain(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.confirmCheckout {
		m.confirmCheckout = false
		if pr, ok := m.selected(); ok && (key == "y" || key == "Y") {
			m.running = "pr checkout"
			return m, prCheckout(m.client, pr.Number)
		}
		return m, nil
	}
	if key == "q" || key == "esc" {
		return m, tea.Quit
	}
	if m.client == nil {
		return m, nil
	}
	m.errMsg, m.okMsg = "", ""
	list := m.lists[m.view]
	switch key {
	case "tab":
		return m.switchView((m.view + 1) % prViewCount)
	case "shift+tab":
		return m.switchView((m.view + prViewCount - 1) % prViewCount)
	case "1", "2", "3":
		return m.switchView(prView(key[0] - '1'))
	case "r":
		if m.view == prViewCurrent {
			m.curDone = false
			return m, prSetup
		}
		m.listOK[m.view] = false
		return m.switchView(m.view)
	case "up", "k":
		if m.cursor[m.view] > 0 {
			m.cursor[m.view]--
		}
	case "down", "j":
		if m.cursor[m.view] < len(list)-1 {
			m.cursor[m.view]++
		}
	case "g":
		m.cursor[m.view] = 0
	case "G":
		m.cursor[m.view] = max(0, len(list)-1)
	case "enter", "c":
		if _, ok := m.selected(); ok {
			m.confirmCheckout = true
		}
	case "n":
		return m.openForm()
	}
	return m, nil
}

// selected is the highlighted pull request in a list view.
func (m prModel) selected() (gh.PR, bool) {
	if m.view == prViewCurrent {
		return gh.PR{}, false
	}
	list := m.lists[m.view]
	if c := m.cursor[m.view]; c < len(list) {
		return list[c], true
	}
	return gh.PR{}, false
}

func (m prModel) openForm() (tea.Model, tea.Cmd) {
	switch {
	case m.branch == "":
		m.errMsg = i18n.T("pr.detached")
	case !m.curDone:
		// Wait for the current PR so an existing one is not duplicated.
	case m.current != nil && m.current.State == "OPEN":
		m.errMsg = i18n.Tf("pr.exists", m.current.Number)
	default:
		m.running = "repo view"
		return m, prPrepareForm(m.client, m.branch)
	}
	return m, nil
}

func (m *prModel) focusForm() tea.Cmd {
	f := &m.form
	f.title.Blur()
	f.base.Blur()
	f.body.Blur()
	switch f.focus {
	case 0:
		return f.title.Focus()
	case 1:
		return f.base.Focus()
	default:
		return f.body.Focus()
	}
}

func (m *prModel) resizeForm() {
	w := m.width - 4
	if w <= 0 || w > 100 {
		w = 100
	}
	m.form.title.Width = w - 14
	m.form.base.Width = w - 14
	m.form.body.SetWidth(w)
	h := m.height - 16
	if h < 4 {
		h = 4
	}
	if h > 15 {
		h = 15
	}
	m.form.body.SetHeight(h)
}

func (m prModel) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.form
	key := msg.String()
	if f.confirm {
		f.confirm = false
		if key == "y" || key == "Y" {
			m.running = "pr create"
			return m, prCreate(m.client, gh.CreateInput{
				Title: strings.TrimSpace(f.title.Value()),
				Body:  f.body.Value(),
				Base:  strings.TrimSpace(f.base.Value()),
			})
		}
		return m, nil
	}
	switch key {
	case "esc":
		f.open = false
		m.errMsg = ""
		return m, nil
	case "tab":
		f.focus = (f.focus + 1) % 3
		return m, m.focusForm()
	case "shift+tab":
		f.focus = (f.focus + 2) % 3
		return m, m.focusForm()
	case "enter":
		if f.focus < 2 {
			f.focus++
			return m, m.focusForm()
		}
	case "ctrl+g":
		m.errMsg = ""
		base := strings.TrimSpace(f.base.Value())
		m.running = "draft"
		return m, prDraft(base, m.branch, m.aiAvailable)
	case "ctrl+s":
		m.errMsg = ""
		base := strings.TrimSpace(f.base.Value())
		switch {
		case strings.TrimSpace(f.title.Value()) == "":
			m.errMsg = i18n.T("pr.title_required")
		case git.ValidateRefName(base) != nil:
			m.errMsg = git.ValidateRefName(base).Error()
		case base == m.branch:
			m.errMsg = i18n.T("pr.same_branch")
		case !f.hasUpstream:
			m.errMsg = i18n.T("pr.needs_push")
		default:
			f.confirm = true
		}
		return m, nil
	}
	return m.updateFormInputs(msg)
}

func (m prModel) updateFormInputs(msg tea.Msg) (tea.Model, tea.Cmd) {
	f := &m.form
	var cmd tea.Cmd
	switch f.focus {
	case 0:
		f.title, cmd = f.title.Update(msg)
	case 1:
		f.base, cmd = f.base.Update(msg)
	default:
		f.body, cmd = f.body.Update(msg)
	}
	return m, cmd
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m prModel) View() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito pr"))
	if m.branch != "" {
		sb.WriteString(style.Dimmed.Render(i18n.T("pr.branch")) + prBranchStyle.Render(m.branch))
	}
	sb.WriteString("\n")

	if !m.loaded {
		sb.WriteString(style.Dimmed.Render(i18n.T("common.loading")))
		return sb.String()
	}
	if m.setupErr != nil {
		sb.WriteString("\n" + m.wrap(style.Failure.Render(m.setupNotice())) + "\n")
		if errors.Is(m.setupErr, gh.ErrNotLoggedIn) {
			sb.WriteString(m.wrap(style.Dimmed.Render(m.setupErr.Error())) + "\n")
		}
		sb.WriteString("\n" + style.Dimmed.Render(i18n.T("pr.hint_quit")))
		return sb.String()
	}
	if m.form.open {
		sb.WriteString(m.viewForm())
		return strings.TrimRight(sb.String(), "\n")
	}

	sb.WriteString(m.viewTabs() + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("pr.hint")) + "\n\n")

	if pr, ok := m.selected(); ok && m.confirmCheckout {
		sb.WriteString(m.wrap(style.Failure.Render(i18n.Tf("pr.confirm_checkout", pr.Number, pr.HeadRef))) + "\n")
		sb.WriteString(style.Label.Render(i18n.T("common.confirm_yn")) + "\n\n")
	}
	sb.WriteString(m.viewStatusLines())

	if m.view == prViewCurrent {
		sb.WriteString(m.viewCurrent())
	} else {
		sb.WriteString(m.viewList())
	}
	return strings.TrimRight(sb.String(), "\n")
}

func (m prModel) setupNotice() string {
	if errors.Is(m.setupErr, gh.ErrNotInstalled) {
		return i18n.T("pr.no_gh")
	}
	if errors.Is(m.setupErr, gh.ErrNotLoggedIn) {
		return i18n.T("pr.no_auth")
	}
	return m.setupErr.Error()
}

func (m prModel) viewStatusLines() string {
	var sb strings.Builder
	if m.running != "" {
		label := i18n.Tf("pr.running", m.running)
		if m.running == "draft" {
			label = i18n.T("pr.drafting")
		}
		sb.WriteString(style.Label.Render(label) + "\n\n")
	}
	if m.errMsg != "" {
		sb.WriteString(m.wrap(style.Failure.Render("! "+m.errMsg)) + "\n\n")
	}
	if m.okMsg != "" {
		sb.WriteString(m.wrap(style.Success.Render("✓ "+m.okMsg)) + "\n\n")
	}
	return sb.String()
}

func (m prModel) viewTabs() string {
	names := []string{i18n.T("pr.tab_current"), i18n.T("pr.tab_mine"), i18n.T("pr.tab_review")}
	parts := make([]string, len(names))
	for i, n := range names {
		label := fmt.Sprintf("%d %s", i+1, n)
		if prView(i) == m.view {
			parts[i] = style.Selected.Render(label)
		} else {
			parts[i] = style.Dimmed.Render(label)
		}
	}
	return strings.Join(parts, " ")
}

func (m prModel) viewCurrent() string {
	switch {
	case m.branch == "":
		return m.wrap(style.Failure.Render(i18n.T("pr.detached"))) + "\n"
	case !m.curDone:
		return style.Dimmed.Render(i18n.T("common.loading")) + "\n"
	case m.current == nil:
		return m.wrap(style.Dimmed.Render(i18n.Tf("pr.none_current", m.branch))) + "\n"
	}
	pr := m.current
	var sb strings.Builder
	sb.WriteString(prNumberStyle.Render(fmt.Sprintf("#%d", pr.Number)) + " " + m.wrap(prTitleStyle.Render(pr.Title)) + "\n")
	sb.WriteString(style.Label.Render(i18n.T("pr.state")) + prStateText(pr.DisplayState()) + "   ")
	sb.WriteString(style.Label.Render(i18n.T("pr.review")) + reviewText(pr.Review) + "   ")
	sb.WriteString(style.Label.Render(i18n.T("pr.checks")) + checksText(pr.Checks) + "\n")
	sb.WriteString(prBranchStyle.Render(pr.HeadRef) + style.Dimmed.Render("→") + prBranchStyle.Render(pr.BaseRef))
	if pr.Author != "" {
		sb.WriteString(style.Dimmed.Render("@" + pr.Author))
	}
	sb.WriteString("\n" + style.Dimmed.Render(pr.URL) + "\n")
	if pr.Body != "" {
		lines := strings.Split(pr.Body, "\n")
		if len(lines) > prBodyLines {
			lines = append(lines[:prBodyLines], "…")
		}
		sb.WriteString("\n")
		for _, l := range lines {
			sb.WriteString(style.Dimmed.MaxWidth(m.width).Render(l) + "\n")
		}
	}
	return sb.String()
}

func (m prModel) viewList() string {
	if !m.listOK[m.view] {
		return style.Dimmed.Render(i18n.T("common.loading")) + "\n"
	}
	list := m.lists[m.view]
	if len(list) == 0 {
		return style.Dimmed.Render(i18n.T("pr.none_list")) + "\n"
	}
	var sb strings.Builder
	for i, pr := range list {
		row := prNumberStyle.Render(fmt.Sprintf("#%-5d", pr.Number)) + " " +
			prStateText(pr.DisplayState()) + "  " + checksText(pr.Checks) + "  " +
			pr.Title + "  " + prBranchStyle.Render(pr.HeadRef)
		if pr.Author != "" && m.view == prViewReview {
			row += style.Dimmed.Render("@" + pr.Author)
		}
		row = lipgloss.NewStyle().MaxWidth(max(0, m.width-2)).Render(row)
		if i == m.cursor[m.view] {
			sb.WriteString(cursorGlyp.Render("▶") + " " + selRowBg.Render(row) + "\n")
		} else {
			sb.WriteString("  " + row + "\n")
		}
	}
	return sb.String()
}

func (m prModel) viewForm() string {
	f := m.form
	var sb strings.Builder
	sb.WriteString(style.Dimmed.Render(i18n.T("pr.hint_form")) + "\n\n")
	labels := []string{i18n.T("pr.form_title"), i18n.T("pr.form_base"), i18n.T("pr.form_body")}
	width := 0
	for _, l := range labels {
		width = max(width, lipgloss.Width(l))
	}
	for i, l := range labels {
		st := style.Label.Padding(0, 1)
		if i == f.focus {
			st = style.Selected
		}
		labels[i] = st.Width(width + 2).Render(l)
	}
	sb.WriteString(labels[0] + " " + f.title.View() + "\n")
	sb.WriteString(labels[1] + " " + f.base.View() + "\n")
	if f.baseRef != "" {
		base := strings.TrimPrefix(strings.TrimPrefix(f.baseRef, "refs/remotes/"), "refs/heads/")
		sb.WriteString(style.Dimmed.Render(i18n.Tf("pr.form_commits", f.commits, base)) + "\n")
	}
	if !f.hasUpstream {
		sb.WriteString(m.wrap(style.Dimmed.Render(i18n.T("pr.needs_push"))) + "\n")
	}
	sb.WriteString(labels[2] + "\n" + f.body.View() + "\n")
	if m.aiAvailable {
		sb.WriteString(m.wrap(style.Dimmed.Render(i18n.Tf("pr.form_ai", m.aiName))) + "\n")
	} else {
		sb.WriteString(m.wrap(style.Dimmed.Render(i18n.T("pr.form_no_ai"))) + "\n")
	}
	sb.WriteString("\n")
	if f.confirm {
		sb.WriteString(m.wrap(style.Failure.Render(i18n.Tf("pr.confirm_create", m.branch, strings.TrimSpace(f.base.Value())))) + "\n")
		if f.unpushed > 0 {
			sb.WriteString(m.wrap(style.Dimmed.Render(i18n.Tf("pr.unpushed", f.unpushed))) + "\n")
		}
		sb.WriteString(style.Label.Render(i18n.T("common.confirm_yn")) + "\n\n")
	}
	sb.WriteString(m.viewStatusLines())
	return sb.String()
}

func prStateText(state string) string {
	st, ok := prStateStyles[state]
	if !ok {
		st = style.Label
	}
	return st.Render(state)
}

func reviewText(r gh.Review) string {
	switch r {
	case gh.ReviewApproved:
		return prPassStyle.Render(i18n.T("pr.review_approved"))
	case gh.ReviewChangesRequested:
		return prFailStyle.Render(i18n.T("pr.review_changes"))
	case gh.ReviewRequired:
		return prPendStyle.Render(i18n.T("pr.review_required"))
	}
	return style.Dimmed.Render(i18n.T("pr.review_none"))
}

// checksText summarizes checks as ✓passed ✗failed ●pending –skipped,
// leaving out zero counts.
func checksText(c gh.Checks) string {
	if c.Total() == 0 {
		return style.Dimmed.Render(i18n.T("pr.checks_none"))
	}
	var parts []string
	add := func(n int, glyph string, st lipgloss.Style) {
		if n > 0 {
			parts = append(parts, st.Render(fmt.Sprintf("%s%d", glyph, n)))
		}
	}
	add(c.Passed, "✓", prPassStyle)
	add(c.Failed, "✗", prFailStyle)
	add(c.Pending, "●", prPendStyle)
	add(c.Skipped, "–", lipgloss.NewStyle().Foreground(style.Muted))
	return strings.Join(parts, " ")
}

// wrap folds long messages to the terminal width instead of cutting them.
func (m prModel) wrap(s string) string {
	if m.width <= 0 {
		return s
	}
	return lipgloss.NewStyle().Width(m.width).Render(s)
}

// RunPR opens the GitHub pull request screen.
func RunPR() {
	if _, err := newProgram(newPRModel(), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

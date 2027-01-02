package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/graph"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// ── lipgloss styles for the commit list ──────────────────────────────────────

var (
	hashStyle   = lipgloss.NewStyle().Foreground(style.Yellow).Bold(true)
	dateStyle   = lipgloss.NewStyle().Foreground(style.Green)
	msgStyle    = lipgloss.NewStyle().Foreground(style.Text)
	authorStyle = lipgloss.NewStyle().Foreground(style.MutedAlt)

	selBar     = lipgloss.NewStyle().Background(style.SelBg)
	selHash    = hashStyle.Background(style.SelBg)
	selDate    = dateStyle.Background(style.SelBg)
	selMsg     = msgStyle.Bold(true).Background(style.SelBg)
	selAuthor  = authorStyle.Background(style.SelBg)
	cursorGlyp = lipgloss.NewStyle().Foreground(style.Accent).Bold(true)
	mergeStyle = lipgloss.NewStyle().Foreground(style.Purple).Bold(true)
)

// ── model ────────────────────────────────────────────────────────────────────

type logPane int

const (
	paneList   logPane = iota
	paneDetail         // showing git show output
)

const (
	// logLimit is how many commits the list loads up front.
	logLimit = 500
	// deepSearchLimit caps matches returned by a full-history search.
	deepSearchLimit = 1000
)

type logModel struct {
	commits []git.CommitEntry
	filter  git.LogFilter // options and paths given to `gito log`
	// truncated is true when history is longer than what was loaded, so a
	// committed search (enter) has to walk the full history via git.
	truncated bool
	cursor    int
	offset    int // first visible row index
	pane      logPane

	// search narrows the list; searching is true while the input has focus.
	search    textinput.Model
	searching bool

	// Full-history search state. Results apply only while the input still
	// holds deepQuery; editing the query falls back to local filtering.
	deepQuery   string
	deepDone    bool
	deepResults []git.CommitEntry
	deepErr     error
	// deepCancel stops the in-flight history search; nil when none runs.
	deepCancel context.CancelFunc

	// loadingMore is true while the next page of history is being read.
	loadingMore bool
	pageErr     error
	// gen is bumped when m or t reloads the list, so pages read for the
	// previous filter are dropped.
	gen int

	// With filter.Graph, rows[i] is the lane layout of commits[i] and builder
	// holds the lanes open after the last loaded commit.
	rows    []graph.Row
	builder *graph.Builder

	detail git.CommitEntry // commit shown in the detail pane
	// detailParents are the recorded parents of the detail commit, read with
	// the detail. For a merge, detailParent picks the diff: 0 is git's
	// combined diff, n compares with parent n.
	detailParents []string
	detailParent  int

	vp        viewport.Model
	vpReady   bool
	vpContent string // raw content waiting to be set when vp is init'd

	width  int
	height int
}

func newLogModel(commits []git.CommitEntry) logModel {
	search := textinput.New()
	search.Placeholder = i18n.T("log.ph_search")
	search.CharLimit = 200
	return logModel{search: search, builder: &graph.Builder{}}.appendCommits(commits)
}

// cleanCommit removes terminal control sequences from the repository text of
// c and folds its whitespace, so each field fits on one line.
func cleanCommit(c git.CommitEntry) git.CommitEntry {
	c.Subject, c.Author = oneLine(c.Subject), oneLine(c.Author)
	if c.Refs != nil {
		refs := make([]git.Ref, len(c.Refs))
		for i, r := range c.Refs {
			r.Name = oneLine(r.Name)
			refs[i] = r
		}
		c.Refs = refs
	}
	return c
}

// appendCommits adds the next loaded commits and, with the graph on, lays
// out their lanes after the ones already placed.
func (m logModel) appendCommits(entries []git.CommitEntry) logModel {
	if m.builder == nil {
		m.builder = &graph.Builder{}
	}
	for _, c := range entries {
		c = cleanCommit(c)
		m.commits = append(m.commits, c)
		if m.filter.Graph {
			m.rows = append(m.rows, m.builder.Next(graph.Commit{Hash: c.Hash, Parents: c.ListedParents()}))
		}
	}
	return m
}

// reload drops the loaded list and reads it again from the first page, after
// m or t changed what git log returns. The search text stays.
func (m logModel) reload() (logModel, tea.Cmd) {
	m = m.cancelDeep()
	m.deepQuery, m.deepDone, m.deepResults, m.deepErr = "", false, nil, nil
	m.gen++
	m.commits, m.rows, m.builder = nil, nil, &graph.Builder{}
	m.cursor, m.offset = 0, 0
	m.truncated, m.pageErr = false, nil
	m.loadingMore = true
	return m, loadPage(m.gen, 0, m.filter)
}

// graphShown reports whether the list draws lanes: the graph is on and the
// whole loaded list is shown, since lanes of a search result would be wrong.
func (m logModel) graphShown() bool {
	return m.filter.Graph && strings.TrimSpace(m.search.Value()) == "" && len(m.rows) == len(m.commits)
}

// matchCommit reports whether c matches every whitespace-separated term of
// query (case-insensitive). A term matches a substring of the subject or
// author, or a prefix of the full hash.
func matchCommit(c git.CommitEntry, query string) bool {
	for _, term := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(strings.ToLower(c.Subject), term) &&
			!strings.Contains(strings.ToLower(c.Author), term) &&
			!strings.HasPrefix(strings.ToLower(c.Hash), term) {
			return false
		}
	}
	return true
}

// filtered returns the commits matching the current search query.
func (m logModel) filtered() []git.CommitEntry {
	q := strings.TrimSpace(m.search.Value())
	if q == "" {
		return m.commits
	}
	if m.deepDone && q == m.deepQuery && m.deepErr == nil {
		return m.deepResults
	}
	var out []git.CommitEntry
	for _, c := range m.commits {
		if matchCommit(c, q) {
			out = append(out, c)
		}
	}
	return out
}

// cancelDeep stops a running history search, if any. The search's query is
// forgotten so re-entering it starts a fresh search instead of waiting on
// the cancelled one.
func (m logModel) cancelDeep() logModel {
	if m.deepCancel != nil {
		m.deepCancel()
		m.deepCancel = nil
		if !m.deepDone {
			m.deepQuery = ""
		}
	}
	return m
}

func (m logModel) quit() (tea.Model, tea.Cmd) {
	return m.cancelDeep(), tea.Quit
}

// maybeLoadMore fetches the next page once the cursor reaches the last
// loaded commit of an unfiltered, truncated list.
func (m logModel) maybeLoadMore() (logModel, tea.Cmd) {
	if !m.truncated || m.loadingMore || m.search.Value() != "" || m.cursor < len(m.commits)-1 {
		return m, nil
	}
	m.loadingMore = true
	return m, loadPage(m.gen, len(m.commits), m.filter)
}

// deepPending reports whether a full-history search for the current query is
// still running.
func (m logModel) deepPending() bool {
	return !m.deepDone && m.deepQuery != "" && m.deepQuery == strings.TrimSpace(m.search.Value())
}

// ── tea messages ─────────────────────────────────────────────────────────────

// detailReadyMsg carries a commit detail. parent is 0 for git show and n for
// the diff against parent n; a message for another commit or choice is stale.
// parents is set with the git show detail.
type detailReadyMsg struct {
	hash    string
	parent  int
	content string
	parents []string
}

type deepSearchMsg struct {
	query   string
	results []git.CommitEntry
	err     error
}

type logPageMsg struct {
	gen     int
	skip    int
	entries []git.CommitEntry
	err     error
}

func loadPage(gen, skip int, f git.LogFilter) tea.Cmd {
	return func() tea.Msg {
		entries, err := git.GetLogPage(skip, logLimit, f)
		return logPageMsg{gen: gen, skip: skip, entries: entries, err: err}
	}
}

func searchHistory(ctx context.Context, query string, f git.LogFilter) tea.Cmd {
	return func() tea.Msg {
		res, err := git.SearchLog(ctx, func(c git.CommitEntry) bool {
			return matchCommit(c, query)
		}, deepSearchLimit, f)
		return deepSearchMsg{query: query, results: res, err: err}
	}
}

func fetchDetail(hash string) tea.Cmd {
	return func() tea.Msg {
		out, err := git.GetCommitDetail(hash)
		if err != nil {
			return detailReadyMsg{hash: hash, content: "Error loading detail: " + err.Error()}
		}
		parents, _ := git.GetParents(hash) // without them the parent choice is off
		return detailReadyMsg{hash: hash, content: out, parents: parents}
	}
}

// fetchParentDiff reads the diff of hash against parent, its parent number n.
func fetchParentDiff(hash, parent string, n int) tea.Cmd {
	return func() tea.Msg {
		out, err := git.GetParentDiff(hash, parent)
		if err != nil {
			out = "Error loading detail: " + err.Error()
		}
		return detailReadyMsg{hash: hash, parent: n, content: out}
	}
}

// openDetail shows c in the detail pane, starting on git show's output.
func (m logModel) openDetail(c git.CommitEntry) (logModel, tea.Cmd) {
	m.pane = paneDetail
	m.vpReady = false
	m.detail = c
	m.detailParents, m.detailParent = nil, 0
	return m, fetchDetail(c.Hash)
}

// ── Init ─────────────────────────────────────────────────────────────────────

func (m logModel) Init() tea.Cmd { return nil }

// ── Update ───────────────────────────────────────────────────────────────────

func (m logModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	// ---- window resize ----
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.pane == paneDetail {
			if m.vpReady {
				m.vp.Width = msg.Width
				m.vp.Height = m.detailHeight()
			}
		}
		return m, nil

	// ---- detail content loaded ----
	case detailReadyMsg:
		if msg.hash != "" && (msg.hash != m.detail.Hash || msg.parent != m.detailParent) {
			return m, nil // for another commit or parent choice
		}
		if msg.hash != "" && msg.parent == 0 {
			m.detailParents = msg.parents
		}
		m.vpContent = msg.content
		m.vp = viewport.New(m.width, m.detailHeight())
		m.vp.SetContent(msg.content)
		m.vpReady = true
		return m, nil

	// ---- full-history search finished ----
	case deepSearchMsg:
		if msg.query != m.deepQuery || errors.Is(msg.err, context.Canceled) {
			return m, nil // stale: a newer search superseded it
		}
		m.deepCancel = nil
		m.deepDone = true
		m.deepResults = nil
		for _, c := range msg.results {
			m.deepResults = append(m.deepResults, cleanCommit(c))
		}
		m.deepErr = msg.err
		m.cursor, m.offset = 0, 0
		return m, nil

	// ---- next page of history ----
	case logPageMsg:
		if msg.gen != m.gen || msg.skip != len(m.commits) {
			return m, nil // stale
		}
		m.loadingMore = false
		if msg.err != nil {
			m.pageErr = msg.err
			m.truncated = false // stop retrying on every keypress
			return m, nil
		}
		m = m.appendCommits(msg.entries)
		m.truncated = len(msg.entries) == logLimit
		return m, nil

	// ---- keyboard ----
	case tea.KeyMsg:
		if m.pane == paneDetail {
			return m.updateDetail(msg)
		}
		if m.searching {
			return m.updateSearch(msg)
		}
		return m.updateList(msg)
	}
	if m.searching {
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}
	return m, nil
}

// updateSearch handles keys while the search input is focused. The list is
// filtered live; enter keeps the filter and returns to navigation, esc clears it.
func (m logModel) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "esc":
		m = m.cancelDeep()
		m.search.SetValue("")
		m.search.Blur()
		m.searching = false
		m.cursor, m.offset = 0, 0
		return m, nil
	case "enter":
		m.search.Blur()
		m.searching = false
		q := strings.TrimSpace(m.search.Value())
		if m.truncated && q != "" && q != m.deepQuery {
			m = m.cancelDeep()
			ctx, cancel := context.WithCancel(context.Background())
			m.deepCancel = cancel
			m.deepQuery = q
			m.deepDone = false
			m.deepResults, m.deepErr = nil, nil
			return m, searchHistory(ctx, q, m.filter)
		}
		return m, nil
	case "up", "down":
		return m.updateList(msg)
	}
	prev := m.search.Value()
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	if m.search.Value() != prev {
		m.cursor, m.offset = 0, 0
		if !m.deepDone {
			m = m.cancelDeep() // the running search is for the old query
		}
	}
	return m, cmd
}

func (m logModel) detailHeight() int {
	h := m.height - 3 // header (2 lines) + blank line
	if h < 1 {
		h = 1
	}
	return h
}

func (m logModel) visibleRows() int {
	v := m.height - 3 // title + hint + blank
	if m.searching || m.search.Value() != "" {
		v -= 2 // search line + blank
	}
	if v < 1 {
		return 10
	}
	return v
}

func (m logModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vis := m.visibleRows()
	commits := m.filtered()
	switch msg.String() {
	case "esc":
		// esc first clears an active filter, then quits.
		if m.search.Value() != "" {
			m = m.cancelDeep()
			m.search.SetValue("")
			m.cursor, m.offset = 0, 0
			return m, nil
		}
		return m.quit()
	case "ctrl+c", "q":
		return m.quit()
	case "/":
		m.searching = true
		return m, m.search.Focus()
	case "m": // all → merges only → no merges
		m.filter.Merges = (m.filter.Merges + 1) % 3
		return m.reload()
	case "t":
		m.filter.Graph = !m.filter.Graph
		return m.reload()
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			if m.cursor < m.offset {
				m.offset = m.cursor
			}
		}
	case "down", "j":
		if m.cursor < len(commits)-1 {
			m.cursor++
			if m.cursor >= m.offset+vis {
				m.offset = m.cursor - vis + 1
			}
		}
		return m.maybeLoadMore()
	case "g": // jump to top
		m.cursor = 0
		m.offset = 0
	case "G": // jump to bottom
		m.cursor = len(commits) - 1
		if m.cursor < 0 {
			m.cursor = 0
		}
		if m.cursor-vis+1 > 0 {
			m.offset = m.cursor - vis + 1
		}
		return m.maybeLoadMore()
	case "enter":
		if m.cursor >= len(commits) {
			return m, nil
		}
		return m.openDetail(commits[m.cursor])
	}
	return m, nil
}

func (m logModel) updateDetail(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		m.pane = paneList
		m.vpReady = false
		return m, nil
	case "p":
		n := len(m.detailParents)
		if n < 2 {
			break
		}
		m.detailParent = (m.detailParent + 1) % (n + 1)
		m.vpReady = false
		if m.detailParent == 0 {
			return m, fetchDetail(m.detail.Hash)
		}
		return m, fetchParentDiff(m.detail.Hash, m.detailParents[m.detailParent-1], m.detailParent)
	}
	if m.vpReady {
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	return m, nil
}

// ── View ─────────────────────────────────────────────────────────────────────

func (m logModel) View() string {
	if m.pane == paneDetail {
		return m.viewDetail()
	}
	return m.viewList()
}

func (m logModel) viewList() string {
	var sb strings.Builder
	width := m.width
	if width <= 0 {
		width = 80
	}

	// header
	commits := m.filtered()
	title := "gito log"
	if d := describeFilter(m.filter); d != "" {
		title += "  ›  " + d
	}
	sb.WriteString(style.Title.Render(title))
	if m.filter.Graph {
		sb.WriteString(style.Dimmed.Render("  · " + i18n.T("log.graph_on")))
	}
	total := fmt.Sprintf("%d", len(m.commits))
	if m.truncated {
		total += "+"
	}
	switch {
	case m.deepPending():
		sb.WriteString(style.Dimmed.Render("  " + i18n.T("log.searching_history")))
	case m.deepDone && m.deepQuery == strings.TrimSpace(m.search.Value()) && m.deepErr != nil:
		sb.WriteString(style.Failure.Render("  " + m.deepErr.Error()))
	case m.deepDone && m.deepQuery == strings.TrimSpace(m.search.Value()):
		sb.WriteString(style.Dimmed.Render(fmt.Sprintf("  %d %s", len(commits), i18n.T("log.full_history"))))
	case len(commits) == len(m.commits):
		sb.WriteString(style.Dimmed.Render(fmt.Sprintf("  %s commits", total)))
	default:
		sb.WriteString(style.Dimmed.Render(fmt.Sprintf("  %d / %s commits", len(commits), total)))
	}
	if m.loadingMore {
		sb.WriteString(style.Dimmed.Render("  " + i18n.T("log.loading_more")))
	}
	if m.pageErr != nil {
		sb.WriteString(style.Failure.Render("  " + m.pageErr.Error()))
	}
	sb.WriteString("\n")
	hint := i18n.T("log.hint_list")
	if m.searching {
		hint = i18n.T("log.hint_search")
	}
	sb.WriteString(style.Dimmed.Render(fitWidth(hint, width-2))) // Dimmed pads both sides
	sb.WriteString("\n\n")
	if m.searching || m.search.Value() != "" {
		sb.WriteString(style.Label.Render(i18n.T("common.search")) + m.search.View() + "\n\n")
	}

	if len(commits) == 0 {
		if m.deepPending() || m.loadingMore {
			return sb.String()
		}
		key := "log.no_match"
		switch {
		case len(m.commits) == 0:
			key = "log.none_filter" // a reload after m found nothing
		case m.truncated && strings.TrimSpace(m.search.Value()) != m.deepQuery:
			key = "log.no_match_more" // local miss; history beyond the first page is unsearched
		}
		msg := i18n.T(key)
		if key == "log.none_filter" {
			msg = "  " + msg
		}
		sb.WriteString(style.Dimmed.Render(msg) + "\n")
		return sb.String()
	}

	vis := m.visibleRows()
	end := min(m.offset+vis, len(commits))
	lanes, pad := 0, 0
	if m.graphShown() {
		lanes = graphLaneLimit(width)
		for i := m.offset; i < end; i++ {
			pad = max(pad, m.rows[i].Pad(lanes))
		}
	}
	for i := m.offset; i < end; i++ {
		cells := ""
		if m.graphShown() {
			cells = renderGraphCells(m.rows[i], lanes, pad, isHead(commits[i]))
		}
		sb.WriteString(renderLogRow(commits[i], i == m.cursor, cells, pad, width) + "\n")
	}

	// Header (3 lines) + visibleRows rows fill the screen exactly; a trailing
	// newline would add one more line and scroll the title off the top.
	return strings.TrimSuffix(sb.String(), "\n")
}

// mergeSegments renders the badge of a merge commit: its number of parents
// and, when the subject names it, the merged branch.
func mergeSegments(c git.CommitEntry) []segment {
	if !c.IsMerge() {
		return nil
	}
	text := i18n.Tf("log.merge_badge", len(c.Parents))
	if b := oneLine(git.MergedBranch(c.Subject)); b != "" {
		text += " ← " + b
	}
	return []segment{{"[" + text + "] ", mergeStyle}}
}

// renderLogRow draws one commit in width columns: cursor, optional lanes
// (cells, pad columns wide), hash, then on terminals 60 columns or wider the
// date, then the merge badge, refs and subject, and the author when room is
// left. Text is cut by display width, so Hangul counts as two columns.
func renderLogRow(c git.CommitEntry, sel bool, cells string, pad, width int) string {
	prefix := "  "
	hs, ds, ms, as := hashStyle, dateStyle, msgStyle, authorStyle
	if sel {
		prefix = graphCursorMark
		hs, ds, ms, as = selHash, selDate, selMsg, selAuthor
	}
	line := prefix
	budget := width - 2
	if cells != "" {
		line += cells + " "
		budget -= pad + 1
	}
	line += hs.Render(c.Short) + " "
	budget -= lipgloss.Width(c.Short) + 1

	var segs, tail []segment
	tailWidth := 0
	if width >= 60 {
		segs = append(segs, segment{c.Date + " ", ds})
		author := fitWidth(c.Author, 16)
		tail = []segment{{" (" + author + ")", as}}
		tailWidth = lipgloss.Width(author) + 3
		if budget-lipgloss.Width(c.Date)-1-tailWidth < 10 {
			tail, tailWidth = nil, 0
		}
	}
	segs = append(segs, mergeSegments(c)...)
	segs = append(segs, refSegments(c.Refs)...)
	segs = append(segs, segment{c.Subject, ms})
	line += fitSegments(segs, budget-tailWidth)
	if tail != nil {
		line += fitSegments(tail, tailWidth)
	}
	return line
}

func (m logModel) viewDetail() string {
	c := m.detail

	width := m.width
	if width <= 0 {
		width = 80
	}
	hint := i18n.T("log.hint_detail")
	if n := len(m.detailParents); n > 1 {
		mode := i18n.T("log.diff_combined")
		if m.detailParent > 0 {
			p := m.detailParents[m.detailParent-1]
			if len(p) > 7 {
				p = p[:7]
			}
			mode = i18n.Tf("log.diff_parent", m.detailParent, n, p)
		}
		hint = mode + "   " + i18n.T("log.hint_detail_merge") + "   " + hint
	}
	header := style.Title.Render("gito log  ›  detail") + "\n" +
		hashStyle.Render(c.Short) + "  " +
		dateStyle.Render(c.Date) + "  " +
		msgStyle.Render(c.Subject) + "  " +
		authorStyle.Render("("+c.Author+")") + "\n" +
		style.Dimmed.Render(fitWidth(hint, width-2)) + "\n\n"

	if !m.vpReady {
		return header + style.Dimmed.Render("  "+i18n.T("common.loading"))
	}
	return header + m.vp.View()
}

// ── RunLog ───────────────────────────────────────────────────────────────────

// parseLogArgs turns the arguments of `gito log` into a filter. Options are
// spelled as in git and may come before or after paths; everything after "--"
// is a path.
func parseLogArgs(args []string) (git.LogFilter, error) {
	var f git.LogFilter
	options := []struct {
		name  string
		value *string
	}{
		{"-S", &f.Text},
		{"-G", &f.Regex},
		{"--author", &f.Author},
		{"--since", &f.Since},
		{"--until", &f.Until},
	}
next:
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			f.Paths = append(f.Paths, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") {
			f.Paths = append(f.Paths, arg)
			continue
		}
		if mf, ok := map[string]git.MergeFilter{"--merges": git.OnlyMerges, "--no-merges": git.NoMerges}[arg]; ok {
			if f.Merges != git.AllCommits && f.Merges != mf {
				return f, errors.New(i18n.T("log.err_merges"))
			}
			f.Merges = mf
			continue
		}
		for _, o := range options {
			value, attached := strings.CutPrefix(arg, o.name)
			if !attached {
				continue
			}
			if strings.HasPrefix(o.name, "--") && value != "" {
				if !strings.HasPrefix(value, "=") {
					continue // a longer, unknown option
				}
				value = value[1:]
			} else if value == "" && i+1 < len(args) {
				i++
				value = args[i]
			}
			if value == "" {
				return f, errors.New(i18n.Tf("log.err_value", o.name))
			}
			*o.value = value
			continue next
		}
		return f, errors.New(i18n.Tf("log.err_option", arg))
	}
	if f.Text != "" && f.Regex != "" {
		return f, errors.New(i18n.T("log.err_s_and_g")) // git rejects the pair too
	}
	return f, nil
}

// describeFilter renders f for the title, spelled like the command line.
func describeFilter(f git.LogFilter) string {
	var parts []string
	for _, o := range []struct{ name, value string }{
		{"-S ", f.Text},
		{"-G ", f.Regex},
		{"--author=", f.Author},
		{"--since=", f.Since},
		{"--until=", f.Until},
	} {
		if o.value != "" {
			parts = append(parts, o.name+o.value)
		}
	}
	switch f.Merges {
	case git.OnlyMerges:
		parts = append(parts, "--merges")
	case git.NoMerges:
		parts = append(parts, "--no-merges")
	}
	return strings.Join(append(parts, f.Paths...), " ")
}

// RunLog opens the log viewer, limited by the options and paths in args.
func RunLog(args []string) {
	filter, err := parseLogArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, style.Failure.Render(err.Error()))
		os.Exit(1)
	}
	entries, err := git.GetLogPage(0, logLimit, filter)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if len(entries) == 0 {
		switch {
		case !git.HasCommits():
			fmt.Println(i18n.T("log.none"))
		case describeFilter(filter) == strings.Join(filter.Paths, " "):
			fmt.Println(i18n.T("log.none_path"))
		default:
			fmt.Println(i18n.T("log.none_filter"))
		}
		return
	}

	m := newLogModel(entries)
	m.filter = filter // the graph starts off, so no lanes are laid out yet
	m.truncated = len(entries) == logLimit
	p := newProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

package ui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/graph"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
	"github.com/mrkayhyun/gito/internal/termsafe"
)

// graphPage is how many commits the graph reads at a time.
const graphPage = 500

var (
	graphLineStyle  = lipgloss.NewStyle().Foreground(style.Purple)
	graphNodeStyle  = lipgloss.NewStyle().Foreground(style.Yellow).Bold(true)
	refHeadStyle    = lipgloss.NewStyle().Foreground(style.Accent).Bold(true)
	refBranchStyle  = lipgloss.NewStyle().Foreground(style.Green).Bold(true)
	refRemoteStyle  = lipgloss.NewStyle().Foreground(style.Red)
	refTagStyle     = lipgloss.NewStyle().Foreground(style.Orange).Bold(true)
	refPunctStyle   = lipgloss.NewStyle().Foreground(style.MutedAlt)
	graphCursorMark = cursorGlyp.Render("▶") + " "
	// graphDim is style.Dimmed without its padding, so widths add up.
	graphDim = lipgloss.NewStyle().Foreground(style.Muted)
)

// graphModel is the `gito graph` screen: the commit history with branches and
// merges drawn as lanes. Enter opens the same detail screen as `gito log`.
type graphModel struct {
	commits []git.GraphCommit
	rows    []graph.Row    // rows[i] is the layout of commits[i]
	builder *graph.Builder // open lanes after the last loaded commit

	remotes bool // include remote branches
	more    bool // the last page was full, so history may continue
	loading bool
	gen     int // bumped on reload so pages of an earlier load are dropped
	err     error

	cursor, offset int
	width, height  int

	detail *logModel // the commit detail screen, while it is open
}

type graphPageMsg struct {
	gen, skip int
	commits   []git.GraphCommit
	err       error
}

func newGraphModel(remotes bool) graphModel {
	return graphModel{builder: &graph.Builder{}, remotes: remotes}
}

func loadGraphPage(gen, skip int, remotes bool) tea.Cmd {
	return func() tea.Msg {
		commits, err := git.GetGraphPage(skip, graphPage, remotes)
		return graphPageMsg{gen: gen, skip: skip, commits: commits, err: err}
	}
}

// oneLine removes terminal control sequences from repository text and folds
// its whitespace, so it occupies exactly one screen line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(termsafe.Strip(s)), " ")
}

// addPage lays out the commits that follow the loaded ones.
func (m graphModel) addPage(skip int, commits []git.GraphCommit) graphModel {
	if skip != len(m.commits) {
		return m
	}
	for _, c := range commits {
		c.Subject, c.Author = oneLine(c.Subject), oneLine(c.Author)
		refs := make([]git.Ref, len(c.Refs))
		for i, r := range c.Refs {
			r.Name = oneLine(r.Name)
			refs[i] = r
		}
		c.Refs = refs
		m.commits = append(m.commits, c)
		m.rows = append(m.rows, m.builder.Next(graph.Commit{Hash: c.Hash, Parents: c.Parents}))
	}
	m.more = len(commits) == graphPage
	return m
}

func (m graphModel) Init() tea.Cmd { return nil }

func (m graphModel) visibleRows() int {
	if v := m.height - 3; v >= 1 {
		return v
	}
	return 10
}

// maybeLoad reads the next page once the cursor is within a screen of the
// last loaded commit.
func (m graphModel) maybeLoad() (graphModel, tea.Cmd) {
	if !m.more || m.loading || m.cursor < len(m.commits)-m.visibleRows() {
		return m, nil
	}
	m.loading = true
	return m, loadGraphPage(m.gen, len(m.commits), m.remotes)
}

func (m graphModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case graphPageMsg:
		if msg.gen != m.gen || msg.skip != len(m.commits) {
			return m, nil // from an earlier load
		}
		m.loading = false
		if msg.err != nil {
			m.err, m.more = msg.err, false
			return m, nil
		}
		return m.addPage(msg.skip, msg.commits), nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	if m.detail != nil {
		next, cmd := m.detail.Update(msg)
		d := next.(logModel)
		m.detail = &d
		if d.pane != paneDetail {
			m.detail = nil
		}
		return m, cmd
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		return m.updateKey(key)
	}
	return m, nil
}

func (m graphModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vis := m.visibleRows()
	last := len(m.commits) - 1
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "pgup":
		m.cursor -= vis
	case "pgdown", " ":
		m.cursor += vis
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = last
	case "a":
		m.remotes = !m.remotes
		m.gen++
		m.commits, m.rows, m.builder = nil, nil, &graph.Builder{}
		m.cursor, m.offset, m.err, m.more = 0, 0, nil, false
		m.loading = true
		return m, loadGraphPage(m.gen, 0, m.remotes)
	case "enter":
		if m.cursor > last {
			return m, nil
		}
		d := newLogModel(nil)
		d.width, d.height = m.width, m.height
		d.pane = paneDetail
		d.detail = m.commits[m.cursor].CommitEntry
		m.detail = &d
		return m, fetchDetail(d.detail.Hash)
	default:
		return m, nil
	}
	m.cursor = max(0, min(m.cursor, last))
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	return m.maybeLoad()
}

// graphLaneLimit is how many lanes fit a terminal width columns wide. The
// graph takes at most a third of the width and leaves room for the cursor,
// the hash and some of the subject; a narrow terminal still shows one lane.
func graphLaneLimit(width int) int {
	if width <= 0 {
		width = 80
	}
	byText := (width - 2 - 8 - 20 + 1) / 2
	byShare := (width/3 + 1) / 2
	return max(1, min(byText, byShare))
}

// fitWidth cuts s to at most width terminal columns, ending it with "…" when
// anything was cut. Wide characters (Hangul, CJK) count as two columns.
func fitWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		w := lipgloss.Width(string(r))
		if used+w > width-1 {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return b.String() + "…"
}

// segment is a piece of a row with its style.
type segment struct {
	text string
	st   lipgloss.Style
}

// fitSegments renders segs cut to width columns in total.
func fitSegments(segs []segment, width int) string {
	var sb strings.Builder
	for _, s := range segs {
		if width <= 0 {
			break
		}
		t := s.text
		if w := lipgloss.Width(t); w > width {
			t = fitWidth(t, width)
			width = 0
		} else {
			width -= w
		}
		sb.WriteString(s.st.Render(t))
	}
	return sb.String()
}

// refSegments renders the refs of a commit as "(HEAD → main, tag: v1) ".
func refSegments(refs []git.Ref) []segment {
	if len(refs) == 0 {
		return nil
	}
	segs := []segment{{"(", refPunctStyle}}
	for i, r := range refs {
		if i > 0 {
			segs = append(segs, segment{", ", refPunctStyle})
		}
		switch {
		case r.Kind == git.RefHead:
			segs = append(segs, segment{"HEAD", refHeadStyle})
		case r.Head:
			segs = append(segs, segment{"HEAD → ", refHeadStyle}, segment{r.Name, refBranchStyle})
		case r.Kind == git.RefTag:
			segs = append(segs, segment{"tag: " + r.Name, refTagStyle})
		case r.Kind == git.RefRemote:
			segs = append(segs, segment{r.Name, refRemoteStyle})
		default:
			segs = append(segs, segment{r.Name, refBranchStyle})
		}
	}
	return append(segs, segment{") ", refPunctStyle})
}

func isHead(c git.GraphCommit) bool {
	for _, r := range c.Refs {
		if r.Head {
			return true
		}
	}
	return false
}

// renderGraphCells draws a row's lanes padded to pad columns, with the commit
// node styled apart from the lines.
func renderGraphCells(r graph.Row, lanes, pad int, head bool) string {
	const mark = "\x00"
	s := r.Render(lanes, mark)
	s += strings.Repeat(" ", max(0, pad-r.Pad(lanes)))
	before, after, _ := strings.Cut(s, mark)
	nodeGlyph := "●"
	if head {
		nodeGlyph = "◉"
	}
	return graphLineStyle.Render(before) + graphNodeStyle.Render(nodeGlyph) + graphLineStyle.Render(after)
}

func (m graphModel) View() string {
	if m.detail != nil {
		return m.detail.View()
	}
	width := m.width
	if width <= 0 {
		width = 80
	}

	total := fmt.Sprintf("%d", len(m.commits))
	if m.more {
		total += "+"
	}
	title := style.Title.Render("gito graph")
	head := []segment{{" " + i18n.Tf("graph.count", total), graphDim}}
	if m.remotes {
		head = append(head, segment{"  · " + i18n.T("graph.remotes"), graphDim})
	}
	if m.loading {
		head = append(head, segment{"  " + i18n.T("log.loading_more"), graphDim})
	}
	if m.err != nil {
		head = append(head, segment{"  " + oneLine(m.err.Error()), style.Failure})
	}
	var sb strings.Builder
	sb.WriteString(title + fitSegments(head, width-lipgloss.Width(title)) + "\n")
	sb.WriteString(graphDim.Render(" "+fitWidth(i18n.T("graph.hint"), width-1)) + "\n")

	end := min(len(m.commits), m.offset+m.visibleRows())
	lanes := graphLaneLimit(width)
	pad := 0
	for i := m.offset; i < end; i++ {
		pad = max(pad, m.rows[i].Pad(lanes))
	}
	for i := m.offset; i < end; i++ {
		sb.WriteString("\n" + m.renderRow(i, lanes, pad, width))
	}
	return sb.String()
}

// renderRow draws one commit: cursor, lanes, hash, refs, subject and, when
// the terminal is wide enough, author and date.
func (m graphModel) renderRow(i, lanes, pad, width int) string {
	c := m.commits[i]
	sel := i == m.cursor
	prefix := "  "
	hs, ms := hashStyle, msgStyle
	if sel {
		prefix, hs, ms = graphCursorMark, selHash, selMsg
	}
	line := prefix + renderGraphCells(m.rows[i], lanes, pad, isHead(c)) + " " + hs.Render(c.Short) + " "
	budget := width - 2 - pad - 1 - lipgloss.Width(c.Short) - 1

	var tail []segment
	tailWidth := 0
	if width >= 60 {
		author := fitWidth(c.Author, 16)
		tail = []segment{{"  " + author, authorStyle}, {" " + c.Date, dateStyle}}
		tailWidth = 2 + lipgloss.Width(author) + 1 + lipgloss.Width(c.Date)
		if budget-tailWidth < 10 {
			tail, tailWidth = nil, 0
		}
	}
	segs := append(refSegments(c.Refs), segment{c.Subject, ms})
	line += fitSegments(segs, budget-tailWidth)
	if tail != nil {
		line += fitSegments(tail, tailWidth)
	}
	return line
}

// RunGraph opens the commit graph screen.
func RunGraph() {
	commits, err := git.GetGraphPage(0, graphPage, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", termsafe.Strip(err.Error()))
		os.Exit(1)
	}
	if len(commits) == 0 {
		fmt.Println(i18n.T("log.none"))
		return
	}
	m := newGraphModel(false).addPage(0, commits)
	p := newProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

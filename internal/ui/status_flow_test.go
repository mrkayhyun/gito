package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// Unstaging a staged rename must unstage both halves. Unstaging only the new
// path used to leave the old path's deletion staged.
func TestStatusUnstageRenameRestoresBothPaths(t *testing.T) {
	flowRepo(t)
	runGit(t, ".", "mv", "README.md", "MOVED.md")
	m := loadStatus(t, statusModel{width: 80, height: 24})
	i := statusIndex(t, m, "MOVED.md", secStaged)
	if m.entries[i].file.OldPath != "README.md" {
		t.Fatalf("not reported as a rename: %+v", m.entries[i].file)
	}
	if v := m.View(); !strings.Contains(v, "MOVED.md") {
		t.Errorf("list view:\n%s", v)
	}
	m.cursor = i
	res, _ := feed(t, m, keyMsg(" "))
	if em := res.(statusModel).errMsg; em != "" {
		t.Fatalf("unstage rename: %s", em)
	}
	if got := gitText(t, "diff", "--cached", "--name-status"); got != "" {
		t.Errorf("index still differs from HEAD after unstaging the rename:\n%s", got)
	}
	if _, err := os.Stat("MOVED.md"); err != nil {
		t.Errorf("working tree file lost: %v", err)
	}
}

// Started below the repository root, the whole-file actions use the
// root-relative paths git status reports.
func TestStatusFromSubdirectory(t *testing.T) {
	dir := flowRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "pkg", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "deep", "x.go"), []byte("package deep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "pkg"))

	m := loadStatus(t, statusModel{width: 80, height: 24})
	m.cursor = statusIndex(t, m, "README.md", secUnstaged)
	res, _ := feed(t, m, keyMsg(" "))
	if em := res.(statusModel).errMsg; em != "" {
		t.Fatalf("stage from subdirectory: %s", em)
	}
	m = loadStatus(t, res)
	m.cursor = statusIndex(t, m, "README.md", secStaged)

	// The diff pane of a staged file shows its hunk.
	res, cmd := feed(t, m, keyMsg("d"))
	res, _ = res.Update(cmd())
	sm := res.(statusModel)
	if sm.errMsg != "" || len(sm.patch.Hunks) != 1 {
		t.Fatalf("diff from subdirectory: err %q hunks %d", sm.errMsg, len(sm.patch.Hunks))
	}
	if v := sm.View(); !strings.Contains(v, i18n.T("status.hunk_hint_unstage")) || !strings.Contains(v, "edited") {
		t.Errorf("staged diff view:\n%s", v)
	}
	res, _ = feed(t, res, escKey())

	m = loadStatus(t, res)
	m.cursor = statusIndex(t, m, "README.md", secStaged)
	res, _ = feed(t, m, keyMsg(" "))
	m = loadStatus(t, res)
	m.cursor = statusIndex(t, m, "README.md", secUnstaged)
	res, _ = feed(t, m, keyMsg("D"), keyMsg("y"))
	if em := res.(statusModel).errMsg; em != "" {
		t.Fatalf("discard from subdirectory: %s", em)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "README.md")); string(b) != "hello\n" {
		t.Errorf("README.md = %q", b)
	}
}

func TestStatusViewSectionsAndClean(t *testing.T) {
	flowRepo(t)
	m := loadStatus(t, statusModel{width: 80, height: 24})
	if v := m.View(); !strings.Contains(v, i18n.T("status.clean")) {
		t.Errorf("clean view:\n%s", v)
	}
	stageFile(t, "staged.txt", "s\n")
	if err := os.WriteFile("README.md", []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("new.txt", []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = loadStatus(t, m)
	v := m.View()
	for _, want := range []string{"Staged", "staged.txt", "README.md", "new.txt"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}
	// Movement clamps at both ends.
	res, _ := feed(t, m, keyMsg("k"))
	if res.(statusModel).cursor != 0 {
		t.Error("k at the top must stay")
	}
	res, _ = feed(t, m, keyMsg("j"), keyMsg("j"), keyMsg("j"), keyMsg("j"))
	if c := res.(statusModel).cursor; c != len(m.entries)-1 {
		t.Errorf("cursor = %d, want %d", c, len(m.entries)-1)
	}
	// A reload with fewer entries pulls the cursor back in range.
	sm := res.(statusModel)
	runGit(t, ".", "add", "-A")
	sm = loadStatus(t, sm)
	if sm.cursor >= len(sm.entries) {
		t.Errorf("cursor %d out of range %d", sm.cursor, len(sm.entries))
	}
	if _, cmd := feed(t, sm, keyMsg("q")); !isQuit(cmd) {
		t.Error("q must quit")
	}
	if sm.Init() == nil {
		t.Error("Init must load the status")
	}
}

// Outside a repository the load error is shown instead of an empty list.
func TestStatusLoadErrorShown(t *testing.T) {
	isolateUIEnv(t)
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(mustGetwd(t)))
	m, _ := tea.Model(statusModel{}).Update(doStatusLoad()())
	if sm := m.(statusModel); sm.errMsg == "" || !strings.Contains(sm.View(), sm.errMsg) {
		t.Errorf("err %q view:\n%s", sm.errMsg, sm.View())
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}

// The diff pane follows the window size, moves between hunks and goes back
// to the list on esc.
func TestStatusDiffPaneNavigation(t *testing.T) {
	flowRepo(t)
	var body strings.Builder
	for i := 0; i < 40; i++ {
		body.WriteString("line\n")
	}
	stageFile(t, "long.txt", body.String())
	runGit(t, ".", "commit", "-q", "-m", "long")
	lines := strings.Split(body.String(), "\n")
	lines[2], lines[30] = "first change", "second change"
	if err := os.WriteFile("long.txt", []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	m := loadStatus(t, statusModel{width: 80, height: 24})
	m.cursor = statusIndex(t, m, "long.txt", secUnstaged)
	res, cmd := feed(t, m, keyMsg("d"))
	if v := res.View(); !strings.Contains(v, i18n.T("common.loading")) {
		t.Errorf("loading view:\n%s", v)
	}
	res, _ = res.Update(cmd())
	res, _ = res.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sm := res.(statusModel)
	if len(sm.patch.Hunks) != 2 || sm.vp.Width != 100 || sm.vp.Height != 24 {
		t.Fatalf("hunks %d viewport %dx%d", len(sm.patch.Hunks), sm.vp.Width, sm.vp.Height)
	}
	if v := sm.View(); !strings.Contains(v, i18n.Tf("status.hunk_position", 1, 2)) {
		t.Errorf("view:\n%s", v)
	}
	res, _ = feed(t, sm, keyMsg("n"), keyMsg("n"))
	if h := res.(statusModel).hunk; h != 1 {
		t.Errorf("n past the last hunk: %d", h)
	}
	res, _ = feed(t, res, keyMsg("p"), keyMsg("p"))
	if h := res.(statusModel).hunk; h != 0 {
		t.Errorf("p past the first hunk: %d", h)
	}
	// Scrolling keys reach the viewport.
	res, _ = feed(t, res, tea.KeyMsg{Type: tea.KeyPgDown})
	// r reloads the patch.
	res, cmd = feed(t, res, keyMsg("r"))
	if cmd == nil || !res.(statusModel).diffBusy {
		t.Fatal("r must reload the diff")
	}
	// A hunk key while loading does nothing.
	if _, c := feed(t, res, keyMsg(" ")); c != nil {
		t.Error("space while loading must not apply a hunk")
	}
	res, _ = res.Update(cmd())
	res, cmd = feed(t, res, escKey())
	if res.(statusModel).pane != statusPaneList || cmd == nil {
		t.Error("esc must go back to the list and reload it")
	}
	if _, cmd := feed(t, sm, ctrlCKey()); !isQuit(cmd) {
		t.Error("ctrl+c in the diff pane must quit")
	}
}

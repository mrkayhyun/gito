package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// runStash feeds cmd's message back into m until no command is left, the way
// the Bubble Tea runtime would, and returns the final model.
func runStash(t *testing.T, m tea.Model, cmd tea.Cmd) stashModel {
	t.Helper()
	for i := 0; cmd != nil && i < 5; i++ {
		m, cmd = m.Update(cmd())
	}
	return m.(stashModel)
}

func pushFileIndex(t *testing.T, m stashModel, path string) int {
	t.Helper()
	for i, f := range m.push.files {
		if f == path {
			return i
		}
	}
	t.Fatalf("%s not offered: %v", path, m.push.files)
	return -1
}

// Stash two of three changed files, including a new one after confirmation;
// the third stays in the working tree.
func TestStashPushSelectedFilesFlow(t *testing.T) {
	flowRepo(t)
	stageFile(t, "keep.txt", "keep\n")
	stageFile(t, "b.txt", "b\n")
	runGit(t, ".", "commit", "-q", "-m", "two files")
	for name, body := range map[string]string{"README.md": "edit\n", "keep.txt": "keep edit\n", "new.txt": "new\n"} {
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	m := stashModel{width: 80, height: 24}
	res, cmd := feed(t, m, keyMsg("s"))
	sm := runStash(t, res, cmd)
	if sm.pane != stashPaneFiles || sm.errMsg != "" {
		t.Fatalf("pane %v err %q", sm.pane, sm.errMsg)
	}
	if v := sm.View(); !strings.Contains(v, i18n.T("stash.push_new_tag")) {
		t.Errorf("new files must be tagged:\n%s", v)
	}
	sm.push.cursor = pushFileIndex(t, sm, "README.md")
	res, _ = feed(t, sm, keyMsg(" "))
	sm = res.(stashModel)
	sm.push.cursor = pushFileIndex(t, sm, "new.txt")
	res, _ = feed(t, sm, keyMsg(" "), enterKey())
	if res.(stashModel).pane != stashPaneConfirmUntracked {
		t.Fatalf("a new file must ask first, pane %v", res.(stashModel).pane)
	}
	if v := res.View(); !strings.Contains(v, "new.txt") || !strings.Contains(v, "README.md") {
		t.Errorf("confirm view:\n%s", v)
	}
	// n goes back without stashing.
	res, _ = feed(t, res, keyMsg("n"))
	if res.(stashModel).pane != stashPaneFiles || gitText(t, "stash", "list") != "" {
		t.Fatal("n must not stash")
	}
	res, cmd = feed(t, res, enterKey(), keyMsg("y"))
	sm = runStash(t, res, cmd)
	if sm.errMsg != "" || sm.successMsg == "" || len(sm.stashes) != 1 {
		t.Fatalf("push: err %q stashes %+v", sm.errMsg, sm.stashes)
	}
	if b, _ := os.ReadFile("README.md"); string(b) != "hello\n" {
		t.Errorf("README.md not stashed: %q", b)
	}
	if _, err := os.Stat("new.txt"); !os.IsNotExist(err) {
		t.Errorf("new.txt not stashed: %v", err)
	}
	if b, _ := os.ReadFile("keep.txt"); string(b) != "keep edit\n" {
		t.Errorf("unselected keep.txt changed: %q", b)
	}
}

// Stash one hunk of a file and keep the other in the working tree.
func TestStashPushSingleHunkFlow(t *testing.T) {
	flowRepo(t)
	var body []string
	for i := 0; i < 30; i++ {
		body = append(body, "line")
	}
	stageFile(t, "long.txt", strings.Join(body, "\n")+"\n")
	runGit(t, ".", "commit", "-q", "-m", "long")
	body[1], body[25] = "top edit", "bottom edit"
	if err := os.WriteFile("long.txt", []byte(strings.Join(body, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, cmd := feed(t, stashModel{width: 80, height: 24}, keyMsg("s"))
	sm := runStash(t, res, cmd)
	res, cmd = feed(t, sm, keyMsg("h"))
	sm = runStash(t, res, cmd)
	if sm.pane != stashPaneHunks || len(sm.push.patch.Hunks) != 2 {
		t.Fatalf("pane %v hunks %d err %q", sm.pane, len(sm.push.patch.Hunks), sm.errMsg)
	}
	if v := sm.View(); !strings.Contains(v, "top edit") {
		t.Errorf("hunk view:\n%s", v)
	}
	// k at the top stays; j moves to the second hunk; enter stashes it alone.
	res, cmd = feed(t, sm, keyMsg("k"), keyMsg("j"), enterKey())
	sm = runStash(t, res, cmd)
	if sm.errMsg != "" || len(sm.stashes) != 1 {
		t.Fatalf("hunk push: err %q stashes %+v", sm.errMsg, sm.stashes)
	}
	got, _ := os.ReadFile("long.txt")
	if !strings.Contains(string(got), "top edit") || strings.Contains(string(got), "bottom edit") {
		t.Errorf("working tree after hunk stash:\n%s", got)
	}
	if diff := gitText(t, "stash", "show", "-p", "stash@{0}"); !strings.Contains(diff, "+bottom edit") || strings.Contains(diff, "top edit") {
		t.Errorf("stash content:\n%s", diff)
	}
}

// h on a new file explains that it has no hunks, and space toggles a mark.
func TestStashPushNewFileHasNoHunks(t *testing.T) {
	flowRepo(t)
	if err := os.WriteFile("new.txt", []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, cmd := feed(t, stashModel{width: 80, height: 24}, keyMsg("s"))
	sm := runStash(t, res, cmd)
	res, cmd = feed(t, sm, keyMsg("h"))
	if cmd != nil || res.(stashModel).errMsg != i18n.T("stash.push_no_hunks") {
		t.Errorf("err %q", res.(stashModel).errMsg)
	}
	res, _ = feed(t, sm, keyMsg(" "), keyMsg(" "))
	if res.(stashModel).push.marked["new.txt"] {
		t.Error("second space must unmark")
	}
	if _, cmd := feed(t, sm, ctrlCKey()); !isQuit(cmd) {
		t.Error("ctrl+c must quit")
	}
}

// git diff --name-only reports root-relative paths, so pushing them must
// work when gito is started in a subdirectory.
func TestStashPushFromSubdirectory(t *testing.T) {
	dir := flowRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "s.txt"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "sub")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "sub"))

	res, cmd := feed(t, stashModel{width: 80, height: 24}, keyMsg("s"))
	sm := runStash(t, res, cmd)
	sm.push.cursor = pushFileIndex(t, sm, "README.md")
	res, cmd = feed(t, sm, enterKey())
	sm = runStash(t, res, cmd)
	if sm.errMsg != "" || len(sm.stashes) != 1 {
		t.Fatalf("push from subdirectory: err %q stashes %+v", sm.errMsg, sm.stashes)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "README.md")); string(b) != "hello\n" {
		t.Errorf("README.md not stashed: %q", b)
	}
}

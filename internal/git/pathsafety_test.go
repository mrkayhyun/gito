package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Paths reported by `git status --porcelain` are relative to the repository
// root, while `git add/restore -- <path>` read a pathspec relative to the
// current directory and treat glob characters as wildcards. The tests below pin
// that every path-taking helper acts on exactly the file it was given, from
// any directory.

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func stagedNames(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("git", "diff", "--cached", "--name-only", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range strings.Split(string(out), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}

// subdirRepo commits a.txt and sub/a.txt, modifies both and leaves the current
// directory at sub/.
func subdirRepo(t *testing.T) {
	t.Helper()
	cleanup := setupRepo(t)
	t.Cleanup(cleanup)
	writeFile(t, "a.txt", "root v1\n")
	writeFile(t, "sub/a.txt", "sub v1\n")
	run(t, ".", "add", "-A")
	run(t, ".", "commit", "-q", "-m", "add files")
	writeFile(t, "a.txt", "root v2\n")
	writeFile(t, "sub/a.txt", "sub v2\n")
	chdir(t, "sub")
}

func TestDiscardFileFromSubdirectoryTouchesOnlyThatFile(t *testing.T) {
	subdirRepo(t)
	files, err := GetFileStatuses()
	if err != nil {
		t.Fatal(err)
	}
	var root string
	for _, f := range files {
		if f.Path == "a.txt" {
			root = f.Path
		}
	}
	if root == "" {
		t.Fatalf("root a.txt not reported: %+v", files)
	}
	if err := DiscardFile(root); err != nil {
		t.Fatalf("discard %q: %v", root, err)
	}
	if got := readFile(t, "a.txt"); got != "sub v2\n" {
		t.Errorf("sub/a.txt lost its change: %q", got)
	}
	if got := readFile(t, "../a.txt"); got != "root v1\n" {
		t.Errorf("root a.txt was not restored: %q", got)
	}
}

func TestStageAndUnstageFromSubdirectory(t *testing.T) {
	subdirRepo(t)
	if err := StageFile("sub/a.txt"); err != nil {
		t.Fatalf("stage root-relative path from a subdirectory: %v", err)
	}
	if got := stagedNames(t); len(got) != 1 || got[0] != "sub/a.txt" {
		t.Fatalf("staged %v, want [sub/a.txt]", got)
	}
	if err := UnstageFile("sub/a.txt"); err != nil {
		t.Fatalf("unstage: %v", err)
	}
	if err := StageFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	if got := stagedNames(t); len(got) != 1 || got[0] != "a.txt" {
		t.Fatalf("staged %v, want [a.txt] (the root file)", got)
	}
}

func TestGetFileDiffFromSubdirectory(t *testing.T) {
	subdirRepo(t)
	out, err := GetFileDiff("a.txt", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "root v2") || strings.Contains(out, "sub v2") {
		t.Errorf("diff of root a.txt shows the wrong file:\n%s", out)
	}
}

func skipGlobNamesOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("'*' is not a valid file name character on Windows")
	}
}

// globRepo commits "*.txt" and b.txt and modifies both.
func globRepo(t *testing.T) {
	t.Helper()
	skipGlobNamesOnWindows(t)
	cleanup := setupRepo(t)
	t.Cleanup(cleanup)
	writeFile(t, "*.txt", "star v1\n")
	writeFile(t, "b.txt", "b v1\n")
	run(t, ".", "add", "-A")
	run(t, ".", "commit", "-q", "-m", "add files")
	writeFile(t, "*.txt", "star v2\n")
	writeFile(t, "b.txt", "b v2\n")
}

func TestDiscardFileGlobNameIsLiteral(t *testing.T) {
	globRepo(t)
	if err := DiscardFile("*.txt"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, "b.txt"); got != "b v2\n" {
		t.Errorf("discarding the file named *.txt also discarded b.txt: %q", got)
	}
	if got := readFile(t, "*.txt"); got != "star v1\n" {
		t.Errorf("*.txt not restored: %q", got)
	}
}

func TestStageFileGlobNameIsLiteral(t *testing.T) {
	globRepo(t)
	if err := StageFile("*.txt"); err != nil {
		t.Fatal(err)
	}
	if got := stagedNames(t); len(got) != 1 || got[0] != "*.txt" {
		t.Fatalf("staged %v, want only [*.txt]", got)
	}
	run(t, ".", "add", "b.txt")
	if err := UnstageFile("*.txt"); err != nil {
		t.Fatal(err)
	}
	if got := stagedNames(t); len(got) != 1 || got[0] != "b.txt" {
		t.Fatalf("after unstaging *.txt staged %v, want [b.txt]", got)
	}
}

func TestStashPushPathsFromSubdirectory(t *testing.T) {
	subdirRepo(t)
	files, err := StashChangedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("changed files %v", files)
	}
	if err := StashPushPathsUntracked("", []string{"a.txt"}, false); err != nil {
		t.Fatalf("stash root a.txt from sub/: %v", err)
	}
	if got := readFile(t, "a.txt"); got != "sub v2\n" {
		t.Errorf("sub/a.txt was stashed instead of the root file: %q", got)
	}
	if got := readFile(t, "../a.txt"); got != "root v1\n" {
		t.Errorf("root a.txt still modified: %q", got)
	}
}

func TestStashPushUntrackedFromSubdirectory(t *testing.T) {
	subdirRepo(t)
	writeFile(t, "new.txt", "untracked\n")
	untracked, err := StashUntrackedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(untracked) != 1 || untracked[0] != "sub/new.txt" {
		t.Fatalf("untracked %v", untracked)
	}
	if err := StashPushPathsUntracked("", untracked, true); err != nil {
		t.Fatalf("stash untracked root-relative path from sub/: %v", err)
	}
	if _, err := os.Stat("new.txt"); !os.IsNotExist(err) {
		t.Errorf("untracked file was not stashed: %v", err)
	}
}

func TestStashPushPathsGlobNameIsLiteral(t *testing.T) {
	globRepo(t)
	if err := StashPushPaths("", []string{"*.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, "b.txt"); got != "b v2\n" {
		t.Errorf("stashing *.txt also stashed b.txt: %q", got)
	}
}

// twoFileConflict creates UU conflicts on name and on other.txt.
func twoFileConflict(t *testing.T, name string) {
	t.Helper()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	writeFile(t, name, "base\n")
	writeFile(t, "other.txt", "base\n")
	run(t, ".", "add", "-A")
	run(t, ".", "commit", "-q", "-m", "base")
	run(t, ".", "checkout", "-q", "-b", "theirs")
	writeFile(t, name, "theirs\n")
	writeFile(t, "other.txt", "theirs\n")
	run(t, ".", "commit", "-q", "-am", "theirs")
	run(t, ".", "checkout", "-q", base)
	writeFile(t, name, "ours\n")
	writeFile(t, "other.txt", "ours\n")
	run(t, ".", "commit", "-q", "-am", "ours")
	if err := exec.Command("git", "merge", "theirs").Run(); err == nil {
		t.Fatal("expected a merge conflict")
	}
}

func unmergedPaths(t *testing.T) []string {
	t.Helper()
	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range st.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestResolveFileSideGlobNameIsLiteral(t *testing.T) {
	skipGlobNamesOnWindows(t)
	defer setupRepo(t)()
	twoFileConflict(t, "*.txt")
	if err := ResolveFileSide("*.txt", Theirs); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, "*.txt"); got != "theirs\n" {
		t.Errorf("*.txt = %q, want theirs", got)
	}
	if got := unmergedPaths(t); len(got) != 1 || got[0] != "other.txt" {
		t.Errorf("unmerged %v, want [other.txt] left for the user", got)
	}
	if got := readFile(t, "other.txt"); !strings.Contains(got, "<<<<<<<") {
		t.Errorf("other.txt was overwritten by resolving *.txt: %q", got)
	}
}

func TestResolveDeletedGlobNameIsLiteral(t *testing.T) {
	skipGlobNamesOnWindows(t)
	defer setupRepo(t)()
	twoFileConflict(t, "*.txt")
	if err := ResolveDeleted("*.txt", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("other.txt"); err != nil {
		t.Errorf("removing *.txt also removed other.txt: %v", err)
	}
}

func TestConflictStateBinaryFromSubdirectory(t *testing.T) {
	defer setupRepo(t)()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	writeFile(t, "bin.dat", "base\x00\n")
	writeFile(t, "sub/keep.txt", "x\n")
	run(t, ".", "add", "-A")
	run(t, ".", "commit", "-q", "-m", "base")
	run(t, ".", "checkout", "-q", "-b", "theirs")
	writeFile(t, "bin.dat", "theirs\x00\n")
	run(t, ".", "commit", "-q", "-am", "theirs")
	run(t, ".", "checkout", "-q", base)
	writeFile(t, "bin.dat", "ours\x00\n")
	run(t, ".", "commit", "-q", "-am", "ours")
	if err := exec.Command("git", "merge", "theirs").Run(); err == nil {
		t.Fatal("expected a merge conflict")
	}
	chdir(t, "sub")
	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != 1 || st.Files[0].Path != "bin.dat" || !st.Files[0].Binary {
		t.Fatalf("binary conflict not detected from a subdirectory: %+v", st.Files)
	}
}

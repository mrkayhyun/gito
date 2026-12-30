package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRepoFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// "[file].txt" is a glob that also matches f.txt. Acting on the first must
// never touch the second.
func TestFileOpsTreatPathLiterally(t *testing.T) {
	defer setupRepo(t)()
	const glob = "[file].txt"
	addCommit(t, glob, "orig\n", "glob name")
	addCommit(t, "f.txt", "orig\n", "decoy")
	writeRepoFile(t, glob, "changed\n")
	writeRepoFile(t, "f.txt", "precious\n")

	if err := StageFile(glob); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only"); got != glob {
		t.Errorf("staged %q, want only %q", got, glob)
	}

	run(t, ".", "add", "f.txt")
	if err := UnstageFile(glob); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only"); got != "f.txt" {
		t.Errorf("after unstage the index has %q, want only f.txt", got)
	}
	run(t, ".", "reset", "-q")

	if err := DiscardFile(glob); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile("f.txt"); string(b) != "precious\n" {
		t.Errorf("discarding %q also discarded f.txt: %q", glob, b)
	}
	if b, _ := os.ReadFile(glob); string(b) != "orig\n" {
		t.Errorf("%q not discarded: %q", glob, b)
	}
}

// The same literal rule applies before the first commit, where unstaging
// uses reset instead of restore.
func TestUnstageFileLiteralBeforeFirstCommit(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()
	writeRepoFile(t, "[file].txt", "a\n")
	writeRepoFile(t, "f.txt", "b\n")
	run(t, ".", "add", "-A")

	if err := UnstageFile("[file].txt"); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only"); got != "f.txt" {
		t.Errorf("index = %q, want only f.txt", got)
	}
}

// git status reports paths relative to the repository root, so the file
// operations must work when gito is started from a subdirectory.
func TestFileOpsFromSubdirectory(t *testing.T) {
	defer setupRepo(t)()
	if err := os.MkdirAll(filepath.Join("a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join("sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	addCommit(t, filepath.Join("a", "f.txt"), "orig\n", "add a/f")
	writeRepoFile(t, filepath.Join("sub", "keep"), "k\n")
	writeRepoFile(t, filepath.Join("a", "f.txt"), "changed\n")
	if err := os.Chdir("sub"); err != nil {
		t.Fatal(err)
	}

	files, err := GetFileStatuses()
	if err != nil {
		t.Fatal(err)
	}
	var path string
	for _, f := range files {
		if strings.HasSuffix(f.Path, "f.txt") {
			path = f.Path
		}
	}
	if path != "a/f.txt" {
		t.Fatalf("status path = %q, want a/f.txt (%+v)", path, files)
	}

	if err := StageFile(path); err != nil {
		t.Fatalf("stage from subdirectory: %v", err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only"); got != "a/f.txt" {
		t.Errorf("staged %q", got)
	}
	if err := UnstageFile(path); err != nil {
		t.Fatalf("unstage from subdirectory: %v", err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only"); got != "" {
		t.Errorf("still staged: %q", got)
	}
	if err := DiscardFile(path); err != nil {
		t.Fatalf("discard from subdirectory: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join("..", "a", "f.txt")); string(b) != "orig\n" {
		t.Errorf("not discarded: %q", b)
	}
}

// Non-ASCII names must come back as they are, not C-quoted, so the blame
// picker can open them.
func TestListTrackedFilesUnquotedAndBlameable(t *testing.T) {
	defer setupRepo(t)()
	const name = "한글 파일.txt"
	addCommit(t, name, "hello\n", "korean name")

	files, err := ListTrackedFiles()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range files {
		if f == name {
			found = true
		}
	}
	if !found {
		t.Fatalf("ListTrackedFiles = %q, want it to contain %q", files, name)
	}
	out, err := GetBlame(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "hello") {
		t.Errorf("blame = %q", out)
	}
}

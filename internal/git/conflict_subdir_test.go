package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// subdirMarkerConflict makes docs/f.txt conflict with 10-character markers,
// set only for docs/ by .gitattributes, then chdirs into an unrelated
// subdirectory, the way gito runs when started below the repository root.
func subdirMarkerConflict(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll("docs", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("other", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("other", "keep"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".gitattributes", []byte("docs/*.txt conflict-marker-size=10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "docs/f.txt", "one\nbase\nthree\n", "add f")
	run(t, ".", "checkout", "-q", "-b", "other-branch")
	commitFile(t, "docs/f.txt", "one\ntheirs\nthree\n", "theirs")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "docs/f.txt", "one\nours\nthree\n", "ours")
	if err := exec.Command("git", "merge", "other-branch").Run(); err == nil {
		t.Fatal("expected merge conflict")
	}
	raw, _ := os.ReadFile(filepath.Join("docs", "f.txt"))
	if !strings.Contains(string(raw), strings.Repeat("<", 10)+" ") {
		t.Fatalf("git did not use 10-character markers:\n%s", raw)
	}
	if err := os.Chdir("other"); err != nil {
		t.Fatal(err)
	}
}

// Paths from git status are relative to the repository root, so the marker
// size must be looked up for that file, not for a same-named path below the
// current directory.
func TestLoadConflictHunksFromSubdirUsesMarkerSize(t *testing.T) {
	defer setupRepo(t)()
	subdirMarkerConflict(t)

	hunks, err := LoadConflictHunks("docs/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(hunks) != 1 {
		t.Fatalf("hunks = %d, want 1", len(hunks))
	}
}

func TestResolveFileHunksFromSubdirUsesMarkerSize(t *testing.T) {
	defer setupRepo(t)()
	subdirMarkerConflict(t)

	if err := ResolveFileHunks("docs/f.txt", []Choice{Theirs}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join("..", "docs", "f.txt"))
	if string(got) != "one\ntheirs\nthree\n" {
		t.Errorf("content = %q", got)
	}
	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != 0 {
		t.Errorf("file should be staged as resolved: %+v", st.Files)
	}
	if err := ContinueOperation(OpMerge); err != nil {
		t.Fatal(err)
	}
}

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

// globConflict leaves "[file].txt" conflicted (modify/modify, or
// delete/modify when deleted) next to a clean f.txt with uncommitted edits.
// The glob name also matches f.txt, which no resolution may touch.
func globConflict(t *testing.T, deleted bool) {
	t.Helper()
	const glob = "[file].txt"
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, glob, "one\nbase\n", "add glob")
	commitFile(t, "f.txt", "decoy\n", "add decoy")
	run(t, ".", "checkout", "-q", "-b", "other-branch")
	commitFile(t, glob, "one\ntheirs\n", "theirs")
	run(t, ".", "checkout", "-q", base)
	if deleted {
		run(t, ".", "rm", "-q", "--", glob)
		run(t, ".", "commit", "-q", "-m", "delete")
	} else {
		commitFile(t, glob, "one\nours\n", "ours")
	}
	if err := exec.Command("git", "merge", "other-branch").Run(); err == nil {
		t.Fatal("expected merge conflict")
	}
	writeRepoFile(t, "f.txt", "precious\n")
}

func assertDecoyUntouched(t *testing.T) {
	t.Helper()
	b, err := os.ReadFile("f.txt")
	if err != nil || string(b) != "precious\n" {
		t.Errorf("f.txt = %q, %v; its uncommitted edit must survive", b, err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only", "--", "f.txt"); got != "" {
		t.Errorf("f.txt must not be staged: %q", got)
	}
}

func TestResolveFileSideMatchesPathLiterally(t *testing.T) {
	defer setupRepo(t)()
	globConflict(t, false)
	if err := ResolveFileSide("[file].txt", Theirs); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile("[file].txt"); string(b) != "one\ntheirs\n" {
		t.Errorf("[file].txt = %q", b)
	}
	assertDecoyUntouched(t)
}

func TestResolveFileMatchesPathLiterally(t *testing.T) {
	defer setupRepo(t)()
	globConflict(t, false)
	if err := ResolveFile("[file].txt", []byte("one\nmerged\n")); err != nil {
		t.Fatal(err)
	}
	assertDecoyUntouched(t)
}

func TestResolveDeletedMatchesPathLiterally(t *testing.T) {
	for _, keep := range []bool{true, false} {
		func() {
			defer setupRepo(t)()
			globConflict(t, true)
			if err := ResolveDeleted("[file].txt", keep); err != nil {
				t.Fatal(err)
			}
			_, err := os.Stat("[file].txt")
			if keep && err != nil {
				t.Errorf("keep: [file].txt missing: %v", err)
			}
			if !keep && !os.IsNotExist(err) {
				t.Errorf("delete: [file].txt still there: %v", err)
			}
			assertDecoyUntouched(t)
		}()
	}
}

// Binary detection reads the conflicted file at its root-relative path, also
// when gito runs from a subdirectory.
func TestGetConflictStateBinaryFromSubdir(t *testing.T) {
	defer setupRepo(t)()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	if err := os.MkdirAll("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, filepath.Join("sub", "keep"), "k\n")
	commitFile(t, "bin.dat", "a\x00b", "add bin")
	run(t, ".", "checkout", "-q", "-b", "topic")
	commitFile(t, "bin.dat", "t\x00t", "topic bin")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "bin.dat", "m\x00m", "main bin")
	gitIgnoreErr("merge", "topic")
	if err := os.Chdir("sub"); err != nil {
		t.Fatal(err)
	}
	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != 1 || st.Files[0].Path != "bin.dat" || !st.Files[0].Binary {
		t.Errorf("files = %+v, want bin.dat marked binary", st.Files)
	}
}

package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveRepoPath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", "..", "../x", "sub/../../x", "/etc/passwd", ".", "a\x00b"} {
		if _, err := resolveRepoPath(root, p); err == nil {
			t.Errorf("resolveRepoPath(%q) should fail", p)
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := resolveRepoPath(root, "sub/file.go"); err != nil || got != filepath.Join(realRoot, "sub", "file.go") {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestResolveRepoPathSymlinkedRoot(t *testing.T) {
	real := t.TempDir()
	if err := os.MkdirAll(filepath.Join(real, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	realEval, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	linkRoot := filepath.Join(t.TempDir(), "repo-link")
	if err := os.Symlink(real, linkRoot); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, root := range []string{linkRoot, realEval} {
		got, err := resolveRepoPath(root, "sub/file.go")
		if err != nil || got != filepath.Join(realEval, "sub", "file.go") {
			t.Errorf("root %q: got %q, %v", root, got, err)
		}
		if _, err := resolveRepoPath(root, "../x"); err == nil {
			t.Errorf("root %q: ../x should fail", root)
		}
	}
}

func TestResolveRepoPathSymlinkDirEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := resolveRepoPath(root, "link/file"); err == nil {
		t.Error("path through symlinked dir escaping the root should fail")
	}
}

func revOut(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitFile(t *testing.T, name, content, msg string) {
	t.Helper()
	addCommit(t, name, content, msg)
}

// mergeConflict creates a UU conflict on f.txt via a merge of "other" into
// the default branch and returns the default branch name.
func mergeConflict(t *testing.T) string {
	t.Helper()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "f.txt", "one\nbase\nthree\n", "add f")
	run(t, ".", "checkout", "-q", "-b", "other")
	commitFile(t, "f.txt", "one\ntheirs\nthree\n", "theirs")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "f.txt", "one\nours\nthree\n", "ours")
	if err := exec.Command("git", "merge", "other").Run(); err == nil {
		t.Fatal("expected merge conflict")
	}
	return base
}

func TestResolveFileMergeContinue(t *testing.T) {
	defer setupRepo(t)()
	mergeConflict(t)
	if err := os.Chmod("f.txt", 0o755); err != nil {
		t.Fatal(err)
	}

	raw, _ := os.ReadFile("f.txt")
	segs, err := ParseConflicts(raw, DefaultConflictMarkerSize)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range segs {
		if s.Hunk != nil {
			s.Hunk.Choice = Both
		}
	}
	out, err := RenderResolved(segs)
	if err != nil {
		t.Fatal(err)
	}

	// Markers are refused and nothing is written.
	if err := ResolveFile("f.txt", raw); err == nil {
		t.Fatal("content with markers must be refused")
	}
	if err := ContinueOperation(OpMerge); err == nil {
		t.Fatal("continue must refuse while conflicts remain")
	}

	if err := ResolveFile("f.txt", out); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat("f.txt")
		if info.Mode().Perm() != 0o755 {
			t.Errorf("perm = %v, want 0755", info.Mode().Perm())
		}
	}
	if err := ContinueOperation(OpMerge); err != nil {
		t.Fatal(err)
	}
	if n := strings.Fields(revOut(t, "rev-list", "--parents", "-n1", "HEAD")); len(n) != 3 {
		t.Errorf("HEAD should be a merge commit, got %v", n)
	}
	got, _ := os.ReadFile("f.txt")
	if string(got) != "one\nours\ntheirs\nthree\n" {
		t.Errorf("content = %q", got)
	}
	if st, _ := GetConflictState(); st.Op != OpNone {
		t.Errorf("op = %v after continue", st.Op)
	}
}

func TestContinueRefusesStagedMarkers(t *testing.T) {
	defer setupRepo(t)()
	mergeConflict(t)
	run(t, ".", "add", "f.txt") // stages the file with markers
	err := ContinueOperation(OpMerge)
	if err == nil || !strings.Contains(err.Error(), "markers") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveFileRefusesSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs privileges on Windows")
	}
	defer setupRepo(t)()
	if err := os.Symlink("README.md", "ln"); err != nil {
		t.Fatal(err)
	}
	if err := ResolveFile("ln", []byte("x\n")); err == nil {
		t.Fatal("symlink must be refused")
	}
	if err := ResolveFile("../outside", []byte("x\n")); err == nil {
		t.Fatal("escaping path must be refused")
	}
}

func TestAbortMergeRestores(t *testing.T) {
	defer setupRepo(t)()
	mergeConflict(t)
	head := revOut(t, "rev-parse", "HEAD")
	if err := AbortOperation(OpMerge); err != nil {
		t.Fatal(err)
	}
	if revOut(t, "rev-parse", "HEAD") != head {
		t.Error("HEAD changed")
	}
	got, _ := os.ReadFile("f.txt")
	if string(got) != "one\nours\nthree\n" {
		t.Errorf("worktree = %q", got)
	}
	if revOut(t, "status", "--porcelain") != "" {
		t.Error("worktree not clean")
	}
	if err := AbortOperation(OpRevert); err == nil {
		t.Error("revert abort should be unsupported")
	}
}

func TestResolveFileSide(t *testing.T) {
	for _, tc := range []struct {
		side Choice
		want string
	}{{Ours, "one\nours\nthree\n"}, {Theirs, "one\ntheirs\nthree\n"}} {
		func() {
			defer setupRepo(t)()
			mergeConflict(t)
			if err := ResolveFileSide("f.txt", tc.side); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile("f.txt")
			if string(got) != tc.want {
				t.Errorf("content = %q, want %q", got, tc.want)
			}
			if st, _ := GetConflictState(); len(st.Files) != 0 {
				t.Errorf("files remain: %v", st.Files)
			}
		}()
	}
	if err := ResolveFileSide("f.txt", Both); err == nil {
		t.Error("Both is not a valid file-level side")
	}
}

func TestCherryPickContinue(t *testing.T) {
	defer setupRepo(t)()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "f.txt", "one\nbase\nthree\n", "add f")
	run(t, ".", "checkout", "-q", "-b", "other")
	commitFile(t, "f.txt", "one\ntheirs\nthree\n", "pick me")
	pick := revOut(t, "rev-parse", "HEAD")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "f.txt", "one\nours\nthree\n", "ours")
	if err := exec.Command("git", "cherry-pick", pick).Run(); err == nil {
		t.Fatal("expected conflict")
	}
	st, err := GetConflictState()
	if err != nil || st.Op != OpCherryPick || len(st.Files) != 1 {
		t.Fatalf("state = %+v, %v", st, err)
	}
	if err := ResolveFile("f.txt", []byte("one\nmerged\nthree\n")); err != nil {
		t.Fatal(err)
	}
	if err := ContinueOperation(OpCherryPick); err != nil {
		t.Fatal(err)
	}
	if revOut(t, "log", "-1", "--pretty=%s") != "pick me" {
		t.Error("cherry-picked commit missing")
	}
	if st, _ := GetConflictState(); st.Op != OpNone {
		t.Errorf("op = %v", st.Op)
	}
}

func TestRebaseConflictContinueAndAbort(t *testing.T) {
	skipRebaseOnWindows(t)
	defer setupRepo(t)()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "f.txt", "one\nbase\nthree\n", "add f")
	run(t, ".", "checkout", "-q", "-b", "topic")
	commitFile(t, "f.txt", "one\ntopic\nthree\n", "topic change")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "f.txt", "one\nmain\nthree\n", "main change")
	run(t, ".", "checkout", "-q", "topic")
	topicHead := revOut(t, "rev-parse", "HEAD")

	rebase := func() {
		if err := exec.Command("git", "rebase", base).Run(); err == nil {
			t.Fatal("expected rebase conflict")
		}
		if st, _ := GetConflictState(); st.Op != OpRebase {
			t.Fatalf("op = %v", st.Op)
		}
	}
	rebase()
	if err := AbortOperation(OpRebase); err != nil {
		t.Fatal(err)
	}
	if revOut(t, "rev-parse", "HEAD") != topicHead {
		t.Error("abort did not restore HEAD")
	}

	rebase()
	if err := ResolveFile("f.txt", []byte("one\nboth\nthree\n")); err != nil {
		t.Fatal(err)
	}
	if err := ContinueOperation(OpRebase); err != nil {
		t.Fatal(err)
	}
	if st, _ := GetConflictState(); st.Op != OpNone {
		t.Errorf("op = %v after rebase continue", st.Op)
	}
	got, _ := os.ReadFile("f.txt")
	if string(got) != "one\nboth\nthree\n" {
		t.Errorf("content = %q", got)
	}
}

// deleteModify makes f.txt deleted on one side and modified on the other.
// If deletedByUs, the current branch deletes it.
func deleteModify(t *testing.T, deletedByUs bool) {
	t.Helper()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "f.txt", "one\nbase\n", "add f")
	run(t, ".", "checkout", "-q", "-b", "other")
	if deletedByUs {
		commitFile(t, "f.txt", "one\nchanged\n", "modify")
	} else {
		run(t, ".", "rm", "-q", "f.txt")
		run(t, ".", "commit", "-q", "-m", "delete")
	}
	run(t, ".", "checkout", "-q", base)
	if deletedByUs {
		run(t, ".", "rm", "-q", "f.txt")
		run(t, ".", "commit", "-q", "-m", "delete")
	} else {
		commitFile(t, "f.txt", "one\nchanged\n", "modify")
	}
	if err := exec.Command("git", "merge", "other").Run(); err == nil {
		t.Fatal("expected conflict")
	}
}

func TestResolveDeleted(t *testing.T) {
	for _, deletedByUs := range []bool{true, false} {
		for _, keep := range []bool{true, false} {
			func() {
				defer setupRepo(t)()
				deleteModify(t, deletedByUs)
				st, _ := GetConflictState()
				if len(st.Files) != 1 {
					t.Fatalf("files = %v", st.Files)
				}
				want := DeletedByThem
				if deletedByUs {
					want = DeletedByUs
				}
				if st.Files[0].Kind != want {
					t.Fatalf("kind = %v, want %v", st.Files[0].Kind, want)
				}
				if err := ResolveDeleted("f.txt", keep); err != nil {
					t.Fatal(err)
				}
				_, statErr := os.Stat("f.txt")
				if keep && statErr != nil {
					t.Errorf("keep: file missing: %v", statErr)
				}
				if !keep && statErr == nil {
					t.Error("delete: file still present")
				}
				if err := ContinueOperation(OpMerge); err != nil {
					t.Fatal(err)
				}
			}()
		}
	}
}

func TestBinaryConflictSideChoice(t *testing.T) {
	defer setupRepo(t)()
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "b.bin", "base\x00\x01", "add bin")
	run(t, ".", "checkout", "-q", "-b", "other")
	commitFile(t, "b.bin", "theirs\x00\x02", "bin theirs")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "b.bin", "ours\x00\x03", "bin ours")
	if err := exec.Command("git", "merge", "other").Run(); err == nil {
		t.Fatal("expected conflict")
	}
	st, _ := GetConflictState()
	if len(st.Files) != 1 || !st.Files[0].Binary {
		t.Fatalf("state = %+v", st)
	}
	if err := ResolveFileSide("b.bin", Theirs); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile("b.bin")
	if string(got) != "theirs\x00\x02" {
		t.Errorf("content = %q", got)
	}
	if err := ContinueOperation(OpMerge); err != nil {
		t.Fatal(err)
	}
}

func TestCreateConflictBackupRef(t *testing.T) {
	defer setupRepo(t)()
	ref, err := CreateConflictBackupRef()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ref, "refs/gito/conflict-backup/") {
		t.Errorf("ref = %q", ref)
	}
	if revOut(t, "rev-parse", ref) != revOut(t, "rev-parse", "HEAD") {
		t.Error("ref does not point at HEAD")
	}
}

func TestResolveFileHunks(t *testing.T) {
	defer setupRepo(t)()
	mergeConflict(t)

	if err := ResolveFileHunks("f.txt", []Choice{Unresolved}); err == nil {
		t.Error("unresolved choice must be refused")
	}
	err := ResolveFileHunks("f.txt", []Choice{Ours, Theirs})
	if !errors.Is(err, ErrHunkMismatch) {
		t.Errorf("hunk count mismatch: got %v", err)
	}
	if raw, _ := os.ReadFile("f.txt"); !HasMarkers(raw, DefaultConflictMarkerSize) {
		t.Fatal("file must be untouched after refused resolution")
	}
	if err := ResolveFileHunks("../f.txt", []Choice{Ours}); err == nil {
		t.Error("path outside the repository must be refused")
	}

	if err := ResolveFileHunks("f.txt", []Choice{Theirs}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile("f.txt"); string(got) != "one\ntheirs\nthree\n" {
		t.Errorf("content = %q", got)
	}
	if st, _ := GetConflictState(); len(st.Files) != 0 {
		t.Errorf("file should be staged as resolved: %+v", st.Files)
	}
}

func TestResolveFileHunksPreservesCRLF(t *testing.T) {
	defer setupRepo(t)()
	run(t, ".", "config", "core.autocrlf", "false")
	base := revOut(t, "rev-parse", "--abbrev-ref", "HEAD")
	commitFile(t, "w.txt", "a\r\nbase\r\nz\r\n", "add")
	run(t, ".", "checkout", "-q", "-b", "other")
	commitFile(t, "w.txt", "a\r\ntheirs\r\nz\r\n", "theirs")
	run(t, ".", "checkout", "-q", base)
	commitFile(t, "w.txt", "a\r\nours\r\nz\r\n", "ours")
	if err := exec.Command("git", "merge", "other").Run(); err == nil {
		t.Fatal("expected conflict")
	}
	if err := ResolveFileHunks("w.txt", []Choice{Both}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile("w.txt"); string(got) != "a\r\nours\r\ntheirs\r\nz\r\n" {
		t.Errorf("content = %q", got)
	}
}

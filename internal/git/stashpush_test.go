package git

import (
	"os"
	"strings"
	"testing"
)

func numbered(n int, changed map[int]string) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		if v, ok := changed[i]; ok {
			sb.WriteString(v + "\n")
		} else {
			sb.WriteString("line" + string(rune('A'+i%26)) + string(rune('a'+i/26)) + "\n")
		}
	}
	return sb.String()
}

func setupTwoHunks(t *testing.T) (string, func()) {
	t.Helper()
	cleanup := setupRepo(t)
	dir, _ := os.Getwd()
	if err := os.WriteFile("f.txt", []byte(numbered(40, nil)), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "add f")
	if err := os.WriteFile("f.txt", []byte(numbered(40, map[int]string{2: "FIRST", 38: "SECOND"})), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, cleanup
}

func TestStashPushPathsLeavesOthers(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	dir, _ := os.Getwd()
	_ = os.WriteFile("a.txt", []byte("a\n"), 0o644)
	_ = os.WriteFile("b.txt", []byte("b\n"), 0o644)
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "ab")
	_ = os.WriteFile("a.txt", []byte("a2\n"), 0o644)
	_ = os.WriteFile("b.txt", []byte("b2\n"), 0o644)

	files, err := StashChangedFiles()
	if err != nil || len(files) != 2 {
		t.Fatalf("files=%v err=%v", files, err)
	}
	if err := StashPushPaths("only a", []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile("a.txt")
	b, _ := os.ReadFile("b.txt")
	if string(a) != "a\n" || string(b) != "b2\n" {
		t.Fatalf("a=%q b=%q", a, b)
	}
	stashes, _ := GetStashes()
	if len(stashes) != 1 || stashes[0].Subject != "only a" {
		t.Fatalf("stashes=%+v", stashes)
	}
	if err := StashPushPaths("", nil); err == nil {
		t.Fatal("expected error for no paths")
	}
}

func TestStashPushHunksLeavesUnselected(t *testing.T) {
	dir, cleanup := setupTwoHunks(t)
	defer cleanup()
	patch, err := GetHeadPatch("f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(patch.Hunks) != 2 {
		t.Fatalf("hunks=%d", len(patch.Hunks))
	}
	if err := StashPushHunks(patch, []int{0}, "first"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile("f.txt")
	if strings.Contains(string(got), "FIRST") || !strings.Contains(string(got), "SECOND") {
		t.Fatalf("working tree wrong:\n%s", got)
	}
	stashes, _ := GetStashes()
	if len(stashes) != 1 || stashes[0].Subject != "first" || stashes[0].Branch == "" {
		t.Fatalf("stashes=%+v", stashes)
	}
	show, _ := StashShow("stash@{0}")
	if !strings.Contains(show, "FIRST") || strings.Contains(show, "SECOND") {
		t.Fatalf("stash content wrong:\n%s", show)
	}
	// The stash holds exactly the selected hunk: popping it onto a clean tree restores it.
	run(t, dir, "checkout", "--", "f.txt")
	if err := StashPop("stash@{0}"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile("f.txt")
	if !strings.Contains(string(got), "FIRST") || strings.Contains(string(got), "SECOND") {
		t.Fatalf("after pop:\n%s", got)
	}
}

func TestStashPushHunksStagedAndErrors(t *testing.T) {
	dir, cleanup := setupTwoHunks(t)
	defer cleanup()
	run(t, dir, "add", "f.txt")
	patch, err := GetHeadPatch("f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := StashPushHunks(patch, nil, ""); err == nil {
		t.Fatal("expected error for empty selection")
	}
	if err := StashPushHunks(patch, []int{5}, ""); err == nil {
		t.Fatal("expected error for bad index")
	}
	if err := StashPushHunks(patch, []int{1}, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile("f.txt")
	if !strings.Contains(string(got), "FIRST") || strings.Contains(string(got), "SECOND") {
		t.Fatalf("working tree wrong:\n%s", got)
	}
	cached := runOut(t, dir, "diff", "--cached")
	if !strings.Contains(cached, "FIRST") || strings.Contains(cached, "SECOND") {
		t.Fatalf("index wrong:\n%s", cached)
	}
	stashes, _ := GetStashes()
	if len(stashes) != 1 || stashes[0].Subject != "WIP" {
		t.Fatalf("stashes=%+v", stashes)
	}
	// Stale patch is rejected.
	patch, _ = GetHeadPatch("f.txt")
	_ = os.WriteFile("f.txt", []byte(numbered(40, map[int]string{2: "CHANGED"})), 0o644)
	if err := StashPushHunks(patch, []int{0}, ""); err != ErrStalePatch {
		t.Fatalf("err=%v", err)
	}
}

func runOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := outGit(dir, nil, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStashUntrackedFilesAndPush(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	dir, _ := os.Getwd()
	_ = os.WriteFile("a.txt", []byte("a\n"), 0o644)
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "add a")
	_ = os.WriteFile("a.txt", []byte("a2\n"), 0o644)
	_ = os.WriteFile("new.txt", []byte("new\n"), 0o644)
	_ = os.WriteFile("other.txt", []byte("other\n"), 0o644)
	_ = os.WriteFile(".gitignore", []byte("ignored.txt\n"), 0o644)
	_ = os.WriteFile("ignored.txt", []byte("x\n"), 0o644)
	if err := os.MkdirAll("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile("sub/deep.txt", []byte("deep\n"), 0o644)

	files, err := StashUntrackedFiles()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(files, ",")
	for _, want := range []string{"new.txt", "other.txt", ".gitignore", "sub/deep.txt"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %v", want, files)
		}
	}
	if strings.Contains(got, "ignored.txt") || strings.Contains(got, "a.txt") {
		t.Errorf("unexpected entries: %v", files)
	}

	// Plain push rejects an untracked path.
	if err := StashPushPaths("", []string{"new.txt"}); err == nil {
		t.Fatal("plain push of an untracked path should fail")
	}
	if err := StashPushPathsUntracked("mixed", []string{"a.txt", "new.txt", "sub/deep.txt"}, true); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"new.txt", "sub/deep.txt"} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s should be removed from the working tree", f)
		}
	}
	if b, _ := os.ReadFile("a.txt"); string(b) != "a\n" {
		t.Errorf("a.txt = %q", b)
	}
	if _, err := os.Stat("other.txt"); err != nil {
		t.Errorf("unselected untracked file must stay: %v", err)
	}
	if _, err := os.Stat("ignored.txt"); err != nil {
		t.Errorf("ignored file must stay: %v", err)
	}
	if err := StashPop("stash@{0}"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile("new.txt"); string(b) != "new\n" {
		t.Errorf("new.txt after pop = %q", b)
	}
	if b, _ := os.ReadFile("a.txt"); string(b) != "a2\n" {
		t.Errorf("a.txt after pop = %q", b)
	}
}

func TestStashPushUntrackedOnly(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	_ = os.WriteFile("only.txt", []byte("o\n"), 0o644)
	if err := StashPushPathsUntracked("", nil, true); err == nil {
		t.Error("no paths should fail")
	}
	if err := StashPushPathsUntracked("u", []string{"only.txt"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("only.txt"); !os.IsNotExist(err) {
		t.Error("only.txt should be stashed")
	}
	files, _ := StashUntrackedFiles()
	if len(files) != 0 {
		t.Errorf("files = %v", files)
	}
}

// The stash list is loaded once; if a stash is pushed in another terminal
// while it is open, stash@{0} names a different entry. Dropping or popping
// the selected entry must act on the stash the user selected.
func TestStashEntryOpsFollowTheSelectedStash(t *testing.T) {
	for _, op := range []string{"drop", "pop"} {
		t.Run(op, func(t *testing.T) {
			defer setupRepo(t)()
			writeFile(t, "README.md", "first\n")
			run(t, ".", "stash", "push", "-q", "-m", "selected")
			list, err := GetStashes()
			if err != nil || len(list) != 1 {
				t.Fatalf("GetStashes: %+v %v", list, err)
			}
			selected := list[0]
			writeFile(t, "README.md", "second\n")
			run(t, ".", "stash", "push", "-q", "-m", "pushed meanwhile")

			if op == "drop" {
				err = StashDropEntry(selected)
			} else {
				err = StashPopEntry(selected)
			}
			if err != nil {
				t.Fatal(err)
			}
			left, err := GetStashes()
			if err != nil || len(left) != 1 || left[0].Subject != "pushed meanwhile" {
				t.Fatalf("wrong stash removed, left: %+v %v", left, err)
			}
			if op == "pop" {
				if got := readFile(t, "README.md"); got != "first\n" {
					t.Errorf("popped the wrong stash: README.md = %q", got)
				}
			}
		})
	}
}

func TestStashEntryOpsRefuseVanishedStash(t *testing.T) {
	defer setupRepo(t)()
	writeFile(t, "README.md", "first\n")
	run(t, ".", "stash", "push", "-q")
	list, _ := GetStashes()
	run(t, ".", "stash", "drop", "-q")
	writeFile(t, "README.md", "other\n")
	run(t, ".", "stash", "push", "-q")
	if err := StashDropEntry(list[0]); err == nil {
		t.Fatal("dropping a stash that no longer exists must fail")
	}
	if left, _ := GetStashes(); len(left) != 1 {
		t.Errorf("an unrelated stash was dropped: %+v", left)
	}
}

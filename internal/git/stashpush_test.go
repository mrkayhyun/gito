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

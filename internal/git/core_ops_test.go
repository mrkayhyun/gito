package git

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCommitAndAmend(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()

	// Nothing staged: git refuses, and its own message is surfaced.
	err := Commit("feat: nothing")
	if err == nil {
		t.Fatal("Commit with nothing staged must fail")
	}
	if strings.TrimSpace(err.Error()) == "" {
		t.Error("error must carry git's message")
	}

	if err := os.WriteFile("a.txt", []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StageFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	msg := "feat(core): add a\n\nlonger body line"
	if err := Commit(msg); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if got := gitOut(t, ".", "log", "-1", "--pretty=%B"); got != msg {
		t.Errorf("message = %q, want %q", got, msg)
	}
	if got := GetLastCommitSubject(); got != "feat(core): add a" {
		t.Errorf("GetLastCommitSubject = %q", got)
	}
	count := gitOut(t, ".", "rev-list", "--count", "HEAD")

	if err := CommitAmend("fix: reworded"); err != nil {
		t.Fatalf("CommitAmend: %v", err)
	}
	if got := GetLastCommitSubject(); got != "fix: reworded" {
		t.Errorf("subject after amend = %q", got)
	}
	if got := gitOut(t, ".", "rev-list", "--count", "HEAD"); got != count {
		t.Errorf("amend changed commit count: %s -> %s", count, got)
	}
	if got := gitOut(t, ".", "show", "--name-only", "--pretty=", "HEAD"); got != "a.txt" {
		t.Errorf("amend must keep the commit's files, got %q", got)
	}
}

func TestCommitAmendWithoutCommitsFails(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	chdirTemp(t, dir)
	if err := CommitAmend("x"); err == nil {
		t.Error("amend in an unborn repository must fail")
	}
	if got := GetLastCommitSubject(); got != "" {
		t.Errorf("GetLastCommitSubject on unborn repo = %q, want empty", got)
	}
}

func TestRepoInfo(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	wd, _ := os.Getwd()
	want, err := filepath.EvalSymlinks(wd)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	chdirTemp(t, "sub")
	root, err := RepoRoot()
	if err != nil {
		t.Fatalf("RepoRoot: %v", err)
	}
	if filepath.Clean(root) != filepath.Clean(want) {
		t.Errorf("RepoRoot from subdir = %q, want %q", root, want)
	}

	branch, err := CurrentBranch()
	if err != nil {
		t.Fatal(err)
	}
	if got := CurrentBranchName(); got != branch {
		t.Errorf("CurrentBranchName = %q, want %q", got, branch)
	}
	head := HeadHash()
	if !regexp.MustCompile(`^[0-9a-f]{40,64}$`).MatchString(head) {
		t.Errorf("HeadHash = %q, want a full hash", head)
	}

	run(t, ".", "checkout", "-q", "--detach")
	if got := CurrentBranchName(); got != "" {
		t.Errorf("CurrentBranchName on detached HEAD = %q, want empty", got)
	}
	if got := HeadHash(); got != head {
		t.Errorf("HeadHash after detach = %q, want %q", got, head)
	}
}

func TestRepoInfoUnbornAndOutside(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	chdirTemp(t, dir)
	if got := HeadHash(); got != "" {
		t.Errorf("HeadHash on unborn repo = %q, want empty", got)
	}
	if got := CurrentBranchName(); got == "" {
		t.Error("unborn branch still has a name")
	}

	outside := t.TempDir()
	chdirTemp(t, outside)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	if _, err := RepoRoot(); err == nil {
		t.Error("RepoRoot outside a repository must fail")
	}
	if got := CurrentBranchName(); got != "" {
		t.Errorf("CurrentBranchName outside a repository = %q", got)
	}
	if got := HeadHash(); got != "" {
		t.Errorf("HeadHash outside a repository = %q", got)
	}
}

func TestConflictKindAndOperationString(t *testing.T) {
	kinds := map[ConflictKind]string{
		BothModified: "both-modified", BothAdded: "both-added", BothDeleted: "both-deleted",
		DeletedByUs: "deleted-by-us", DeletedByThem: "deleted-by-them",
		AddedByUs: "added-by-us", AddedByThem: "added-by-them", ConflictKind(99): "unknown",
	}
	for k, want := range kinds {
		if got := k.String(); got != want {
			t.Errorf("ConflictKind(%d) = %q, want %q", int(k), got, want)
		}
	}
	ops := map[Operation]string{
		OpNone: "none", OpMerge: "merge", OpCherryPick: "cherry-pick",
		OpRebase: "rebase", OpRevert: "revert", Operation(42): "none",
	}
	for o, want := range ops {
		if got := o.String(); got != want {
			t.Errorf("Operation(%d) = %q, want %q", int(o), got, want)
		}
	}
	for _, op := range []Operation{OpNone, Operation(42)} {
		if ours, theirs := SideLabels(op); ours != "" || theirs != "" {
			t.Errorf("SideLabels(%v) = %q, %q; want empty", op, ours, theirs)
		}
	}
}

func TestConflictMarkerSizeFromAttributes(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	attrs := "*.big conflict-marker-size=12\n*.bad conflict-marker-size=abc\n*.zero conflict-marker-size=0\n"
	if err := os.WriteFile(".gitattributes", []byte(attrs), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := map[string]int{
		"a.big":     12,
		"dir/b.big": 12,
		"a.bad":     DefaultConflictMarkerSize, // not a number
		"a.zero":    DefaultConflictMarkerSize, // below 1
		"plain.txt": DefaultConflictMarkerSize, // unspecified
	}
	for path, want := range cases {
		if got := ConflictMarkerSize(path); got != want {
			t.Errorf("ConflictMarkerSize(%q) = %d, want %d", path, got, want)
		}
	}
}

func TestConflictMarkerSizeOutsideRepo(t *testing.T) {
	outside := t.TempDir()
	chdirTemp(t, outside)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	if got := ConflictMarkerSize("x.txt"); got != DefaultConflictMarkerSize {
		t.Errorf("outside a repo = %d, want default", got)
	}
}

func TestDeleteRemoteTagErrors(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	newBareRemote(t)
	// An empty remote defaults to origin; the tag does not exist there.
	err := DeleteRemoteTag("v0.0.0-missing", "")
	if err == nil {
		t.Fatal("deleting a tag the remote does not have must fail")
	}
	if !strings.Contains(err.Error(), "v0.0.0-missing") {
		t.Errorf("error should name the tag, got %q", err)
	}
}

func TestGetRemotesParsesFetchAndPush(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	run(t, ".", "remote", "add", "origin", "https://example.com/a.git")
	run(t, ".", "remote", "set-url", "--push", "origin", "git@example.com:a.git")
	run(t, ".", "remote", "add", "backup", "/tmp/backup.git")
	remotes, err := GetRemotes()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RemoteEntry{}
	for _, r := range remotes {
		got[r.Name] = r
	}
	if r := got["origin"]; r.FetchURL != "https://example.com/a.git" || r.PushURL != "git@example.com:a.git" {
		t.Errorf("origin = %+v", r)
	}
	if r := got["backup"]; r.FetchURL != "/tmp/backup.git" || r.PushURL != "/tmp/backup.git" {
		t.Errorf("backup = %+v", r)
	}
	if len(remotes) != 2 {
		t.Errorf("want 2 remotes, got %+v", remotes)
	}
}

func TestGetRefsListsBranchesThenTags(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	run(t, ".", "branch", "zeta")
	run(t, ".", "tag", "v1.10.0")
	run(t, ".", "tag", "v1.9.0")
	refs, err := GetRefs()
	if err != nil {
		t.Fatal(err)
	}
	branch, _ := CurrentBranch()
	want := []string{branch, "zeta", "v1.10.0", "v1.9.0"}
	if strings.Join(refs, ",") != strings.Join(want, ",") {
		t.Errorf("GetRefs = %q, want %q", refs, want)
	}
}

func TestListTrackedFilesExcludesUntracked(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	if err := os.WriteFile("untracked.txt", []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := ListTrackedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(files, ",") != "README.md" {
		t.Errorf("ListTrackedFiles = %q, want only README.md", files)
	}
	out, err := GetBlame("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Test User") || !strings.Contains(out, "hello") {
		t.Errorf("blame output missing author or line: %q", out)
	}
	if _, err := GetBlame("untracked.txt"); err == nil {
		t.Error("blame of an untracked file must fail")
	}
}

func TestUnstageFileBeforeFirstCommit(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	chdirTemp(t, dir)
	if err := os.WriteFile("a.txt", []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StageFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := UnstageFile("a.txt"); err != nil {
		t.Fatalf("UnstageFile in a repository without commits: %v", err)
	}
	files, err := GetFileStatuses()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !files[0].IsUntracked() {
		t.Errorf("after unstage: %+v, want a.txt untracked", files)
	}
	if data, _ := os.ReadFile("a.txt"); string(data) != "a\n" {
		t.Errorf("working tree changed: %q", data)
	}
}

func TestUnstageFileKeepsWorkingTree(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	if err := os.WriteFile("README.md", []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StageFile("README.md"); err != nil {
		t.Fatal(err)
	}
	if err := UnstageFile("README.md"); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, ".", "diff", "--cached", "--name-only"); got != "" {
		t.Errorf("still staged: %q", got)
	}
	if data, _ := os.ReadFile("README.md"); string(data) != "staged\n" {
		t.Errorf("working tree changed: %q", data)
	}
}

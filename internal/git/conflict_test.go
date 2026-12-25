package git

import (
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func uLine(xy, path string) string {
	return "u " + xy + " N... 100644 100644 100644 100644 aaa bbb ccc " + path + "\x00"
}

func TestParseConflictStatus(t *testing.T) {
	cases := []struct {
		xy   string
		kind ConflictKind
	}{
		{"UU", BothModified},
		{"AA", BothAdded},
		{"DD", BothDeleted},
		{"DU", DeletedByUs},
		{"UD", DeletedByThem},
		{"AU", AddedByUs},
		{"UA", AddedByThem},
	}
	for _, c := range cases {
		files, err := parseConflictStatus([]byte(uLine(c.xy, "f.txt")))
		if err != nil {
			t.Fatalf("%s: %v", c.xy, err)
		}
		want := []ConflictFile{{Path: "f.txt", Kind: c.kind, Modes: [3]string{"100644", "100644", "100644"}}}
		if !reflect.DeepEqual(files, want) {
			t.Errorf("%s: got %+v want %+v", c.xy, files, want)
		}
	}
}

func TestParseConflictStatusPathsAndMixedEntries(t *testing.T) {
	data := "# branch.oid abc\x00" +
		"1 .M N... 100644 100644 100644 aaa bbb modified.txt\x00" +
		"2 R. N... 100644 100644 100644 aaa bbb R100 new name.txt\x00old name.txt\x00" +
		uLine("UU", "with space.txt") +
		uLine("AA", "new\nline.txt") +
		"? untracked.txt\x00"
	files, err := parseConflictStatus([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Path != "with space.txt" || files[1].Path != "new\nline.txt" {
		t.Fatalf("unexpected files: %+v", files)
	}
}

func TestParseConflictStatusModesAndErrors(t *testing.T) {
	rec := "u DU N... 100644 000000 100755 100644 aaa bbb ccc x.sh\x00"
	files, err := parseConflictStatus([]byte(rec))
	if err != nil {
		t.Fatal(err)
	}
	if files[0].Modes != [3]string{"100644", "000000", "100755"} {
		t.Errorf("modes = %v", files[0].Modes)
	}
	if _, err := parseConflictStatus([]byte("u UU short\x00")); err == nil {
		t.Error("expected error for malformed entry")
	}
	if _, err := parseConflictStatus([]byte(uLine("XX", "f"))); err == nil {
		t.Error("expected error for unknown code")
	}
	if files, err := parseConflictStatus(nil); err != nil || len(files) != 0 {
		t.Errorf("empty input: %v %v", files, err)
	}
}

func TestSideLabels(t *testing.T) {
	cases := map[Operation][2]string{
		OpMerge:      {SideCurrentBranch, SideIncomingBranch},
		OpCherryPick: {SideCurrentBranch, SidePickedCommit},
		OpRebase:     {SideBase, SideMyCommit},
		OpNone:       {"", ""},
	}
	for op, want := range cases {
		o, th := SideLabels(op)
		if o != want[0] || th != want[1] {
			t.Errorf("%v: got %q %q", op, o, th)
		}
	}
}

// conflictRepo prepares a repo where README.md differs on the current branch
// ("main side") and on "topic" ("topic side"). It returns the original branch
// name; the current branch is left on it.
func conflictRepo(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "branch", "--show-current").Output()
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(string(out))
	run(t, ".", "checkout", "-q", "-b", "topic")
	addCommit(t, "README.md", "topic side\n", "topic change")
	run(t, ".", "checkout", "-q", base)
	addCommit(t, "README.md", "main side\n", "main change")
	return base
}

func gitIgnoreErr(args ...string) {
	_ = exec.Command("git", args...).Run()
}

func TestGetConflictStateClean(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()

	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Op != OpNone || len(st.Files) != 0 {
		t.Errorf("clean repo: %+v", st)
	}
}

func TestGetConflictStateMerge(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	conflictRepo(t)
	gitIgnoreErr("merge", "topic")

	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Op != OpMerge {
		t.Errorf("Op = %v, want merge", st.Op)
	}
	if len(st.Files) != 1 || st.Files[0].Path != "README.md" || st.Files[0].Kind != BothModified || st.Files[0].Binary {
		t.Errorf("Files = %+v", st.Files)
	}
}

func TestGetConflictStateCherryPick(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	conflictRepo(t)
	gitIgnoreErr("cherry-pick", "topic")

	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Op != OpCherryPick {
		t.Errorf("Op = %v, want cherry-pick", st.Op)
	}
	if len(st.Files) != 1 || st.Files[0].Kind != BothModified {
		t.Errorf("Files = %+v", st.Files)
	}
}

func TestGetConflictStateRebase(t *testing.T) {
	skipRebaseOnWindows(t)
	cleanup := setupRepo(t)
	defer cleanup()
	base := conflictRepo(t)
	run(t, ".", "checkout", "-q", "topic")
	gitIgnoreErr("rebase", base)

	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Op != OpRebase {
		t.Fatalf("Op = %v, want rebase", st.Op)
	}
	if len(st.Files) != 1 || st.Files[0].Kind != BothModified {
		t.Errorf("Files = %+v", st.Files)
	}
	if st.Progress.Total < 1 || st.Progress.Current < 1 {
		t.Errorf("Progress = %+v", st.Progress)
	}
	// Stage 2 is the base side, stage 3 the commit being replayed.
	two, err := exec.Command("git", "show", ":2:README.md").Output()
	if err != nil {
		t.Fatal(err)
	}
	three, err := exec.Command("git", "show", ":3:README.md").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(two) != "main side\n" || string(three) != "topic side\n" {
		t.Errorf("stage 2 = %q, stage 3 = %q", two, three)
	}
}

func TestGetConflictStateDeleteModify(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	out, _ := exec.Command("git", "branch", "--show-current").Output()
	base := strings.TrimSpace(string(out))
	run(t, ".", "checkout", "-q", "-b", "topic")
	addCommit(t, "README.md", "topic side\n", "topic change")
	run(t, ".", "checkout", "-q", base)
	run(t, ".", "rm", "-q", "README.md")
	run(t, ".", "commit", "-q", "-m", "delete readme")
	gitIgnoreErr("merge", "topic")

	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != 1 || st.Files[0].Kind != DeletedByUs {
		t.Errorf("Files = %+v", st.Files)
	}
}

func TestGetConflictStateBinary(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	out, _ := exec.Command("git", "branch", "--show-current").Output()
	base := strings.TrimSpace(string(out))
	write := func(b string) {
		if err := os.WriteFile("bin.dat", []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a\x00b")
	run(t, ".", "add", "-A")
	run(t, ".", "commit", "-q", "-m", "add bin")
	run(t, ".", "checkout", "-q", "-b", "topic")
	write("t\x00t")
	run(t, ".", "commit", "-q", "-am", "topic bin")
	run(t, ".", "checkout", "-q", base)
	write("m\x00m")
	run(t, ".", "commit", "-q", "-am", "main bin")
	gitIgnoreErr("merge", "topic")

	st, err := GetConflictState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != 1 || !st.Files[0].Binary {
		t.Errorf("Files = %+v", st.Files)
	}
}

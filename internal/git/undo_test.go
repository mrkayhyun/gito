package git

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A checkout changes HEAD's reflog but must never become a reset of the
// destination branch to the source branch's tip.
func TestUndoRejectsBranchSwitch(t *testing.T) {
	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{"preview", func() error {
			info, err := GetUndoInfo()
			if info != nil {
				return nil // fail below: a reset target must not be offered
			}
			return err
		}},
		{"soft", RunUndo},
		{"hard", RunUndoHard},
	} {
		t.Run(operation.name, func(t *testing.T) {
			cleanup := setupRepo(t)
			defer cleanup()
			run(t, ".", "checkout", "-b", "feature")
			addCommit(t, "feature.txt", "feature\n", "feature commit")
			run(t, ".", "checkout", "-")
			before, err := exec.Command("git", "rev-parse", "HEAD").Output()
			if err != nil {
				t.Fatal(err)
			}
			if operation.name == "hard" {
				if err := os.WriteFile("README.md", []byte("keep my work\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := operation.run(); err == nil {
				t.Error("undo must reject a branch switch")
			}
			after, err := exec.Command("git", "rev-parse", "HEAD").Output()
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Error("undo moved the destination branch after a checkout")
			}
			if operation.name == "hard" {
				content, err := os.ReadFile("README.md")
				if err != nil || string(content) != "keep my work\n" {
					t.Errorf("rejected hard undo must preserve working files: %q, %v", content, err)
				}
			}
		})
	}
}

func TestGetUndoInfoAfterCommit(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()

	// After the initial commit, HEAD@{1} doesn't exist, so no undo.
	info, err := GetUndoInfo()
	if err != nil {
		t.Fatalf("GetUndoInfo: %v", err)
	}
	if info != nil {
		t.Fatalf("expected nil info for initial commit, got %+v", info)
	}

	// Make a second commit.
	addCommit(t, "a.txt", "a\n", "add a")

	info, err = GetUndoInfo()
	if err != nil {
		t.Fatalf("GetUndoInfo: %v", err)
	}
	if info == nil {
		t.Fatalf("expected non-nil info after second commit")
	}
	if info.CurrentSubject != "add a" {
		t.Errorf("CurrentSubject = %q, want %q", info.CurrentSubject, "add a")
	}
	if info.PreviousSubject != "initial commit" {
		t.Errorf("PreviousSubject = %q, want %q", info.PreviousSubject, "initial commit")
	}
	if info.Action == "" {
		t.Errorf("Action should not be empty")
	}
	if info.CurrentHash == "" || info.PreviousHash == "" {
		t.Errorf("hashes should not be empty: %+v", info)
	}
}

func TestRunUndoSoft(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()

	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")

	// Before undo: HEAD is "add b".
	headBefore, _ := exec.Command("git", "log", "-1", "--pretty=format:%s").Output()
	if strings.TrimSpace(string(headBefore)) != "add b" {
		t.Fatalf("precondition: HEAD subject = %q", string(headBefore))
	}

	if err := RunUndo(); err != nil {
		t.Fatalf("RunUndo: %v", err)
	}

	// After undo: HEAD should be "add a".
	headAfter, _ := exec.Command("git", "log", "-1", "--pretty=format:%s").Output()
	if strings.TrimSpace(string(headAfter)) != "add a" {
		t.Errorf("after undo, HEAD subject = %q, want %q", string(headAfter), "add a")
	}

	// With --soft, b.txt should still exist in the working tree as a staged change.
	if _, err := os.Stat("b.txt"); err != nil {
		t.Errorf("b.txt should still exist after soft undo: %v", err)
	}
}

func TestRunUndoHard(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()

	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")

	if err := RunUndoHard(); err != nil {
		t.Fatalf("RunUndoHard: %v", err)
	}

	headAfter, _ := exec.Command("git", "log", "-1", "--pretty=format:%s").Output()
	if strings.TrimSpace(string(headAfter)) != "add a" {
		t.Errorf("after hard undo, HEAD subject = %q, want %q", string(headAfter), "add a")
	}

	// With --hard, b.txt should be gone from the working tree.
	if _, err := os.Stat("b.txt"); !os.IsNotExist(err) {
		t.Errorf("b.txt should NOT exist after hard undo, stat err = %v", err)
	}
}

func TestRunUndoDirtyGuard(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()

	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")

	// Make an unstaged modification.
	if err := os.WriteFile("a.txt", []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := RunUndo()
	if err == nil {
		t.Fatalf("expected error on dirty working tree")
	}
	if !strings.Contains(err.Error(), "unstaged changes") {
		t.Errorf("unexpected error: %v", err)
	}
}

// The undo screen shows a target and waits for confirmation. If another git
// command moves HEAD meanwhile, HEAD@{1} names a different commit; undo must
// refuse instead of resetting (or hard-resetting) to something not shown.
func TestRunUndoFromRefusesWhenHeadMoved(t *testing.T) {
	for _, hard := range []bool{false, true} {
		t.Run(map[bool]string{false: "soft", true: "hard"}[hard], func(t *testing.T) {
			defer setupRepo(t)()
			addCommit(t, "a.txt", "a\n", "add a")
			addCommit(t, "b.txt", "b\n", "add b")
			info, err := GetUndoInfo()
			if err != nil || info == nil {
				t.Fatalf("GetUndoInfo: %+v %v", info, err)
			}
			addCommit(t, "c.txt", "c\n", "add c (another terminal)")
			before := revOut(t, "rev-parse", "HEAD")
			if err := RunUndoFrom(info, hard); err == nil {
				t.Fatal("undo must refuse after HEAD moved")
			}
			if got := revOut(t, "rev-parse", "HEAD"); got != before {
				t.Errorf("HEAD moved: %s -> %s", before, got)
			}
			if _, err := os.Stat("c.txt"); err != nil {
				t.Errorf("the newer commit's file was lost: %v", err)
			}
		})
	}
}

func TestRunUndoFromResetsToPreviewedCommit(t *testing.T) {
	defer setupRepo(t)()
	addCommit(t, "a.txt", "a\n", "add a")
	addCommit(t, "b.txt", "b\n", "add b")
	info, err := GetUndoInfo()
	if err != nil || info == nil {
		t.Fatalf("GetUndoInfo: %+v %v", info, err)
	}
	if err := RunUndoFrom(info, false); err != nil {
		t.Fatal(err)
	}
	if got := revOut(t, "rev-parse", "HEAD"); got != info.PreviousHash {
		t.Errorf("HEAD = %s, want %s", got, info.PreviousHash)
	}
}

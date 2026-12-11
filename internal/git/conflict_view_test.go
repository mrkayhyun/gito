package git

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConflictHunks(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", []byte("x\n<<<<<<< HEAD\none\n=======\ntwo\n>>>>>>> other\ny\n"))
	hunks, err := LoadConflictHunks("a.txt")
	if err != nil || len(hunks) != 1 {
		t.Fatalf("hunks=%v err=%v", hunks, err)
	}
	if string(hunks[0].Ours[0]) != "one\n" || string(hunks[0].Theirs[0]) != "two\n" {
		t.Errorf("unexpected hunk: %+v", hunks[0])
	}

	write("bin.dat", []byte("a\x00b"))
	if _, err := LoadConflictHunks("bin.dat"); !errors.Is(err, ErrManualConflict) {
		t.Errorf("binary: err=%v", err)
	}
	write("bad.txt", []byte("<<<<<<< HEAD\nonly\n"))
	if _, err := LoadConflictHunks("bad.txt"); !errors.Is(err, ErrManualConflict) {
		t.Errorf("unmatched: err=%v", err)
	}
	if _, err := LoadConflictHunks("../x"); err == nil {
		t.Error("escaping path accepted")
	}
}

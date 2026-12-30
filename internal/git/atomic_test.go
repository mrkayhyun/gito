package git

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A failed rename in atomicReplace removes its temp file and leaves the
// target as it was.
func TestAtomicReplaceRenameFailureCleansUp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "f.txt")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := atomicReplace(target, []byte("x"), 0o644); err == nil {
		t.Fatal("rename over a non-empty directory must fail")
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".gito-resolve-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestAtomicReplaceReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced here")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := atomicReplace(target, []byte("new"), 0o644); err == nil {
		t.Fatal("write into a read-only directory must fail")
	}
	if b, _ := os.ReadFile(target); string(b) != "old" {
		t.Errorf("target changed: %q", b)
	}
}

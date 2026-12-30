package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// leftovers returns the temp files atomicWrite may have left in dir.
func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".gito-config-") {
			out = append(out, e.Name())
		}
	}
	return out
}

// A failed rename (the target is a non-empty directory) reports the error
// and removes the temp file.
func TestAtomicWriteRenameFailureCleansUp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.json")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(target, []byte("{}")); err == nil {
		t.Fatal("rename over a non-empty directory must fail")
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Errorf("temp files left behind: %v", l)
	}
}

// The parent cannot be created when a path component is a regular file.
func TestAtomicWriteParentIsFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(blocker, "sub", "config.json"), []byte("{}")); err == nil {
		t.Fatal("a file in the parent path must fail")
	}
}

// An unwritable directory fails before anything is replaced.
func TestAtomicWriteReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced here")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "config.json")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := atomicWrite(target, []byte("new")); err == nil {
		t.Fatal("write into a read-only directory must fail")
	}
	if b, _ := os.ReadFile(target); string(b) != "old" {
		t.Errorf("target changed: %q", b)
	}
}

// An existing file keeps its permission bits; a new one is private.
func TestAtomicWriteModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	dir := t.TempDir()
	existing := filepath.Join(dir, "a.json")
	if err := os.WriteFile(existing, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(existing, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(existing, []byte("y")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(existing); info.Mode().Perm() != 0o640 {
		t.Errorf("existing mode = %v, want 0640", info.Mode().Perm())
	}
	fresh := filepath.Join(dir, "new", "b.json")
	if err := atomicWrite(fresh, []byte("z")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(fresh); info.Mode().Perm() != 0o600 {
		t.Errorf("new file mode = %v, want 0600", info.Mode().Perm())
	}
}

package hooks

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func trustLeftovers(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".gito-trust-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestAtomicWrite0600RenameFailureCleansUp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "trusted-hooks.json")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite0600(target, []byte("{}")); err == nil {
		t.Fatal("rename over a non-empty directory must fail")
	}
	if l := trustLeftovers(t, dir); len(l) != 0 {
		t.Errorf("temp files left behind: %v", l)
	}
}

func TestAtomicWrite0600ParentIsFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite0600(filepath.Join(blocker, "trusted-hooks.json"), []byte("{}")); err == nil {
		t.Fatal("a file in the parent path must fail")
	}
}

// The trust store is private even when it replaces a world-readable file.
func TestAtomicWrite0600ReplacesWithPrivateFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "trusted-hooks.json")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite0600(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	if b, _ := os.ReadFile(target); string(b) != "new" {
		t.Errorf("content = %q", b)
	}
}

func TestAtomicWrite0600ReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced here")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := atomicWrite0600(filepath.Join(dir, "t.json"), []byte("{}")); err == nil {
		t.Fatal("write into a read-only directory must fail")
	}
}

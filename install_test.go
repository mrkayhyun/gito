package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// runUninstall runs `install.sh --uninstall` against a temporary rc file.
func runUninstall(t *testing.T, zshrc string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh targets POSIX shells")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	cmd := exec.Command("bash", "install.sh", "--uninstall")
	cmd.Env = append(os.Environ(), "INSTALL_DIR="+t.TempDir(), "ZSHRC="+zshrc)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install.sh --uninstall: %v\n%s", err, out)
	}
}

const gitoBlock = "# >>> gito installer >>>\nexport PATH=\"/x:$PATH\"\n# <<< gito installer <<<\n"

func TestUninstallRemovesOnlyTheBlock(t *testing.T) {
	rc := filepath.Join(t.TempDir(), ".zshrc")
	if err := os.WriteFile(rc, []byte("before\n"+gitoBlock+"after\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	runUninstall(t, rc)
	got, _ := os.ReadFile(rc)
	if string(got) != "before\nafter\n" {
		t.Errorf("rc = %q", got)
	}
	if fi, err := os.Stat(rc); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("rc mode changed: %v %v", fi.Mode(), err)
	}
}

// A begin marker whose end marker was edited away must not make uninstall
// drop every line that follows it.
func TestUninstallKeepsRcWhenEndMarkerMissing(t *testing.T) {
	rc := filepath.Join(t.TempDir(), ".zshrc")
	content := "before\n# >>> gito installer >>>\nexport PATH=\"/x:$PATH\"\nalias ll='ls -l'\nsource ~/.secrets\n"
	if err := os.WriteFile(rc, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runUninstall(t, rc)
	got, _ := os.ReadFile(rc)
	if string(got) != content {
		t.Errorf("rc truncated:\n%q\nwant\n%q", got, content)
	}
}

// A symlinked rc file (dotfile managers) must stay a symlink, with the block
// removed from its target.
func TestUninstallKeepsSymlinkedRc(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles-zshrc")
	if err := os.WriteFile(target, []byte("x\n"+gitoBlock), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, ".zshrc")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	runUninstall(t, link)
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rc symlink was replaced by a regular file: %v %v", fi.Mode(), err)
	}
	if got, _ := os.ReadFile(target); string(got) != "x\n" {
		t.Errorf("target = %q", got)
	}
}

//go:build !windows

package hooks

import (
	"os/exec"
	"syscall"
	"time"
)

// setupProc puts the child in its own process group and kills the whole
// group on cancel.
func setupProc(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	// Grandchildren may keep the output pipe open; do not wait forever.
	cmd.WaitDelay = 2 * time.Second
}

//go:build windows

package hooks

import (
	"os/exec"
	"strconv"
	"time"
)

// setupProc kills the process tree with taskkill on cancel (best effort).
func setupProc(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := strconv.Itoa(cmd.Process.Pid)
		// #nosec G204 -- fixed program, numeric PID.
		kill := exec.Command("taskkill", "/T", "/F", "/PID", pid)
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
}

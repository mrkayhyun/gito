package hooks

import (
	"errors"
	"os/exec"
	"time"
)

// Command builds the process for an output "terminal" hook. The UI hands it
// to tea.ExecProcess, which releases the terminal and connects stdin, stdout
// and stderr when they are nil. EnsureRunnable is checked again here, so a
// stale approval is refused just like in Run.
//
// The command is built from the same Spec as a captured run: resolved path,
// substituted argument slice (no shell), resolved cwd and filtered
// environment. Two things differ on purpose: no timeout (the user interacts
// with the hook directly, design 5.6) and no separate process group, because
// a background group would be stopped by the terminal when it reads input.
// Ctrl+C reaches the hook through the terminal.
func Command(p Plan) (*exec.Cmd, error) {
	if err := EnsureRunnable(p.Hook); err != nil {
		return nil, err
	}
	if !p.Terminal() {
		return nil, errors.New("hooks: not an output \"terminal\" hook")
	}
	// #nosec G204 -- Path is resolved and approval-gated by ResolveCommand,
	// Args are an argument slice with no shell (design 5.3/5.4).
	cmd := exec.Command(p.Spec.Path, p.Spec.Args...)
	cmd.Dir = p.Spec.Dir
	cmd.Env = p.Spec.Env
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	return cmd, nil
}

// TerminalResult turns the error returned by a finished terminal hook into a
// Result. A non-zero exit is reported in ExitCode, not as an error; other
// failures (for example the process could not start) are returned.
func TerminalResult(err error, d time.Duration) (Result, error) {
	res := Result{Duration: d}
	if err == nil {
		return res, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.ExitCode = ee.ExitCode()
		return res, nil
	}
	res.ExitCode = -1
	return res, err
}

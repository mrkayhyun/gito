package hooks

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

const (
	// DefaultTimeout applies when Options.Timeout is zero or negative.
	DefaultTimeout = 60 * time.Second
	// MaxTimeout is the hard upper bound for Options.Timeout.
	MaxTimeout = 600 * time.Second
	// DefaultMaxOutput is the captured output cap when Options.MaxOutput is unset.
	DefaultMaxOutput = 1 << 20
)

// ErrBusy is returned when another hook is already running.
var ErrBusy = errors.New("hooks: another hook is already running")

var running sync.Mutex

// Spec describes one process to run. Path must already be resolved by
// ResolveCommand, Args substituted by Substitute, Dir by ResolveCwd, and Env
// built by BuildEnv. The runner never consults the parent environment.
type Spec struct {
	Path string
	Args []string
	Dir  string
	Env  []string
}

// Options controls limits for Run.
type Options struct {
	Timeout   time.Duration
	MaxOutput int
}

// Result is the outcome of a finished process. Output is raw; use Display
// for anything shown to the user.
type Result struct {
	ExitCode  int
	Output    []byte
	Truncated bool
	Duration  time.Duration
	TimedOut  bool
	Canceled  bool
}

// Display returns the output with terminal control sequences removed.
func (r Result) Display() string { return SanitizeDisplay(string(r.Output)) }

// cappedBuffer keeps the first max bytes and discards the rest, but always
// reports a full write so the child never blocks on a full pipe.
type cappedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	room := c.max - c.buf.Len()
	if room > len(p) {
		room = len(p)
	}
	if room > 0 {
		c.buf.Write(p[:room])
	}
	if room < len(p) {
		c.truncated = true
	}
	return len(p), nil
}

// Run checks that h may run (EnsureRunnable) right before executing spec, so
// the approval gate does not depend on the caller. spec must have been built
// from h. It returns ErrNotRunnable (wrapped) when the check fails.
func Run(ctx context.Context, h LoadedHook, spec Spec, opts Options) (Result, error) {
	if err := EnsureRunnable(h); err != nil {
		return Result{}, err
	}
	return run(ctx, spec, opts)
}

// run executes spec with stdout and stderr merged into a capped buffer. A
// non-zero exit code is reported in Result, not as an error. Timeout and
// cancellation kill the whole process tree.
func run(ctx context.Context, spec Spec, opts Options) (Result, error) {
	if !running.TryLock() {
		return Result{}, ErrBusy
	}
	defer running.Unlock()

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	maxOut := opts.MaxOutput
	if maxOut <= 0 {
		maxOut = DefaultMaxOutput
	}

	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// #nosec G204 -- Path is resolved and approval-gated by ResolveCommand,
	// Args are an argument slice with no shell (design 5.3/5.4).
	cmd := exec.CommandContext(tctx, spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Stdin = nil // os.DevNull
	out := &cappedBuffer{max: maxOut}
	cmd.Stdout = out
	cmd.Stderr = out
	setupProc(cmd)

	start := time.Now()
	err := cmd.Run()
	res := Result{Duration: time.Since(start)}
	out.mu.Lock()
	res.Output = append([]byte(nil), out.buf.Bytes()...)
	res.Truncated = out.truncated
	out.mu.Unlock()

	switch {
	case errors.Is(tctx.Err(), context.DeadlineExceeded) && ctx.Err() == nil:
		res.TimedOut = true
	case ctx.Err() != nil:
		res.Canceled = true
	}
	res.ExitCode = -1
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}

	var ee *exec.ExitError
	// A hook that backgrounds a process can leave the output pipe open past
	// WaitDelay; that is not a failure when the hook itself exited 0.
	if errors.Is(err, exec.ErrWaitDelay) && res.ExitCode == 0 {
		err = nil
	}
	if err != nil && !errors.As(err, &ee) && !res.TimedOut && !res.Canceled {
		return res, err
	}
	return res, nil
}

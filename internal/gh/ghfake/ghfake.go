// Package ghfake is a fake gh executable for tests. Only test code imports it.
//
// Install copies the running test binary into a temporary directory as gh
// (gh.exe on Windows) and puts that directory first on PATH, so code under
// test finds it with exec.LookPath like the real gh. When the copy runs, the
// package's TestMain calls Main, which answers from a scenario file instead
// of running the tests. Nothing touches the network.
package ghfake

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// Environment variables the fake reads. EnvScenario is only set by Install,
// so a normal test run never takes the fake path.
const (
	EnvScenario = "GITO_FAKE_GH_SCENARIO"
	EnvLog      = "GITO_FAKE_GH_LOG"
)

// Rule answers a call whose arguments start with Args.
type Rule struct {
	Args   []string `json:"args"`
	Stdout string   `json:"stdout,omitempty"`
	Stderr string   `json:"stderr,omitempty"`
	Exit   int      `json:"exit,omitempty"`
}

// Call is one recorded invocation of the fake.
type Call struct {
	Args  []string `json:"args"`
	Stdin string   `json:"stdin,omitempty"`
	Env   []string `json:"env,omitempty"` // the GH_* and NO_COLOR variables it saw
}

// Main acts as gh when the process was started as the fake and exits. It
// returns without doing anything otherwise. Call it first in TestMain.
func Main() {
	path := os.Getenv(EnvScenario)
	if path == "" {
		return
	}
	os.Exit(serve(path, os.Getenv(EnvLog), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func serve(scenario, logPath string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	data, err := os.ReadFile(scenario) // #nosec G304 G703 -- test scenario path set by Install
	if err != nil {
		fmt.Fprintln(stderr, "ghfake:", err)
		return 98
	}
	var rules []Rule
	if err := json.Unmarshal(data, &rules); err != nil {
		fmt.Fprintln(stderr, "ghfake:", err)
		return 98
	}
	call := Call{Args: args}
	if in, err := io.ReadAll(stdin); err == nil {
		call.Stdin = string(in)
	}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GH_") || strings.HasPrefix(kv, "NO_COLOR=") {
			call.Env = append(call.Env, kv)
		}
	}
	if logPath != "" {
		if line, err := json.Marshal(call); err == nil {
			if f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil { // #nosec G304 G703 -- test log path set by Install
				_, _ = f.Write(append(line, '\n'))
				_ = f.Close()
			}
		}
	}
	for _, r := range rules {
		if hasPrefix(args, r.Args) {
			fmt.Fprint(stdout, r.Stdout)
			fmt.Fprint(stderr, r.Stderr)
			return r.Exit
		}
	}
	fmt.Fprintf(stderr, "ghfake: no rule for %q\n", args)
	return 99
}

func hasPrefix(args, prefix []string) bool {
	if len(prefix) > len(args) {
		return false
	}
	for i, p := range prefix {
		if args[i] != p {
			return false
		}
	}
	return true
}

var (
	binOnce sync.Once
	binDir  string
	binErr  error
)

// Cleanup removes the copied binary. Call it in TestMain after m.Run.
func Cleanup() {
	if binDir != "" {
		_ = os.RemoveAll(binDir)
	}
}

// Name is the executable name gh has on this platform.
func Name() string {
	if runtime.GOOS == "windows" {
		return "gh.exe"
	}
	return "gh"
}

func fakeBinDir() (string, error) {
	binOnce.Do(func() {
		var exe string
		exe, binErr = os.Executable()
		if binErr != nil {
			return
		}
		binDir, binErr = os.MkdirTemp("", "gito-ghfake-")
		if binErr != nil {
			return
		}
		binErr = copyFile(exe, filepath.Join(binDir, Name()))
	})
	return binDir, binErr
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- the running test binary
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700) // #nosec G302 G304 -- fake gh must be executable
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// Install makes the fake answer gh calls for the rest of the test and
// returns a function that reads the calls made so far. The fake directory is
// prepended to PATH, so git and other tools stay reachable.
func Install(t testing.TB, rules ...Rule) func() []Call {
	t.Helper()
	dir, err := fakeBinDir()
	if err != nil {
		t.Fatalf("ghfake: %v", err)
	}
	work := t.TempDir()
	scenario := filepath.Join(work, "scenario.json")
	data, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scenario, data, 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(work, "calls.jsonl")
	t.Setenv(EnvScenario, scenario)
	t.Setenv(EnvLog, logPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []Call {
		data, err := os.ReadFile(logPath) // #nosec G304 -- test log path
		if err != nil {
			return nil
		}
		var calls []Call
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if line == "" {
				continue
			}
			var c Call
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatalf("ghfake log: %v", err)
			}
			calls = append(calls, c)
		}
		return calls
	}
}

// HidePATH points PATH at an empty directory, so gh (and every other tool)
// cannot be found. Use it for the "gh is not installed" case.
func HidePATH(t testing.TB) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	t.Setenv(EnvScenario, "")
}

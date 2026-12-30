package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// cliArgsEnv carries the arguments for a re-executed test binary that runs
// main() instead of the tests. Arguments are separated by \x1f.
const cliArgsEnv = "GITO_CLI_TEST_ARGS"

func TestMain(m *testing.M) {
	if args, ok := os.LookupEnv(cliArgsEnv); ok {
		os.Args = append([]string{"gito"}, strings.Split(args, "\x1f")...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type cliResult struct {
	stdout, stderr string
	code           int
}

// cliEnv prepares an isolated environment: a temp HOME with no gito config,
// a working directory that is not inside any repository, and English output.
type cliEnv struct {
	home, dir string
}

func newCLIEnv(t *testing.T) cliEnv {
	t.Helper()
	root := t.TempDir()
	e := cliEnv{home: filepath.Join(root, "home"), dir: filepath.Join(root, "work")}
	for _, d := range []string{e.home, e.dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e cliEnv) run(t *testing.T, extraEnv []string, args ...string) cliResult {
	t.Helper()
	if len(args) == 0 {
		t.Fatal("running main() without arguments would open the interactive menu")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Dir = e.dir
	cmd.Env = append(os.Environ(),
		cliArgsEnv+"="+strings.Join(args, "\x1f"),
		"HOME="+e.home,
		"USERPROFILE="+e.home,
		"XDG_CONFIG_HOME="+filepath.Join(e.home, ".config"),
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(e.dir),
		"LANG=en_US.UTF-8", "LC_ALL=", "LC_MESSAGES=", "LANGUAGE=", "GITO_LANG=",
		"GITO_THEME=",
	)
	cmd.Env = append(cmd.Env, extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %v: %v", args, err)
	}
	return cliResult{stdout.String(), stderr.String(), code}
}

func TestCLIVersion(t *testing.T) {
	e := newCLIEnv(t)
	for _, arg := range []string{"version", "--version", "-v"} {
		r := e.run(t, nil, arg)
		if r.code != 0 || r.stdout != "gito dev\n" {
			t.Errorf("%s: code %d, stdout %q, stderr %q", arg, r.code, r.stdout, r.stderr)
		}
	}
}

func TestCLIHelp(t *testing.T) {
	e := newCLIEnv(t)
	for _, arg := range []string{"help", "-h", "--help"} {
		r := e.run(t, nil, arg)
		if r.code != 0 || !strings.Contains(r.stdout, "Usage:") || !strings.Contains(r.stdout, "gito completion bash|zsh|fish") {
			t.Errorf("%s: code %d, stdout %q", arg, r.code, r.stdout)
		}
	}
}

// An unknown or mistyped theme must not break startup.
func TestCLIUnknownThemeFallsBack(t *testing.T) {
	e := newCLIEnv(t)
	r := e.run(t, []string{"GITO_THEME=neon"}, "version")
	if r.code != 0 || r.stdout != "gito dev\n" {
		t.Errorf("code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

// The "lang" field in gito.json overrides the language detected from the
// environment, so the help text changes.
func TestCLILangFromConfig(t *testing.T) {
	e := newCLIEnv(t)
	en := e.run(t, nil, "help").stdout
	if err := os.WriteFile(filepath.Join(e.dir, "gito.json"), []byte(`{"lang":"ko"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ko := e.run(t, nil, "help").stdout
	if en == ko {
		t.Fatal("help text did not change with lang=ko")
	}
	if !strings.Contains(ko, "Usage:") {
		t.Errorf("structure lost in Korean help: %q", ko)
	}
	// The config file wins over the environment.
	if got := e.run(t, []string{"GITO_LANG=ja"}, "help").stdout; got != ko {
		t.Error("GITO_LANG overrode the gito.json lang")
	}
	if err := os.Remove(filepath.Join(e.dir, "gito.json")); err != nil {
		t.Fatal(err)
	}
	if ja := e.run(t, []string{"GITO_LANG=ja"}, "help").stdout; ja == en || ja == ko {
		t.Error("GITO_LANG=ja did not select Japanese")
	}
}

func TestCLIUnknownCommand(t *testing.T) {
	e := newCLIEnv(t)
	r := e.run(t, nil, "frobnicate")
	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "frobnicate") {
		t.Errorf("stderr should name the command: %q", r.stderr)
	}
	if !strings.Contains(r.stdout, "Usage:") {
		t.Errorf("help should follow the error: %q", r.stdout)
	}
}

func TestCLIRejectsArgsForArglessCommand(t *testing.T) {
	e := newCLIEnv(t)
	r := e.run(t, nil, "status", "extra")
	if r.code != 1 || !strings.Contains(r.stderr, "status") {
		t.Errorf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestCLINotARepository(t *testing.T) {
	e := newCLIEnv(t)
	for _, cmd := range []string{"status", "log", "hooks"} {
		r := e.run(t, nil, cmd)
		if r.code != 1 || r.stderr == "" {
			t.Errorf("%s outside a repo: code %d, stderr %q", cmd, r.code, r.stderr)
		}
	}
}

func TestCLICompletion(t *testing.T) {
	e := newCLIEnv(t)
	r := e.run(t, nil, "completion", "bash")
	if r.code != 0 || !strings.Contains(r.stdout, "complete -o filenames -F _gito gito") {
		t.Errorf("bash: code %d, stdout %q", r.code, r.stdout)
	}
	for _, bad := range [][]string{{"completion"}, {"completion", "powershell"}, {"completion", "bash", "zsh"}} {
		r := e.run(t, nil, bad...)
		if r.code != 1 || r.stderr == "" || r.stdout != "" {
			t.Errorf("%v: code %d, stdout %q, stderr %q", bad, r.code, r.stdout, r.stderr)
		}
	}
}

// __hooknames lists configured hooks for shell completion inside a
// repository and prints nothing outside one.
func TestCLIHookNames(t *testing.T) {
	e := newCLIEnv(t)
	cfgDir := filepath.Join(e.home, ".config", "gito")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	userCfg := `{"hooks":[{"name":"lint","command":"make","args":["lint"]},{"name":"deploy-docs","command":"make"}]}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(userCfg), 0o600); err != nil {
		t.Fatal(err)
	}

	if r := e.run(t, nil, hookNamesCommand); r.code != 0 || r.stdout != "" {
		t.Errorf("outside a repo: code %d, stdout %q", r.code, r.stdout)
	}

	gitInit := exec.Command("git", "init", "-q")
	gitInit.Dir = e.dir
	if out, err := gitInit.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	r := e.run(t, nil, hookNamesCommand)
	if r.code != 0 || r.stdout != "lint\ndeploy-docs\n" {
		t.Errorf("in a repo: code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

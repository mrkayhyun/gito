package hooks

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func terminalPlan(t *testing.T, mode string) (Plan, Session) {
	t.Helper()
	user := `{"hooks":[{"name":"t","command":` + jsonStr(os.Args[0]) +
		`,"output":"terminal","timeout_sec":1,"args":["-test.run=TestHelperProcess","--","a b","$(x)","{branch}"],` +
		`"env":{"GITO_HELPER_MODE":"` + mode + `"}}]}`
	s, _ := newSession(t, user, `{}`)
	h, ok := FindHook(s.Load(), "t")
	if !ok {
		t.Fatal("hook not found")
	}
	p, err := Prepare(h, s, []string{"GITO_TEST_SECRET=x"})
	if err != nil {
		t.Fatal(err)
	}
	return p, s
}

func TestPrepareTerminalAndCommand(t *testing.T) {
	p, s := terminalPlan(t, "args")
	if !p.Terminal() {
		t.Fatal("plan must be terminal")
	}
	cmd, err := Command(p)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != p.Spec.Path || cmd.Dir != p.Spec.Dir || cmd.SysProcAttr != nil {
		t.Errorf("path/dir/attr mismatch: %+v", cmd)
	}
	// Arguments stay separate: no shell, substitution already applied.
	args := cmd.Args[1:]
	n := len(args)
	if args[n-3] != "a b" || args[n-2] != "$(x)" || args[n-1] != s.Branch {
		t.Errorf("args = %q", args)
	}
	for _, e := range cmd.Env {
		if strings.HasPrefix(e, "GITO_TEST_SECRET=") {
			t.Errorf("parent env leaked: %q", e)
		}
	}
	if cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil {
		t.Error("stdio must be left for tea.ExecProcess")
	}
}

func TestExecuteRefusesTerminal(t *testing.T) {
	p, _ := terminalPlan(t, "args")
	if _, err := Execute(context.Background(), p); !errors.Is(err, ErrTerminalMode) {
		t.Fatalf("want ErrTerminalMode, got %v", err)
	}
}

func TestCommandRefusals(t *testing.T) {
	p, _ := terminalPlan(t, "args")
	p.Hook.Disabled = true
	if _, err := Command(p); !errors.Is(err, ErrNotRunnable) {
		t.Fatalf("disabled: want ErrNotRunnable, got %v", err)
	}
	s, _ := newSession(t, `{"hooks":[{"name":"c","command":`+jsonStr(os.Args[0])+`}]}`, `{}`)
	h, _ := FindHook(s.Load(), "c")
	cp, err := Prepare(h, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Command(cp); err == nil {
		t.Fatal("capture plan must not build a terminal command")
	}
}

func TestCommandRunsWithoutTimeout(t *testing.T) {
	p, _ := terminalPlan(t, "exit")
	cmd, err := Command(p)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	res, err := TerminalResult(cmd.Run(), time.Since(start))
	if err != nil || res.ExitCode != 7 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestTerminalResult(t *testing.T) {
	if r, err := TerminalResult(nil, time.Second); err != nil || r.ExitCode != 0 || r.Duration != time.Second {
		t.Errorf("ok: %+v %v", r, err)
	}
	boom := errors.New("start failed")
	if r, err := TerminalResult(boom, 0); !errors.Is(err, boom) || r.ExitCode != -1 {
		t.Errorf("start error: %+v %v", r, err)
	}
}

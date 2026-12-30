package ui

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/hooks"
)

type fakeHooks struct {
	res       hooks.LoadResult
	trusted   int
	untrusted int
	trustErr  error
	prepared  []string
	executed  int
	execRes   hooks.Result
	execErr   error
	commands  int
	cmdErr    error
}

func (f *fakeHooks) deps() hooksDeps {
	return hooksDeps{
		load:  func() hooks.LoadResult { return f.res },
		trust: func(hooks.LoadResult) error { f.trusted++; return f.trustErr },
		untrust: func() error {
			f.untrusted++
			return nil
		},
		prepare: func(h hooks.LoadedHook) (hooks.Plan, error) {
			f.prepared = append(f.prepared, h.Hook.Name)
			return hooks.Plan{Hook: h, CommandLine: "/bin/" + h.Hook.Command}, nil
		},
		command: func(hooks.Plan) (*exec.Cmd, error) {
			f.commands++
			if f.cmdErr != nil {
				return nil, f.cmdErr
			}
			return exec.Command("true"), nil
		},
		execute: func(context.Context, hooks.Plan) (hooks.Result, error) {
			f.executed++
			return f.execRes, f.execErr
		},
	}
}

func userHook(name string) hooks.LoadedHook {
	return hooks.LoadedHook{Hook: config.Hook{Name: name, Command: name}, Source: config.SourceUser, Trusted: true}
}

func repoHook(name string) hooks.LoadedHook {
	return hooks.LoadedHook{Hook: config.Hook{Name: name, Command: name}, Source: config.SourceRepo, Disabled: true}
}

func step(t *testing.T, m hooksModel, msg tea.Msg) (hooksModel, tea.Cmd) {
	t.Helper()
	u, cmd := m.Update(msg)
	return u.(hooksModel), cmd
}

// runCmd executes cmd and feeds a resulting hookDoneMsg back into the model.
func runCmd(t *testing.T, m hooksModel, cmd tea.Cmd) hooksModel {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	msg, ok := cmd().(hookDoneMsg)
	if !ok {
		t.Fatal("expected hookDoneMsg")
	}
	m, _ = step(t, m, msg)
	return m
}

func TestHooksListNavigationAndConfirmCancel(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a"), userHook("b")}}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("j"))
	if m.cursor != 1 {
		t.Fatalf("cursor = %d", m.cursor)
	}
	m, _ = step(t, m, enterKey())
	if m.pane != hooksPaneConfirm || len(f.prepared) != 1 || f.prepared[0] != "b" {
		t.Fatalf("pane=%v prepared=%v", m.pane, f.prepared)
	}
	if !strings.Contains(m.View(), "/bin/b") {
		t.Error("confirm screen must show the command line")
	}
	m, _ = step(t, m, escKey())
	if m.pane != hooksPaneList || f.executed != 0 {
		t.Fatalf("esc must cancel without running: pane=%v executed=%d", m.pane, f.executed)
	}
}

func TestHooksRunShowsResult(t *testing.T) {
	f := &fakeHooks{
		res:     hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a")}},
		execRes: hooks.Result{ExitCode: 3, Output: []byte("hello\nworld\x1b[31m\n"), Duration: 1500 * time.Millisecond, Truncated: true},
	}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, enterKey())
	m, cmd := step(t, m, keyMsg("y"))
	if m.pane != hooksPaneRunning {
		t.Fatalf("pane = %v", m.pane)
	}
	m = runCmd(t, m, cmd)
	if m.pane != hooksPaneResult || f.executed != 1 {
		t.Fatalf("pane=%v executed=%d", m.pane, f.executed)
	}
	v := m.View()
	for _, want := range []string{"hello", "world", "3", "1.5s"} {
		if !strings.Contains(v, want) {
			t.Errorf("result view missing %q:\n%s", want, v)
		}
	}
	if strings.ContainsRune(v, 0x1b) && strings.Contains(v, "[31m") {
		t.Error("escape sequences must be stripped from output")
	}
	if !m.cut {
		t.Error("runner truncation must be reported")
	}
	m, _ = step(t, m, enterKey())
	if m.pane != hooksPaneList {
		t.Errorf("enter must return to list, pane=%v", m.pane)
	}
}

func TestHooksNoConfirmRunsImmediately(t *testing.T) {
	no := false
	h := userHook("a")
	h.Hook.Confirm = &no
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{h}}}
	m := newHooksModel(f.deps(), false)
	m, cmd := step(t, m, enterKey())
	if m.pane != hooksPaneRunning {
		t.Fatalf("pane = %v", m.pane)
	}
	m = runCmd(t, m, cmd)
	if f.executed != 1 {
		t.Fatal("hook did not run")
	}
}

func TestHooksEscCancelsRunningHook(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a")}}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, enterKey())
	m, _ = step(t, m, enterKey())
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m, _ = step(t, m, escKey())
	if ctx.Err() == nil {
		t.Error("esc must cancel the running hook")
	}
	if m.pane != hooksPaneRunning {
		t.Error("model waits for the runner to report back")
	}
}

func TestHooksTrustScreenStatesHashScopeAndTrusts(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{repoHook("build")}, RepoHash: "deadbeef"}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("t"))
	if m.pane != hooksPaneTrust {
		t.Fatalf("pane = %v", m.pane)
	}
	v := m.View()
	for _, want := range []string{"deadbeef", "build", "only the hooks section", "scripts"} {
		if !strings.Contains(v, want) {
			t.Errorf("trust screen missing %q:\n%s", want, v)
		}
	}
	m, _ = step(t, m, escKey())
	if f.trusted != 0 || m.pane != hooksPaneList {
		t.Fatal("esc must not trust")
	}
	m, _ = step(t, m, keyMsg("t"))
	m, _ = step(t, m, keyMsg("y"))
	if f.trusted != 1 || m.pane != hooksPaneList {
		t.Fatalf("trusted=%d pane=%v", f.trusted, m.pane)
	}
}

func TestHooksTrustErrorsAndNothingToTrust(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a")}}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("t"))
	if m.pane != hooksPaneList || !m.noticeErr {
		t.Fatalf("no repo hooks: pane=%v noticeErr=%v", m.pane, m.noticeErr)
	}
	f = &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{repoHook("b")}, RepoHash: "h"}, trustErr: hooks.ErrRepoHooksDisabled}
	m = newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("t"))
	m, _ = step(t, m, keyMsg("y"))
	if !m.noticeErr || !strings.Contains(m.notice, "allow_repo_hooks") {
		t.Errorf("notice = %q", m.notice)
	}
}

func TestHooksDisabledHookIsNotRun(t *testing.T) {
	h := repoHook("x")
	h.Reason = "repository hooks are disabled (hooks_policy.allow_repo_hooks is false)"
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{h}}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, enterKey())
	if m.pane != hooksPaneList || !m.noticeErr || len(f.prepared) != 0 {
		t.Fatalf("pane=%v noticeErr=%v prepared=%v", m.pane, m.noticeErr, f.prepared)
	}
}

func TestHooksUntrustReloads(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a")}}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("u"))
	if f.untrusted != 1 || m.noticeErr {
		t.Fatalf("untrusted=%d noticeErr=%v", f.untrusted, m.noticeErr)
	}
}

func TestHooksRunByName(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a"), userHook("b")}}}
	m, _ := newHooksModel(f.deps(), true).startByName("b")
	if m.pane != hooksPaneConfirm || f.prepared[0] != "b" {
		t.Fatalf("pane=%v prepared=%v", m.pane, f.prepared)
	}
	m, cmd := step(t, m, escKey())
	if cmd == nil || cmd() != tea.Quit() {
		t.Error("esc in run mode must quit")
	}

	m, _ = newHooksModel(f.deps(), true).startByName("zzz")
	if m.pane != hooksPaneResult || !strings.Contains(m.View(), "zzz") {
		t.Errorf("unknown name must show an error result: %v", m.View())
	}
}

func TestHooksExecuteErrorShown(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a")}}, execErr: hooks.ErrBusy}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, enterKey())
	m, cmd := step(t, m, enterKey())
	m = runCmd(t, m, cmd)
	if m.resultErr == "" || !strings.Contains(m.View(), m.resultErr) {
		t.Error("busy error must be displayed")
	}
}

func TestHooksResultScroll(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 100; i++ {
		sb.WriteString("line\n")
	}
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{userHook("a")}}, execRes: hooks.Result{Output: []byte(sb.String())}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, enterKey())
	m, cmd := step(t, m, enterKey())
	m = runCmd(t, m, cmd)
	m, _ = step(t, m, keyMsg("j"))
	if m.scroll != 1 {
		t.Errorf("scroll = %d", m.scroll)
	}
	m, _ = step(t, m, keyMsg("k"))
	m, _ = step(t, m, keyMsg("k"))
	if m.scroll != 0 {
		t.Errorf("scroll = %d", m.scroll)
	}
}

func terminalHook(name string) hooks.LoadedHook {
	h := userHook(name)
	h.Hook.Output = "terminal"
	return h
}

// terminalDeps makes prepare return a terminal plan.
func terminalDeps(f *fakeHooks) hooksDeps {
	d := f.deps()
	d.prepare = func(h hooks.LoadedHook) (hooks.Plan, error) {
		f.prepared = append(f.prepared, h.Hook.Name)
		return hooks.Plan{Hook: h, CommandLine: "/bin/" + h.Hook.Command}, nil
	}
	return d
}

func TestHooksTerminalUsesExecProcess(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{terminalHook("ed")}}}
	m := newHooksModel(terminalDeps(f), false)
	// A terminal hook still goes through the confirmation pane first.
	m, cmd := step(t, m, enterKey())
	if m.pane != hooksPaneConfirm || cmd != nil || f.commands != 0 || f.executed != 0 {
		t.Fatalf("enter must only open the confirmation: pane=%v cmd=%v commands=%d", m.pane, cmd != nil, f.commands)
	}
	m, cmd = step(t, m, keyMsg("y"))
	if m.pane != hooksPaneRunning || cmd == nil || f.commands != 1 || f.executed != 0 {
		t.Fatalf("pane=%v cmd=%v commands=%d executed=%d", m.pane, cmd != nil, f.commands, f.executed)
	}
	// The ExecProcess callback reports through hookDoneMsg like capture hooks.
	m, _ = step(t, m, hookDoneMsg{res: hooks.Result{ExitCode: 3}})
	if m.pane != hooksPaneResult || m.result.ExitCode != 3 {
		t.Fatalf("pane=%v result=%+v", m.pane, m.result)
	}
}

func TestHooksTerminalCommandRefused(t *testing.T) {
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{terminalHook("ed")}}, cmdErr: errors.New("nope")}
	m := newHooksModel(terminalDeps(f), false)
	m, _ = step(t, m, enterKey())
	m, cmd := step(t, m, keyMsg("y"))
	if m.pane != hooksPaneList || cmd != nil || !m.noticeErr || m.notice == "" || f.commands != 1 {
		t.Fatalf("pane=%v cmd=%v notice=%q commands=%d", m.pane, cmd != nil, m.notice, f.commands)
	}
}

// The env and cwd of a repository hook are part of what the user approves,
// so the trust and confirmation screens must show them.
func TestHooksTrustAndConfirmShowEnvAndCwd(t *testing.T) {
	h := repoHook("build")
	h.Hook.Env = map[string]string{"MODE": "release", "CI": "1"}
	h.Hook.Cwd = "tools"
	f := &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{h}, RepoHash: "deadbeef"}}
	m := newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("t"))
	v := m.View()
	for _, want := range []string{"CI=1", "MODE=release", "tools"} {
		if !strings.Contains(v, want) {
			t.Errorf("trust screen missing %q:\n%s", want, v)
		}
	}
	if strings.Index(v, "CI=1") > strings.Index(v, "MODE=release") {
		t.Errorf("env is not listed in a stable (sorted) order:\n%s", v)
	}

	u := userHook("deploy")
	u.Hook.Env = map[string]string{"TARGET": "prod"}
	f = &fakeHooks{res: hooks.LoadResult{Hooks: []hooks.LoadedHook{u}}}
	m = newHooksModel(f.deps(), false)
	m, _ = step(t, m, keyMsg("enter"))
	if m.pane != hooksPaneConfirm {
		t.Fatalf("pane = %v", m.pane)
	}
	if v := m.View(); !strings.Contains(v, "TARGET=prod") {
		t.Errorf("confirm screen missing env:\n%s", v)
	}
}

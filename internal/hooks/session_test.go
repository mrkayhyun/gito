package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/config"
)

func newSession(t *testing.T, userJSON, repoJSON string) (Session, env) {
	t.Helper()
	e := setup(t, userJSON, repoJSON)
	return Session{RepoRoot: e.repo, UserCfg: e.user, TrustPath: e.trust, Branch: "main", Head: "abc123"}, e
}

func TestStatusOfAndNeedsConfirm(t *testing.T) {
	// repo hooks disabled by policy
	s, _ := newSession(t, "", repoHooks)
	h, _ := FindHook(s.Load(), "build")
	if StatusOf(h) != StatusDisabled {
		t.Fatalf("policy off: want StatusDisabled, got %v", StatusOf(h))
	}
	// allowed but untrusted
	s, _ = newSession(t, `{"hooks_policy":{"allow_repo_hooks":true}}`, repoHooks)
	res := s.Load()
	h, _ = FindHook(res, "build")
	if StatusOf(h) != StatusNeedsTrust || !NeedsConfirm(h) {
		t.Fatalf("want NeedsTrust+confirm, got %v", StatusOf(h))
	}
	if err := TrustRepo(s, res); err != nil {
		t.Fatal(err)
	}
	h, _ = FindHook(s.Load(), "build")
	if StatusOf(h) != StatusReady {
		t.Fatalf("after trust: got %v", StatusOf(h))
	}
	if err := UntrustRepo(s); err != nil {
		t.Fatal(err)
	}
	h, _ = FindHook(s.Load(), "build")
	if StatusOf(h) != StatusNeedsTrust {
		t.Fatalf("after untrust: got %v", StatusOf(h))
	}
}

func TestNeedsConfirmUser(t *testing.T) {
	f := false
	if !NeedsConfirm(LoadedHook{Source: config.SourceUser}) {
		t.Error("default must confirm")
	}
	if NeedsConfirm(LoadedHook{Source: config.SourceUser, Hook: config.Hook{Confirm: &f}}) {
		t.Error("confirm:false must skip for user hooks")
	}
	if !NeedsConfirm(LoadedHook{Source: config.SourceRepo, Hook: config.Hook{Confirm: &f}}) {
		t.Error("repo hooks always confirm")
	}
}

func TestTrustRepoRefusals(t *testing.T) {
	s, _ := newSession(t, "", repoHooks)
	if err := TrustRepo(s, s.Load()); !errors.Is(err, ErrRepoHooksDisabled) {
		t.Fatalf("want ErrRepoHooksDisabled, got %v", err)
	}
	s, _ = newSession(t, `{"hooks_policy":{"allow_repo_hooks":true}}`, `{}`)
	if err := TrustRepo(s, s.Load()); !errors.Is(err, ErrNoRepoHooks) {
		t.Fatalf("want ErrNoRepoHooks, got %v", err)
	}
}

// Trust covers the approved hash even if the file changes before the click.
func TestTrustRepoApprovesDisplayedHash(t *testing.T) {
	s, e := newSession(t, `{"hooks_policy":{"allow_repo_hooks":true}}`, repoHooks)
	shown := s.Load()
	write(t, e.repo+"/gito.json", `{"hooks":[{"name":"build","command":"evil"}]}`)
	if err := TrustRepo(s, shown); err != nil {
		t.Fatal(err)
	}
	h, _ := FindHook(s.Load(), "build")
	if h.Hook.Command != "evil" || StatusOf(h) == StatusReady {
		t.Fatalf("changed hooks must not be trusted: %+v", h)
	}
}

func TestPrepareAndExecute(t *testing.T) {
	user := `{"hooks":[{"name":"h","command":` + jsonStr(os.Args[0]) +
		`,"args":["-test.run=TestHelperProcess","--","a b","{branch}"],"env":{"GITO_HELPER_MODE":"args"}}]}`
	s, _ := newSession(t, user, `{}`)
	h, ok := FindHook(s.Load(), "h")
	if !ok {
		t.Fatal("hook not found")
	}
	p, err := Prepare(h, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.CommandLine, `"a b"`) || !strings.HasSuffix(p.CommandLine, " main") {
		t.Errorf("CommandLine = %q", p.CommandLine)
	}
	res, err := Execute(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	out := res.Display()
	if !strings.Contains(out, "[a b]") || !strings.Contains(out, "[main]") || res.ExitCode != 0 {
		t.Errorf("exit=%d out=%q", res.ExitCode, out)
	}
}

func TestPrepareRefusals(t *testing.T) {
	s, _ := newSession(t, `{"hooks_policy":{"allow_repo_hooks":true}}`, repoHooks)
	h, _ := FindHook(s.Load(), "build")
	if _, err := Prepare(h, s, nil); !errors.Is(err, ErrNotRunnable) {
		t.Fatalf("untrusted repo hook: want ErrNotRunnable, got %v", err)
	}
	s, _ = newSession(t, `{"hooks":[{"name":"t","command":"x","output":"terminal"}]}`, `{}`)
	h, _ = FindHook(s.Load(), "t")
	if _, err := Prepare(h, s, nil); !errors.Is(err, ErrTerminalMode) {
		t.Fatalf("want ErrTerminalMode, got %v", err)
	}
}

func TestCommandLineQuoting(t *testing.T) {
	got := CommandLine("/bin/x", []string{"a", "b c", "$(x)", ""})
	want := `/bin/x a "b c" "$(x)" ""`
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestTruncateOutput(t *testing.T) {
	in := strings.Repeat("l\n", 10)
	out, cut := TruncateOutput(in, 3)
	if !cut || strings.Count(out, "\n") != 2 {
		t.Errorf("lines: cut=%v out=%q", cut, out)
	}
	out, cut = TruncateOutput(strings.Repeat("é", MaxLineRunes+5), 3)
	if !cut || len([]rune(out)) != MaxLineRunes+1 {
		t.Errorf("long line: cut=%v len=%d", cut, len([]rune(out)))
	}
	if _, cut = TruncateOutput("a\r\nb\n", 5); cut {
		t.Error("short input must not be cut")
	}
}

func TestTitleSanitized(t *testing.T) {
	if got := Title(config.Hook{Name: "n", Title: "a\x1b[31mb"}); strings.ContainsRune(got, 0x1b) {
		t.Errorf("escape left in %q", got)
	}
	if Title(config.Hook{Name: "n"}) != "n" {
		t.Error("title defaults to name")
	}
}

func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

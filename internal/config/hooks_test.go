package config

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const userHooksJSON = `{
  "hooks_policy": {"allow_repo_hooks": false},
  "hooks": [
    {"name": "lint", "title": "lint", "command": "make", "args": ["lint"], "output": "capture", "timeout_sec": 120},
    {"name": "pr", "title": "PR", "command": "gh", "args": ["pr", "create", "--head", "{branch}", "--fill"],
     "output": "terminal", "env_passthrough": ["GH_TOKEN"], "confirm": true}
  ]
}`

const repoHooksJSON = `{"hooks": [{"name": "test", "title": "test", "command": "go", "args": ["test", "./..."], "timeout_sec": 300}]}`

func TestHooks_ParseDesignExamples(t *testing.T) {
	var u Config
	if err := json.Unmarshal([]byte(userHooksJSON), &u); err != nil {
		t.Fatal(err)
	}
	if len(u.Hooks) != 2 || u.Hooks[1].Args[3] != "{branch}" || u.HooksPolicy.AllowRepoHooks {
		t.Fatalf("unexpected parse: %+v", u)
	}
	if err := ValidateHooks(u.Hooks, SourceUser); err != nil {
		t.Errorf("user example rejected: %v", err)
	}
	var r Config
	if err := json.Unmarshal([]byte(repoHooksJSON), &r); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHooks(r.Hooks, SourceRepo); err != nil {
		t.Errorf("repo example rejected: %v", err)
	}
}

func okHook() Hook { return Hook{Name: "lint", Command: "make", Args: []string{"lint"}} }

func TestValidateHooks_Invalid(t *testing.T) {
	mod := func(f func(h *Hook)) Hook { h := okHook(); f(&h); return h }
	tests := []struct {
		name string
		src  Source
		h    Hook
		want string
	}{
		{"empty name", SourceUser, mod(func(h *Hook) { h.Name = "" }), "name"},
		{"uppercase name", SourceUser, mod(func(h *Hook) { h.Name = "Lint" }), "name"},
		{"digit first", SourceUser, mod(func(h *Hook) { h.Name = "1a" }), "name"},
		{"long name", SourceUser, mod(func(h *Hook) { h.Name = "a" + strings.Repeat("b", 32) }), "name"},
		{"bad output", SourceUser, mod(func(h *Hook) { h.Output = "tty" }), "output"},
		{"negative timeout", SourceUser, mod(func(h *Hook) { h.TimeoutSec = -1 }), "timeout_sec"},
		{"big timeout", SourceUser, mod(func(h *Hook) { h.TimeoutSec = 601 }), "timeout_sec"},
		{"long title", SourceUser, mod(func(h *Hook) { h.Title = strings.Repeat("가", 81) }), "title"},
		{"control title", SourceUser, mod(func(h *Hook) { h.Title = "a\x1b[2Jb" }), "title"},
		{"empty command", SourceUser, mod(func(h *Hook) { h.Command = " " }), "command"},
		{"NUL command", SourceUser, mod(func(h *Hook) { h.Command = "a\x00b" }), "command"},
		{"unknown placeholder", SourceUser, mod(func(h *Hook) { h.Args = []string{"{bogus}"} }), "args[0]"},
		{"unclosed brace", SourceUser, mod(func(h *Hook) { h.Args = []string{"x", "{branch"} }), "args[1]"},
		{"nested brace", SourceUser, mod(func(h *Hook) { h.Args = []string{"{{branch}}"} }), "args[0]"},
		{"NUL arg", SourceUser, mod(func(h *Hook) { h.Args = []string{"a\x00"} }), "args[0]"},
		{"context file", SourceUser, mod(func(h *Hook) { h.Context = "file" }), "context"},
		{"context commit", SourceUser, mod(func(h *Hook) { h.Context = "commit" }), "context"},
		{"context unknown", SourceUser, mod(func(h *Hook) { h.Context = "x" }), "context"},
		{"bad env key", SourceUser, mod(func(h *Hook) { h.Env = map[string]string{"A=B": "1"} }), "env"},
		{"repo env_passthrough", SourceRepo, mod(func(h *Hook) { h.EnvPassthrough = []string{"GH_TOKEN"} }), "env_passthrough"},
		{"repo PATH", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"PATH": "/x"} }), "env"},
		{"repo path lower", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"Path": "/x"} }), "env"},
		{"repo LD_PRELOAD", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"LD_PRELOAD": "x"} }), "env"},
		{"repo LD_LIBRARY_PATH", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"LD_LIBRARY_PATH": "x"} }), "env"},
		{"repo DYLD", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"DYLD_INSERT_LIBRARIES": "x"} }), "env"},
		{"repo GIT", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"GIT_DIR": "x"} }), "env"},
		{"repo GITO", SourceRepo, mod(func(h *Hook) { h.Env = map[string]string{"GITO_FOO": "x"} }), "env"},
		{"repo abs cwd", SourceRepo, mod(func(h *Hook) { h.Cwd = "/tmp" }), "cwd"},
		{"repo backslash cwd", SourceRepo, mod(func(h *Hook) { h.Cwd = `\tmp` }), "cwd"},
		{"repo dotdot cwd", SourceRepo, mod(func(h *Hook) { h.Cwd = "a/../../b" }), "cwd"},
		{"repo dotdot backslash cwd", SourceRepo, mod(func(h *Hook) { h.Cwd = `a\..\..\b` }), "cwd"},
		{"repo sh -c", SourceRepo, Hook{Name: "x", Command: "sh", Args: []string{"-c", "id"}}, "command"},
		{"repo bash -lc", SourceRepo, Hook{Name: "x", Command: "/bin/bash", Args: []string{"-lc", "id"}}, "command"},
		{"repo cmd /c", SourceRepo, Hook{Name: "x", Command: `C:\Windows\System32\CMD.EXE`, Args: []string{"/C", "dir"}}, "command"},
		{"repo powershell -Command", SourceRepo, Hook{Name: "x", Command: "powershell", Args: []string{"-Command", "id"}}, "command"},
		{"repo pwsh -EncodedCommand", SourceRepo, Hook{Name: "x", Command: "pwsh.exe", Args: []string{"-EncodedCommand", "AA"}}, "command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateHooks([]Hook{tt.h}, tt.src)
			if err == nil {
				t.Fatal("expected error")
			}
			var he *HookError
			if !errors.As(err, &he) || he.Field != tt.want {
				t.Errorf("err = %v, want field %q", err, tt.want)
			}
			if tt.src == SourceRepo && tt.want != "name" && tt.want != "args[0]" && tt.want != "context" &&
				!errors.Is(err, ErrRepoHookRestricted) {
				t.Errorf("want ErrRepoHookRestricted, got %v", err)
			}
		})
	}
}

func TestValidateHooks_DuplicateName(t *testing.T) {
	err := ValidateHooks([]Hook{okHook(), okHook()}, SourceUser)
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("err = %v, want duplicate", err)
	}
}

func TestValidateHooks_Valid(t *testing.T) {
	f := false
	hooks := []Hook{
		{Name: "a", Command: "/usr/local/bin/x", Args: []string{"{repo}", "x-{branch}-{head}", "--", "{file}", "{commit}"}, Confirm: &f, Context: "global"},
		{Name: "b-1", Title: strings.Repeat("가", 80), Command: "make", Output: "terminal", TimeoutSec: 600, Cwd: "sub/dir", Env: map[string]string{"FOO": "1"}},
		{Name: "c", Command: "gh", Env: map[string]string{"GH_HOST": "h"}, EnvPassthrough: []string{"GH_TOKEN"}, Cwd: "/abs"},
		{Name: "d", Command: "bash", Args: []string{"script.sh", "--color"}},
	}
	if err := ValidateHooks(hooks[:3], SourceUser); err != nil {
		t.Errorf("user: %v", err)
	}
	if err := ValidateHooks([]Hook{hooks[1], hooks[3]}, SourceRepo); err != nil {
		t.Errorf("repo: %v", err)
	}
	// A user hook may run a shell string; only repo hooks are restricted.
	if err := ValidateHooks([]Hook{{Name: "sh", Command: "sh", Args: []string{"-c", "make && make test"}}}, SourceUser); err != nil {
		t.Errorf("user shell hook rejected: %v", err)
	}
	if err := ValidateHooks(nil, SourceRepo); err != nil {
		t.Errorf("nil hooks: %v", err)
	}
}

func TestValidatePlaceholders(t *testing.T) {
	for _, s := range []string{"", "plain", "{repo}", "a{branch}b{head}", "}", "a}b"} {
		if err := ValidatePlaceholders(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"{", "{repo", "{}", "{Repo}", "{{repo}}", "x{file"} {
		if err := ValidatePlaceholders(s); err == nil {
			t.Errorf("%q: expected error", s)
		}
	}
}

func TestEffectiveConfirm(t *testing.T) {
	f, tr := false, true
	tests := []struct {
		c    *bool
		src  Source
		want bool
	}{
		{nil, SourceUser, true},
		{&f, SourceUser, false},
		{&tr, SourceUser, true},
		{nil, SourceRepo, true},
		{&f, SourceRepo, true},
	}
	for i, tt := range tests {
		if got := EffectiveConfirm(Hook{Confirm: tt.c}, tt.src); got != tt.want {
			t.Errorf("case %d: got %v, want %v", i, got, tt.want)
		}
	}
}

func TestStripRepoPolicy(t *testing.T) {
	cfg := Config{Lang: "ko", HooksPolicy: HooksPolicy{AllowRepoHooks: true}}
	got, stripped := StripRepoPolicy(cfg)
	if !stripped || got.HooksPolicy.AllowRepoHooks || got.Lang != "ko" {
		t.Errorf("got %+v stripped=%v", got, stripped)
	}
	if !cfg.HooksPolicy.AllowRepoHooks {
		t.Error("input was modified")
	}
	if _, stripped := StripRepoPolicy(Config{}); stripped {
		t.Error("empty policy reported as stripped")
	}
}

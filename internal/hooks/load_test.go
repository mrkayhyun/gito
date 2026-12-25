package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/config"
)

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

type env struct{ repo, user, trust string }

func setup(t *testing.T, userJSON, repoJSON string) env {
	t.Helper()
	d := t.TempDir()
	e := env{repo: filepath.Join(d, "repo"), user: filepath.Join(d, "home", "config.json"), trust: filepath.Join(d, "home", "trusted-hooks.json")}
	write(t, filepath.Join(e.repo, "gito.json"), repoJSON)
	if userJSON != "" {
		write(t, e.user, userJSON)
	}
	return e
}

const repoHooks = `{"hooks":[{"name":"build","command":"make"}]}`

func find(res LoadResult, name string, src config.Source) (LoadedHook, bool) {
	for _, h := range res.Hooks {
		if h.Hook.Name == name && h.Source == src {
			return h, true
		}
	}
	return LoadedHook{}, false
}

func TestHashStable(t *testing.T) {
	var a, b config.Config
	_ = jsonUnmarshal(`{"lang":"en","hooks":[{"name":"x","command":"c","env":{"A":"1","B":"2"}}]}`, &a)
	_ = jsonUnmarshal(`{ "hooks" : [ {"env":{"B":"2","A":"1"},  "command":"c","name":"x"} ], "theme":"dark" }`, &b)
	ha, _ := HooksHash(a.Hooks)
	hb, _ := HooksHash(b.Hooks)
	if ha == "" || ha != hb {
		t.Fatalf("hash differs: %s %s", ha, hb)
	}
	b.Hooks[0].Command = "d"
	hc, _ := HooksHash(b.Hooks)
	if hc == ha {
		t.Fatal("changed content must change hash")
	}
}

func TestTrustStore(t *testing.T) {
	d := t.TempDir()
	repo := filepath.Join(d, "r")
	_ = os.Mkdir(repo, 0o755)
	s := NewTrustStore(filepath.Join(d, "sub", "t.json"))
	if s.IsTrusted(repo, "h1") {
		t.Fatal("trusted before Trust")
	}
	if err := s.Trust(repo, "h1"); err != nil {
		t.Fatal(err)
	}
	if !s.IsTrusted(repo, "h1") || s.IsTrusted(repo, "h2") || s.IsTrusted(repo, "") {
		t.Fatal("hash matching wrong")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(d, "sub", "t.json"))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v, %v", info.Mode().Perm(), err)
		}
	}
	if err := s.Trust(repo, "h2"); err != nil {
		t.Fatal(err)
	}
	if s.IsTrusted(repo, "h1") || !s.IsTrusted(repo, "h2") {
		t.Fatal("Trust must replace entry")
	}
	if err := s.Untrust(repo); err != nil || s.IsTrusted(repo, "h2") {
		t.Fatalf("untrust failed: %v", err)
	}
	if err := s.Untrust(repo); err != nil {
		t.Fatal(err)
	}
}

func TestRepoPathNormalization(t *testing.T) {
	d := t.TempDir()
	repo := filepath.Join(d, "r")
	_ = os.Mkdir(repo, 0o755)
	s := NewTrustStore(filepath.Join(d, "t.json"))
	_ = s.Trust(repo+string(filepath.Separator)+".", "h")
	if !s.IsTrusted(repo, "h") {
		t.Fatal("Clean not applied")
	}
	link := filepath.Join(d, "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Skip("symlinks unavailable: " + err.Error())
	}
	if !s.IsTrusted(link, "h") {
		t.Fatal("symlink not resolved")
	}
}

func TestRepoHooksNeedAllowAndTrust(t *testing.T) {
	// No allow flag: never runnable, even with a matching trust entry.
	e := setup(t, "", repoHooks)
	hash, _ := HooksHash([]config.Hook{{Name: "build", Command: "make"}})
	if err := NewTrustStore(e.trust).Trust(e.repo, hash); err != nil {
		t.Fatal(err)
	}
	res := LoadHooks(e.repo, e.user, e.trust)
	h, ok := find(res, "build", config.SourceRepo)
	if !ok || !h.Disabled || EnsureRunnable(h) == nil {
		t.Fatalf("repo hook runnable without allow flag: %+v", h)
	}

	// Allow flag but no trust entry.
	e = setup(t, `{"hooks_policy":{"allow_repo_hooks":true}}`, repoHooks)
	h, _ = find(LoadHooks(e.repo, e.user, e.trust), "build", config.SourceRepo)
	if !h.Disabled || EnsureRunnable(h) == nil {
		t.Fatal("repo hook runnable without trust")
	}

	// Allow plus matching trust: runnable.
	if err := NewTrustStore(e.trust).Trust(e.repo, hash); err != nil {
		t.Fatal(err)
	}
	res = LoadHooks(e.repo, e.user, e.trust)
	h, _ = find(res, "build", config.SourceRepo)
	if h.Disabled || !h.Trusted || EnsureRunnable(h) != nil {
		t.Fatalf("expected runnable: %+v", h)
	}

	// Content change untrusts.
	write(t, filepath.Join(e.repo, "gito.json"), `{"hooks":[{"name":"build","command":"evil"}]}`)
	h, _ = find(LoadHooks(e.repo, e.user, e.trust), "build", config.SourceRepo)
	if !h.Disabled || EnsureRunnable(h) == nil {
		t.Fatal("changed hooks must be untrusted")
	}

	// TOCTOU: allow flag revoked or trust removed after load.
	write(t, filepath.Join(e.repo, "gito.json"), repoHooks)
	h, _ = find(LoadHooks(e.repo, e.user, e.trust), "build", config.SourceRepo)
	if EnsureRunnable(h) != nil {
		t.Fatal("should be runnable")
	}
	_ = NewTrustStore(e.trust).Untrust(e.repo)
	if EnsureRunnable(h) == nil {
		t.Fatal("untrust after load must block")
	}
	_ = NewTrustStore(e.trust).Trust(e.repo, hash)
	write(t, e.user, `{"hooks_policy":{"allow_repo_hooks":false}}`)
	if EnsureRunnable(h) == nil {
		t.Fatal("revoked allow flag after load must block")
	}
}

func TestRepoPolicyIgnored(t *testing.T) {
	e := setup(t, "", `{"hooks_policy":{"allow_repo_hooks":true},"hooks":[{"name":"build","command":"make"}]}`)
	hash, _ := HooksHash([]config.Hook{{Name: "build", Command: "make"}})
	_ = NewTrustStore(e.trust).Trust(e.repo, hash)
	res := LoadHooks(e.repo, e.user, e.trust)
	h, _ := find(res, "build", config.SourceRepo)
	if !h.Disabled || EnsureRunnable(h) == nil {
		t.Fatal("repo policy must not enable repo hooks")
	}
	if len(res.Warnings) == 0 {
		t.Fatal("expected warning")
	}
}

func TestUserShadowsRepo(t *testing.T) {
	e := setup(t, `{"hooks_policy":{"allow_repo_hooks":true},"hooks":[{"name":"build","command":"mine"}]}`, repoHooks)
	hash, _ := HooksHash([]config.Hook{{Name: "build", Command: "make"}})
	_ = NewTrustStore(e.trust).Trust(e.repo, hash)
	res := LoadHooks(e.repo, e.user, e.trust)
	u, _ := find(res, "build", config.SourceUser)
	r, _ := find(res, "build", config.SourceRepo)
	if u.Disabled || EnsureRunnable(u) != nil || u.Hook.Command != "mine" {
		t.Fatalf("user hook should run: %+v", u)
	}
	if !r.Disabled || EnsureRunnable(r) == nil {
		t.Fatal("repo hook must be shadowed")
	}
}

func TestValidationDisablesHook(t *testing.T) {
	e := setup(t, `{"hooks_policy":{"allow_repo_hooks":true},"hooks":[{"name":"Bad Name","command":"x"}]}`,
		`{"hooks":[{"name":"sh","command":"bash","args":["-c","id"]},{"name":"ok","command":"make"}]}`)
	hs := []config.Hook{{Name: "sh", Command: "bash", Args: []string{"-c", "id"}}, {Name: "ok", Command: "make"}}
	hash, _ := HooksHash(hs)
	_ = NewTrustStore(e.trust).Trust(e.repo, hash)
	res := LoadHooks(e.repo, e.user, e.trust)
	if u, ok := find(res, "Bad Name", config.SourceUser); !ok || !u.Disabled || EnsureRunnable(u) == nil {
		t.Fatal("invalid user hook must be disabled")
	}
	if s, _ := find(res, "sh", config.SourceRepo); !s.Disabled || s.Reason == "" || EnsureRunnable(s) == nil {
		t.Fatal("shell-string repo hook must be disabled")
	}
	if o, _ := find(res, "ok", config.SourceRepo); o.Disabled || EnsureRunnable(o) != nil {
		t.Fatal("valid sibling should still run")
	}
}

func TestNoRepoRoot(t *testing.T) {
	e := setup(t, `{"hooks":[{"name":"a","command":"x"}]}`, repoHooks)
	res := LoadHooks("", e.user, e.trust)
	if len(res.Hooks) != 1 || res.Hooks[0].Disabled {
		t.Fatalf("%+v", res.Hooks)
	}
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }

func TestReadConfigRejectsNonRegular(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks and /dev/zero are POSIX-only")
	}
	d := t.TempDir()
	link := filepath.Join(d, "gito.json")
	if err := os.Symlink("/dev/zero", link); err != nil {
		t.Skip("symlinks unavailable: " + err.Error())
	}
	if _, ok, err := readConfig(link); err == nil || ok {
		t.Fatalf("symlink to /dev/zero accepted: ok=%v err=%v", ok, err)
	}
	if _, _, err := readConfig(d); err == nil {
		t.Fatal("directory accepted")
	}
	// A symlink to a regular file is still fine.
	real := filepath.Join(d, "real.json")
	write(t, real, `{}`)
	l2 := filepath.Join(d, "l2.json")
	if err := os.Symlink(real, l2); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := readConfig(l2); err != nil || !ok {
		t.Fatalf("regular symlink rejected: ok=%v err=%v", ok, err)
	}
}

func TestReadConfigSizeCap(t *testing.T) {
	p := filepath.Join(t.TempDir(), "gito.json")
	big := `{"x":"` + strings.Repeat("a", maxConfigSize) + `"}`
	write(t, p, big)
	if _, ok, err := readConfig(p); err == nil || ok {
		t.Fatalf("oversized file accepted: ok=%v err=%v", ok, err)
	}
	write(t, p, `{}`)
	if _, ok, err := readConfig(p); err != nil || !ok {
		t.Fatalf("small file rejected: %v", err)
	}
}

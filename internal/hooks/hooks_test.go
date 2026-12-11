package hooks

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/config"
)

func TestSubstitute(t *testing.T) {
	vals := Values{Repo: "/r", Branch: "main", Head: "abc", File: "a b.go", Commit: "def"}
	got, err := Substitute([]string{"x={repo}/{branch}", "--", "{file}", "{head}{commit}", "plain"}, vals)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"x=/r/main", "--", "a b.go", "abcdef", "plain"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSubstituteNotRecursive(t *testing.T) {
	got, err := Substitute([]string{"{file}"}, Values{File: "{repo}", Repo: "/r"})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != "{repo}" {
		t.Fatalf("value was re-expanded: %q", got[0])
	}
}

func TestSubstituteRejects(t *testing.T) {
	cases := []struct {
		name string
		args []string
		vals Values
	}{
		{"dash branch", []string{"{branch}"}, Values{Branch: "-x"}},
		{"dash file", []string{"{file}"}, Values{File: "--help"}},
		{"dash commit", []string{"{commit}"}, Values{Commit: "-1"}},
		{"nul repo", []string{"{repo}"}, Values{Repo: "a\x00b"}},
		{"nul file", []string{"{file}"}, Values{File: "a\x00"}},
		{"unknown", []string{"{nope}"}, Values{}},
		{"unclosed", []string{"a{repo"}, Values{}},
	}
	for _, c := range cases {
		if _, err := Substitute(c.args, c.vals); err == nil {
			t.Errorf("%s: expected error", c.name)
		}
	}
	// A dash value is fine when its placeholder is not used.
	if _, err := Substitute([]string{"{head}"}, Values{Branch: "-x"}); err != nil {
		t.Errorf("unused dash value rejected: %v", err)
	}
}

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

var parentEnv = []string{
	"PATH=/bin", "HOME=/h", "LANG=C", "LC_ALL=C", "TERM=xterm", "USER=u",
	"ORCAROUTER_API_KEY=k1", "GITO_AI_API_KEY=k2", "GITHUB_TOKEN=t",
	"DB_PASSWORD=p", "MY_SECRET=s", "AWS_KEY=a", "OTHER=o",
}

func TestBuildEnvAllowlistAndSecrets(t *testing.T) {
	h := config.Hook{Name: "x", Env: map[string]string{"FIXED": "1"}}
	m := envMap(BuildEnv(parentEnv, h, config.SourceUser, Values{Repo: "/r", Branch: "b", Head: "h"}))
	for _, k := range []string{"PATH", "HOME", "LANG", "LC_ALL", "TERM", "USER", "FIXED"} {
		if _, ok := m[k]; !ok {
			t.Errorf("%s missing", k)
		}
	}
	for _, k := range []string{"ORCAROUTER_API_KEY", "GITO_AI_API_KEY", "GITHUB_TOKEN", "DB_PASSWORD", "MY_SECRET", "AWS_KEY", "OTHER"} {
		if _, ok := m[k]; ok {
			t.Errorf("%s leaked", k)
		}
	}
	if m["GITO_HOOK"] != "1" || m["GITO_REPO"] != "/r" || m["GITO_BRANCH"] != "b" || m["GITO_HEAD"] != "h" {
		t.Errorf("gito vars wrong: %v", m)
	}
	if _, ok := m["GITO_FILE"]; ok {
		t.Error("GITO_FILE set without a file")
	}
}

func TestBuildEnvPassthrough(t *testing.T) {
	h := config.Hook{Name: "x", EnvPassthrough: []string{"OTHER", "GITHUB_TOKEN"}}
	m := envMap(BuildEnv(parentEnv, h, config.SourceUser, Values{}))
	if m["OTHER"] != "o" || m["GITHUB_TOKEN"] != "t" {
		t.Errorf("user passthrough not honored: %v", m)
	}
	if _, ok := m["DB_PASSWORD"]; ok {
		t.Error("unlisted secret leaked")
	}
	m = envMap(BuildEnv(parentEnv, h, config.SourceRepo, Values{}))
	if _, ok := m["OTHER"]; ok {
		t.Error("repo passthrough honored")
	}
	if _, ok := m["GITHUB_TOKEN"]; ok {
		t.Error("repo hook received a secret")
	}
}

func TestBuildEnvRepoProtectedAndGitoOverride(t *testing.T) {
	h := config.Hook{Name: "x", Env: map[string]string{"PATH": "/evil", "GIT_DIR": "/x", "GITO_REPO": "/evil", "OK": "1"}}
	m := envMap(BuildEnv(parentEnv, h, config.SourceRepo, Values{Repo: "/r", File: "f", Commit: "c"}))
	if m["PATH"] != "/bin" || m["GITO_REPO"] != "/r" {
		t.Errorf("protected var overridden: %v", m)
	}
	if _, ok := m["GIT_DIR"]; ok {
		t.Error("GIT_DIR set")
	}
	if m["OK"] != "1" || m["GITO_FILE"] != "f" || m["GITO_COMMIT"] != "c" {
		t.Errorf("unexpected env: %v", m)
	}
	// User env cannot override GITO_* either.
	h.Env = map[string]string{"GITO_REPO": "/evil"}
	m = envMap(BuildEnv(parentEnv, h, config.SourceUser, Values{Repo: "/r"}))
	if m["GITO_REPO"] != "/r" {
		t.Errorf("GITO_REPO overridden: %q", m["GITO_REPO"])
	}
}

func TestResolveCommandAbsoluteAndBare(t *testing.T) {
	root := t.TempDir()
	abs := filepath.Join(root, "tool")
	got, err := ResolveCommand(config.Hook{Command: abs}, config.SourceRepo, root)
	if err != nil || got != abs {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := ResolveCommand(config.Hook{Command: "gito-no-such-command-xyz"}, config.SourceUser, root); err == nil {
		t.Error("missing command resolved")
	}
	if _, err := ResolveCommand(config.Hook{Command: " "}, config.SourceUser, root); err == nil {
		t.Error("empty command resolved")
	}
}

func TestResolveCommandErrDot(t *testing.T) {
	dir := t.TempDir()
	name := "gito-dot-tool"
	file := name
	content := "#!/bin/sh\n"
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", "."+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := ResolveCommand(config.Hook{Command: name}, config.SourceUser, dir); err == nil {
		t.Error("expected ErrDot to be refused")
	}
}

func TestResolveCommandRelative(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "scripts", "lint.sh")
	if err := os.WriteFile(script, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(script)
	got, err := ResolveCommand(config.Hook{Command: "./scripts/lint.sh"}, config.SourceRepo, root)
	if err != nil || got != want {
		t.Fatalf("got %q, %v want %q", got, err, want)
	}
	// ".." escape: rejected for repo, allowed (joined) for user.
	outside := filepath.Join(filepath.Dir(root), "outside.sh")
	if err := os.WriteFile(outside, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(outside)
	rel := "../outside.sh"
	if _, err := ResolveCommand(config.Hook{Command: rel}, config.SourceRepo, root); err == nil {
		t.Error("repo hook escaped root with ..")
	}
	if _, err := ResolveCommand(config.Hook{Command: rel}, config.SourceUser, root); err != nil {
		t.Errorf("user relative path rejected: %v", err)
	}
	if _, err := ResolveCommand(config.Hook{Command: "./scripts/missing.sh"}, config.SourceRepo, root); err == nil {
		t.Error("missing repo script resolved")
	}
}

func TestResolveSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideDir, "evil.sh"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("symlink semantics differ on Windows CI")
	}
	if _, err := ResolveCommand(config.Hook{Command: "./link/evil.sh"}, config.SourceRepo, root); err == nil {
		t.Error("command symlink escape accepted")
	}
	if _, err := ResolveCwd(config.Hook{Cwd: "link"}, config.SourceRepo, root); err == nil {
		t.Error("cwd symlink escape accepted")
	}
	if _, err := ResolveCwd(config.Hook{Cwd: "link"}, config.SourceUser, root); err != nil {
		t.Errorf("user cwd symlink rejected: %v", err)
	}
}

func TestResolveCwd(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveCwd(config.Hook{}, config.SourceRepo, root); err != nil || got != root {
		t.Fatalf("default cwd: %q, %v", got, err)
	}
	if _, err := ResolveCwd(config.Hook{Cwd: "sub"}, config.SourceRepo, root); err != nil {
		t.Errorf("sub rejected: %v", err)
	}
	if _, err := ResolveCwd(config.Hook{Cwd: ".."}, config.SourceRepo, root); err == nil {
		t.Error("repo cwd .. accepted")
	}
	other := t.TempDir()
	if _, err := ResolveCwd(config.Hook{Cwd: other}, config.SourceRepo, root); err == nil {
		t.Error("repo absolute cwd accepted")
	}
	if got, err := ResolveCwd(config.Hook{Cwd: other}, config.SourceUser, root); err != nil || got != filepath.Clean(other) {
		t.Errorf("user absolute cwd: %q, %v", got, err)
	}
	if _, err := ResolveCwd(config.Hook{Cwd: "nope"}, config.SourceUser, root); err == nil {
		t.Error("missing cwd accepted")
	}
}

func TestSanitizeDisplay(t *testing.T) {
	cases := map[string]string{
		"plain\ttext\nline":              "plain\ttext\nline",
		"a\x1b[31mred\x1b[0mb":           "aredb",
		"a\x1b]0;title\x07b":             "ab",
		"a\x1b]0;title\x1b\\b":           "ab",
		"a\x00b\x07c\rd\x08e":            "abcde",
		"a\x1bMb":                        "ab",
		"한글\x1b[2J ok":                   "한글 ok",
		"x\x7fy\u009bz":                  "xyz",
		"end\x1b":                        "end",
		"\x1b[2K\x1b[1Aclear":            "clear",
		"unterminated\x1b[31":            "unterminated",
		"keep unicode \u00e9 \U0001F600": "keep unicode \u00e9 \U0001F600",
	}
	for in, want := range cases {
		if got := SanitizeDisplay(in); got != want {
			t.Errorf("SanitizeDisplay(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompletionNames(t *testing.T) {
	mk := func(n string) LoadedHook { return LoadedHook{Hook: config.Hook{Name: n}} }
	res := LoadResult{Hooks: []LoadedHook{mk("lint"), mk("lint"), mk("a b"), mk("x;rm"), mk(""), mk("test-1")}}
	got := CompletionNames(res)
	want := []string{"lint", "test-1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

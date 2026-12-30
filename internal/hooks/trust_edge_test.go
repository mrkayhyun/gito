package hooks

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/config"
)

func TestEnvClassification(t *testing.T) {
	cases := []struct {
		name         string
		base, secret bool
	}{
		{"PATH", true, false},
		{"path", true, false}, // case-insensitive (Windows spells it Path)
		{"LC_ALL", true, false},
		{"lc_ctype", true, false},
		{"LC_SERVICE_TOKEN", true, true}, // LC_ prefix must not smuggle a secret
		{"GITHUB_TOKEN", false, true},
		{"github_token", false, true},
		{"AWS_SECRET", false, true},
		{"SSH_KEY", false, true},
		{"DB_PASSWORD", false, true},
		{"ORCAROUTER_API_KEY", false, true},
		{"gito_ai_api_key", false, true},
		{"TOKEN", false, false}, // needs the underscore suffix
		{"KEYBOARD", false, false},
		{"EDITOR", false, false},
	}
	for _, c := range cases {
		if got := isBaseEnv(c.name); got != c.base {
			t.Errorf("isBaseEnv(%q) = %v, want %v", c.name, got, c.base)
		}
		if got := isSecretEnv(c.name); got != c.secret {
			t.Errorf("isSecretEnv(%q) = %v, want %v", c.name, got, c.secret)
		}
	}
}

func TestBuildEnvDropsSecretLookingLocale(t *testing.T) {
	parent := []string{"LC_ALL=C", "LC_SERVICE_TOKEN=leak", "malformed", "=novalue", "PATH=/bin"}
	m := envMap(BuildEnv(parent, config.Hook{}, config.SourceUser, Values{}))
	if _, ok := m["LC_SERVICE_TOKEN"]; ok {
		t.Error("secret-looking LC_ variable reached the hook")
	}
	if m["LC_ALL"] != "C" || m["PATH"] != "/bin" {
		t.Errorf("allowlisted variables missing: %v", m)
	}
	if _, ok := m["malformed"]; ok {
		t.Error("entry without '=' was copied")
	}
}

func TestProtectedKey(t *testing.T) {
	for _, k := range []string{"PATH", "ld_preload", "LD_LIBRARY_PATH", "DYLD_INSERT_LIBRARIES", "GIT_DIR", "git_ssh_command", "GITO_REPO", "BASH_ENV", "node_options"} {
		if !config.ProtectedEnvKey(k) {
			t.Errorf("ProtectedEnvKey(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"FOO", "GITHUB_REF", "LD", "PATHS"} {
		if config.ProtectedEnvKey(k) {
			t.Errorf("ProtectedEnvKey(%q) = true, want false", k)
		}
	}
}

func TestFixedPathsUnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tp, err := TrustPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".config", "gito", "trusted-hooks.json"); tp != want {
		t.Errorf("TrustPath = %q, want %q", tp, want)
	}
	if want := filepath.Join(home, ".config", "gito", "config.json"); UserConfigPath() != want {
		t.Errorf("UserConfigPath = %q, want %q", UserConfigPath(), want)
	}
}

func TestFixedPathsWithoutHome(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("home lookup uses other variables on this platform")
	}
	t.Setenv("HOME", "")
	if _, err := TrustPath(); err == nil {
		t.Error("TrustPath without HOME must fail")
	}
	if got := UserConfigPath(); got != "" {
		t.Errorf("UserConfigPath without HOME = %q, want empty", got)
	}
}

func TestRepoHooksFiltersBySource(t *testing.T) {
	res := LoadResult{Hooks: []LoadedHook{
		{Hook: config.Hook{Name: "u1"}, Source: config.SourceUser},
		{Hook: config.Hook{Name: "r1"}, Source: config.SourceRepo},
		{Hook: config.Hook{Name: "r2"}, Source: config.SourceRepo},
	}}
	got := RepoHooks(res)
	if len(got) != 2 || got[0].Hook.Name != "r1" || got[1].Hook.Name != "r2" {
		t.Errorf("RepoHooks = %+v", got)
	}
	if RepoHooks(LoadResult{}) != nil {
		t.Error("no hooks must give nil")
	}
}

func TestHooksHashNilEqualsEmpty(t *testing.T) {
	a, err := HooksHash(nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := HooksHash([]config.Hook{})
	if a != b || len(a) != 64 {
		t.Errorf("nil %q vs empty %q", a, b)
	}
	c, _ := HooksHash([]config.Hook{{Name: "x", Command: "c"}})
	if c == a {
		t.Error("a hook must change the hash")
	}
}

// A corrupted trust store must never count as approval, and a write must not
// replace it (that would silently drop every other repository's approval).
func TestCorruptTrustStoreIsNotTrustedAndNotOverwritten(t *testing.T) {
	d := t.TempDir()
	repo := filepath.Join(d, "r")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, "t.json")
	const junk = "{not json"
	if err := os.WriteFile(p, []byte(junk), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewTrustStore(p)
	if s.IsTrusted(repo, "h") {
		t.Error("corrupt store reported trust")
	}
	if err := s.Trust(repo, "h"); err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("Trust on corrupt store: err = %v, want one naming the file", err)
	}
	if err := s.Untrust(repo); err == nil {
		t.Error("Untrust on corrupt store must fail")
	}
	if data, _ := os.ReadFile(p); string(data) != junk {
		t.Errorf("corrupt store was overwritten: %q", data)
	}
	if _, err := os.Stat(p + ".lock"); !os.IsNotExist(err) {
		t.Errorf("lock left behind after failed update: %v", err)
	}
}

func TestTrustStoreKeepsOtherRepos(t *testing.T) {
	d := t.TempDir()
	r1, r2 := filepath.Join(d, "r1"), filepath.Join(d, "r2")
	for _, r := range []string{r1, r2} {
		if err := os.Mkdir(r, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := NewTrustStore(filepath.Join(d, "t.json"))
	if err := s.Trust(r1, "a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Trust(r2, "b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Untrust(r1); err != nil {
		t.Fatal(err)
	}
	if s.IsTrusted(r1, "a") || !s.IsTrusted(r2, "b") {
		t.Error("Untrust must remove only its own repository")
	}
}

func TestTrustStoreFollowsSymlink(t *testing.T) {
	d := t.TempDir()
	repo := filepath.Join(d, "r")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(d, "real.json")
	link := filepath.Join(d, "link.json")
	if err := os.WriteFile(target, []byte(`{"entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := NewTrustStore(link).Trust(repo, "h"); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced by a regular file")
	}
	if !NewTrustStore(target).IsTrusted(repo, "h") {
		t.Error("symlink target was not updated")
	}
}

func TestTrustStoreUnderAFileFails(t *testing.T) {
	d := t.TempDir()
	blocker := filepath.Join(d, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewTrustStore(filepath.Join(blocker, "t.json"))
	if err := s.Trust(d, "h"); err == nil {
		t.Error("store whose parent is a file must fail")
	}
}

func TestUntrustRepoWithoutRepo(t *testing.T) {
	if err := UntrustRepo(Session{}); err != ErrNoRepoHooks {
		t.Errorf("UntrustRepo without repo = %v, want ErrNoRepoHooks", err)
	}
}

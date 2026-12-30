package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/hooks"
	"github.com/mrkayhyun/gito/internal/i18n"
)

// hookRepo writes a user config and a repository gito.json into a fresh
// repository with an isolated HOME. The repo hook prints the repository root
// through git, so the test needs no shell or helper binary.
func hookRepo(t *testing.T, userJSON, repoJSON string) string {
	t.Helper()
	dir := flowRepo(t)
	home := os.Getenv("HOME")
	cfg := filepath.Join(home, ".config", "gito", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
		t.Fatal(err)
	}
	if userJSON != "" {
		if err := os.WriteFile(cfg, []byte(userJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if repoJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "gito.json"), []byte(repoJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const (
	hookUserCfg = `{"hooks_policy":{"allow_repo_hooks":true},
		"hooks":[{"name":"mine","title":"Mine","command":"git","args":["--version"],"confirm":false},
		{"name":"bad","title":"Bad \u001b[31mtitle","command":"git"}]}`
	hookRepoCfg = `{"hooks":[{"name":"where","title":"Where am I","command":"git","args":["rev-parse","--show-toplevel"]}]}`
)

// The menu lists hooks from both configs below the built-in commands, with
// escape sequences removed from titles (such a hook is listed but fails
// validation), and selecting one returns "run".
func TestMenuListsRealHooks(t *testing.T) {
	hookRepo(t, hookUserCfg, hookRepoCfg)
	hs := menuHooks()
	if len(hs) != 3 {
		t.Fatalf("menuHooks = %+v", hs)
	}
	titles := map[string]string{}
	for _, h := range hs {
		titles[h.Name] = h.Title
	}
	if titles["mine"] != "Mine" || titles["bad"] != "Bad title" || titles["where"] != "Where am I" {
		t.Errorf("titles = %q", titles)
	}

	m := menuModel{hooks: hs}
	v := m.View()
	if !strings.Contains(v, i18n.T("menu.hooks_divider")) || !strings.Contains(v, "※ Where am I") {
		t.Errorf("menu view lacks the hooks section:\n%s", v)
	}
	if strings.Contains(v, "\x1b[31m") {
		t.Error("a hook title escape sequence reached the menu")
	}
	res, cmd := feed(t, m, keyMsg("G"), enterKey())
	fm := res.(menuModel)
	if fm.chosen != "run" || len(fm.args) != 1 || fm.args[0] != hs[len(hs)-1].Name || !isQuit(cmd) {
		t.Errorf("chosen %q args %v", fm.chosen, fm.args)
	}
}

func TestMenuHooksOutsideRepoIsEmpty(t *testing.T) {
	isolateUIEnv(t)
	t.Chdir(t.TempDir())
	if hs := menuHooks(); hs != nil {
		t.Errorf("outside a repository: %+v", hs)
	}
}

// End to end with the real loader, trust store and runner: a repo hook needs
// trust, then confirmation, then runs in the repository root.
func TestHooksScreenTrustConfirmRun(t *testing.T) {
	dir := hookRepo(t, hookUserCfg, hookRepoCfg)
	deps, err := newHooksDeps()
	if err != nil {
		t.Fatal(err)
	}
	m := newHooksModel(deps, false)
	m, _ = step(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	idx := -1
	for i, h := range m.res.Hooks {
		if h.Hook.Name == "where" {
			idx = i
		}
		if h.Hook.Name == "bad" && hooks.StatusOf(h) != hooks.StatusDisabled {
			t.Errorf("a title with control characters must disable the hook: %+v", h)
		}
	}
	if idx < 0 {
		t.Fatalf("repo hook not loaded: %+v", m.res)
	}
	v := m.View()
	if !strings.Contains(v, i18n.T("hooks.status.trust")) || !strings.Contains(v, i18n.T("hooks.source.repo")) {
		t.Errorf("list view:\n%s", v)
	}

	m.cursor = idx
	m, _ = step(t, m, enterKey())
	if m.pane != hooksPaneTrust {
		t.Fatalf("untrusted repo hook must open the trust screen, pane %v", m.pane)
	}
	if v := m.View(); !strings.Contains(v, "where: git rev-parse --show-toplevel") || !strings.Contains(v, m.res.RepoHash) {
		t.Errorf("trust view:\n%s", v)
	}
	m, _ = step(t, m, keyMsg("y"))
	if m.pane != hooksPaneList || m.noticeErr {
		t.Fatalf("trust failed: %q", m.notice)
	}
	trust, _ := hooks.TrustPath()
	if info, err := os.Stat(trust); err != nil {
		t.Fatalf("trust store not written: %v", err)
	} else if info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("trust store mode %v is readable by others", info.Mode().Perm())
	}

	m.cursor = idx
	m, _ = step(t, m, enterKey())
	if m.pane != hooksPaneConfirm {
		t.Fatalf("repo hooks always confirm, pane %v", m.pane)
	}
	if v := m.View(); !strings.Contains(v, "rev-parse --show-toplevel") {
		t.Errorf("confirm view:\n%s", v)
	}
	m, cmd := step(t, m, keyMsg("y"))
	if m.pane != hooksPaneRunning || !strings.Contains(m.View(), "rev-parse") {
		t.Fatalf("pane %v", m.pane)
	}
	m = runCmd(t, m, cmd)
	if m.pane != hooksPaneResult || m.resultErr != "" {
		t.Fatalf("result: %q", m.resultErr)
	}
	root, _ := filepath.EvalSymlinks(dir)
	out := strings.Join(m.lines, "\n")
	gotRoot, _ := filepath.EvalSymlinks(strings.TrimSpace(out))
	if gotRoot != root {
		t.Errorf("hook output %q, want the repository root %q", out, root)
	}
	if v := m.View(); !strings.Contains(v, i18n.Tf("hooks.result.exit", 0)) {
		t.Errorf("result view:\n%s", v)
	}

	// Back to the list, then untrust: the hook needs trust again.
	m, _ = step(t, m, enterKey())
	m, _ = step(t, m, keyMsg("u"))
	m.cursor = idx
	if st := hooks.StatusOf(m.res.Hooks[idx]); st != hooks.StatusNeedsTrust {
		t.Errorf("after untrust status = %v", st)
	}
}

// A user hook with confirm:false runs at once from `gito run <name>`, and
// leaving its result quits.
func TestRunHookDirectWithoutConfirm(t *testing.T) {
	hookRepo(t, hookUserCfg, "")
	deps, err := newHooksDeps()
	if err != nil {
		t.Fatal(err)
	}
	m, cmd := newHooksModel(deps, true).startByName("mine")
	if m.pane != hooksPaneRunning {
		t.Fatalf("confirm:false must run at once, pane %v err %q", m.pane, m.resultErr)
	}
	m.start = cmd
	m = runCmd(t, m, m.Init())
	if !strings.Contains(strings.Join(m.lines, "\n"), "git version") {
		t.Errorf("output = %q (err %q)", m.lines, m.resultErr)
	}
	if _, cmd := step(t, m, keyMsg("q")); !isQuit(cmd) {
		t.Error("leaving a direct run's result must quit")
	}
}

func TestRunHookDirectUnknownName(t *testing.T) {
	hookRepo(t, "", "")
	deps, err := newHooksDeps()
	if err != nil {
		t.Fatal(err)
	}
	m, cmd := newHooksModel(deps, true).startByName("nope")
	if cmd != nil || m.pane != hooksPaneResult || !strings.Contains(m.View(), "nope") {
		t.Errorf("pane %v view:\n%s", m.pane, m.View())
	}
	if v := m.View(); !strings.Contains(v, i18n.T("hooks.result.title")) {
		t.Errorf("view:\n%s", v)
	}
}

// With repo hooks disabled by policy the hook is listed but refuses to run,
// and its reason is shown under the cursor.
func TestHooksScreenPolicyDisabled(t *testing.T) {
	hookRepo(t, "", hookRepoCfg)
	deps, err := newHooksDeps()
	if err != nil {
		t.Fatal(err)
	}
	m := newHooksModel(deps, false)
	if len(m.res.Hooks) != 1 {
		t.Fatalf("hooks = %+v", m.res.Hooks)
	}
	if v := m.View(); !strings.Contains(v, i18n.T("hooks.status.disabled")) || !strings.Contains(v, m.res.Hooks[0].Reason) {
		t.Errorf("list view:\n%s", v)
	}
	m, cmd := step(t, m, enterKey())
	if cmd != nil || m.pane != hooksPaneList || !m.noticeErr {
		t.Errorf("disabled hook ran or did not explain: pane %v notice %q", m.pane, m.notice)
	}
	// Trusting is refused too, with the policy message.
	m, _ = step(t, m, keyMsg("t"))
	m, _ = step(t, m, keyMsg("y"))
	if m.notice == "" {
		t.Error("trust with the policy off must explain why")
	}
}

package hooks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mrkayhyun/gito/internal/config"
)

// Session holds the repository state a hook run needs. The UI builds one and
// hands it to the functions below, so the logic stays testable without a TUI.
type Session struct {
	RepoRoot  string
	UserCfg   string // user config path ("" when unknown)
	TrustPath string
	Branch    string
	Head      string
}

// Load reads all hooks visible from the session.
func (s Session) Load() LoadResult {
	return LoadHooks(s.RepoRoot, s.UserCfg, s.TrustPath)
}

// FindHook returns the hook called name. User hooks are listed first, so a
// user hook wins over a repo hook with the same name.
func FindHook(res LoadResult, name string) (LoadedHook, bool) {
	for _, h := range res.Hooks {
		if h.Hook.Name == name {
			return h, true
		}
	}
	return LoadedHook{}, false
}

// Status is the run eligibility shown in the hook list.
type Status int

const (
	// StatusReady means the hook can run now.
	StatusReady Status = iota
	// StatusNeedsTrust means a repo hook is allowed by policy but not approved.
	StatusNeedsTrust
	// StatusDisabled means the hook cannot run; LoadedHook.Reason says why.
	StatusDisabled
)

// StatusOf classifies h.
func StatusOf(h LoadedHook) Status {
	switch {
	case !h.Disabled:
		return StatusReady
	case h.Source == config.SourceRepo && h.allowRepo && h.hash != "" && h.Reason == ReasonTrustRequired:
		return StatusNeedsTrust
	}
	return StatusDisabled
}

// NeedsConfirm reports whether the confirmation screen must be shown before
// running h. Repo hooks always confirm; user hooks confirm unless
// confirm is explicitly false.
func NeedsConfirm(h LoadedHook) bool {
	if h.Source == config.SourceRepo {
		return true
	}
	return h.Hook.Confirm == nil || *h.Hook.Confirm
}

// Title returns the display title of h, control characters removed.
func Title(h config.Hook) string {
	t := h.Title
	if t == "" {
		t = h.Name
	}
	return SanitizeDisplay(t)
}

// ErrTerminalMode is returned by Execute for output "terminal" hooks. They
// need the terminal handed over by the UI, so they run through Command.
var ErrTerminalMode = errors.New("output \"terminal\" hooks must run through Command")

// Plan is a fully resolved run: what the confirmation screen shows is exactly
// what Execute runs.
type Plan struct {
	Hook    LoadedHook
	Spec    Spec
	Timeout time.Duration
	// CommandLine is the sanitized, human readable command line.
	CommandLine string
}

// Terminal reports whether the plan is an output "terminal" hook.
func (p Plan) Terminal() bool { return p.Hook.Hook.Output == "terminal" }

// Prepare resolves the executable, working directory, arguments and
// environment for h. parent is the environment to filter (normally
// os.Environ()).
func Prepare(h LoadedHook, s Session, parent []string) (Plan, error) {
	if err := EnsureRunnable(h); err != nil {
		return Plan{}, err
	}
	path, err := ResolveCommand(h.Hook, h.Source, s.RepoRoot)
	if err != nil {
		return Plan{}, err
	}
	dir, err := ResolveCwd(h.Hook, h.Source, s.RepoRoot)
	if err != nil {
		return Plan{}, err
	}
	vals := Values{Repo: s.RepoRoot, Branch: s.Branch, Head: s.Head}
	args, err := Substitute(h.Hook.Args, vals)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{
		Hook: h,
		Spec: Spec{Path: path, Args: args, Dir: dir, Env: BuildEnv(parent, h.Hook, h.Source, vals)},
	}
	if h.Hook.TimeoutSec > 0 {
		p.Timeout = time.Duration(h.Hook.TimeoutSec) * time.Second
	}
	p.CommandLine = SanitizeDisplay(CommandLine(path, args))
	return p, nil
}

// Execute runs the plan. Run re-checks EnsureRunnable, so a stale approval is
// refused even if the UI already showed the confirmation.
func Execute(ctx context.Context, p Plan) (Result, error) {
	if p.Terminal() {
		return Result{}, ErrTerminalMode
	}
	return Run(ctx, p.Hook, p.Spec, Options{Timeout: p.Timeout})
}

// CommandLine joins path and args for display, quoting entries that contain
// spaces or quotes so argument boundaries stay visible.
func CommandLine(path string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	for _, a := range append([]string{path}, args...) {
		if a == "" || strings.ContainsAny(a, " \t\n\"'\\$;&|<>*?()`") {
			a = strconv.Quote(a)
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// EnvLine lists env as KEY=VALUE pairs sorted by key, quoting values that
// contain spaces or quotes, sanitized for display. It is "" for no entries.
func EnvLine(env map[string]string) string {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := env[k]
		if v == "" || strings.ContainsAny(v, " \t\n\"'\\") {
			v = strconv.Quote(v)
		}
		parts = append(parts, k+"="+v)
	}
	return SanitizeDisplay(strings.Join(parts, " "))
}

// ErrRepoHooksDisabled is returned by TrustRepo when the user config does not
// allow repository hooks.
var ErrRepoHooksDisabled = errors.New("repository hooks are disabled (hooks_policy.allow_repo_hooks is false)")

// ErrNoRepoHooks is returned by TrustRepo when the repository defines no hooks.
var ErrNoRepoHooks = errors.New("repository defines no hooks")

// TrustRepo approves the repository hooks section currently in res. It needs
// hooks_policy.allow_repo_hooks in the user config. The approval covers only
// the hooks section hash, not the files the hooks point to.
func TrustRepo(s Session, res LoadResult) error {
	if res.RepoHash == "" || s.RepoRoot == "" {
		return ErrNoRepoHooks
	}
	user, _, err := readConfig(s.UserCfg)
	if err != nil {
		return fmt.Errorf("user config: %w", err)
	}
	if !user.HooksPolicy.AllowRepoHooks {
		return ErrRepoHooksDisabled
	}
	return NewTrustStore(s.TrustPath).Trust(s.RepoRoot, res.RepoHash)
}

// UntrustRepo removes the approval for the repository.
func UntrustRepo(s Session) error {
	if s.RepoRoot == "" {
		return ErrNoRepoHooks
	}
	return NewTrustStore(s.TrustPath).Untrust(s.RepoRoot)
}

// RepoHooks returns the repo-sourced hooks in res, for the trust screen.
func RepoHooks(res LoadResult) []LoadedHook {
	var out []LoadedHook
	for _, h := range res.Hooks {
		if h.Source == config.SourceRepo {
			out = append(out, h)
		}
	}
	return out
}

// Display limits for the result viewer.
const (
	MaxDisplayLines = 2000
	MaxLineRunes    = 500
)

// TruncateOutput keeps the first maxLines lines of s and shortens lines longer
// than MaxLineRunes. It reports whether anything was cut.
func TruncateOutput(s string, maxLines int) (string, bool) {
	cut := false
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > maxLines {
		lines, cut = lines[:maxLines], true
	}
	for i, l := range lines {
		l = strings.TrimRight(l, "\r")
		if r := []rune(l); len(r) > MaxLineRunes {
			l, cut = string(r[:MaxLineRunes])+"…", true
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n"), cut
}

// UserConfigPath returns ~/.config/gito/config.json, the file hooks_policy is
// read from.
func UserConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "gito", "config.json")
}

// CompletionNames returns the distinct hook names in res that are safe to
// offer to a shell: no whitespace, control characters or shell metacharacters.
// It reads configuration only and never runs a hook.
func CompletionNames(res LoadResult) []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range res.Hooks {
		n := h.Hook.Name
		if n == "" || seen[n] || !completionSafe(n) {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func completionSafe(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.' || r == ':' || r == '+' || r == '@':
		default:
			return false
		}
	}
	return true
}

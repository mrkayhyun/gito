package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Hook is a user-defined command shown in the gito menu. It is configuration
// only: this package validates hooks but never runs them. See
// docs/design/custom-hooks.md for the security model.
type Hook struct {
	Name           string            `json:"name"`
	Title          string            `json:"title,omitempty"`
	Command        string            `json:"command"`
	Args           []string          `json:"args,omitempty"`
	Output         string            `json:"output,omitempty"`
	TimeoutSec     int               `json:"timeout_sec,omitempty"`
	Cwd            string            `json:"cwd,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	EnvPassthrough []string          `json:"env_passthrough,omitempty"`
	// Confirm defaults to true when nil. Repo hooks always confirm.
	Confirm *bool `json:"confirm,omitempty"`
	// Context is "global" (default). "file" and "commit" are reserved.
	Context string `json:"context,omitempty"`
}

// HooksPolicy holds hook-related switches. It is honored only from the user
// config, never from a repository gito.json.
type HooksPolicy struct {
	AllowRepoHooks bool `json:"allow_repo_hooks"`
}

// Source says where a hook definition came from. Repository hooks are
// untrusted input and get stricter validation.
type Source int

const (
	// SourceUser is ~/.config/gito/config.json, written by the user.
	SourceUser Source = iota
	// SourceRepo is the repository's gito.json, which may be attacker controlled.
	SourceRepo
)

func (s Source) String() string {
	if s == SourceRepo {
		return "repo"
	}
	return "user"
}

// Hook limits and accepted values.
const (
	MaxHookTimeoutSec = 600
	MaxHookTitleLen   = 80
)

// Placeholders is the closed list of tokens allowed in hook args.
var Placeholders = []string{"{repo}", "{branch}", "{head}", "{file}", "{commit}"}

var hookNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ErrRepoHookRestricted is wrapped by errors for settings that a repository
// hook may not use (env_passthrough, protected env keys, absolute or escaping
// cwd, shell string execution).
var ErrRepoHookRestricted = errors.New("not allowed in repository hooks")

// HookError describes an invalid hook field.
type HookError struct {
	Hook   string // hook name (may be empty or invalid)
	Field  string
	Reason string
	Err    error // optional sentinel, e.g. ErrRepoHookRestricted
}

func (e *HookError) Error() string {
	msg := fmt.Sprintf("hook %q: %s: %s", e.Hook, e.Field, e.Reason)
	if e.Err != nil {
		msg += " (" + e.Err.Error() + ")"
	}
	return msg
}

func (e *HookError) Unwrap() error { return e.Err }

// ValidateHooks checks a list of hooks from one source and returns the first
// problem found as a *HookError.
func ValidateHooks(hooks []Hook, source Source) error {
	seen := map[string]bool{}
	for _, h := range hooks {
		if err := validateHook(h, source); err != nil {
			return err
		}
		if seen[h.Name] {
			return &HookError{Hook: h.Name, Field: "name", Reason: "duplicate name"}
		}
		seen[h.Name] = true
	}
	return nil
}

func validateHook(h Hook, source Source) error {
	bad := func(field, format string, a ...any) error {
		return &HookError{Hook: h.Name, Field: field, Reason: fmt.Sprintf(format, a...)}
	}
	restricted := func(field, format string, a ...any) error {
		return &HookError{Hook: h.Name, Field: field, Reason: fmt.Sprintf(format, a...), Err: ErrRepoHookRestricted}
	}
	repo := source == SourceRepo

	if !hookNameRe.MatchString(h.Name) {
		return bad("name", "must match %s", hookNameRe.String())
	}
	if h.Output != "" && h.Output != "capture" && h.Output != "terminal" {
		return bad("output", "must be \"capture\" or \"terminal\", got %q", h.Output)
	}
	if h.TimeoutSec < 0 || h.TimeoutSec > MaxHookTimeoutSec {
		return bad("timeout_sec", "must be between 0 and %d, got %d", MaxHookTimeoutSec, h.TimeoutSec)
	}
	if utf8.RuneCountInString(h.Title) > MaxHookTitleLen {
		return bad("title", "longer than %d characters", MaxHookTitleLen)
	}
	if strings.IndexFunc(h.Title, unicode.IsControl) >= 0 {
		return bad("title", "must not contain control characters")
	}
	if strings.TrimSpace(h.Command) == "" {
		return bad("command", "is required")
	}
	if strings.ContainsRune(h.Command, 0) {
		return bad("command", "must not contain NUL")
	}
	for i, a := range h.Args {
		if strings.ContainsRune(a, 0) {
			return bad(fmt.Sprintf("args[%d]", i), "must not contain NUL")
		}
		if err := ValidatePlaceholders(a); err != nil {
			return bad(fmt.Sprintf("args[%d]", i), "%v", err)
		}
	}
	switch h.Context {
	case "", "global":
	case "file", "commit":
		return bad("context", "%q is not supported yet (only \"global\")", h.Context)
	default:
		return bad("context", "unknown context %q", h.Context)
	}
	if strings.ContainsRune(h.Cwd, 0) {
		return bad("cwd", "must not contain NUL")
	}
	for k, v := range h.Env {
		if k == "" || strings.ContainsAny(k, "=\x00") || strings.ContainsRune(v, 0) {
			return bad("env", "invalid variable %q", k)
		}
	}
	for _, k := range h.EnvPassthrough {
		if k == "" || strings.ContainsAny(k, "=\x00") {
			return bad("env_passthrough", "invalid variable name %q", k)
		}
	}

	if !repo {
		return nil
	}
	if len(h.EnvPassthrough) > 0 {
		return restricted("env_passthrough", "a repository cannot request user environment variables")
	}
	for k := range h.Env {
		if ProtectedEnvKey(k) {
			return restricted("env", "variable %q is protected", k)
		}
	}
	if h.Cwd != "" {
		if err := checkRepoRelativePath(h.Cwd); err != nil {
			return restricted("cwd", "%v", err)
		}
	}
	if isShellString(h.Command, h.Args) {
		return restricted("command", "shell interpreter with a command-string option")
	}
	return nil
}

// ValidatePlaceholders checks that every '{' in s starts one of the closed
// Placeholders. Unknown or unclosed braces are errors. It is exported so the
// future internal/hooks package validates and substitutes the same way.
func ValidatePlaceholders(s string) error {
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		end := strings.IndexByte(s[i:], '}')
		if end < 0 {
			return fmt.Errorf("unclosed '{' in %q", s)
		}
		tok := s[i : i+end+1]
		if !contains(Placeholders, tok) {
			return fmt.Errorf("unknown placeholder %s (allowed: %s)", tok, strings.Join(Placeholders, " "))
		}
		i += end
	}
	return nil
}

// EffectiveConfirm reports whether the hook needs a confirmation prompt.
// Confirmation is on by default, and confirm=false is ignored for repo hooks.
func EffectiveConfirm(h Hook, source Source) bool {
	if source == SourceRepo || h.Confirm == nil {
		return true
	}
	return *h.Confirm
}

// StripRepoPolicy removes hooks_policy from a config loaded from a repository
// gito.json. A repository must not be able to trust itself. The bool reports
// whether a policy was present so the caller can warn.
func StripRepoPolicy(cfg Config) (Config, bool) {
	stripped := cfg.HooksPolicy != (HooksPolicy{})
	cfg.HooksPolicy = HooksPolicy{}
	return cfg, stripped
}

// protectedEnvNames are variables a repository hook may not set because they
// make a harmless-looking command load or run other code: shell startup files
// and options, interpreter option and module path variables, and glibc's
// charset module path.
var protectedEnvNames = map[string]bool{
	"PATH": true, "IFS": true,
	"BASH_ENV": true, "ENV": true, "ZDOTDIR": true, "PROMPT_COMMAND": true, "SHELLOPTS": true, "BASHOPTS": true,
	"NODE_OPTIONS": true, "NODE_PATH": true,
	"PYTHONSTARTUP": true, "PYTHONPATH": true, "PYTHONHOME": true,
	"PERL5OPT": true, "PERL5LIB": true, "PERLLIB": true,
	"RUBYOPT": true, "RUBYLIB": true,
	"JAVA_TOOL_OPTIONS": true, "_JAVA_OPTIONS": true, "JDK_JAVA_OPTIONS": true,
	"GCONV_PATH": true,
}

// ProtectedEnvKey reports whether a repository hook may not set k: the names
// above plus every LD_*, DYLD_*, GIT_* and GITO_* variable. The dynamic
// loader honors many LD_* names (LD_AUDIT, LD_PRELOAD, ...), so the whole
// prefix is refused. User hooks are not restricted.
func ProtectedEnvKey(k string) bool {
	u := strings.ToUpper(k)
	if protectedEnvNames[u] {
		return true
	}
	for _, p := range []string{"LD_", "DYLD_", "GIT_", "GITO_"} {
		if strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}

// checkRepoRelativePath requires a relative path without ".." elements,
// treating both slash styles as separators regardless of OS.
func checkRepoRelativePath(p string) error {
	if filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return errors.New("must be a relative path")
	}
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return errors.New("must not contain \"..\"")
		}
	}
	return nil
}

var shellNames = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "fish": true,
	"cmd": true, "powershell": true, "pwsh": true,
}

// isShellString is a heuristic: a known shell interpreter given an option that
// runs a command string. It can be bypassed (env, wrapper scripts, other
// interpreters) and is only a guard rail for repository hooks.
func isShellString(command string, args []string) bool {
	base := strings.ToLower(command)
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSuffix(base, ".exe")
	if !shellNames[base] {
		return false
	}
	for _, a := range args {
		l := strings.ToLower(a)
		switch l {
		case "-c", "-command", "-encodedcommand", "/c", "/k":
			return true
		}
		// Combined short flags such as -lc or -ec.
		if len(l) > 2 && l[0] == '-' && l[1] != '-' && strings.Trim(l[1:], "abcdefghijklmnopqrstuvwxyz") == "" && strings.Contains(l[1:], "c") && base != "powershell" && base != "pwsh" {
			return true
		}
	}
	return false
}

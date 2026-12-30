package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/mrkayhyun/gito/internal/ai"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/hooks"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// minGitVersion is the oldest git gito supports. `git restore --staged`
// (unstage in the status screen) arrived in 2.23, the newest feature gito
// relies on; `git branch --show-current` needs 2.22.
var minGitVersion = [3]int{2, 23, 0}

type doctorStatus int

const (
	doctorOK doctorStatus = iota
	doctorInfo
	doctorWarn
	doctorFail
)

// doctorCheck is one line of `gito doctor` output. Detail and Hint must never
// contain a secret value: report whether a secret is set, not what it is.
type doctorCheck struct {
	Section string
	Status  doctorStatus
	Detail  string
	Hint    string
}

// doctorDeps are the outside-world reads doctor makes, replaceable in tests.
type doctorDeps struct {
	gitVersion func() (string, error)
	repoRoot   func() (string, error)
	gitConfig  func(key string) string
	homeDir    func() (string, error)
	trustPath  func() (string, error)
}

func defaultDoctorDeps() doctorDeps {
	return doctorDeps{
		gitVersion: git.Version,
		repoRoot:   git.RepoRoot,
		gitConfig:  git.ConfigValue,
		homeDir:    os.UserHomeDir,
		trustPath:  hooks.TrustPath,
	}
}

// runDoctor prints the environment report and returns the process exit code:
// 1 when any check failed, 0 otherwise (warnings do not fail).
func runDoctor(w io.Writer, args []string, d doctorDeps) int {
	if len(args) > 0 {
		fmt.Fprintln(w, style.Failure.Render(i18n.Tf("err.no_args", "doctor")))
		return 2
	}
	checks := doctorChecks(d)
	writeDoctorReport(w, checks)
	for _, c := range checks {
		if c.Status == doctorFail {
			return 1
		}
	}
	return 0
}

func doctorChecks(d doctorDeps) []doctorCheck {
	var out []doctorCheck
	add := func(section string, st doctorStatus, detail, hint string) {
		out = append(out, doctorCheck{section, st, detail, hint})
	}

	// ── Git ──
	const secGit = "doctor.sec.git"
	gitOK := false
	if raw, err := d.gitVersion(); err != nil {
		add(secGit, doctorFail, i18n.T("doctor.git.missing"), i18n.T("doctor.git.missing_hint"))
	} else if v, ok := parseGitVersion(raw); !ok {
		add(secGit, doctorWarn, i18n.Tf("doctor.git.unparsed", strings.TrimSpace(raw)), "")
		gitOK = true
	} else if versionLess(v, minGitVersion) {
		add(secGit, doctorFail, i18n.Tf("doctor.git.old", formatVersion(v), formatVersion(minGitVersion)), i18n.T("doctor.git.old_hint"))
		gitOK = true
	} else {
		add(secGit, doctorOK, i18n.Tf("doctor.git.version", formatVersion(v), formatVersion(minGitVersion)), "")
		gitOK = true
	}
	root := ""
	if gitOK {
		if r, err := d.repoRoot(); err == nil {
			root = r
			add(secGit, doctorOK, i18n.Tf("doctor.git.repo", r), "")
		} else {
			add(secGit, doctorInfo, i18n.T("doctor.git.no_repo"), "")
		}
		for _, key := range []string{"user.name", "user.email"} {
			if d.gitConfig(key) == "" {
				add(secGit, doctorWarn, i18n.Tf("doctor.git.identity_missing", key),
					i18n.Tf("doctor.git.identity_hint", key))
			} else {
				add(secGit, doctorOK, i18n.Tf("doctor.git.identity_set", key), "")
			}
		}
	}

	// ── Config ──
	const secCfg = "doctor.sec.config"
	var paths []string
	paths = append(paths, "gito.json")
	if home, err := d.homeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".config", "gito", "config.json"))
	}
	var active config.Config
	activePath := ""
	// ai.send_full_diff is read from the user config only (see
	// ai.userFullDiff), so a repository gito.json cannot turn redaction off.
	userFullDiff := false
	for i, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		cfg, err := config.Read(p)
		if err != nil {
			add(secCfg, doctorFail, i18n.Tf("doctor.cfg.invalid_json", p), i18n.T("doctor.cfg.invalid_json_hint"))
			continue
		}
		if i == 1 {
			userFullDiff = cfg.AI.SendFullDiff
		}
		if activePath == "" {
			activePath, active = p, cfg
			add(secCfg, doctorOK, i18n.Tf("doctor.cfg.using", p), "")
		} else {
			add(secCfg, doctorInfo, i18n.Tf("doctor.cfg.shadowed", p, activePath), "")
		}
	}
	if activePath == "" {
		add(secCfg, doctorInfo, i18n.T("doctor.cfg.none"), "")
	} else {
		if err := config.Validate(active); err != nil {
			add(secCfg, doctorFail, i18n.Tf("doctor.cfg.invalid", err), "")
		}
		if _, err := config.BuildKeymap(active.Keys); err != nil {
			add(secCfg, doctorFail, i18n.Tf("doctor.cfg.keys", err), "")
		}
		for _, p := range active.ProtectedBranches {
			if _, err := path.Match(p, ""); err != nil {
				add(secCfg, doctorWarn, i18n.Tf("doctor.cfg.bad_glob", p), i18n.T("doctor.cfg.bad_glob_hint"))
			}
		}
	}
	if v := os.Getenv("GITO_THEME"); v != "" && !containsString(config.Themes, v) {
		add(secCfg, doctorWarn, i18n.Tf("doctor.env.bad_value", "GITO_THEME", v, strings.Join(config.Themes, ", ")), "")
	}
	if v := os.Getenv("GITO_LANG"); v != "" && !supportedLang(v) {
		add(secCfg, doctorWarn, i18n.Tf("doctor.env.bad_value", "GITO_LANG", v, strings.Join(config.Languages, ", ")), "")
	}

	// ── Hooks ──
	const secHooks = "doctor.sec.hooks"
	trustPath, _ := d.trustPath()
	userCfg := ""
	if home, err := d.homeDir(); err == nil {
		userCfg = filepath.Join(home, ".config", "gito", "config.json")
	}
	res := hooks.LoadHooks(root, userCfg, trustPath)
	for _, wmsg := range res.Warnings {
		add(secHooks, doctorWarn, wmsg, "")
	}
	waiting, broken := 0, 0
	for _, h := range res.Hooks {
		switch {
		case !h.Disabled:
		case h.Reason == hooks.ReasonTrustRequired:
			waiting++
		case h.Source == config.SourceRepo && strings.HasPrefix(h.Reason, "repository hooks are disabled"):
			// Off by the user's policy: expected, not a problem.
		default:
			broken++
			add(secHooks, doctorWarn, i18n.Tf("doctor.hooks.disabled", h.Hook.Name, h.Reason), "")
		}
	}
	switch {
	case len(res.Hooks) == 0:
		add(secHooks, doctorInfo, i18n.T("doctor.hooks.none"), "")
	case broken == 0 && waiting == 0:
		add(secHooks, doctorOK, i18n.Tf("doctor.hooks.count", len(res.Hooks)), "")
	}
	if waiting > 0 {
		add(secHooks, doctorWarn, i18n.Tf("doctor.hooks.trust", waiting), i18n.T("doctor.hooks.trust_hint"))
	}

	// ── AI ──
	const secAI = "doctor.sec.ai"
	s := ai.InspectEnv()
	switch {
	case !s.Known:
		add(secAI, doctorFail, i18n.Tf("doctor.ai.unknown", s.Provider), i18n.T("doctor.ai.unknown_hint"))
	case !s.Explicit && !s.KeySet:
		add(secAI, doctorInfo, i18n.Tf("doctor.ai.off", s.KeyVar), i18n.T("doctor.ai.off_hint"))
	default:
		if len(s.Missing) > 0 {
			add(secAI, doctorFail, i18n.Tf("doctor.ai.missing", s.Provider, strings.Join(s.Missing, ", ")), i18n.T("doctor.ai.off_hint"))
		}
		if s.BaseURLErr != nil {
			add(secAI, doctorFail, i18n.Tf("doctor.ai.bad_url", s.BaseURLErr), "")
		}
		if s.Ready() {
			add(secAI, doctorOK, i18n.Tf("doctor.ai.ready", s.Provider, s.Model, s.BaseURL), "")
		}
		keyState := i18n.T("doctor.ai.key_unset")
		if s.KeySet {
			keyState = i18n.T("doctor.ai.key_set")
		}
		if s.KeySet || !s.KeyRequired {
			add(secAI, doctorInfo, s.KeyVar+": "+keyState, "")
		}
		if s.KeySet && s.PlainHTTP() {
			add(secAI, doctorWarn, i18n.T("doctor.ai.plain_http"), i18n.T("doctor.ai.plain_http_hint"))
		}
		if s.FullDiffEnv || userFullDiff {
			add(secAI, doctorWarn, i18n.T("doctor.ai.full_diff"), "")
		}
		add(secAI, doctorInfo, i18n.T("doctor.ai.no_network"), "")
	}
	return out
}

// Report styles without the padding of style.Dimmed and style.Title, so the
// columns line up and piped output has no stray spaces.
var (
	doctorTitle = lipgloss.NewStyle().Bold(true).Foreground(style.Accent)
	doctorDim   = lipgloss.NewStyle().Foreground(style.Muted)
	doctorWarnS = lipgloss.NewStyle().Bold(true).Foreground(style.Orange)
)

func writeDoctorReport(w io.Writer, checks []doctorCheck) {
	fmt.Fprintln(w, doctorTitle.Render("gito doctor"))
	section := ""
	fails, warns := 0, 0
	for _, c := range checks {
		if c.Section != section {
			section = c.Section
			fmt.Fprintln(w, "\n"+style.Label.Render(i18n.T(section)))
		}
		var mark string
		switch c.Status {
		case doctorOK:
			mark = style.Success.Render("[ok]  ")
		case doctorInfo:
			mark = doctorDim.Render("[info]")
		case doctorWarn:
			mark = doctorWarnS.Render("[warn]")
			warns++
		case doctorFail:
			mark = style.Failure.Render("[fail]")
			fails++
		}
		fmt.Fprintf(w, "  %s %s\n", mark, c.Detail)
		if c.Hint != "" {
			fmt.Fprintf(w, "         %s\n", doctorDim.Render("→ "+c.Hint))
		}
	}
	fmt.Fprintln(w)
	if fails == 0 && warns == 0 {
		fmt.Fprintln(w, style.Success.Render(i18n.T("doctor.summary_ok")))
		return
	}
	fmt.Fprintln(w, i18n.Tf("doctor.summary", fails, warns))
}

var gitVersionRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// parseGitVersion reads "git version 2.45.1" and vendor variants such as
// "git version 2.39.3 (Apple Git-145)" or "git version 2.45.1.windows.1".
func parseGitVersion(raw string) ([3]int, bool) {
	var v [3]int
	m := gitVersionRe.FindStringSubmatch(raw)
	if m == nil {
		return v, false
	}
	for i := 0; i < 3; i++ {
		if m[i+1] == "" {
			continue
		}
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func versionLess(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func formatVersion(v [3]int) string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// supportedLang mirrors i18n's detection: the leading language subtag of a
// locale such as "ko_KR.UTF-8" must be a supported language.
func supportedLang(v string) bool {
	tag := strings.ToLower(strings.TrimSpace(v))
	if i := strings.IndexAny(tag, "_-.@"); i >= 0 {
		tag = tag[:i]
	}
	return containsString(config.Languages, tag)
}

package hooks

import (
	"runtime"
	"sort"
	"strings"

	"github.com/mrkayhyun/gito/internal/config"
)

var baseEnvNames = map[string]bool{
	"PATH": true, "HOME": true, "USERPROFILE": true, "SYSTEMROOT": true,
	"TEMP": true, "TMP": true, "LANG": true, "TERM": true, "TMPDIR": true, "USER": true,
}

var secretSuffixes = []string{"_TOKEN", "_SECRET", "_KEY", "_PASSWORD"}

func envKey(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(k)
	}
	return k
}

func isBaseEnv(name string) bool {
	u := strings.ToUpper(name)
	return baseEnvNames[u] || strings.HasPrefix(u, "LC_")
}

func isSecretEnv(name string) bool {
	u := strings.ToUpper(name)
	if u == "ORCAROUTER_API_KEY" || u == "GITO_AI_API_KEY" {
		return true
	}
	for _, s := range secretSuffixes {
		if strings.HasSuffix(u, s) {
			return true
		}
	}
	return false
}

func protectedKey(k string) bool {
	u := strings.ToUpper(k)
	switch u {
	case "PATH", "LD_PRELOAD", "LD_LIBRARY_PATH":
		return true
	}
	for _, p := range []string{"DYLD_", "GIT_", "GITO_"} {
		if strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}

// BuildEnv returns the child environment as KEY=VALUE entries, sorted by key.
// It starts empty and copies only a small allowlist from parent. Passthrough
// names are honored for user hooks only and may include secret-looking names.
// Fixed hook env entries are added next (protected keys are dropped for repo
// hooks), and GITO_* variables are set last so they cannot be overridden.
func BuildEnv(parent []string, h config.Hook, source config.Source, vals Values) []string {
	env := map[string]string{}
	set := func(k, v string) { env[envKey(k)] = k + "=" + v }

	passthrough := map[string]bool{}
	if source == config.SourceUser {
		for _, k := range h.EnvPassthrough {
			passthrough[envKey(k)] = true
		}
	}
	for _, kv := range parent {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			continue
		}
		if passthrough[envKey(k)] {
			set(k, v)
			continue
		}
		if isBaseEnv(k) && !isSecretEnv(k) {
			set(k, v)
		}
	}
	for k, v := range h.Env {
		if source == config.SourceRepo && protectedKey(k) {
			continue
		}
		set(k, v)
	}
	set("GITO_HOOK", "1")
	set("GITO_REPO", vals.Repo)
	set("GITO_BRANCH", vals.Branch)
	set("GITO_HEAD", vals.Head)
	if vals.File != "" {
		set("GITO_FILE", vals.File)
	}
	if vals.Commit != "" {
		set("GITO_COMMIT", vals.Commit)
	}

	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, env[k])
	}
	return out
}

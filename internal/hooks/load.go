package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mrkayhyun/gito/internal/config"
)

// LoadedHook is a hook with its origin and run eligibility. Only hooks with
// Disabled false may run, and EnsureRunnable must be called right before
// execution.
type LoadedHook struct {
	Hook     config.Hook
	Source   config.Source
	Trusted  bool
	Disabled bool
	Reason   string // why the hook is disabled or needs trust

	// Repo state used by EnsureRunnable (repo hooks only).
	repoRoot   string
	hash       string
	trustPath  string
	allowRepo  bool
	userConfig string
}

// LoadResult is the outcome of LoadHooks.
type LoadResult struct {
	Hooks    []LoadedHook
	Warnings []string
	// RepoHash is the hash of the repo hooks section ("" when there are none).
	RepoHash string
}

// ReasonTrustRequired is the Reason of a repo hook that is allowed by policy
// but whose hooks section has not been approved at its current hash.
const ReasonTrustRequired = "trust required"

// ErrNotRunnable is returned by EnsureRunnable for hooks that must not run.
var ErrNotRunnable = errors.New("hook is not runnable")

// LoadHooks reads hooks from the user config at userCfgPath and from
// <repoRoot>/gito.json. User hooks are trusted. Repo hooks run only when the
// user config sets hooks_policy.allow_repo_hooks and the trust store holds the
// current hash. repoRoot may be empty (no repository).
func LoadHooks(repoRoot, userCfgPath, trustPath string) LoadResult {
	var res LoadResult
	user, userOK, err := readConfig(userCfgPath)
	if err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("user config: %v", err))
	}
	if !userOK {
		user = config.Config{}
	}
	allow := user.HooksPolicy.AllowRepoHooks

	userNames := map[string]bool{}
	if err := config.ValidateHooks(user.Hooks, config.SourceUser); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("user hooks: %v", err))
	}
	for _, h := range user.Hooks {
		lh := LoadedHook{Hook: h, Source: config.SourceUser, Trusted: true}
		if err := config.ValidateHooks([]config.Hook{h}, config.SourceUser); err != nil {
			lh.Trusted, lh.Disabled, lh.Reason = false, true, err.Error()
		} else if userNames[h.Name] {
			lh.Trusted, lh.Disabled, lh.Reason = false, true, "duplicate name"
		}
		userNames[h.Name] = true
		res.Hooks = append(res.Hooks, lh)
	}

	if repoRoot == "" {
		return res
	}
	repoCfg, ok, err := readConfig(filepath.Join(repoRoot, "gito.json"))
	if err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("repository gito.json: %v", err))
	}
	if !ok {
		return res
	}
	repoCfg, stripped := config.StripRepoPolicy(repoCfg)
	if stripped {
		res.Warnings = append(res.Warnings, "repository gito.json: hooks_policy ignored (only the user config may set it)")
	}
	if len(repoCfg.Hooks) == 0 {
		return res
	}

	hash, herr := HooksHash(repoCfg.Hooks)
	res.RepoHash = hash
	trusted := herr == nil && allow && NewTrustStore(trustPath).IsTrusted(repoRoot, hash)
	var reason string
	switch {
	case herr != nil:
		reason = "cannot hash repository hooks: " + herr.Error()
	case !allow:
		reason = "repository hooks are disabled (hooks_policy.allow_repo_hooks is false)"
	case !trusted:
		reason = ReasonTrustRequired
	}

	seen := map[string]bool{}
	for _, h := range repoCfg.Hooks {
		lh := LoadedHook{
			Hook: h, Source: config.SourceRepo, Trusted: trusted, Disabled: !trusted, Reason: reason,
			repoRoot: repoRoot, hash: hash, trustPath: trustPath, allowRepo: allow, userConfig: userCfgPath,
		}
		if err := config.ValidateHooks([]config.Hook{h}, config.SourceRepo); err != nil {
			lh.Trusted, lh.Disabled, lh.Reason = false, true, err.Error()
		} else if seen[h.Name] {
			lh.Trusted, lh.Disabled, lh.Reason = false, true, "duplicate name"
		} else if userNames[h.Name] {
			lh.Trusted, lh.Disabled, lh.Reason = false, true, "shadowed by user hook"
		}
		seen[h.Name] = true
		res.Hooks = append(res.Hooks, lh)
	}
	return res
}

// EnsureRunnable re-checks, at execution time, that h may run. User hooks pass
// when valid. Repo hooks must still be allowed by the user config and match the
// trust store, using the definition held in h (not a re-read file), so what the
// user confirmed is what runs.
func EnsureRunnable(h LoadedHook) error {
	if h.Disabled {
		return fmt.Errorf("%w: %s", ErrNotRunnable, h.Reason)
	}
	if err := config.ValidateHooks([]config.Hook{h.Hook}, h.Source); err != nil {
		return fmt.Errorf("%w: %v", ErrNotRunnable, err)
	}
	if h.Source != config.SourceRepo {
		return nil
	}
	user, _, _ := readConfig(h.userConfig)
	if !user.HooksPolicy.AllowRepoHooks {
		return fmt.Errorf("%w: repository hooks are disabled", ErrNotRunnable)
	}
	if !h.Trusted || !NewTrustStore(h.trustPath).IsTrusted(h.repoRoot, h.hash) {
		return fmt.Errorf("%w: repository hooks are not trusted", ErrNotRunnable)
	}
	return nil
}

// maxConfigSize caps how much of a config file is read.
const maxConfigSize = 1 << 20 // 1 MiB

func readConfig(path string) (config.Config, bool, error) {
	if path == "" {
		return config.Config{}, false, nil
	}
	// Stat before open so a FIFO or device is never opened. Stat follows
	// symlinks, so a link to a non-regular file is rejected too.
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return config.Config{}, false, nil
	}
	if err != nil {
		return config.Config{}, false, err
	}
	if !fi.Mode().IsRegular() {
		return config.Config{}, false, fmt.Errorf("%s: not a regular file", path)
	}
	// #nosec G304 -- path is the user config or <repo root>/gito.json chosen by the loader
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return config.Config{}, false, nil
	}
	if err != nil {
		return config.Config{}, false, err
	}
	defer f.Close()
	if fi, err = f.Stat(); err != nil {
		return config.Config{}, false, err
	} else if !fi.Mode().IsRegular() {
		return config.Config{}, false, fmt.Errorf("%s: not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfigSize+1))
	if err != nil {
		return config.Config{}, false, err
	}
	if len(data) > maxConfigSize {
		return config.Config{}, false, fmt.Errorf("%s: file larger than %d bytes", path, maxConfigSize)
	}
	var cfg config.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return config.Config{}, false, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, true, nil
}

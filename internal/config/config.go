// Package config loads gito configuration from:
//  1. ./gito.json  (project-local, takes precedence)
//  2. ~/.config/gito/config.json
//
// Example gito.json:
//
//	{
//	  "lang": "en",
//	  "theme": "auto",
//	  "commit_lint": false,
//	  "commit_types": [
//	    {"key": "feat",  "label": "feat   New feature"},
//	    {"key": "fix",   "label": "fix    Bug fix"}
//	  ]
//	}
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/mrkayhyun/gito/internal/i18n"
)

type CommitType struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type Config struct {
	// Lang optionally overrides the auto-detected UI language ("en", "ko",
	// "ja", "zh"). When empty, the environment-detected language is used.
	Lang string `json:"lang"`
	// Theme selects the color palette: "auto" (default, detect the terminal
	// background), "light" or "dark". GITO_THEME in the environment wins.
	Theme       string       `json:"theme"`
	CommitTypes []CommitType `json:"commit_types"`
	// CommitLint turns on the Conventional Commits check in the commit
	// wizard. It only warns and never blocks. Default off. Save leaves it
	// untouched.
	CommitLint bool `json:"commit_lint,omitempty"`
	// ProtectedBranches lists branch names or globs ("main", "release/*")
	// that gito refuses to delete or force push (see ProtectedBy). Save
	// leaves it untouched.
	ProtectedBranches []string `json:"protected_branches,omitempty"`
	// Keys overrides key bindings per screen (see Keys). Save leaves this
	// section untouched.
	Keys Keys `json:"keys,omitempty"`
	// Hooks are user-defined commands (see ValidateHooks). Save leaves this
	// section untouched.
	Hooks []Hook `json:"hooks,omitempty"`
	// HooksPolicy is honored only from the user config. Save leaves it
	// untouched.
	HooksPolicy HooksPolicy `json:"hooks_policy,omitempty"`
	// AI holds AI commit settings. Save leaves it untouched.
	AI AIConfig `json:"ai,omitempty"`
}

// AIConfig holds the "ai" section of the config file.
type AIConfig struct {
	// SendFullDiff sends the staged diff to the AI provider without secret
	// redaction. Default false (redaction on). GITO_AI_FULL_DIFF=1 does the same.
	// It is honored only from the user config, never from a repository gito.json.
	SendFullDiff bool `json:"send_full_diff,omitempty"`
}

// ProtectedBy returns the protected_branches entry that covers branch, and
// whether there is one. Entries are path.Match globs, so "*" does not cross a
// "/". A malformed glob protects every branch: refusing a delete and naming
// the bad entry is safer than silently protecting nothing.
func (c Config) ProtectedBy(branch string) (string, bool) {
	for _, pattern := range c.ProtectedBranches {
		if ok, err := path.Match(pattern, branch); ok || err != nil {
			return pattern, true
		}
	}
	return "", false
}

// defaultCommitTypes builds the Conventional Commits default types with
// descriptions localized to the active i18n language. It is a function (not a
// package var) so labels reflect the language chosen at load time.
func defaultCommitTypes() []CommitType {
	keys := []string{"feat", "fix", "docs", "style", "refactor", "test", "chore"}
	types := make([]CommitType, len(keys))
	for i, k := range keys {
		types[i] = CommitType{
			Key:   k,
			Label: fmt.Sprintf("%-9s %s", k, i18n.T("committype."+k)),
		}
	}
	return types
}

func Load() Config {
	if cfg, ok := loadFile("gito.json"); ok {
		return finalize(cfg)
	}
	if home, err := os.UserHomeDir(); err == nil {
		path := filepath.Join(home, ".config", "gito", "config.json")
		if cfg, ok := loadFile(path); ok {
			return finalize(cfg)
		}
	}
	return finalize(Config{})
}

// finalize applies a config-specified language override and fills in default
// commit types when none were provided. Applying the language before building
// defaults ensures the default labels are localized correctly.
func finalize(cfg Config) Config {
	if cfg.Lang != "" {
		i18n.SetLang(i18n.Parse(cfg.Lang))
	}
	if len(cfg.CommitTypes) == 0 {
		cfg.CommitTypes = defaultCommitTypes()
	}
	return cfg
}

func loadFile(path string) (Config, bool) {
	// #nosec G304 -- path is one of a fixed set of known config locations (./gito.json or ~/.config/gito/config.json), chosen by the loader, not attacker-controlled
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, false
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, false
	}
	return cfg, true
}

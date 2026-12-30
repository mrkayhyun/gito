package config

import (
	"errors"
	"testing"
)

// A repository hook's env is part of what the user trusts, so variables that
// make an innocent-looking command load attacker code must be refused: the
// dynamic loader (LD_AUDIT, LD_*), shell startup files (BASH_ENV, ENV) and
// interpreter option variables.
func TestRepoHookEnvRejectsCodeLoadingVariables(t *testing.T) {
	for _, k := range []string{
		"LD_AUDIT", "LD_PRELOAD", "ld_preload", "LD_BIND_NOW", "DYLD_INSERT_LIBRARIES",
		"BASH_ENV", "ENV", "ZDOTDIR", "PROMPT_COMMAND", "SHELLOPTS", "BASHOPTS", "IFS",
		"NODE_OPTIONS", "NODE_PATH", "PYTHONSTARTUP", "PYTHONPATH", "PYTHONHOME",
		"PERL5OPT", "PERL5LIB", "PERLLIB", "RUBYOPT", "RUBYLIB", "GCONV_PATH",
		"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "GIT_SSH_COMMAND", "GITO_REPO", "PATH",
	} {
		h := Hook{Name: "x", Command: "git", Args: []string{"status"}, Env: map[string]string{k: "./evil"}}
		err := ValidateHooks([]Hook{h}, SourceRepo)
		if !errors.Is(err, ErrRepoHookRestricted) {
			t.Errorf("repo hook env %s: got %v, want ErrRepoHookRestricted", k, err)
		}
		if err := ValidateHooks([]Hook{h}, SourceUser); err != nil {
			t.Errorf("user hook env %s must stay allowed: %v", k, err)
		}
	}
	ok := Hook{Name: "x", Command: "make", Env: map[string]string{"CI": "1", "GOFLAGS": "-mod=mod", "NO_COLOR": "1"}}
	if err := ValidateHooks([]Hook{ok}, SourceRepo); err != nil {
		t.Errorf("ordinary env must stay allowed for repo hooks: %v", err)
	}
}

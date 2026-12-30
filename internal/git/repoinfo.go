package git

import "strings"

// RepoRoot returns the symlink-resolved top-level directory of the repository
// containing the current directory.
func RepoRoot() (string, error) { return repoRoot() }

// CurrentBranchName returns the checked-out branch name, or "" when HEAD is
// detached.
func CurrentBranchName() string {
	out, err := outGit("", nil, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// HeadHash returns the full hash of HEAD, or "" when there are no commits.
func HeadHash() string {
	out, err := outGit("", nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Version returns the output of `git --version`, such as
// "git version 2.45.1". It fails when git is not on PATH.
func Version() (string, error) { return outGit("", nil, "--version") }

// ConfigValue returns the effective value of a git config key, or "" when the
// key is unset or git fails.
func ConfigValue(key string) string {
	out, err := outGit("", nil, "config", "--get", "--", key)
	if err != nil {
		return ""
	}
	return out
}

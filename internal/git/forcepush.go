package git

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// ForcePushTarget is what a force push of the current branch would replace,
// read from the remote-tracking ref when the sync screen loaded. Expected is
// the hash the screen showed; the push passes it to --force-with-lease, so git
// refuses when the remote branch points anywhere else by the time it runs.
type ForcePushTarget struct {
	Remote    string        // remote the branch tracks, e.g. "origin"
	Branch    string        // local branch, e.g. "feature"
	RemoteRef string        // branch on the remote, e.g. "refs/heads/feature"
	Expected  string        // full hash of the remote-tracking ref
	Count     int           // remote commits the push drops
	Commits   []CommitEntry // up to the requested limit, newest first
}

// RemoteBranch is RemoteRef without "refs/heads/".
func (t ForcePushTarget) RemoteBranch() string {
	return strings.TrimPrefix(t.RemoteRef, "refs/heads/")
}

// LoadForcePushTarget reads the upstream of the current branch and the
// commits on it that HEAD does not contain. It lists at most limit of them;
// Count has the full number. It uses the remote-tracking ref as of the last
// fetch and does not contact the remote.
func LoadForcePushTarget(limit int) (ForcePushTarget, error) {
	branch, err := CurrentBranch()
	if err != nil {
		return ForcePushTarget{}, err
	}
	t := ForcePushTarget{Branch: branch}
	t.Remote = configValue("branch." + branch + ".remote")
	t.RemoteRef = configValue("branch." + branch + ".merge")
	if t.Remote == "" || t.RemoteRef == "" {
		return ForcePushTarget{}, errors.New("no upstream configured for the current branch")
	}
	if t.Remote == "." {
		return ForcePushTarget{}, errors.New("the upstream is a local branch, not a remote")
	}
	out, err := exec.Command("git", "rev-parse", "--verify", "--quiet", "@{upstream}^{commit}").Output()
	if err != nil {
		return ForcePushTarget{}, errors.New("the upstream has not been fetched yet")
	}
	t.Expected = strings.TrimSpace(string(out))
	if !isFullHash(t.Expected) {
		return ForcePushTarget{}, fmt.Errorf("unexpected upstream hash %q", t.Expected)
	}

	// The range is pinned to the hash just read, so the count, the list and
	// the lease all describe the same remote commit.
	out, err = exec.Command("git", "rev-list", "--count", "--end-of-options", t.Expected, "^HEAD").Output()
	if err != nil {
		return ForcePushTarget{}, fmt.Errorf("count remote commits: %w", err)
	}
	if t.Count, err = strconv.Atoi(strings.TrimSpace(string(out))); err != nil {
		return ForcePushTarget{}, fmt.Errorf("count remote commits: %w", err)
	}
	if limit > 0 && t.Count > 0 {
		out, err = exec.Command("git", "log", "-n", strconv.Itoa(limit),
			"--format=%H%x00%h%x00%an%x00%s", "--end-of-options", t.Expected, "^HEAD").Output()
		if err != nil {
			return ForcePushTarget{}, fmt.Errorf("list remote commits: %w", err)
		}
		for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			f := strings.SplitN(line, "\x00", 4)
			if len(f) == 4 {
				t.Commits = append(t.Commits, CommitEntry{Hash: f[0], Short: f[1], Author: f[2], Subject: f[3]})
			}
		}
	}
	return t, nil
}

// ForcePushWithLease replaces the remote branch with the local one, only if
// the remote branch still points at t.Expected. It never uses --force or a
// lease without an expected value.
func ForcePushWithLease(t ForcePushTarget) (string, error) {
	args, err := forcePushArgs(t)
	if err != nil {
		return "", err
	}
	return runSync(args)
}

func forcePushArgs(t ForcePushTarget) ([]string, error) {
	if !isFullHash(t.Expected) {
		return nil, fmt.Errorf("force push needs the full expected remote hash, got %q", t.Expected)
	}
	if err := validateRemoteName(t.Remote); err != nil {
		return nil, err
	}
	if err := ValidateRefName(t.Branch); err != nil {
		return nil, err
	}
	remoteBranch, ok := strings.CutPrefix(t.RemoteRef, "refs/heads/")
	if !ok {
		return nil, fmt.Errorf("force push target %q is not a branch", t.RemoteRef)
	}
	if err := ValidateRefName(remoteBranch); err != nil {
		return nil, err
	}
	return []string{
		"push",
		"--force-with-lease=" + t.RemoteRef + ":" + t.Expected,
		// --end-of-options keeps a remote or refspec that starts with '-'
		// from being parsed as an option.
		"--end-of-options",
		t.Remote,
		"refs/heads/" + t.Branch + ":" + t.RemoteRef,
	}, nil
}

func validateRemoteName(name string) error {
	switch {
	case name == "", name == ".":
		return fmt.Errorf("invalid remote %q", name)
	case strings.HasPrefix(name, "-"):
		return fmt.Errorf("invalid remote %q: must not start with '-'", name)
	}
	for _, r := range name {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("invalid remote %q: must not contain whitespace or control characters", name)
		}
	}
	return nil
}

func isFullHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// IsPushRejected reports whether a push failed because the remote has
// commits the local branch does not contain (git's "non-fast-forward" and
// "fetch first" rejections).
func IsPushRejected(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "[rejected]") &&
		(strings.Contains(msg, "(non-fast-forward)") || strings.Contains(msg, "(fetch first)"))
}

// MainlineBranches lists branch names a force push warns about a second
// time: main, master, git's init.defaultBranch and the default branch of
// remote as recorded in refs/remotes/<remote>/HEAD.
func MainlineBranches(remote string) []string {
	names := []string{"main", "master"}
	add := func(name string) {
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	add(configValue("init.defaultBranch"))
	if remote != "" && !strings.HasPrefix(remote, "-") {
		out, err := exec.Command("git", "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD").Output()
		if err == nil {
			add(strings.TrimPrefix(strings.TrimSpace(string(out)), remote+"/"))
		}
	}
	return names
}

func configValue(key string) string {
	out, err := exec.Command("git", "config", "--get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

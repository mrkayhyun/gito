package git

import (
	"fmt"
	"strings"
)

// ResolveBaseRef returns the full ref a new pull request into base is
// compared against: the remote-tracking branch on the current branch's remote
// (origin when there is none), else the local branch. The remote copy comes
// first because it is what the pull request will be compared with.
func ResolveBaseRef(base string) (string, error) {
	if err := ValidateRefName(base); err != nil {
		return "", err
	}
	remote := UpstreamRemote()
	if remote == "" {
		remote = "origin"
	}
	for _, ref := range []string{"refs/remotes/" + remote + "/" + base, "refs/heads/" + base} {
		if _, err := outGit("", nil, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}"); err == nil {
			return ref, nil
		}
	}
	return "", fmt.Errorf("base branch %q not found locally; fetch it first", base)
}

// CommitSubjectsSince lists the subjects of the non-merge commits on HEAD
// that baseRef lacks, oldest first.
func CommitSubjectsSince(baseRef string) ([]string, error) {
	out, err := outGit("", nil, "log", "--no-merges", "--reverse", "--format=%s", "--end-of-options", baseRef+"..HEAD")
	if err != nil {
		return nil, err
	}
	var subjects []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			subjects = append(subjects, l)
		}
	}
	return subjects, nil
}

// DiffSince returns the plain patch of HEAD against its merge base with
// baseRef: the change a pull request into baseRef would show.
func DiffSince(baseRef string) (string, error) {
	return outGit("", nil, "diff", "--no-ext-diff", "--no-color", "--end-of-options", baseRef+"...HEAD")
}

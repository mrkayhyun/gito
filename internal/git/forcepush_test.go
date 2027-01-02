package git

import (
	"slices"
	"strings"
	"testing"
)

// divergeFromRemote publishes the branch, lets another clone push n commits,
// adds one local commit and fetches, so the branch and its upstream have
// diverged. It returns the bare remote, the other clone and the branch.
func divergeFromRemote(t *testing.T, theirs ...string) (bare, other, branch string) {
	t.Helper()
	bare = newBareRemote(t)
	if _, err := Push("origin"); err != nil {
		t.Fatal(err)
	}
	branch, _ = CurrentBranch()
	other = cloneOf(t, bare)
	for _, subject := range theirs {
		run(t, other, "commit", "-q", "--allow-empty", "-m", subject)
	}
	run(t, other, "push", "-q")
	addCommit(t, "mine.txt", "mine\n", "mine")
	return bare, other, branch
}

// A plain push is rejected; after a fetch the target names the remote commit
// the screen shows, and the lease push with that hash replaces it.
func TestForcePushWithLeaseAfterRejectedPush(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	bare, _, branch := divergeFromRemote(t, "theirs 1", "theirs 2")

	if _, err := Push(""); err == nil {
		t.Fatal("precondition: the plain push must be rejected")
	} else if !IsPushRejected(err) {
		t.Errorf("IsPushRejected(%q) = false", err)
	}
	run(t, ".", "fetch", "-q")

	target, err := LoadForcePushTarget(10)
	if err != nil {
		t.Fatal(err)
	}
	want := ForcePushTarget{
		Remote:    "origin",
		Branch:    branch,
		RemoteRef: "refs/heads/" + branch,
		Expected:  gitOut(t, bare, "rev-parse", branch),
		Count:     2,
	}
	if target.Remote != want.Remote || target.Branch != want.Branch || target.RemoteRef != want.RemoteRef ||
		target.Expected != want.Expected || target.Count != want.Count {
		t.Fatalf("target = %+v, want %+v", target, want)
	}
	if target.RemoteBranch() != branch {
		t.Errorf("RemoteBranch = %q", target.RemoteBranch())
	}
	if len(target.Commits) != 2 || target.Commits[0].Subject != "theirs 2" ||
		target.Commits[1].Subject != "theirs 1" || target.Commits[0].Hash == "" {
		t.Errorf("commits = %+v, want theirs 2 then theirs 1", target.Commits)
	}

	if _, err := ForcePushWithLease(target); err != nil {
		t.Fatalf("lease push: %v", err)
	}
	if got, local := gitOut(t, bare, "rev-parse", branch), gitOut(t, ".", "rev-parse", "HEAD"); got != local {
		t.Errorf("remote %s = %s, want local %s", branch, got, local)
	}
	if ahead, behind, _ := GetAheadBehind(); ahead != 0 || behind != 0 {
		t.Errorf("after lease push ahead %d behind %d", ahead, behind)
	}
}

// When the remote moves after the screen read it, the lease fails and the
// newer remote commit survives.
func TestForcePushWithLeaseFailsWhenRemoteMoved(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	bare, other, branch := divergeFromRemote(t, "theirs")
	run(t, ".", "fetch", "-q")
	target, err := LoadForcePushTarget(10)
	if err != nil {
		t.Fatal(err)
	}

	run(t, other, "commit", "-q", "--allow-empty", "-m", "pushed while the screen was open")
	run(t, other, "push", "-q")
	moved := gitOut(t, bare, "rev-parse", branch)

	if _, err := ForcePushWithLease(target); err == nil {
		t.Fatal("the lease must fail when the remote moved")
	}
	if got := gitOut(t, bare, "rev-parse", branch); got != moved {
		t.Errorf("remote moved to %s; %s must survive", got, moved)
	}

	// A fetch alone does not help: the target still holds the old hash.
	run(t, ".", "fetch", "-q")
	if _, err := ForcePushWithLease(target); err == nil {
		t.Fatal("a stale target must keep failing after a fetch")
	}
	if got := gitOut(t, bare, "rev-parse", branch); got != moved {
		t.Errorf("remote moved to %s after a stale lease", got)
	}
}

func TestForcePushArgsUseExplicitLease(t *testing.T) {
	hash := strings.Repeat("a", 40)
	target := ForcePushTarget{Remote: "origin", Branch: "feat/x", RemoteRef: "refs/heads/feat/y", Expected: hash}
	args, err := forcePushArgs(target)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"push", "--force-with-lease=refs/heads/feat/y:" + hash, "--end-of-options", "origin", "refs/heads/feat/x:refs/heads/feat/y"}
	if !slices.Equal(args, want) {
		t.Errorf("args = %q\nwant %q", args, want)
	}
	for _, a := range args {
		if a == "--force" || a == "-f" || a == "--force-with-lease" || strings.HasPrefix(a, "+") {
			t.Errorf("args contain an unconditional force: %q", a)
		}
	}
}

func TestForcePushArgsRejectUnsafeTargets(t *testing.T) {
	hash := strings.Repeat("b", 40)
	ok := ForcePushTarget{Remote: "origin", Branch: "main", RemoteRef: "refs/heads/main", Expected: hash}
	cases := map[string]func(*ForcePushTarget){
		"no expected hash":  func(p *ForcePushTarget) { p.Expected = "" },
		"short hash":        func(p *ForcePushTarget) { p.Expected = "abc1234" },
		"non-hex hash":      func(p *ForcePushTarget) { p.Expected = strings.Repeat("z", 40) },
		"option remote":     func(p *ForcePushTarget) { p.Remote = "--upload-pack=x" },
		"local upstream":    func(p *ForcePushTarget) { p.Remote = "." },
		"empty remote":      func(p *ForcePushTarget) { p.Remote = "" },
		"option branch":     func(p *ForcePushTarget) { p.Branch = "-f" },
		"not a branch ref":  func(p *ForcePushTarget) { p.RemoteRef = "refs/tags/v1" },
		"bad remote branch": func(p *ForcePushTarget) { p.RemoteRef = "refs/heads/a..b" },
		"refspec in branch": func(p *ForcePushTarget) { p.Branch = "a:b" },
	}
	for name, mutate := range cases {
		p := ok
		mutate(&p)
		if args, err := forcePushArgs(p); err == nil {
			t.Errorf("%s: args %q, want an error", name, args)
		}
	}
	if _, err := forcePushArgs(ok); err != nil {
		t.Errorf("valid target: %v", err)
	}
}

func TestLoadForcePushTargetNeedsUpstream(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	if _, err := LoadForcePushTarget(10); err == nil {
		t.Error("a branch without upstream has no force push target")
	}
	run(t, ".", "checkout", "-q", "--detach")
	if _, err := LoadForcePushTarget(10); err == nil {
		t.Error("detached HEAD has no force push target")
	}
}

// The commit list is capped, the count is not.
func TestLoadForcePushTargetLimitsList(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	divergeFromRemote(t, "t1", "t2", "t3")
	run(t, ".", "fetch", "-q")
	target, err := LoadForcePushTarget(2)
	if err != nil {
		t.Fatal(err)
	}
	if target.Count != 3 || len(target.Commits) != 2 {
		t.Errorf("count %d, listed %d; want 3 and 2", target.Count, len(target.Commits))
	}
}

func TestIsPushRejected(t *testing.T) {
	for msg, want := range map[string]bool{
		" ! [rejected]        main -> main (non-fast-forward)": true,
		" ! [rejected]        main -> main (fetch first)":      true,
		" ! [rejected]        v1 -> v1 (already exists)":       false,
		"fatal: could not read from remote repository":         false,
	} {
		if got := IsPushRejected(errString(msg)); got != want {
			t.Errorf("IsPushRejected(%q) = %v, want %v", msg, got, want)
		}
	}
	if IsPushRejected(nil) {
		t.Error("nil is not a rejection")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestMainlineBranches(t *testing.T) {
	cleanup := setupRepo(t)
	defer cleanup()
	bare := newBareRemote(t)
	run(t, ".", "config", "init.defaultBranch", "trunk")
	run(t, ".", "push", "-q", "origin", "HEAD:refs/heads/develop")
	run(t, bare, "symbolic-ref", "HEAD", "refs/heads/develop")
	run(t, ".", "fetch", "-q")
	run(t, ".", "remote", "set-head", "origin", "--auto")

	got := MainlineBranches("origin")
	for _, name := range []string{"main", "master", "trunk", "develop"} {
		if !slices.Contains(got, name) {
			t.Errorf("MainlineBranches = %q, missing %q", got, name)
		}
	}
	if slices.Contains(got, "feature") {
		t.Errorf("MainlineBranches = %q", got)
	}
}

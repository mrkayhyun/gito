// Package gh reads and creates GitHub pull requests through the user's own
// gh CLI. gito never sees or stores a token: gh handles authentication, and
// this package only runs it with argument arrays (no shell) and parses its
// JSON output. Every string gh returns is attacker controlled (anyone can
// open a pull request), so titles, bodies, names and errors pass through
// termsafe before they reach the screen.
package gh

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/termsafe"
)

var (
	// ErrNotInstalled means gh is not on PATH.
	ErrNotInstalled = errors.New("gh is not installed")
	// ErrNotLoggedIn means `gh auth status` failed.
	ErrNotLoggedIn = errors.New("gh is not logged in")
	// ErrNoPR means the current branch has no pull request.
	ErrNoPR = errors.New("no pull request for the current branch")
)

// Timeouts for one gh call. Reads are short; checkout fetches and create
// pushes nothing but may wait on the API.
const (
	readTimeout  = 30 * time.Second
	writeTimeout = 2 * time.Minute
)

// Client runs one gh executable.
type Client struct {
	path string
}

// Find locates gh on PATH.
func Find() (*Client, error) {
	p, err := exec.LookPath("gh")
	if err != nil {
		return nil, ErrNotInstalled
	}
	return &Client{path: p}, nil
}

// run executes gh with args and returns stdout. A failure returns gh's
// sanitized stderr as the error text.
func (c *Client) run(ctx context.Context, timeout time.Duration, stdin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// #nosec G204 -- path comes from exec.LookPath("gh"); args are fixed flags
	// plus a PR number or a validated ref name, passed without a shell.
	cmd := exec.CommandContext(ctx, c.path, args...)
	// gh must never wait for an answer the TUI cannot give, and its output
	// must be plain. GIT_TERMINAL_PROMPT covers the git fetch inside checkout.
	cmd.Env = append(cmd.Environ(),
		"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_SPINNER_DISABLED=1",
		"NO_COLOR=1", "CLICOLOR=0", "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("gh %s: timed out after %s", args[0], timeout)
	}
	if err != nil {
		msg := strings.TrimSpace(termsafe.Strip(stderr.String()))
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return stdout.String(), nil
}

// AuthStatus reports ErrNotLoggedIn (wrapping gh's message) when gh has no
// usable login.
func (c *Client) AuthStatus(ctx context.Context) error {
	if _, err := c.run(ctx, readTimeout, "", "auth", "status"); err != nil {
		return fmt.Errorf("%w: %s", ErrNotLoggedIn, err.Error())
	}
	return nil
}

// Review is GitHub's review decision for a pull request.
type Review string

const (
	ReviewNone             Review = ""
	ReviewApproved         Review = "APPROVED"
	ReviewChangesRequested Review = "CHANGES_REQUESTED"
	ReviewRequired         Review = "REVIEW_REQUIRED"
)

// Checks counts a pull request's status checks by outcome.
type Checks struct {
	Passed, Failed, Pending, Skipped int
}

// Total is the number of checks.
func (c Checks) Total() int { return c.Passed + c.Failed + c.Pending + c.Skipped }

// PR is one pull request, with every string already sanitized.
type PR struct {
	Number  int
	Title   string // one line
	Body    string
	State   string // OPEN, CLOSED or MERGED
	IsDraft bool
	URL     string
	HeadRef string
	BaseRef string
	Author  string
	Review  Review
	Checks  Checks
}

// DisplayState is State, with open drafts shown as DRAFT.
func (p PR) DisplayState() string {
	if p.IsDraft && p.State == "OPEN" {
		return "DRAFT"
	}
	return p.State
}

const listFields = "number,title,state,isDraft,url,headRefName,baseRefName,author,reviewDecision,statusCheckRollup"
const viewFields = listFields + ",body"

type rawPR struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	State       string `json:"state"`
	IsDraft     bool   `json:"isDraft"`
	URL         string `json:"url"`
	HeadRefName string `json:"headRefName"`
	BaseRefName string `json:"baseRefName"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
	ReviewDecision    string     `json:"reviewDecision"`
	StatusCheckRollup []rawCheck `json:"statusCheckRollup"`
}

// rawCheck is a CheckRun (status, conclusion) or a StatusContext (state).
type rawCheck struct {
	Typename   string `json:"__typename"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

// oneLine strips control sequences and folds every run of whitespace
// (including newlines) into a single space.
func oneLine(s string) string {
	return strings.Join(strings.Fields(termsafe.Strip(s)), " ")
}

func (r rawPR) clean() PR {
	pr := PR{
		Number:  r.Number,
		Title:   oneLine(r.Title),
		Body:    strings.TrimSpace(termsafe.Strip(strings.ReplaceAll(r.Body, "\r\n", "\n"))),
		State:   strings.ToUpper(oneLine(r.State)),
		IsDraft: r.IsDraft,
		URL:     oneLine(r.URL),
		HeadRef: oneLine(r.HeadRefName),
		BaseRef: oneLine(r.BaseRefName),
		Author:  oneLine(r.Author.Login),
		Review:  Review(strings.ToUpper(oneLine(r.ReviewDecision))),
	}
	for _, c := range r.StatusCheckRollup {
		pr.Checks.add(c)
	}
	return pr
}

func (c *Checks) add(r rawCheck) {
	if r.Typename == "StatusContext" || (r.Status == "" && r.State != "") {
		switch strings.ToUpper(r.State) {
		case "SUCCESS":
			c.Passed++
		case "FAILURE", "ERROR":
			c.Failed++
		default: // PENDING, EXPECTED
			c.Pending++
		}
		return
	}
	if strings.ToUpper(r.Status) != "COMPLETED" {
		c.Pending++
		return
	}
	switch strings.ToUpper(r.Conclusion) {
	case "SUCCESS":
		c.Passed++
	case "NEUTRAL", "SKIPPED":
		c.Skipped++
	default: // FAILURE, CANCELLED, TIMED_OUT, ACTION_REQUIRED, STARTUP_FAILURE, STALE
		c.Failed++
	}
}

func parsePR(data []byte) (PR, error) {
	var r rawPR
	if err := json.Unmarshal(data, &r); err != nil {
		return PR{}, fmt.Errorf("parse gh output: %w", err)
	}
	return r.clean(), nil
}

func parsePRList(data []byte) ([]PR, error) {
	var raw []rawPR
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse gh output: %w", err)
	}
	out := make([]PR, 0, len(raw))
	for _, r := range raw {
		out = append(out, r.clean())
	}
	return out, nil
}

// CurrentPR returns the pull request for the checked-out branch, or ErrNoPR.
func (c *Client) CurrentPR(ctx context.Context) (PR, error) {
	out, err := c.run(ctx, readTimeout, "", "pr", "view", "--json", viewFields)
	if err != nil {
		if strings.Contains(err.Error(), "no pull requests found") {
			return PR{}, ErrNoPR
		}
		return PR{}, err
	}
	return parsePR([]byte(out))
}

// ListKind selects a pull request list.
type ListKind int

const (
	// ListMine is the open pull requests the user authored.
	ListMine ListKind = iota
	// ListReviewRequested is the open pull requests that ask for the user's review.
	ListReviewRequested
)

// listLimit caps a list; the screen shows open pull requests only.
const listLimit = "50"

// List returns the open pull requests of kind in the current repository.
func (c *Client) List(ctx context.Context, kind ListKind) ([]PR, error) {
	args := []string{"pr", "list", "--state", "open", "--limit", listLimit, "--json", listFields}
	if kind == ListReviewRequested {
		args = append(args, "--search", "review-requested:@me")
	} else {
		args = append(args, "--author", "@me")
	}
	out, err := c.run(ctx, readTimeout, "", args...)
	if err != nil {
		return nil, err
	}
	return parsePRList([]byte(out))
}

// Checkout checks out pull request number with `gh pr checkout`, which
// fetches it and switches to a local branch. It returns gh's output.
func (c *Client) Checkout(ctx context.Context, number int) (string, error) {
	if number <= 0 {
		return "", fmt.Errorf("invalid pull request number %d", number)
	}
	out, err := c.run(ctx, writeTimeout, "", "pr", "checkout", strconv.Itoa(number))
	return strings.TrimSpace(termsafe.Strip(out)), err
}

// CreateInput is a new pull request from the current branch.
type CreateInput struct {
	Title string
	Body  string
	Base  string
}

// Create opens a pull request from the current (already pushed) branch into
// in.Base and returns its URL. gh works out the head branch and its remote,
// so forks work as they do with plain `gh pr create`. The body goes through
// stdin, so its size is not limited by the command line.
func (c *Client) Create(ctx context.Context, in CreateInput) (string, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return "", errors.New("title is empty")
	}
	if strings.ContainsAny(title, "\r\n") {
		return "", errors.New("title must be one line")
	}
	if err := git.ValidateRefName(in.Base); err != nil {
		return "", err
	}
	// --flag=value keeps a title that starts with '-' from being read as a flag.
	out, err := c.run(ctx, writeTimeout, in.Body,
		"pr", "create", "--title="+title, "--base="+in.Base, "--body-file", "-")
	if err != nil {
		return "", err
	}
	// gh may print warnings first; the URL is the last line.
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return oneLine(lines[len(lines)-1]), nil
}

// DefaultBranch returns the repository's default branch on GitHub.
func (c *Client) DefaultBranch(ctx context.Context) (string, error) {
	out, err := c.run(ctx, readTimeout, "", "repo", "view", "--json", "defaultBranchRef", "--jq", ".defaultBranchRef.name")
	if err != nil {
		return "", err
	}
	name := oneLine(out)
	if err := git.ValidateRefName(name); err != nil {
		return "", err
	}
	return name, nil
}

// DefaultDraft is the title and body offered for a new pull request when no
// AI provider is configured: one commit gives its subject as the title, more
// give the branch name, and the body lists the commit subjects.
func DefaultDraft(branch string, subjects []string) (title, body string) {
	title = branch
	if len(subjects) == 1 {
		title = subjects[0]
	}
	lines := make([]string, 0, len(subjects))
	for _, s := range subjects {
		lines = append(lines, "- "+s)
	}
	return title, strings.Join(lines, "\n")
}

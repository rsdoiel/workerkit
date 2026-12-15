// Package github is a thin wrapper over the gh command line tool. It runs gh
// with os/exec and reads its JSON output. Errors are wrapped sentinels so
// callers classify them with errors.Is; gh's own messages are never matched.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors. The first three mean gh cannot be used (exit 69), and the
// messages say which case it is. ErrNoRemote is a missing input (exit 66).
// ErrCommand is a gh call that failed (exit 74 during a sync).
var (
	// ErrNotInstalled means gh was not found on PATH.
	ErrNotInstalled = errors.New("gh is not installed")
	// ErrNotAuthenticated means gh has no login.
	ErrNotAuthenticated = errors.New("gh is not authenticated (run: gh auth login)")
	// ErrUnreachable means gh has a login but could not verify it: GitHub
	// cannot be reached, or the login is no longer valid. gh exits 1 for both,
	// so they cannot be told apart without reading its messages.
	ErrUnreachable = errors.New("gh auth status failed: GitHub cannot be reached or the login is no longer valid (try: gh auth login)")
	// ErrNoRemote means no GitHub repository could be found for a plain `## GitHub` heading.
	ErrNoRemote = errors.New("no origin remote")
	// ErrCommand means a gh call failed.
	ErrCommand = errors.New("gh command failed")
	// ErrMissingScope means the gh token lacks the project scope a Project
	// heading needs (exit 69). It is raised only when gh reports the token's
	// scopes and they do not include it.
	ErrMissingScope = errors.New("the gh token lacks the project scope (run: gh auth refresh -s project)")
)

/** Issue is a GitHub issue as gh reports it.
 *
 * Fields:
 *   Number (int)    — the issue number.
 *   Title  (string) — the title, unformatted.
 *   Body   (string) — the body, unformatted.
 *   State  (string) — "OPEN" or "CLOSED".
 */
type Issue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	State  string `json:"state"`
}

/** Open reports whether the issue is open.
 *
 * Returns:
 *   bool — true for state OPEN.
 *
 * Example:
 *   if issue.Open() { ... }
 */
func (i Issue) Open() bool { return i.State == "OPEN" }

/** ProjectIssue is an open issue listed by a GitHub Project, with the
 * repository it belongs to: a project spans repositories, so the number alone
 * does not name an issue.
 *
 * Fields:
 *   Repo  (string) — "OWNER/REPO" of the issue.
 *   Issue (Issue)  — number, title, body and state; the state is always OPEN, because
 *                    the project is listed with the open-issue filter.
 */
type ProjectIssue struct {
	Repo string
	Issue
}

/** Client is what sync needs from GitHub. GH implements it with the gh tool. */
type Client interface {
	// Preflight checks that gh is installed and logged in.
	Preflight() error
	// ListOpen returns the open issues of OWNER/REPO.
	ListOpen(repo string) ([]Issue, error)
	// View returns one issue, open or closed.
	View(repo string, number int) (Issue, error)
	// Close closes an issue, with a comment when it is not empty.
	Close(repo string, number int, comment string) error
	// Create makes an issue and returns its number and URL.
	Create(repo, title, body string) (int, string, error)
	// ProjectAccess checks the token's project scope: read access, or write
	// access when write is true. It returns ErrMissingScope when gh reports
	// the token's scopes and they lack it.
	ProjectAccess(write bool) error
	// ProjectIssues returns the open issues of project number of owner; a
	// non-empty assignee ("@login" or "@me") limits them to that person.
	ProjectIssues(owner string, number int, assignee string) ([]ProjectIssue, error)
	// ProjectItemAdd adds an issue, by URL, to project number of owner.
	ProjectItemAdd(owner string, number int, issueURL string) error
}

// listLimit is the most issues one list asks for. A reply of exactly that many
// might have been cut short, which is an error rather than a quiet gap.
const listLimit = 1000

const jsonFields = "number,title,body,state"

/** GH runs the gh command line tool.
 *
 * Fields:
 *   Dir     (string)        — the directory gh runs in; empty for the current one.
 *   Timeout (time.Duration) — the longest one gh call may take; 60 seconds from New.
 */
type GH struct {
	Dir     string
	Timeout time.Duration
}

var _ Client = (*GH)(nil)

/** New returns a GH that runs in dir.
 *
 * Parameters:
 *   dir (string) — the working directory for gh; empty for the current one.
 *
 * Returns:
 *   *GH — a client with a 60 second timeout per call.
 *
 * Example:
 *   c := github.New("")
 *   if err := c.Preflight(); err != nil { ... }
 */
func New(dir string) *GH { return &GH{Dir: dir, Timeout: 60 * time.Second} }

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// run runs gh and returns its standard output. A failure to start gh is
// ErrNotInstalled, a timeout is ErrUnreachable, and a non-zero exit is
// ErrCommand carrying the first line of gh's standard error.
func (g *GH) run(stdin string, args ...string) (string, error) {
	path, err := exec.LookPath("gh")
	if err != nil {
		return "", ErrNotInstalled
	}
	timeout := g.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = g.Dir
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%w: gh %s timed out after %s", ErrUnreachable, args[0], timeout)
	}
	if err != nil {
		msg := firstLine(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%w: gh %s: %s", ErrCommand, strings.Join(args[:min(2, len(args))], " "), msg)
	}
	return stdout.String(), nil
}

/** Preflight checks that gh is installed (ErrNotInstalled) and has a login
 * (ErrNotAuthenticated, from `gh auth token`, which reads only local state),
 * then that the login works (ErrUnreachable, from `gh auth status`). All three
 * are exit 69. Sync runs it before it reads or writes anything.
 *
 * Returns:
 *   error — nil, or one of the three sentinels.
 *
 * Example:
 *   if err := github.New("").Preflight(); err != nil { return err }
 */
func (g *GH) Preflight() error {
	if _, err := exec.LookPath("gh"); err != nil {
		return ErrNotInstalled
	}
	if _, err := g.run("", "auth", "token"); err != nil {
		if errors.Is(err, ErrCommand) {
			return ErrNotAuthenticated
		}
		return err
	}
	if _, err := g.run("", "auth", "status"); err != nil {
		if errors.Is(err, ErrCommand) {
			return ErrUnreachable
		}
		return err
	}
	return nil
}

func decode(out string, v any, what string) error {
	if err := json.Unmarshal([]byte(out), v); err != nil {
		return fmt.Errorf("%w: gh %s: unexpected output: %v", ErrCommand, what, err)
	}
	return nil
}

/** ListOpen returns the open issues of a repository (pull requests are not issues).
 *
 * Parameters:
 *   repo (string) — "OWNER/REPO".
 *
 * Returns:
 *   []Issue — the open issues.
 *   error   — ErrCommand when gh fails, answers with something unreadable, or
 *             answers with so many issues the list may be cut short.
 *
 * Example:
 *   issues, err := c.ListOpen("rsdoiel/todo")
 */
func (g *GH) ListOpen(repo string) ([]Issue, error) {
	out, err := g.run("", "issue", "list", "-R", repo, "--state", "open",
		"--limit", strconv.Itoa(listLimit), "--json", jsonFields)
	if err != nil {
		return nil, err
	}
	var issues []Issue
	if err := decode(out, &issues, "issue list"); err != nil {
		return nil, err
	}
	if len(issues) >= listLimit {
		return nil, fmt.Errorf("%w: %s has %d or more open issues, more than sync reads at once", ErrCommand, repo, listLimit)
	}
	return issues, nil
}

/** View returns one issue, open or closed.
 *
 * Parameters:
 *   repo   (string) — "OWNER/REPO".
 *   number (int)    — the issue number.
 *
 * Returns:
 *   Issue — the issue.
 *   error — ErrCommand when gh fails.
 *
 * Example:
 *   issue, err := c.View("rsdoiel/todo", 1)
 */
func (g *GH) View(repo string, number int) (Issue, error) {
	out, err := g.run("", "issue", "view", strconv.Itoa(number), "-R", repo, "--json", jsonFields)
	if err != nil {
		return Issue{}, err
	}
	var issue Issue
	if err := decode(out, &issue, "issue view"); err != nil {
		return Issue{}, err
	}
	return issue, nil
}

/** Close closes an issue.
 *
 * Parameters:
 *   repo    (string) — "OWNER/REPO".
 *   number  (int)    — the issue number.
 *   comment (string) — a closing comment; empty for none.
 *
 * Returns:
 *   error — ErrCommand when gh fails.
 *
 * Example:
 *   err := c.Close("rsdoiel/todo", 1, "Shipped in v0.0.1.")
 */
func (g *GH) Close(repo string, number int, comment string) error {
	args := []string{"issue", "close", strconv.Itoa(number), "-R", repo}
	if comment != "" {
		args = append(args, "--comment", comment)
	}
	_, err := g.run("", args...)
	return err
}

var issueURLRe = regexp.MustCompile(`/issues/(\d+)\s*$`)

/** Create makes an issue. The body goes to gh on standard input, so its length
 * and contents never meet the command line.
 *
 * Parameters:
 *   repo  (string) — "OWNER/REPO".
 *   title (string) — the issue title.
 *   body  (string) — the issue body.
 *
 * Returns:
 *   int    — the new issue's number.
 *   string — the new issue's URL, which a project needs to add it.
 *   error  — ErrCommand when gh fails or its answer holds no issue number.
 *
 * Example:
 *   n, url, err := c.Create("rsdoiel/todo", "A title", "Details.")
 */
func (g *GH) Create(repo, title, body string) (int, string, error) {
	out, err := g.run(body, "issue", "create", "-R", repo, "--title", title, "--body-file", "-")
	if err != nil {
		return 0, "", err
	}
	url := strings.TrimSpace(out)
	m := issueURLRe.FindStringSubmatch(url)
	if m == nil {
		return 0, "", fmt.Errorf("%w: gh issue create: no issue number in %q", ErrCommand, firstLine(out))
	}
	n, _ := strconv.Atoi(m[1])
	return n, url, nil
}

/** ProjectAccess checks that the gh token can use GitHub Projects. gh reports
 * the token's scopes in the X-OAuth-Scopes header of an API response, which is
 * read here; the text of gh's messages is never matched. Reading a project
 * needs the project or read:project scope, adding an item needs project. A
 * token that has no such header (a fine-grained or app token) cannot be
 * checked, so nothing is reported missing and a real refusal shows as a failed
 * call later.
 *
 * Parameters:
 *   write (bool) — true to require the scope that adds items.
 *
 * Returns:
 *   error — nil, ErrMissingScope, or ErrCommand when the API call fails.
 *
 * Example:
 *   if err := c.ProjectAccess(false); err != nil { return err }
 */
func (g *GH) ProjectAccess(write bool) error {
	out, err := g.run("", "api", "user", "--include")
	if err != nil {
		return err
	}
	scopes, found := parseScopes(out)
	if !found {
		return nil
	}
	if scopes["project"] || (!write && scopes["read:project"]) {
		return nil
	}
	if write && scopes["read:project"] {
		return fmt.Errorf("%w (adding an item to a project needs project, not only read:project)", ErrMissingScope)
	}
	return ErrMissingScope
}

// parseScopes reads the X-OAuth-Scopes header from the head of an
// "gh api --include" answer. found is false when there is no such header.
func parseScopes(out string) (scopes map[string]bool, found bool) {
	scopes = map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			break // the headers end at the first blank line
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), "x-oauth-scopes") {
			continue
		}
		found = true
		for _, sc := range strings.Split(value, ",") {
			if sc = strings.TrimSpace(sc); sc != "" {
				scopes[sc] = true
			}
		}
	}
	return scopes, found
}

type projectList struct {
	TotalCount int `json:"totalCount"`
	Items      []struct {
		Content struct {
			Type       string `json:"type"`
			Number     int    `json:"number"`
			Repository string `json:"repository"`
			Title      string `json:"title"`
			Body       string `json:"body"`
		} `json:"content"`
	} `json:"items"`
}

/** ProjectIssues lists the open issues of a GitHub Project. The query
 * "is:issue is:open" does the choosing, because a project item carries no
 * open or closed state; items that are not issues (pull requests, draft items)
 * are dropped whatever the query returned. A list that the project says is
 * longer than what came back is an error, never a partial answer.
 *
 * Parameters:
 *   owner    (string) — the user or organization that owns the project.
 *   number   (int)    — the project number.
 *   assignee (string) — "@login" or "@me" to limit to one person; empty for everyone.
 *
 * Returns:
 *   []ProjectIssue — the issues, with their repositories, in the project's order.
 *   error          — ErrCommand when gh fails, answers with something unreadable, or the list was cut short.
 *
 * Example:
 *   issues, err := c.ProjectIssues("caltechlibrary", 6, "@rsdoiel")
 */
func (g *GH) ProjectIssues(owner string, number int, assignee string) ([]ProjectIssue, error) {
	query := "is:issue is:open"
	if assignee != "" {
		who := strings.TrimPrefix(assignee, "@")
		if who == "me" {
			who = "@me" // gh's own spelling for the logged-in user
		}
		query += " assignee:" + who
	}
	out, err := g.run("", "project", "item-list", strconv.Itoa(number), "--owner", owner,
		"--format", "json", "--limit", strconv.Itoa(listLimit), "--query", query)
	if err != nil {
		return nil, err
	}
	var list projectList
	if err := decode(out, &list, "project item-list"); err != nil {
		return nil, err
	}
	if list.TotalCount > len(list.Items) {
		return nil, fmt.Errorf("%w: gh project item-list: project %s/%d has %d matching items and %d came back; the list was cut short",
			ErrCommand, owner, number, list.TotalCount, len(list.Items))
	}
	var issues []ProjectIssue
	for _, it := range list.Items {
		c := it.Content
		if c.Type != "Issue" || c.Number == 0 || c.Repository == "" {
			continue
		}
		issues = append(issues, ProjectIssue{Repo: c.Repository,
			Issue: Issue{Number: c.Number, Title: c.Title, Body: c.Body, State: "OPEN"}})
	}
	return issues, nil
}

/** ProjectItemAdd adds an issue to a GitHub Project.
 *
 * Parameters:
 *   owner    (string) — the user or organization that owns the project.
 *   number   (int)    — the project number.
 *   issueURL (string) — the issue's URL, as gh issue create prints it.
 *
 * Returns:
 *   error — ErrCommand when gh fails.
 *
 * Example:
 *   err := c.ProjectItemAdd("caltechlibrary", 6, "https://github.com/caltechlibrary/x/issues/7")
 */
func (g *GH) ProjectItemAdd(owner string, number int, issueURL string) error {
	_, err := g.run("", "project", "item-add", strconv.Itoa(number), "--owner", owner, "--url", issueURL)
	return err
}

var (
	scpRemoteRe = regexp.MustCompile(`^[^@/\s]+@([^:/\s]+):([^/\s]+)/([^/\s]+?)(?:\.git)?/?$`)
	urlRemoteRe = regexp.MustCompile(`^[a-z+]+://(?:[^@/\s]+@)?([^/\s]+)/([^/\s]+)/([^/\s]+?)(?:\.git)?/?$`)
)

/** ParseRemote turns a git remote URL into its host and "OWNER/REPO". It reads
 * the scp form (git@github.com:OWNER/REPO.git) and the ssh:// and https://
 * forms. The host is lower case and has no port.
 *
 * Parameters:
 *   url (string) — a git remote URL.
 *
 * Returns:
 *   string — the host, such as "github.com".
 *   string — "OWNER/REPO".
 *   error  — ErrNoRemote when the URL does not name an owner and a repository.
 *
 * Example:
 *   host, repo, err := github.ParseRemote("git@github.com:rsdoiel/todo.git")
 */
func ParseRemote(url string) (host, repo string, err error) {
	url = strings.TrimSpace(url)
	for _, re := range []*regexp.Regexp{scpRemoteRe, urlRemoteRe} {
		if m := re.FindStringSubmatch(url); m != nil {
			host = strings.ToLower(m[1])
			if i := strings.IndexByte(host, ':'); i >= 0 {
				host = host[:i]
			}
			return host, m[2] + "/" + m[3], nil
		}
	}
	return "", "", fmt.Errorf("%w: cannot read OWNER/REPO from %q", ErrNoRemote, url)
}

/** RepoFromRemote turns a git remote URL into "OWNER/REPO", whatever the host.
 *
 * Parameters:
 *   url (string) — a git remote URL.
 *
 * Returns:
 *   string — "OWNER/REPO".
 *   error  — ErrNoRemote when the URL does not name an owner and a repository.
 *
 * Example:
 *   repo, err := github.RepoFromRemote("git@github.com:rsdoiel/todo.git")
 */
func RepoFromRemote(url string) (string, error) {
	_, repo, err := ParseRemote(url)
	return repo, err
}

/** Origin returns the host and "OWNER/REPO" of the origin remote of the git
 * repository in dir.
 *
 * Parameters:
 *   dir (string) — a directory in the git repository; empty for the current one.
 *
 * Returns:
 *   string — the host.
 *   string — "OWNER/REPO".
 *   error  — ErrNoRemote when dir is not a git repository, has no origin
 *            remote, or the remote is not a URL of a known form.
 *
 * Example:
 *   host, repo, err := github.Origin(".")
 */
func Origin(dir string) (host, repo string, err error) {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("%w: the git repository has no origin remote, so a plain \"## GitHub\" heading names nothing", ErrNoRemote)
	}
	return ParseRemote(stdout.String())
}

/** OriginRepo returns "OWNER/REPO" for the origin remote of the git repository
 * in dir. A plain `## GitHub` heading means this repository.
 *
 * Parameters:
 *   dir (string) — a directory in the git repository; empty for the current one.
 *
 * Returns:
 *   string — "OWNER/REPO".
 *   error  — ErrNoRemote when dir is not a git repository, has no origin
 *            remote, or the remote is not a GitHub style URL.
 *
 * Example:
 *   repo, err := github.OriginRepo(".")
 */
func OriginRepo(dir string) (string, error) {
	_, repo, err := Origin(dir)
	return repo, err
}

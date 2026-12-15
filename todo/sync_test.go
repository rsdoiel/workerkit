package todo

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsdoiel/workerkit/internal/fakegh"
	"github.com/rsdoiel/workerkit/todo/github"
)

type env struct {
	t    *testing.T
	dir  string
	gh   *fakegh.Fake
	out  bytes.Buffer
	errb bytes.Buffer
}

// setup makes a directory holding TODO.md (when todoMD is not empty), a fake
// gh that is logged in, and an environment with no editor.
func setup(t *testing.T, todoMD string) *env {
	t.Helper()
	e := &env{t: t, dir: t.TempDir(), gh: fakegh.New(t)}
	if todoMD != "" {
		if err := os.WriteFile(filepath.Join(e.dir, FileName), []byte(todoMD), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e.gh.On(t, "auth_token", "tok\n", "", 0)
	e.gh.On(t, "auth_status", "", "", 0)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	return e
}

func (e *env) list(issues ...github.Issue) { e.listFor("issue_list", issues...) }

func (e *env) listFor(key string, issues ...github.Issue) {
	e.t.Helper()
	if issues == nil {
		issues = []github.Issue{}
	}
	b, err := json.Marshal(issues)
	if err != nil {
		e.t.Fatal(err)
	}
	e.gh.On(e.t, key, string(b), "", 0)
}

// pi is one issue as a project lists it.
type pi struct {
	repo        string
	n           int
	title, body string
}

// projectList sets the answer of a project item-list call: key is
// "project_item-list" or one call of it, "project_item-list#2".
func (e *env) projectList(key string, items ...pi) {
	e.t.Helper()
	type content struct {
		Type       string `json:"type"`
		Number     int    `json:"number"`
		Repository string `json:"repository"`
		Title      string `json:"title"`
		Body       string `json:"body"`
	}
	var list struct {
		TotalCount int                  `json:"totalCount"`
		Items      []map[string]content `json:"items"`
	}
	for _, it := range items {
		list.Items = append(list.Items, map[string]content{"content": {"Issue", it.n, it.repo, it.title, it.body}})
	}
	list.TotalCount = len(list.Items)
	b, err := json.Marshal(list)
	if err != nil {
		e.t.Fatal(err)
	}
	e.gh.On(e.t, key, string(b), "", 0)
}

func (e *env) view(i github.Issue) {
	e.t.Helper()
	b, _ := json.Marshal(i)
	e.gh.On(e.t, "issue_view_"+itoa(i.Number), string(b), "", 0)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func open(n int, title, body string) github.Issue {
	return github.Issue{Number: n, Title: title, Body: body, State: "OPEN"}
}

func closed(n int, title, body string) github.Issue {
	return github.Issue{Number: n, Title: title, Body: body, State: "CLOSED"}
}

func (e *env) sync(stdin string) (Summary, error) {
	e.t.Helper()
	s := &Syncer{Dir: e.dir, Client: github.New(e.dir), In: strings.NewReader(stdin), Out: &e.out, Err: &e.errb}
	return s.Run()
}

func (e *env) file() string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, FileName))
	if err != nil {
		e.t.Fatal(err)
	}
	return string(b)
}

func (e *env) expectFile(want string) {
	e.t.Helper()
	if got := e.file(); got != want {
		e.t.Errorf("TODO.md =\n%s\nwant\n%s", got, want)
	}
}

func (e *env) issueCalls() []string { return e.gh.IssueCalls(e.t) }

const listCall = "issue list -R a/b --state open --limit 1000 --json number,title,body,state"

// fakeEditor writes a script that records the file it was given and then
// replaces the file's content. It returns the script path and the path the
// initial content is recorded at.
func fakeEditor(t *testing.T, replacement string, exit int) (script, seen string) {
	t.Helper()
	dir := t.TempDir()
	seen = filepath.Join(dir, "seen")
	body := filepath.Join(dir, "replacement")
	if err := os.WriteFile(body, []byte(replacement), 0o644); err != nil {
		t.Fatal(err)
	}
	script = filepath.Join(dir, "editor")
	src := "#!/bin/sh\nfor last; do :; done\ncp \"$last\" '" + seen + "'\ncat '" + body + "' > \"$last\"\nexit " + itoa(exit) + "\n"
	if err := os.WriteFile(script, []byte(src), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, seen
}

func TestSyncPreflightFailureTouchesNothing(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #1 x\n"
	t.Run("gh not installed", func(t *testing.T) {
		e := setup(t, src)
		t.Setenv("PATH", t.TempDir())
		_, err := e.sync("")
		if !errors.Is(err, github.ErrNotInstalled) {
			t.Fatalf("err = %v", err)
		}
		e.expectFile(src)
	})
	t.Run("not authenticated", func(t *testing.T) {
		e := setup(t, src)
		e.gh.On(t, "auth_token", "", "no token", 1)
		_, err := e.sync("")
		if !errors.Is(err, github.ErrNotAuthenticated) {
			t.Fatalf("err = %v", err)
		}
		e.expectFile(src)
		if c := e.issueCalls(); len(c) != 0 {
			t.Errorf("issue calls after a failed preflight: %q", c)
		}
	})
	t.Run("a missing TODO.md is not created", func(t *testing.T) {
		e := setup(t, "")
		e.gh.On(t, "auth_token", "", "no token", 1)
		if _, err := e.sync(""); !errors.Is(err, github.ErrNotAuthenticated) {
			t.Fatalf("err = %v", err)
		}
		if _, err := os.Stat(filepath.Join(e.dir, FileName)); err == nil {
			t.Error("TODO.md was created")
		}
	})
}

func TestSyncMalformedHeadingIsDataErrorBeforeAnyIssueCall(t *testing.T) {
	const src = "## GitHub nonsense words\n- [ ] issue #1 x\n"
	e := setup(t, src)
	_, err := e.sync("")
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Line != 1 {
		t.Fatalf("err = %v, want *ParseError at line 1", err)
	}
	e.expectFile(src)
	if c := e.issueCalls(); len(c) != 0 {
		t.Errorf("issue calls: %q", c)
	}
}

func TestSyncAddsOpenIssuesInNumberOrder(t *testing.T) {
	e := setup(t, "# Notes\n\n- [ ] a local note\n\n## GitHub a/b\n\n- [ ] issue #1 old\n")
	e.list(open(3, "# Three", "- [ ] sub task\nplain"), open(1, "old", ""), open(2, "Two", "details\r\nmore"))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("# Notes\n\n- [ ] a local note\n\n## GitHub a/b\n\n" +
		"- [ ] issue #1 old\n" +
		"- [ ] issue #2 Two\n      details\n      more\n" +
		"- [ ] issue #3 Three\n          - [ ] sub task\n      plain\n")
	if sum.Added != 2 || sum.Updated != 0 || sum.Failed != 0 {
		t.Errorf("summary = %+v", sum)
	}
	if c := e.issueCalls(); len(c) != 1 || c[0] != listCall {
		t.Errorf("issue calls = %q", c)
	}
}

func TestSyncUpdatesTitleAndBodyFromGitHub(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #1 locally edited\n      local body\n- [ ] issue #2 same\n      same body\n")
	e.list(open(1, "Upstream title", "upstream body"), open(2, "same", "same body"))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub a/b\n- [ ] issue #1 Upstream title\n      upstream body\n- [ ] issue #2 same\n      same body\n")
	if sum.Updated != 1 || sum.Added != 0 {
		t.Errorf("summary = %+v, want one update", sum)
	}
}

func TestSyncChecksAnItemWhoseIssueIsClosed(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #1 open one\n- [ ] issue #3 closed upstream\n      local body stays\n"
	e := setup(t, src)
	e.list(open(1, "open one", ""))
	e.view(closed(3, "Renamed upstream", "other body"))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub a/b\n- [ ] issue #1 open one\n- [x] issue #3 closed upstream\n      local body stays\n")
	if sum.Checked != 1 {
		t.Errorf("summary = %+v", sum)
	}
	want := []string{listCall, "issue view 3 -R a/b --json number,title,body,state"}
	if c := e.issueCalls(); strings.Join(c, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %q, want %q", c, want)
	}
}

func TestSyncDoesNotLookUpCheckedItems(t *testing.T) {
	const src = "## GitHub a/b\n- [x] issue #5 done long ago\n"
	e := setup(t, src)
	e.list()
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	e.expectFile(src)
	if c := e.issueCalls(); len(c) != 1 {
		t.Errorf("calls = %q, want only the list", c)
	}
}

func TestSyncDoesNotReAddAClosedIssueOrACheckedItem(t *testing.T) {
	const src = "## GitHub a/b\n- [x] issue #1 closed on GitHub\n"
	e := setup(t, src)
	e.list(open(1, "x", ""))
	e.sync("n\n")
	e.expectFile(src)
}

func TestSyncClosesACheckedItemAfterThePrompt(t *testing.T) {
	const src = "## GitHub a/b\n- [x] issue #4 Ship it\n"
	for _, reply := range []string{"n\n", "no\n", "\n", ""} {
		t.Run("reply "+strings.TrimSpace(reply)+"|", func(t *testing.T) {
			e := setup(t, src)
			e.list(open(4, "Ship it", "the body\nsecond line"))
			sum, err := e.sync(reply)
			if err != nil {
				t.Fatal(err)
			}
			e.expectFile(src)
			if sum.Closed != 1 {
				t.Errorf("summary = %+v", sum)
			}
			want := []string{listCall, "issue close 4 -R a/b"}
			if c := e.issueCalls(); strings.Join(c, "|") != strings.Join(want, "|") {
				t.Errorf("calls = %q, want %q", c, want)
			}
			out := e.out.String()
			for _, s := range []string{"#4", "Ship it", "the body", "second line", "add a comment? y/n"} {
				if !strings.Contains(out, s) {
					t.Errorf("stdout lacks %q:\n%s", s, out)
				}
			}
			if strings.Index(out, "the body") > strings.Index(out, "add a comment? y/n") {
				t.Errorf("the issue text must come before the prompt:\n%s", out)
			}
		})
	}
}

func TestSyncClosingCommentThroughTheEditor(t *testing.T) {
	const src = "## GitHub a/b\n- [x] issue #4 Ship it\n"
	t.Run("y with VISUAL", func(t *testing.T) {
		e := setup(t, src)
		e.list(open(4, "Ship it", ""))
		script, seen := fakeEditor(t, "closing comment\nShipped in v1.\n\nThanks.\n", 0)
		t.Setenv("VISUAL", script)
		t.Setenv("EDITOR", "/nonexistent/editor")
		if _, err := e.sync("y\n"); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(seen); string(b) != "closing comment\n" {
			t.Errorf("editor was given %q, want the header line only", b)
		}
		want := "issue close 4 -R a/b --comment Shipped in v1.\n\nThanks."
		if c := e.issueCalls(); len(c) != 2 || c[1] != want {
			t.Errorf("calls = %q, want close with %q", c, want)
		}
		e.expectFile(src)
	})
	t.Run("yes, EDITOR with arguments", func(t *testing.T) {
		e := setup(t, src)
		e.list(open(4, "Ship it", ""))
		script, _ := fakeEditor(t, "closing comment\nDone.\n", 0)
		t.Setenv("EDITOR", script+" -w")
		if _, err := e.sync("YES\n"); err != nil {
			t.Fatal(err)
		}
		if c := e.issueCalls(); len(c) != 2 || c[1] != "issue close 4 -R a/b --comment Done." {
			t.Errorf("calls = %q", c)
		}
	})
	t.Run("a header-only file closes with no comment", func(t *testing.T) {
		e := setup(t, src)
		e.list(open(4, "Ship it", ""))
		script, _ := fakeEditor(t, "closing comment\n", 0)
		t.Setenv("VISUAL", script)
		if _, err := e.sync("y\n"); err != nil {
			t.Fatal(err)
		}
		if c := e.issueCalls(); len(c) != 2 || c[1] != "issue close 4 -R a/b" {
			t.Errorf("calls = %q", c)
		}
	})
	t.Run("a comment without the header line is kept whole", func(t *testing.T) {
		e := setup(t, src)
		e.list(open(4, "Ship it", ""))
		script, _ := fakeEditor(t, "No header here\n", 0)
		t.Setenv("VISUAL", script)
		if _, err := e.sync("y\n"); err != nil {
			t.Fatal(err)
		}
		if c := e.issueCalls(); len(c) != 2 || c[1] != "issue close 4 -R a/b --comment No header here" {
			t.Errorf("calls = %q", c)
		}
	})
}

func TestSyncAsksAgainWithoutAnEditor(t *testing.T) {
	const src = "## GitHub a/b\n- [x] issue #4 Ship it\n"
	e := setup(t, src)
	e.list(open(4, "Ship it", ""))
	if _, err := e.sync("y\nn\n"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.errb.String(), "wk: no editor: set VISUAL or EDITOR") {
		t.Errorf("stderr = %q", e.errb.String())
	}
	if n := strings.Count(e.out.String(), "add a comment? y/n"); n != 2 {
		t.Errorf("prompt shown %d times, want 2", n)
	}
	if c := e.issueCalls(); len(c) != 2 || c[1] != "issue close 4 -R a/b" {
		t.Errorf("calls = %q", c)
	}
}

func TestSyncNoEditorThenEndOfInputClosesWithNoComment(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [x] issue #4 Ship it\n")
	e.list(open(4, "Ship it", ""))
	if _, err := e.sync("y\n"); err != nil {
		t.Fatal(err)
	}
	if c := e.issueCalls(); len(c) != 2 || c[1] != "issue close 4 -R a/b" {
		t.Errorf("calls = %q", c)
	}
}

func TestSyncEditorFailureAsksAgain(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [x] issue #4 Ship it\n")
	e.list(open(4, "Ship it", ""))
	script, _ := fakeEditor(t, "closing comment\nlost\n", 3)
	t.Setenv("VISUAL", script)
	if _, err := e.sync("y\nn\n"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.errb.String(), "wk: editor") {
		t.Errorf("stderr = %q", e.errb.String())
	}
	if c := e.issueCalls(); len(c) != 2 || c[1] != "issue close 4 -R a/b" {
		t.Errorf("a failed editor must not leak its text: %q", c)
	}
}

func TestSyncUnrecognisedReplyAsksAgain(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [x] issue #4 Ship it\n")
	e.list(open(4, "Ship it", ""))
	if _, err := e.sync("maybe\nn\n"); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(e.out.String(), "add a comment? y/n"); n != 2 {
		t.Errorf("prompt shown %d times, want 2", n)
	}
}

func TestSyncPromptsOncePerIssue(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [x] issue #4 a\n- [x] issue #5 b\n")
	e.list(open(4, "a", ""), open(5, "b", ""))
	sum, err := e.sync("n\nn\n")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Closed != 2 || strings.Count(e.out.String(), "add a comment? y/n") != 2 {
		t.Errorf("summary = %+v, stdout:\n%s", sum, e.out.String())
	}
}

func TestSyncCreatesIssuesForQuestionMarkItems(t *testing.T) {
	e := setup(t, "## GitHub a/b\n\n- [ ] issue #? Describe the problem\n      Details of the problem.\n      - [ ] a local sub item\n")
	e.list()
	e.gh.On(t, "issue_create", "https://github.com/a/b/issues/7\n", "", 0)
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub a/b\n\n- [ ] issue #7 Describe the problem\n      Details of the problem.\n      - [ ] a local sub item\n")
	if sum.Created != 1 || sum.Added != 0 {
		t.Errorf("summary = %+v", sum)
	}
	if got := e.gh.Stdin(t); got != "Details of the problem." && got != "Details of the problem.\n" {
		t.Errorf("body sent = %q", got)
	}
	want := []string{listCall, "issue create -R a/b --title Describe the problem --body-file -"}
	if c := e.issueCalls(); strings.Join(c, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %q, want %q", c, want)
	}
}

func TestSyncCreateWithoutATitleIsDataErrorAndChangesNothing(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #1 fine\n\n- [ ] issue #?\n"
	e := setup(t, src)
	_, err := e.sync("")
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Line != 4 {
		t.Fatalf("err = %v, want *ParseError at line 4", err)
	}
	e.expectFile(src)
	if c := e.issueCalls(); len(c) != 0 {
		t.Errorf("issue calls = %q", c)
	}
}

func TestSyncLocalItemsAreNeverTouched(t *testing.T) {
	const src = "# Action Items\n\n- [x] Draft a README.md.\n- [ ] Revise it.\n\n## Notes\n\n- [ ] issue #9 only words here\n\n## GitHub a/b\n\n- [ ] a plain note under GitHub\n"
	e := setup(t, src)
	e.list()
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	e.expectFile(src)
	if c := e.issueCalls(); len(c) != 1 {
		t.Errorf("calls = %q, want only the list", c)
	}
}

func TestSyncSecondRunIsAByteIdenticalNoOp(t *testing.T) {
	e := setup(t, "# Notes\n\n- [ ] note\n\n## GitHub a/b\n\n- [ ] issue #? New thing\n      body\n- [ ] issue #3 gone upstream\n")
	e.gh.On(t, "issue_create", "https://github.com/a/b/issues/7\n", "", 0)
	e.list(open(1, "# Heading", "- [ ] task\r\ntext"), open(2, "Two", ""))
	e.view(closed(3, "gone", ""))
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	first := e.file()
	e.list(open(1, "# Heading", "- [ ] task\r\ntext"), open(2, "Two", ""), open(7, "New thing", "body"))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	if e.file() != first {
		t.Errorf("second sync changed the file:\n%s\n--- vs ---\n%s", first, e.file())
	}
	if sum != (Summary{}) {
		t.Errorf("second sync summary = %+v, want all zero", sum)
	}
}

func TestSyncFailurePartWayFinishesWhatItCanAndReportsTheFirst(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #3 gone\n- [ ] issue #4 gone too\n")
	e.list(open(2, "Two", ""))
	e.gh.On(t, "issue_view_3", "", "boom three", 1)
	e.gh.On(t, "issue_view_4", "", "boom four", 1)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) || !strings.Contains(err.Error(), "boom three") {
		t.Fatalf("err = %v, want the first failure (boom three)", err)
	}
	e.expectFile("## GitHub a/b\n- [ ] issue #3 gone\n- [ ] issue #4 gone too\n- [ ] issue #2 Two\n")
	if sum.Added != 1 || sum.Failed != 2 {
		t.Errorf("summary = %+v", sum)
	}
	if !strings.Contains(e.errb.String(), "boom four") || strings.Contains(e.errb.String(), "boom three") {
		t.Errorf("stderr should hold the later failures only (the first is the returned error): %q", e.errb.String())
	}
	if !strings.Contains(e.out.String(), "2 failed") {
		t.Errorf("stdout lacks the counts: %q", e.out.String())
	}
}

func TestSyncAFailedListSkipsThatSectionOnly(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #1 x\n\n## GitHub c/d\n")
	e.gh.On(t, "issue_list", "", "no such repo", 1)
	_, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) {
		t.Fatalf("err = %v", err)
	}
	// Both sections failed to list; the file is untouched.
	e.expectFile("## GitHub a/b\n- [ ] issue #1 x\n\n## GitHub c/d\n")
}

func TestSyncCreateIsSavedBeforeTheNextCall(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #? first\n- [ ] issue #? second\n")
	e.list()
	e.gh.On(t, "issue_create#1", "https://github.com/a/b/issues/7\n", "", 0)
	e.gh.On(t, "issue_create#2", "", "rate limited", 1)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) {
		t.Fatalf("err = %v, want ErrCommand", err)
	}
	e.expectFile("## GitHub a/b\n- [ ] issue #7 first\n- [ ] issue #? second\n")
	if sum.Created != 1 || sum.Failed != 1 {
		t.Errorf("summary = %+v", sum)
	}
	// When the second create started, the first number was already on disk.
	calls := e.gh.Calls(t)
	last := len(calls) - 1
	if calls[last][0] != "issue" || calls[last][1] != "create" {
		t.Fatalf("last call = %q", calls[last])
	}
	if got := e.gh.TodoAt(t, last); !strings.Contains(got, "issue #7 first") {
		t.Errorf("TODO.md when the second create ran:\n%s", got)
	}
}

func TestSyncPlainGitHubHeadingUsesTheOriginRemote(t *testing.T) {
	e := setup(t, "## GitHub\n")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = e.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("remote", "add", "origin", "git@github.com:a/b.git")
	e.list(open(1, "One", ""))
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub\n\n- [ ] issue #1 One\n")
	if c := e.issueCalls(); len(c) != 1 || c[0] != listCall {
		t.Errorf("calls = %q", c)
	}
}

func TestSyncPlainGitHubHeadingWithoutOriginIsNoInputAndChangesNothing(t *testing.T) {
	const src = "## GitHub\n- [ ] issue #1 x\n"
	e := setup(t, src)
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = e.dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	_, err := e.sync("")
	if !errors.Is(err, github.ErrNoRemote) {
		t.Fatalf("err = %v, want ErrNoRemote", err)
	}
	e.expectFile(src)
	if c := e.issueCalls(); len(c) != 0 {
		t.Errorf("issue calls = %q", c)
	}
}

func TestSyncCreatesTODOmdWhenAbsentAndThereAreOpenIssues(t *testing.T) {
	e := setup(t, "")
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = e.dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("git", "remote", "add", "origin", "https://github.com/a/b")
	cmd.Dir = e.dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	e.list(open(1, "One", "body"))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("# TODO\n\n## GitHub\n\n- [ ] issue #1 One\n      body\n")
	if sum.Added != 1 {
		t.Errorf("summary = %+v", sum)
	}
}

func TestSyncAbsentTODOmdWithNoOpenIssuesIsNoInput(t *testing.T) {
	e := setup(t, "")
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = e.dir
	cmd.Run()
	cmd = exec.Command("git", "remote", "add", "origin", "https://github.com/a/b")
	cmd.Dir = e.dir
	cmd.Run()
	e.list()
	_, err := e.sync("")
	if !errors.Is(err, ErrMissing) {
		t.Fatalf("err = %v, want ErrMissing", err)
	}
	if _, err := os.Stat(filepath.Join(e.dir, FileName)); err == nil {
		t.Error("TODO.md was created with nothing to put in it")
	}
}

func TestSyncCannotCreateTODOmdIsNoInput(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	e := setup(t, "")
	for _, a := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/a/b"}} {
		cmd := exec.Command("git", a...)
		cmd.Dir = e.dir
		cmd.Run()
	}
	e.list(open(1, "One", ""))
	if err := os.Chmod(e.dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(e.dir, 0o755)
	_, err := e.sync("")
	if !errors.Is(err, ErrMissing) {
		t.Fatalf("err = %v, want ErrMissing", err)
	}
}

func TestSyncUnwritableTODOmdIsAnIOError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	e := setup(t, "## GitHub a/b\n")
	e.list(open(1, "One", ""))
	if err := os.Chmod(e.dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(e.dir, 0o755)
	_, err := e.sync("")
	if !errors.Is(err, ErrWrite) {
		t.Fatalf("err = %v, want ErrWrite", err)
	}
}

func TestSyncNamedOtherRepositoryIsLookedUpByNumber(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue c/d#8 other repo\n- [ ] issue #1 mine\n")
	e.list(open(1, "mine", ""))
	e.view(closed(8, "other repo", ""))
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub a/b\n- [x] issue c/d#8 other repo\n- [ ] issue #1 mine\n")
	want := []string{listCall, "issue view 8 -R c/d --json number,title,body,state"}
	if c := e.issueCalls(); strings.Join(c, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %q, want %q", c, want)
	}
}

func TestSplitCommandLine(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"vi", []string{"vi"}},
		{"code -w", []string{"code", "-w"}},
		{"  emacsclient   -t ", []string{"emacsclient", "-t"}},
		{`"/opt/my editor/ed" --flag`, []string{"/opt/my editor/ed", "--flag"}},
		{`ed 'a b' c`, []string{"ed", "a b", "c"}},
	}
	for _, tt := range tests {
		got, err := splitCommandLine(tt.in)
		if err != nil || strings.Join(got, "\x00") != strings.Join(tt.want, "\x00") {
			t.Errorf("splitCommandLine(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	if _, err := splitCommandLine(`ed "unterminated`); err == nil {
		t.Error("an unterminated quote must be an error")
	}
}

// gitRepo makes the project directory a git repository with this origin.
func (e *env) gitRepo(origin string) {
	e.t.Helper()
	for _, a := range [][]string{{"init", "-q"}, {"remote", "add", "origin", origin}} {
		cmd := exec.Command("git", a...)
		cmd.Dir = e.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			e.t.Fatalf("git %v: %v\n%s", a, err, out)
		}
	}
}

func TestSyncAddsTheGitHubHeadingWhenTheFileHasNone(t *testing.T) {
	e := setup(t, "# Notes\n\n- [ ] a local note\n")
	e.gitRepo("git@github.com:a/b.git")
	e.list(open(2, "Two", "body"), open(1, "One", ""))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Notes\n\n- [ ] a local note\n\n## GitHub\n\n- [ ] issue #1 One\n- [ ] issue #2 Two\n      body\n"
	e.expectFile(want)
	if sum.Added != 2 {
		t.Errorf("summary = %+v", sum)
	}
	if c := e.issueCalls(); len(c) != 1 || c[0] != listCall {
		t.Errorf("calls = %q", c)
	}
	// The next sync finds the heading and has nothing to do.
	e.list(open(2, "Two", "body"), open(1, "One", ""))
	sum, err = e.sync("")
	if err != nil || sum != (Summary{}) {
		t.Errorf("second sync = %+v, %v", sum, err)
	}
	e.expectFile(want)
}

func TestSyncAddsTheHeadingToAnEmptyFileAndToOneWithOnlyAProjectHeading(t *testing.T) {
	t.Run("empty file", func(t *testing.T) {
		e := setup(t, "\n")
		e.gitRepo("https://github.com/a/b")
		e.list(open(1, "One", ""))
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
		e.expectFile("\n## GitHub\n\n- [ ] issue #1 One\n")
	})
	t.Run("only a Project heading", func(t *testing.T) {
		e := setup(t, "## Project org/6\n- [ ] issue a/b#1 x\n")
		e.gitRepo("git@github.com:a/b.git")
		e.list(open(3, "Three", ""))
		e.projectList("project_item-list", pi{"a/b", 1, "x", ""})
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
		e.expectFile("## Project org/6\n- [ ] issue a/b#1 x\n\n## GitHub\n\n- [ ] issue #3 Three\n")
	})
}

func TestSyncLeavesTheFileAloneWhenThereIsNothingToAdd(t *testing.T) {
	const src = "# Notes\n\n- [ ] a local note\n"
	t.Run("no open issues", func(t *testing.T) {
		e := setup(t, src)
		e.gitRepo("git@github.com:a/b.git")
		e.list()
		sum, err := e.sync("")
		if err != nil || sum != (Summary{}) {
			t.Fatalf("sum %+v, err %v", sum, err)
		}
		e.expectFile(src)
	})
	t.Run("not a git repository", func(t *testing.T) {
		e := setup(t, src)
		sum, err := e.sync("")
		if err != nil || sum != (Summary{}) {
			t.Fatalf("sum %+v, err %v", sum, err)
		}
		e.expectFile(src)
		if c := e.issueCalls(); len(c) != 0 {
			t.Errorf("issue calls = %q", c)
		}
	})
	t.Run("a git repository with no origin", func(t *testing.T) {
		e := setup(t, src)
		cmd := exec.Command("git", "init", "-q")
		cmd.Dir = e.dir
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
		e.expectFile(src)
		if c := e.issueCalls(); len(c) != 0 {
			t.Errorf("issue calls = %q", c)
		}
	})
	t.Run("origin is not on github.com", func(t *testing.T) {
		e := setup(t, src)
		e.gitRepo("git@gitlab.com:a/b.git")
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
		e.expectFile(src)
		if c := e.issueCalls(); len(c) != 0 {
			t.Errorf("issue calls = %q", c)
		}
	})
}

func TestSyncFailedListWhileAddingTheHeadingIsAFailureAndChangesNothing(t *testing.T) {
	const src = "# Notes\n"
	e := setup(t, src)
	e.gitRepo("git@github.com:a/b.git")
	e.gh.On(t, "issue_list", "", "HTTP 502", 1)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) || sum.Failed != 1 {
		t.Fatalf("sum %+v, err %v", sum, err)
	}
	e.expectFile(src)
}

func TestSyncAGitHubHeadingInTheFileMeansNoOriginLookup(t *testing.T) {
	// The heading names its repository, so a directory that is not a git
	// repository is fine and the heading is not added a second time.
	e := setup(t, "## GitHub a/b\n")
	e.list()
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub a/b\n")
}

// apiCalls returns the recorded gh calls that are not the preflight's auth
// checks: what a sync asked of GitHub.
func (e *env) otherCalls() []string {
	e.t.Helper()
	var out []string
	for _, c := range e.gh.Calls(e.t) {
		if c[0] != "auth" {
			out = append(out, strings.Join(c, " "))
		}
	}
	return out
}

func scopes(list string) string {
	return "HTTP/2.0 200 OK\r\nX-Oauth-Scopes: " + list + "\r\n\r\n{}"
}

func TestSyncProjectItemsMustNameTheirRepository(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		line      int
	}{
		{"bare number", "## Project org/6\n- [ ] issue #4 x\n", 2},
		{"bare new", "# Notes\n\n## Project org/6\n\n- [ ] issue #? a new one\n", 5},
		{"named but new with no title", "## Project org/6\n- [ ] issue o/r#4 fine\n- [ ] issue o/r#?\n", 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := setup(t, tt.src)
			e.gh.On(t, "api_user", scopes("project, repo"), "", 0)
			_, err := e.sync("")
			var pe *ParseError
			if !errors.As(err, &pe) || pe.Line != tt.line {
				t.Fatalf("err = %v, want *ParseError at line %d", err, tt.line)
			}
			if tt.name == "bare number" && !strings.Contains(pe.Msg, "OWNER/REPO#4") {
				t.Errorf("message %q should show the form to write", pe.Msg)
			}
			e.expectFile(tt.src)
			if c := e.otherCalls(); len(c) != 0 {
				t.Errorf("a data error must come before any call: %q", c)
			}
		})
	}
}

func TestSyncBareReferencesUnderAGitHubHeadingStillWork(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #1 x\n\n## Project org/6\n- [ ] issue o/r#4 y\n")
	e.list(open(1, "x", ""))
	e.projectList("project_item-list", pi{"o/r", 4, "y", ""})
	e.gh.On(t, "api_user", scopes("project, repo"), "", 0)
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
}

func TestSyncProjectHeadingNeedsTheProjectScope(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #1 x\n\n## Project org/6\n- [ ] issue o/r#4 y\n"
	t.Run("missing", func(t *testing.T) {
		e := setup(t, src)
		e.gh.On(t, "api_user", scopes("admin:public_key, gist, read:org, repo"), "", 0)
		_, err := e.sync("")
		if !errors.Is(err, github.ErrMissingScope) {
			t.Fatalf("err = %v, want ErrMissingScope", err)
		}
		if !strings.Contains(err.Error(), "gh auth refresh -s project") {
			t.Errorf("message %q lacks the hint", err)
		}
		e.expectFile(src)
		if c := e.otherCalls(); len(c) != 1 || c[0] != "api user --include" {
			t.Errorf("calls = %q, want only the scope check (nothing read or sent before it)", c)
		}
	})
	t.Run("read:project is enough to read", func(t *testing.T) {
		e := setup(t, src)
		e.list(open(1, "x", ""))
		e.projectList("project_item-list", pi{"o/r", 4, "y", ""})
		e.gh.On(t, "api_user", scopes("read:project, repo"), "", 0)
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("checked once for two Project headings", func(t *testing.T) {
		e := setup(t, "## Project org/6\n\n## Project org/3 @me\n")
		e.projectList("project_item-list")
		e.gh.On(t, "api_user", scopes("project"), "", 0)
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, c := range e.otherCalls() {
			if strings.HasPrefix(c, "api") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("scope checks = %d, want one", n)
		}
	})
}

func TestSyncCreatingUnderAProjectNeedsTheWriteScope(t *testing.T) {
	const src = "## Project org/6\n- [ ] issue o/r#? new thing\n"
	t.Run("read:project is not enough", func(t *testing.T) {
		e := setup(t, src)
		e.gh.On(t, "api_user", scopes("read:project, repo"), "", 0)
		_, err := e.sync("")
		if !errors.Is(err, github.ErrMissingScope) {
			t.Fatalf("err = %v, want ErrMissingScope", err)
		}
		e.expectFile(src)
		if c := e.otherCalls(); len(c) != 1 {
			t.Errorf("calls = %q", c)
		}
	})
	t.Run("project is enough", func(t *testing.T) {
		e := setup(t, src)
		e.projectList("project_item-list")
		e.gh.On(t, "issue_create", "https://github.com/o/r/issues/7\n", "", 0)
		e.gh.On(t, "api_user", scopes("project, repo"), "", 0)
		if _, err := e.sync(""); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSyncWithoutAProjectHeadingNeverAsksAboutScopes(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #1 x\n")
	e.list(open(1, "x", ""))
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "api") {
			t.Errorf("unneeded scope check: %q", c)
		}
	}
}

func TestSyncScopeCheckFailureIsACommandFailureAndChangesNothing(t *testing.T) {
	const src = "## Project org/6\n"
	e := setup(t, src)
	e.gh.On(t, "api_user", "", "HTTP 502", 1)
	_, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) {
		t.Fatalf("err = %v, want ErrCommand", err)
	}
	e.expectFile(src)
}

const projectCall = "project item-list 6 --owner org --format json --limit 1000 --query is:issue is:open"

func TestSyncProjectAddsOpenIssuesWithTheirRepositories(t *testing.T) {
	e := setup(t, "# Notes\n\n## Project org/6\n\n- [ ] a plain note\n")
	e.projectList("project_item-list",
		pi{"o/r2", 7, "Seven in two", ""}, pi{"o/r1", 9, "# Nine", "- [ ] task\nplain"}, pi{"o/r1", 7, "Seven in one", "body"})
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Notes\n\n## Project org/6\n\n- [ ] a plain note\n" +
		"- [ ] issue o/r1#7 Seven in one\n      body\n" +
		"- [ ] issue o/r1#9 Nine\n          - [ ] task\n      plain\n" +
		"- [ ] issue o/r2#7 Seven in two\n"
	e.expectFile(want)
	if sum.Added != 3 || sum.Failed != 0 {
		t.Errorf("summary = %+v", sum)
	}
	var project []string
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "project") || strings.HasPrefix(c, "issue") {
			project = append(project, c)
		}
	}
	if len(project) != 1 || project[0] != projectCall {
		t.Errorf("calls = %q, want only %q", project, projectCall)
	}
	// A second sync with the same project finds nothing to do.
	e.projectList("project_item-list",
		pi{"o/r2", 7, "Seven in two", ""}, pi{"o/r1", 9, "# Nine", "- [ ] task\nplain"}, pi{"o/r1", 7, "Seven in one", "body"})
	sum, err = e.sync("")
	if err != nil || sum != (Summary{}) {
		t.Errorf("second sync = %+v, %v", sum, err)
	}
	e.expectFile(want)
}

func TestSyncProjectUpdatesCheckesAndLooksUpOnlyWhatItMust(t *testing.T) {
	e := setup(t, "## Project org/6\n"+
		"- [ ] issue o/r#1 edited locally\n      local body\n"+
		"- [ ] issue o/r#2 same\n"+
		"- [ ] issue o/r#3 closed upstream\n      keep this\n"+
		"- [x] issue o/r#5 checked long ago\n")
	e.projectList("project_item-list", pi{"o/r", 1, "Upstream", "upstream body"}, pi{"o/r", 2, "same", ""})
	e.view(closed(3, "Renamed", "other"))
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## Project org/6\n" +
		"- [ ] issue o/r#1 Upstream\n      upstream body\n" +
		"- [ ] issue o/r#2 same\n" +
		"- [x] issue o/r#3 closed upstream\n      keep this\n" +
		"- [x] issue o/r#5 checked long ago\n")
	if sum.Updated != 1 || sum.Checked != 1 || sum.Added != 0 {
		t.Errorf("summary = %+v", sum)
	}
	var issue []string
	for _, c := range e.issueCalls() {
		issue = append(issue, c)
	}
	if len(issue) != 1 || issue[0] != "issue view 3 -R o/r --json number,title,body,state" {
		t.Errorf("issue calls = %q: one view for the unchecked item that left the list, none for the checked one", issue)
	}
}

func TestSyncProjectClosesACheckedItemAfterThePrompt(t *testing.T) {
	e := setup(t, "## Project org/6\n- [x] issue o/r#4 Ship it\n")
	e.projectList("project_item-list", pi{"o/r", 4, "Ship it", "the body"})
	sum, err := e.sync("n\n")
	if err != nil || sum.Closed != 1 {
		t.Fatalf("sum %+v, err %v", sum, err)
	}
	if c := e.issueCalls(); len(c) != 1 || c[0] != "issue close 4 -R o/r" {
		t.Errorf("issue calls = %q", c)
	}
	if out := e.out.String(); !strings.Contains(out, "#4 Ship it") || !strings.Contains(out, "add a comment? y/n") {
		t.Errorf("stdout = %q", out)
	}
}

func TestSyncProjectAssigneeLimitsWhatIsAddedNotWhatIsSynchronized(t *testing.T) {
	e := setup(t, "## Project org/6 @rsdoiel\n"+
		"- [ ] issue o/r#2 stale title\n"+
		"- [x] issue o/r#3 done, still open\n"+
		"- [ ] issue o/r#4 closed upstream\n"+
		"- [x] issue o/r#6 checked and closed\n")
	// The first call is every open issue of the project, the second only the
	// ones assigned to rsdoiel.
	e.projectList("project_item-list#1",
		pi{"o/r", 1, "mine", ""}, pi{"o/r", 2, "Fresh title", ""}, pi{"o/r", 3, "done, still open", ""}, pi{"o/r", 5, "someone else's", ""})
	e.projectList("project_item-list#2", pi{"o/r", 1, "mine", ""})
	e.view(closed(4, "x", ""))
	sum, err := e.sync("n\n")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## Project org/6 @rsdoiel\n" +
		"- [ ] issue o/r#2 Fresh title\n" +
		"- [x] issue o/r#3 done, still open\n" +
		"- [x] issue o/r#4 closed upstream\n" +
		"- [x] issue o/r#6 checked and closed\n" +
		"- [ ] issue o/r#1 mine\n")
	if sum.Added != 1 || sum.Updated != 1 || sum.Checked != 1 || sum.Closed != 1 {
		t.Errorf("summary = %+v", sum)
	}
	calls := e.otherCalls()
	var lists []string
	for _, c := range calls {
		if strings.HasPrefix(c, "project item-list") {
			lists = append(lists, c[strings.Index(c, "--query"):])
		}
	}
	if len(lists) != 2 || lists[0] != "--query is:issue is:open" || lists[1] != "--query is:issue is:open assignee:rsdoiel" {
		t.Errorf("list queries = %q", lists)
	}
}

func TestSyncProjectAssigneeMeIsPassedAsAtMe(t *testing.T) {
	e := setup(t, "## Project org/6 @me\n")
	e.projectList("project_item-list")
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	last := e.otherCalls()
	if c := last[len(last)-1]; !strings.HasSuffix(c, "--query is:issue is:open assignee:@me") {
		t.Errorf("last call = %q", c)
	}
}

func TestSyncSeveralHeadingsAreSynchronizedInFileOrderAndOnTheirOwn(t *testing.T) {
	e := setup(t, "## GitHub a/b\n\n## Project org/6\n- [ ] issue o/r#7 old\n\n## Project org/3\n- [ ] issue o/r#7 older\n")
	e.list(open(1, "One", ""))
	e.projectList("project_item-list#1", pi{"o/r", 7, "New", ""})
	e.projectList("project_item-list#2", pi{"o/r", 7, "New", ""})
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## GitHub a/b\n\n- [ ] issue #1 One\n\n## Project org/6\n- [ ] issue o/r#7 New\n\n## Project org/3\n- [ ] issue o/r#7 New\n")
	if sum.Added != 1 || sum.Updated != 2 {
		t.Errorf("summary = %+v, want the same issue updated under both Project headings", sum)
	}
	var order []string
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "issue list") || strings.HasPrefix(c, "project") {
			order = append(order, strings.Fields(c)[0])
		}
	}
	if strings.Join(order, " ") != "issue project project" {
		t.Errorf("order = %q", order)
	}
}

func TestSyncProjectListFailureSkipsThatHeadingOnly(t *testing.T) {
	e := setup(t, "## Project org/6\n- [ ] issue o/r#1 x\n\n## GitHub a/b\n")
	e.gh.On(t, "project_item-list", "", "Could not resolve to a ProjectV2", 1)
	e.list(open(2, "Two", ""))
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) || !strings.Contains(err.Error(), "ProjectV2") {
		t.Fatalf("err = %v", err)
	}
	e.expectFile("## Project org/6\n- [ ] issue o/r#1 x\n\n## GitHub a/b\n\n- [ ] issue #2 Two\n")
	if sum.Added != 1 || sum.Failed != 1 {
		t.Errorf("summary = %+v", sum)
	}
}

func TestSyncProjectListCutShortIsAFailureNotAPartialSync(t *testing.T) {
	const src = "## Project org/6\n"
	e := setup(t, src)
	e.gh.On(t, "project_item-list", `{"totalCount":1500,"items":[{"content":{"type":"Issue","number":1,"repository":"o/r","title":"t","body":""}}]}`, "", 0)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) || !strings.Contains(err.Error(), "cut short") || sum.Added != 0 {
		t.Fatalf("sum %+v, err %v", sum, err)
	}
	e.expectFile(src)
}

func TestSyncProjectDraftItemsAndPullRequestsAreNeverAdded(t *testing.T) {
	e := setup(t, "## Project org/6\n")
	e.gh.On(t, "project_item-list", `{"totalCount":3,"items":[
	  {"content":{"type":"DraftIssue","title":"a draft","body":"x"}},
	  {"content":{"type":"PullRequest","number":5,"repository":"o/r","title":"a pr","body":""}},
	  {"content":{"type":"Issue","number":6,"repository":"o/r","title":"an issue","body":""}}]}`, "", 0)
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	e.expectFile("## Project org/6\n\n- [ ] issue o/r#6 an issue\n")
}

func TestSyncCreatesAnIssueUnderAProjectAndAddsItToTheProject(t *testing.T) {
	e := setup(t, "## Project org/6\n\n- [ ] issue o/r#? Describe the problem\n      Details of the problem.\n      - [ ] a local sub item\n")
	e.projectList("project_item-list")
	e.gh.On(t, "issue_create", "https://github.com/o/r/issues/7\n", "", 0)
	sum, err := e.sync("")
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile("## Project org/6\n\n- [ ] issue o/r#7 Describe the problem\n      Details of the problem.\n      - [ ] a local sub item\n")
	if sum.Created != 1 || sum.Added != 0 || sum.Failed != 0 {
		t.Errorf("summary = %+v", sum)
	}
	var calls []string
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "project") || strings.HasPrefix(c, "issue") {
			calls = append(calls, c)
		}
	}
	want := []string{
		projectCall,
		"issue create -R o/r --title Describe the problem --body-file -",
		"project item-add 6 --owner org --url https://github.com/o/r/issues/7",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls =\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	// The next sync sees an ordinary item: the project now lists it, and
	// nothing is created or added again.
	e.projectList("project_item-list", pi{"o/r", 7, "Describe the problem", "Details of the problem."})
	sum, err = e.sync("")
	if err != nil || sum != (Summary{}) {
		t.Errorf("second sync = %+v, %v", sum, err)
	}
}

func TestSyncProjectCreateSavesTheNumberBeforeAddingToTheProject(t *testing.T) {
	e := setup(t, "## Project org/6\n- [ ] issue o/r#? one\n")
	e.projectList("project_item-list")
	e.gh.On(t, "issue_create", "https://github.com/o/r/issues/7\n", "", 0)
	if _, err := e.sync(""); err != nil {
		t.Fatal(err)
	}
	calls := e.gh.Calls(t)
	for i, c := range calls {
		if c[0] == "project" && c[1] == "item-add" {
			if got := e.gh.TodoAt(t, i); !strings.Contains(got, "issue o/r#7 one") {
				t.Errorf("TODO.md when the add started:\n%s", got)
			}
			return
		}
	}
	t.Fatal("no project item-add call")
}

func TestSyncProjectCreateWhoseAddFailsKeepsTheNumberAndDoesNotRetry(t *testing.T) {
	e := setup(t, "## Project org/6\n- [ ] issue o/r#? one\n")
	e.projectList("project_item-list")
	e.gh.On(t, "issue_create", "https://github.com/o/r/issues/7\n", "", 0)
	e.gh.On(t, "project_item-add", "", "HTTP 502", 1)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) {
		t.Fatalf("err = %v, want ErrCommand", err)
	}
	for _, s := range []string{"o/r#7", "created", "org/6"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q lacks %q", err, s)
		}
	}
	e.expectFile("## Project org/6\n- [ ] issue o/r#7 one\n")
	if sum.Created != 1 || sum.Failed != 1 {
		t.Errorf("summary = %+v", sum)
	}

	// The next sync treats the item as any other: it is not in the project's
	// list, so it is looked up, found open and left as it is. No second create
	// and no second add.
	e2 := e
	e2.projectList("project_item-list")
	e2.view(open(7, "one", ""))
	e2.errb.Reset()
	before := len(e2.gh.Calls(t))
	sum, err = e2.sync("")
	if err != nil || sum != (Summary{}) {
		t.Fatalf("second sync = %+v, %v", sum, err)
	}
	for _, c := range e2.gh.Calls(t)[before:] {
		if (c[0] == "project" && c[1] == "item-add") || (c[0] == "issue" && c[1] == "create") {
			t.Errorf("second sync repeated %q", c)
		}
	}
	e2.expectFile("## Project org/6\n- [ ] issue o/r#7 one\n")
}

func TestSyncProjectCreateFailureCreatesNothingToAdd(t *testing.T) {
	e := setup(t, "## Project org/6\n- [ ] issue o/r#? one\n")
	e.projectList("project_item-list")
	e.gh.On(t, "issue_create", "", "validation failed", 1)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) || sum.Failed != 1 || sum.Created != 0 {
		t.Fatalf("sum %+v, err %v", sum, err)
	}
	e.expectFile("## Project org/6\n- [ ] issue o/r#? one\n")
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "project item-add") {
			t.Errorf("added a project item for an issue that was not created: %q", c)
		}
	}
}

func TestSyncProjectSecondCreateFailingKeepsTheFirst(t *testing.T) {
	e := setup(t, "## Project org/6\n- [ ] issue o/r#? first\n- [ ] issue o/r2#? second\n")
	e.projectList("project_item-list")
	e.gh.On(t, "issue_create#1", "https://github.com/o/r/issues/7\n", "", 0)
	e.gh.On(t, "issue_create#2", "", "rate limited", 1)
	sum, err := e.sync("")
	if !errors.Is(err, github.ErrCommand) {
		t.Fatalf("err = %v", err)
	}
	e.expectFile("## Project org/6\n- [ ] issue o/r#7 first\n- [ ] issue o/r2#? second\n")
	if sum.Created != 1 || sum.Failed != 1 {
		t.Errorf("summary = %+v", sum)
	}
	var adds int
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "project item-add") {
			adds++
		}
	}
	if adds != 1 {
		t.Errorf("project item-add calls = %d, want 1", adds)
	}
}

func TestSyncCreateUnderAnAssigneeHeadingAndAlongsideAGitHubHeading(t *testing.T) {
	e := setup(t, "## GitHub a/b\n- [ ] issue #? plain one\n\n## Project org/6 @me\n- [ ] issue o/r#? project one\n")
	e.list()
	e.projectList("project_item-list#1")
	e.projectList("project_item-list#2")
	e.gh.On(t, "issue_create#1", "https://github.com/a/b/issues/3\n", "", 0)
	e.gh.On(t, "issue_create#2", "https://github.com/o/r/issues/9\n", "", 0)
	sum, err := e.sync("")
	if err != nil || sum.Created != 2 {
		t.Fatalf("sum %+v, err %v", sum, err)
	}
	e.expectFile("## GitHub a/b\n- [ ] issue #3 plain one\n\n## Project org/6 @me\n- [ ] issue o/r#9 project one\n")
	var adds []string
	for _, c := range e.otherCalls() {
		if strings.HasPrefix(c, "project item-add") {
			adds = append(adds, c)
		}
	}
	if len(adds) != 1 || !strings.HasSuffix(adds[0], "https://github.com/o/r/issues/9") {
		t.Errorf("item-add calls = %q: only the Project heading's issue is added to a project", adds)
	}
}

// A dry run reads GitHub and decides, and then neither writes the file, nor
// closes or creates an issue, nor asks the closing question.
func TestDryRunChangesNothingAndRecordsWhatSyncWouldDo(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #1 old title\n- [x] issue #2 to close\n- [ ] issue #? Brand new\n      its body\n"
	e := setup(t, src)
	e.list(open(1, "new title", ""), open(2, "to close", ""), open(3, "added upstream", ""))
	s := &Syncer{Dir: e.dir, Client: github.New(e.dir), Out: &e.out, Err: &e.errb, DryRun: true}
	sum, err := s.Run()
	if err != nil {
		t.Fatal(err)
	}
	e.expectFile(src)
	if sum.Added != 1 || sum.Updated != 1 || sum.Closed != 1 || sum.Created != 1 {
		t.Errorf("summary = %+v", sum)
	}
	want := "## GitHub a/b\n- [ ] issue #1 new title\n- [x] issue #2 to close\n- [ ] issue #? Brand new\n      its body\n- [ ] issue #3 added upstream\n"
	if string(s.After) != want || string(s.Before) != src {
		t.Errorf("before %q after %q", s.Before, s.After)
	}
	if len(s.Actions) != 2 || s.Actions[0] != "close a/b#2 to close" || s.Actions[1] != "create a/b Brand new" {
		t.Errorf("actions = %q", s.Actions)
	}
	for _, c := range e.issueCalls() {
		if !strings.HasPrefix(c, "issue list") && !strings.HasPrefix(c, "issue view") {
			t.Errorf("a dry run made the call %q", c)
		}
	}
	if strings.Contains(e.out.String(), "add a comment") {
		t.Errorf("a dry run asked the closing question: %q", e.out.String())
	}
}

func TestDryRunWithNothingToDoHasNoChanges(t *testing.T) {
	const src = "## GitHub a/b\n- [ ] issue #1 same\n"
	e := setup(t, src)
	e.list(open(1, "same", ""))
	s := &Syncer{Dir: e.dir, Client: github.New(e.dir), Out: &e.out, Err: &e.errb, DryRun: true}
	if _, err := s.Run(); err != nil {
		t.Fatal(err)
	}
	if string(s.After) != src || len(s.Actions) != 0 {
		t.Errorf("after %q actions %q", s.After, s.Actions)
	}
}

func TestDryRunOnAProjectCreateDoesNotNeedWriteScope(t *testing.T) {
	e := setup(t, "## Project org/6\n- [ ] issue o/r#? New\n")
	e.projectList("project_item-list")
	s := &Syncer{Dir: e.dir, Client: github.New(e.dir), Out: &e.out, Err: &e.errb, DryRun: true}
	if _, err := s.Run(); err != nil {
		t.Fatal(err)
	}
	if len(s.Actions) != 1 || s.Actions[0] != "create o/r New" {
		t.Errorf("actions = %q", s.Actions)
	}
}

package github

import (
	"errors"
	"github.com/rsdoiel/workerkit/internal/fakegh"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPreflight(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "auth_token", "SECRET-TOKEN\n", "", 0)
		f.On(t, "auth_status", "", "", 0)
		if err := New("").Preflight(); err != nil {
			t.Fatalf("Preflight = %v", err)
		}
	})
	t.Run("gh not installed", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		err := New("").Preflight()
		if !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("err = %v, want ErrNotInstalled", err)
		}
	})
	t.Run("not authenticated", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "auth_token", "", "no oauth token found", 1)
		err := New("").Preflight()
		if !errors.Is(err, ErrNotAuthenticated) {
			t.Fatalf("err = %v, want ErrNotAuthenticated", err)
		}
		if !strings.Contains(err.Error(), "gh auth login") {
			t.Errorf("message %q lacks the hint", err)
		}
	})
	t.Run("token present but status fails", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "auth_token", "SECRET-TOKEN\n", "", 0)
		f.On(t, "auth_status", "", "X Failed to log in", 1)
		err := New("").Preflight()
		if !errors.Is(err, ErrUnreachable) {
			t.Fatalf("err = %v, want ErrUnreachable", err)
		}
		if strings.Contains(err.Error(), "SECRET-TOKEN") {
			t.Errorf("error leaks the token: %q", err)
		}
	})
	t.Run("distinct messages", func(t *testing.T) {
		msgs := map[string]bool{ErrNotInstalled.Error(): true, ErrNotAuthenticated.Error(): true, ErrUnreachable.Error(): true}
		if len(msgs) != 3 {
			t.Errorf("the three unavailable cases share a message")
		}
	})
}

const listJSON = `[{"number":1,"title":"Prototype","body":"first\r\nsecond","state":"OPEN"},{"number":3,"title":"# Three","body":"","state":"OPEN"}]`

func TestListOpen(t *testing.T) {
	f := fakegh.New(t)
	f.On(t, "issue_list", listJSON, "", 0)
	got, err := New("").ListOpen("a/b")
	if err != nil {
		t.Fatal(err)
	}
	want := []Issue{
		{Number: 1, Title: "Prototype", Body: "first\r\nsecond", State: "OPEN"},
		{Number: 3, Title: "# Three", State: "OPEN"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issues = %+v\nwant %+v", got, want)
	}
	wantArgs := []string{"issue", "list", "-R", "a/b", "--state", "open", "--limit", "1000", "--json", "number,title,body,state"}
	if c := f.Calls(t); len(c) != 1 || !reflect.DeepEqual(c[0], wantArgs) {
		t.Errorf("calls = %q, want %q", c, wantArgs)
	}
}

func TestListOpenFailures(t *testing.T) {
	t.Run("gh fails", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "issue_list", "", "could not resolve repository\nsecond line", 1)
		_, err := New("").ListOpen("a/b")
		if !errors.Is(err, ErrCommand) {
			t.Fatalf("err = %v, want ErrCommand", err)
		}
		if !strings.Contains(err.Error(), "could not resolve repository") || strings.Contains(err.Error(), "second line") {
			t.Errorf("message %q should carry gh's first stderr line only", err)
		}
	})
	t.Run("not JSON", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "issue_list", "<html>", "", 0)
		if _, err := New("").ListOpen("a/b"); !errors.Is(err, ErrCommand) {
			t.Fatalf("err = %v, want ErrCommand", err)
		}
	})
	t.Run("too many to be sure", func(t *testing.T) {
		f := fakegh.New(t)
		var b strings.Builder
		b.WriteString("[")
		for i := 1; i <= 1000; i++ {
			if i > 1 {
				b.WriteString(",")
			}
			b.WriteString(`{"number":` + strconv.Itoa(i) + `,"title":"t","body":"","state":"OPEN"}`)
		}
		b.WriteString("]")
		f.On(t, "issue_list", b.String(), "", 0)
		if _, err := New("").ListOpen("a/b"); !errors.Is(err, ErrCommand) {
			t.Fatalf("err = %v, want ErrCommand for a possibly truncated list", err)
		}
	})
}

func TestView(t *testing.T) {
	f := fakegh.New(t)
	f.On(t, "issue_view_7", `{"number":7,"title":"Done","body":"b","state":"CLOSED"}`, "", 0)
	got, err := New("").View("a/b", 7)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Issue{Number: 7, Title: "Done", Body: "b", State: "CLOSED"}) {
		t.Errorf("issue = %+v", got)
	}
	want := []string{"issue", "view", "7", "-R", "a/b", "--json", "number,title,body,state"}
	if c := f.Calls(t); len(c) != 1 || !reflect.DeepEqual(c[0], want) {
		t.Errorf("calls = %q, want %q", c, want)
	}
	f.On(t, "issue_view_8", "", "no issue", 1)
	if _, err := New("").View("a/b", 8); !errors.Is(err, ErrCommand) {
		t.Errorf("err = %v, want ErrCommand", err)
	}
}

func TestIssueOpen(t *testing.T) {
	if !(Issue{State: "OPEN"}).Open() || (Issue{State: "CLOSED"}).Open() {
		t.Error("Open() wrong")
	}
}

func TestClose(t *testing.T) {
	f := fakegh.New(t)
	c := New("")
	if err := c.Close("a/b", 7, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Close("a/b", 8, "Done in v1.\nSecond line."); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"issue", "close", "7", "-R", "a/b"},
		{"issue", "close", "8", "-R", "a/b", "--comment", "Done in v1.\nSecond line."},
	}
	if got := f.Calls(t); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
	f.On(t, "issue_close_9", "", "denied", 1)
	if err := c.Close("a/b", 9, ""); !errors.Is(err, ErrCommand) {
		t.Errorf("err = %v, want ErrCommand", err)
	}
}

func TestCreate(t *testing.T) {
	f := fakegh.New(t)
	f.On(t, "issue_create", "https://github.com/a/b/issues/42\n", "", 0)
	n, url, err := New("").Create("a/b", "A title", "line one\n- line two\n")
	if err != nil {
		t.Fatal(err)
	}
	if n != 42 || url != "https://github.com/a/b/issues/42" {
		t.Errorf("number, url = %d, %q; want 42 and the issue's URL", n, url)
	}
	want := []string{"issue", "create", "-R", "a/b", "--title", "A title", "--body-file", "-"}
	if c := f.Calls(t); len(c) != 1 || !reflect.DeepEqual(c[0], want) {
		t.Errorf("calls = %q, want %q", c, want)
	}
	if got := f.Stdin(t); got != "line one\n- line two\n" {
		t.Errorf("body on stdin = %q", got)
	}
	f.On(t, "issue_create", "created, no url here\n", "", 0)
	if _, _, err := New("").Create("a/b", "t", ""); !errors.Is(err, ErrCommand) {
		t.Errorf("err = %v, want ErrCommand when the number cannot be read", err)
	}
}

func TestTimeoutIsUnreachable(t *testing.T) {
	f := fakegh.New(t)
	f.Sleep(t, "issue_list", 5)
	f.On(t, "issue_list", "[]", "", 0)
	c := New("")
	c.Timeout = 100 * time.Millisecond
	start := time.Now()
	_, err := c.ListOpen("a/b")
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v, want ErrUnreachable", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("did not stop at the timeout")
	}
}

func TestRepoFromRemote(t *testing.T) {
	tests := []struct{ url, want string }{
		{"git@github.com:rsdoiel/todo.git", "rsdoiel/todo"},
		{"git@github.com:rsdoiel/todo", "rsdoiel/todo"},
		{"https://github.com/rsdoiel/todo.git", "rsdoiel/todo"},
		{"https://github.com/rsdoiel/todo", "rsdoiel/todo"},
		{"https://github.com/rsdoiel/todo/", "rsdoiel/todo"},
		{"ssh://git@github.com/rsdoiel/todo.git", "rsdoiel/todo"},
		{"https://user:pw@github.com/rsdoiel/todo.git", "rsdoiel/todo"},
		{"git@github.com:a/b.c.git", "a/b.c"},
	}
	for _, tt := range tests {
		got, err := RepoFromRemote(tt.url)
		if err != nil || got != tt.want {
			t.Errorf("RepoFromRemote(%q) = %q, %v; want %q", tt.url, got, err, tt.want)
		}
	}
	for _, bad := range []string{"", "nonsense", "https://github.com/onlyowner", "/local/path/repo"} {
		if _, err := RepoFromRemote(bad); !errors.Is(err, ErrNoRemote) {
			t.Errorf("RepoFromRemote(%q) err = %v, want ErrNoRemote", bad, err)
		}
	}
}

func TestOriginRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Run("with origin", func(t *testing.T) {
		dir := t.TempDir()
		git(dir, "init", "-q")
		git(dir, "remote", "add", "origin", "git@github.com:rsdoiel/todo.git")
		got, err := OriginRepo(dir)
		if err != nil || got != "rsdoiel/todo" {
			t.Errorf("OriginRepo = %q, %v", got, err)
		}
	})
	t.Run("no origin", func(t *testing.T) {
		dir := t.TempDir()
		git(dir, "init", "-q")
		_, err := OriginRepo(dir)
		if !errors.Is(err, ErrNoRemote) {
			t.Fatalf("err = %v, want ErrNoRemote", err)
		}
		if !strings.Contains(err.Error(), "origin") {
			t.Errorf("message %q should say there is no origin remote", err)
		}
	})
	t.Run("not a repository", func(t *testing.T) {
		if _, err := OriginRepo(t.TempDir()); !errors.Is(err, ErrNoRemote) {
			t.Fatalf("err = %v, want ErrNoRemote", err)
		}
	})
}

func TestParseRemoteGivesTheHost(t *testing.T) {
	tests := []struct{ url, host, repo string }{
		{"git@github.com:rsdoiel/todo.git", "github.com", "rsdoiel/todo"},
		{"https://github.com/rsdoiel/todo", "github.com", "rsdoiel/todo"},
		{"ssh://git@github.com:22/rsdoiel/todo.git", "github.com", "rsdoiel/todo"},
		{"https://user:pw@GitHub.com/rsdoiel/todo.git", "github.com", "rsdoiel/todo"},
		{"git@gitlab.com:a/b.git", "gitlab.com", "a/b"},
		{"https://git.example.org/a/b", "git.example.org", "a/b"},
	}
	for _, tt := range tests {
		host, repo, err := ParseRemote(tt.url)
		if err != nil || host != tt.host || repo != tt.repo {
			t.Errorf("ParseRemote(%q) = %q, %q, %v; want %q, %q", tt.url, host, repo, err, tt.host, tt.repo)
		}
	}
	if _, _, err := ParseRemote("nonsense"); !errors.Is(err, ErrNoRemote) {
		t.Errorf("err = %v, want ErrNoRemote", err)
	}
}

func TestOriginGivesHostAndRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	for _, a := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@gitlab.com:a/b.git"}} {
		cmd := exec.Command("git", a...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", a, err, out)
		}
	}
	host, repo, err := Origin(dir)
	if err != nil || host != "gitlab.com" || repo != "a/b" {
		t.Errorf("Origin = %q, %q, %v", host, repo, err)
	}
	if _, _, err := Origin(t.TempDir()); !errors.Is(err, ErrNoRemote) {
		t.Errorf("err = %v, want ErrNoRemote outside a repository", err)
	}
}

const projectJSON = `{"totalCount":5,"items":[
 {"id":"I1","title":"One","content":{"type":"Issue","number":7,"repository":"o/r1","title":"One","body":"first\r\nsecond","url":"https://github.com/o/r1/issues/7"}},
 {"id":"I2","title":"Draft","content":{"type":"DraftIssue","id":"D2","title":"Draft","body":"not an issue"}},
 {"id":"I3","title":"A PR","content":{"type":"PullRequest","number":9,"repository":"o/r1","title":"A PR","body":"pr"}},
 {"id":"I4","title":"Seven again","content":{"type":"Issue","number":7,"repository":"o/r2","title":"Seven again","body":""}},
 {"id":"I5","title":"Gone","content":{}}
]}`

func TestProjectIssues(t *testing.T) {
	f := fakegh.New(t)
	f.On(t, "project_item-list_6", projectJSON, "", 0)
	got, err := New("").ProjectIssues("org", 6, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []ProjectIssue{
		{Repo: "o/r1", Issue: Issue{Number: 7, Title: "One", Body: "first\r\nsecond", State: "OPEN"}},
		{Repo: "o/r2", Issue: Issue{Number: 7, Title: "Seven again", Body: "", State: "OPEN"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issues = %+v\nwant %+v", got, want)
	}
	wantArgs := []string{"project", "item-list", "6", "--owner", "org", "--format", "json", "--limit", "1000", "--query", "is:issue is:open"}
	if c := f.Calls(t); len(c) != 1 || !reflect.DeepEqual(c[0], wantArgs) {
		t.Errorf("calls = %q, want %q", c, wantArgs)
	}
}

func TestProjectIssuesAssigneeQuery(t *testing.T) {
	for assignee, query := range map[string]string{
		"@rsdoiel": "is:issue is:open assignee:rsdoiel",
		"@me":      "is:issue is:open assignee:@me",
		"":         "is:issue is:open",
	} {
		f := fakegh.New(t)
		f.On(t, "project_item-list", `{"totalCount":0,"items":[]}`, "", 0)
		if _, err := New("").ProjectIssues("org", 3, assignee); err != nil {
			t.Fatal(err)
		}
		c := f.Calls(t)
		if len(c) != 1 || c[0][len(c[0])-1] != query || c[0][len(c[0])-2] != "--query" {
			t.Errorf("assignee %q: calls = %q, want query %q", assignee, c, query)
		}
	}
}

func TestProjectIssuesFailures(t *testing.T) {
	t.Run("gh fails", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "project_item-list", "", "could not resolve to a ProjectV2", 1)
		_, err := New("").ProjectIssues("org", 6, "")
		if !errors.Is(err, ErrCommand) || !strings.Contains(err.Error(), "could not resolve") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("not JSON", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "project_item-list", "<html>", "", 0)
		if _, err := New("").ProjectIssues("org", 6, ""); !errors.Is(err, ErrCommand) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("list cut short", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "project_item-list", `{"totalCount":1500,"items":[{"content":{"type":"Issue","number":1,"repository":"o/r","title":"t","body":""}}]}`, "", 0)
		_, err := New("").ProjectIssues("org", 6, "")
		if !errors.Is(err, ErrCommand) || !strings.Contains(err.Error(), "cut short") {
			t.Fatalf("err = %v, want ErrCommand saying the list was cut short", err)
		}
	})
}

func TestProjectAccess(t *testing.T) {
	header := func(scopes string) string {
		return "HTTP/2.0 200 OK\r\nContent-Type: application/json\r\nX-Oauth-Scopes: " + scopes + "\r\nX-Accepted-Oauth-Scopes: \r\n\r\n{\"login\":\"x\"}"
	}
	tests := []struct {
		name, out string
		write     bool
		missing   bool
	}{
		{"project scope reads", header("gist, project, repo"), false, false},
		{"project scope writes", header("gist, project, repo"), true, false},
		{"read:project reads", header("read:project, repo"), false, false},
		{"read:project cannot write", header("read:project, repo"), true, true},
		{"no project scope", header("admin:public_key, gist, read:org, repo"), false, true},
		{"no project scope, write", header("repo"), true, true},
		{"empty scope list", header(""), false, true},
		{"lower case header name", "HTTP/2.0 200 OK\r\nx-oauth-scopes: project\r\n\r\n{}", true, false},
		{"scope names are whole words", header("not-project, myproject:read"), false, true},
		// A fine-grained token or an app token has no X-OAuth-Scopes header: the
		// scopes cannot be read, so nothing is claimed missing.
		{"no scope header at all", "HTTP/2.0 200 OK\r\nContent-Type: application/json\r\n\r\n{}", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := fakegh.New(t)
			f.On(t, "api_user", tt.out, "", 0)
			err := New("").ProjectAccess(tt.write)
			if tt.missing {
				if !errors.Is(err, ErrMissingScope) {
					t.Fatalf("err = %v, want ErrMissingScope", err)
				}
				if !strings.Contains(err.Error(), "gh auth refresh -s project") {
					t.Errorf("message %q lacks the hint", err)
				}
			} else if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			want := []string{"api", "user", "--include"}
			if c := f.Calls(t); len(c) != 1 || !reflect.DeepEqual(c[0], want) {
				t.Errorf("calls = %q, want %q", c, want)
			}
		})
	}
	t.Run("gh api fails", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "api_user", "", "HTTP 502", 1)
		if err := New("").ProjectAccess(false); !errors.Is(err, ErrCommand) {
			t.Fatalf("err = %v, want ErrCommand", err)
		}
	})
	t.Run("the token is never echoed", func(t *testing.T) {
		f := fakegh.New(t)
		f.On(t, "api_user", "HTTP/2.0 200 OK\r\nX-Oauth-Scopes: repo\r\nAuthorization: token SECRET-TOKEN\r\n\r\n{}", "", 0)
		err := New("").ProjectAccess(false)
		if err == nil || strings.Contains(err.Error(), "SECRET-TOKEN") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestProjectItemAdd(t *testing.T) {
	f := fakegh.New(t)
	if err := New("").ProjectItemAdd("org", 6, "https://github.com/o/r/issues/7"); err != nil {
		t.Fatal(err)
	}
	want := []string{"project", "item-add", "6", "--owner", "org", "--url", "https://github.com/o/r/issues/7"}
	if c := f.Calls(t); len(c) != 1 || !reflect.DeepEqual(c[0], want) {
		t.Errorf("calls = %q, want %q", c, want)
	}
	f.On(t, "project_item-add", "", "denied", 1)
	if err := New("").ProjectItemAdd("org", 6, "u"); !errors.Is(err, ErrCommand) {
		t.Errorf("err = %v, want ErrCommand", err)
	}
}

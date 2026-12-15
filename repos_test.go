package workerkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func intp(n int) *int { return &n }

func TestParseStatus(t *testing.T) {
	cases := []struct {
		name, text string
		state      string
		branch     *string
		ahead, bhd *int
	}{
		{"clean with upstream", "# branch.oid abc\n# branch.head main\n# branch.upstream o/main\n# branch.ab +0 -0\n", "clean", ptr("main"), intp(0), intp(0)},
		{"behind", "# branch.head main\n# branch.ab +0 -3\n", "clean", ptr("main"), intp(0), intp(3)},
		{"dirty", "# branch.head main\n1 .M N... 100644 100644 100644 a b f\n", "dirty", ptr("main"), nil, nil},
		{"untracked is dirty", "# branch.head main\n? new.txt\n", "dirty", ptr("main"), nil, nil},
		{"detached", "# branch.head (detached)\n", "clean", nil, nil, nil},
		{"nothing", "", "clean", nil, nil, nil},
	}
	for _, c := range cases {
		s := ParseStatus(c.text)
		if s.State != c.state || !reflect.DeepEqual(s.Branch, c.branch) || !reflect.DeepEqual(s.Ahead, c.ahead) || !reflect.DeepEqual(s.Behind, c.bhd) {
			t.Errorf("%s: got %+v", c.name, s)
		}
	}
}

func TestTargets(t *testing.T) {
	root := t.TempDir()
	repoIn(t, root)
	for _, d := range []string{"beta", "extras/tool", "extras/deep/more", "tmp/skipped", ".hidden/x", "node_modules/y", "a/b/c/d"} {
		repoIn(t, filepath.Join(root, d))
	}
	os.MkdirAll(filepath.Join(root, "alpha"), 0o755)
	w := &Workspace{Root: root, Entries: ParseList("alpha\n: A.\n\nbeta\n: B.\n\nalpha\n: Again.\n")}
	var warned []error
	got, err := Targets(w, func(err error) { warned = append(warned, err) })
	if err != nil || len(warned) != 0 {
		t.Fatalf("err = %v, warned %v", err, warned)
	}
	// a/b/c/d is four levels down, so it is not searched.
	want := []Target{
		{".", root, "workspace"},
		{"alpha", filepath.Join(root, "alpha"), "project"},
		{"beta", filepath.Join(root, "beta"), "project"},
		{"extras/deep/more", filepath.Join(root, "extras/deep/more"), "unlisted"},
		{"extras/tool", filepath.Join(root, "extras/tool"), "unlisted"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestStatusOfATarget(t *testing.T) {
	root := t.TempDir()
	repoIn(t, filepath.Join(root, "repo"))
	os.MkdirAll(filepath.Join(root, "plain"), 0o755)
	mkfile(t, filepath.Join(root, "repo", "new.txt"), "x")
	for _, c := range []struct {
		name, state string
	}{{"repo", "dirty"}, {"plain", "not-git"}, {"gone", "missing"}} {
		s, err := StatusOf(Target{c.name, filepath.Join(root, c.name), "project"})
		if err != nil || s.State != c.state || s.Name != c.name || s.Kind != "project" {
			t.Errorf("%s: %+v, %v", c.name, s, err)
		}
	}
	// A damaged repository is a data failure.
	mkfile(t, filepath.Join(root, "bad", ".git", "HEAD"), "garbage")
	if _, err := StatusOf(Target{"bad", filepath.Join(root, "bad"), "project"}); AsFailure(err).Code != 65 {
		t.Errorf("damaged: %v", err)
	}
}

func TestCloneURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/r":          "git@github.com:o/r",
		"https://github.com/o/r.git":      "git@github.com:o/r",
		"https://github.com/o/r/":         "git@github.com:o/r",
		"https://codeberg.org/o/r":        "git@codeberg.org:o/r",
		"https://example.org/o/r":         "https://example.org/o/r",
		"ssh://git@example.org/o/r":       "ssh://git@example.org/o/r",
		"git@example.org:o/r":             "git@example.org:o/r",
		"https://gitlab.com/g/sub/r.git/": "git@gitlab.com:g/sub/r",
	} {
		if got, err := CloneURL(in); err != nil || got != want {
			t.Errorf("CloneURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"ext::sh -c x", "file:///etc", "git@host::x", "http://example.org/r", "/local/path", "-oProxy=x"} {
		if _, err := CloneURL(bad); AsFailure(err).Code != 65 {
			t.Errorf("CloneURL(%q) should be refused, err = %v", bad, err)
		}
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// origin makes a bare repository with one commit and a clone of it.
func origin(t *testing.T) (bare, clone string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	bare = filepath.Join(dir, "origin.git")
	seed := filepath.Join(dir, "seed")
	os.MkdirAll(seed, 0o755)
	git(t, dir, "init", "-q", "--bare", "-b", "main", bare)
	git(t, seed, "init", "-q", "-b", "main")
	mkfile(t, filepath.Join(seed, "f.txt"), "one\n")
	git(t, seed, "add", "-A")
	git(t, seed, "commit", "-q", "-m", "one")
	git(t, seed, "push", "-q", bare, "main")
	clone = filepath.Join(dir, "clone")
	git(t, dir, "clone", "-q", bare, clone)
	return bare, clone
}

func TestPull(t *testing.T) {
	bare, clone := origin(t)
	target := Target{"clone", clone, "project"}
	if o, err := Pull(target); err != nil || o.Result != "current" {
		t.Fatalf("nothing new: %+v, %v", o, err)
	}
	// Someone else pushes.
	other := filepath.Join(filepath.Dir(clone), "other")
	git(t, filepath.Dir(clone), "clone", "-q", bare, other)
	mkfile(t, filepath.Join(other, "g.txt"), "two\n")
	git(t, other, "add", "-A")
	git(t, other, "commit", "-q", "-m", "two")
	git(t, other, "push", "-q")
	if o, err := Pull(target); err != nil || o.Result != "updated" {
		t.Fatalf("behind: %+v, %v", o, err)
	}
	if _, err := os.Stat(filepath.Join(clone, "g.txt")); err != nil {
		t.Error("g.txt was not brought in")
	}
	// A local commit and a new upstream one diverge, and are not merged.
	mkfile(t, filepath.Join(clone, "mine.txt"), "mine\n")
	git(t, clone, "add", "-A")
	git(t, clone, "commit", "-q", "-m", "mine")
	mkfile(t, filepath.Join(other, "h.txt"), "three\n")
	git(t, other, "add", "-A")
	git(t, other, "commit", "-q", "-m", "three")
	git(t, other, "push", "-q")
	o, err := Pull(target)
	if err != nil || o.Result != "diverged" || o.Failure == nil || o.Failure.Code != 1 ||
		o.Failure.Message != "diverged from upstream, 1 ahead, 1 behind" {
		t.Errorf("diverged: %+v, %v", o, err)
	}
}

func TestPullWithoutUpstream(t *testing.T) {
	_, clone := origin(t)
	git(t, clone, "checkout", "-q", "-b", "local")
	if o, err := Pull(Target{"clone", clone, "project"}); err != nil || o.Result != "no-upstream" {
		t.Errorf("%+v, %v", o, err)
	}
}

func TestCloneOutcomes(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "present"), 0o755)
	mkfile(t, filepath.Join(root, "afile"), "x")
	w := &Workspace{Root: root}
	url := ptr("https://github.com/o/r")
	cases := []struct {
		name   string
		e      Entry
		named  bool
		result string
		code   int
	}{
		{"present", Entry{Name: "present", URL: url}, true, "present", 0},
		{"no url, listed", Entry{Name: "x"}, false, "no-url", 0},
		{"no url, named", Entry{Name: "x"}, true, "no-url", 1},
	}
	for _, c := range cases {
		o, err := Clone(w, c.e, c.named)
		code := 0
		if o.Failure != nil {
			code = o.Failure.Code
		}
		if err != nil || o.Result != c.result || code != c.code {
			t.Errorf("%s: %+v, %v", c.name, o, err)
		}
	}
	_, err := Clone(w, Entry{Name: "afile", URL: url}, true)
	if f := AsFailure(err); err == nil || f.Code != 65 || !strings.Contains(f.Message, "not a directory") {
		t.Errorf("a file in the way: %v", err)
	}
	_, err = Clone(w, Entry{Name: "odd", URL: ptr("ext::sh -c x")}, true)
	if AsFailure(err).Code != 65 {
		t.Errorf("unsupported URL: %v", err)
	}
}

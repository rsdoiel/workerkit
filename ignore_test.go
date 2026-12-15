package workerkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIgnoreEntry(t *testing.T) {
	for in, want := range map[string]string{
		"tools/x": "/tools/x",
		"w[1]":    `/w\[1]`,
		"a*b?c":   `/a\*b\?c`,
		`a\b`:     `/a\\b`,
		"trail ":  `/trail\ `,
	} {
		if got, err := IgnoreEntry(in); err != nil || got != want {
			t.Errorf("IgnoreEntry(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := IgnoreEntry("a\nb"); AsFailure(err).Code != 65 {
		t.Errorf("line break: %v", err)
	}
}

func repoIn(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	os.MkdirAll(dir, 0o755)
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
}

func TestUnignored(t *testing.T) {
	root := t.TempDir()
	repoIn(t, root)
	repoIn(t, filepath.Join(root, "nested"))
	repoIn(t, filepath.Join(root, "group", "deep"))
	mkfile(t, filepath.Join(root, "marked", ".ignore_this"), "")
	mkfile(t, filepath.Join(root, "plain", "file.txt"), "x")
	mkfile(t, filepath.Join(root, "skipped", "x", ".git", "HEAD"), "")
	mkfile(t, filepath.Join(root, ".gitignore"), "/skipped\n")
	var warned []error
	got, err := Unignored(root, func(err error) { warned = append(warned, err) })
	if err != nil || len(warned) != 0 {
		t.Fatalf("err = %v, warned %v", err, warned)
	}
	want := []Found{{"group/deep", ".git"}, {"marked", ".ignore_this"}, {"nested", ".git"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestUnignoredNeedsARepository(t *testing.T) {
	_, err := Unignored(t.TempDir(), func(error) {})
	if f := AsFailure(err); err == nil || f.Code != 66 || !strings.Contains(f.Message, "not a Git repository") {
		t.Errorf("err = %v", err)
	}
}

func TestAddEntries(t *testing.T) {
	root := t.TempDir()
	if err := AddEntries(root, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); err == nil {
		t.Error("no entries should leave the file alone")
	}
	if err := AddEntries(root, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(filepath.Join(root, ".gitignore")); return string(b) }
	if want := "# added by wk repo ignore\n/a\n"; read() != want {
		t.Errorf("created = %q", read())
	}
	AddEntries(root, []string{"/b"})
	if want := "# added by wk repo ignore\n/a\n\n# added by wk repo ignore\n/b\n"; read() != want {
		t.Errorf("appended = %q", read())
	}
	mkfile(t, filepath.Join(root, ".gitignore"), "unfinished")
	AddEntries(root, []string{"/c"})
	if want := "unfinished\n\n# added by wk repo ignore\n/c\n"; read() != want {
		t.Errorf("unfinished line = %q", read())
	}
}

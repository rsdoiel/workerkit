package workerkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExists(t *testing.T) {
	dir := t.TempDir()
	os.Symlink("nowhere", filepath.Join(dir, "dangling"))
	for path, want := range map[string]bool{dir: true, filepath.Join(dir, "dangling"): true, filepath.Join(dir, "none"): false} {
		if got, err := Exists(path); err != nil || got != want {
			t.Errorf("Exists(%s) = %v, %v", path, got, err)
		}
	}
}

func TestGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	if out, err := Git(dir, []string{"init", "-q"}, ""); err != nil || !out.Success {
		t.Fatalf("init: %+v, %v", out, err)
	}
	out, err := Git(dir, []string{"rev-parse", "--is-inside-work-tree"}, "")
	if err != nil || !out.Success || strings.TrimSpace(out.Stdout) != "true" {
		t.Errorf("rev-parse: %+v, %v", out, err)
	}
	// Failure carries git's own explanation and a code.
	out, err = Git(dir, []string{"show", "nosuchref"}, "")
	if err != nil || out.Success || out.Code == 0 || !strings.HasPrefix(out.Reason, "fatal:") {
		t.Errorf("show: %+v, %v", out, err)
	}
	// Input reaches standard input.
	out, _ = Git(dir, []string{"hash-object", "--stdin"}, "hello\n")
	if !out.Success || len(strings.TrimSpace(out.Stdout)) != 40 {
		t.Errorf("hash-object: %+v", out)
	}
}

func TestGitNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := Git(t.TempDir(), []string{"status"}, "")
	if f := AsFailure(err); err == nil || f.Code != 69 {
		t.Errorf("err = %v", err)
	}
}

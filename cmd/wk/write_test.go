// write_test.go runs wk under a file size limit, so that it dies partway
// through a write, and checks that no file is left cut short. It also checks
// what replacing a file must not change. Set WK_BIN to test another program.
package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// big is larger than the limit, whether the shell counts it in 512 or 1024
// byte blocks.
var big = strings.Repeat("x", 8*1024*1024)

const limit = 4096

type lab struct {
	t    *testing.T
	root string
	bin  string
}

// workspace makes a workspace with stand-ins for cmt, go and kb on PATH.
func workspace(t *testing.T) *lab {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	for _, tool := range []string{"cmt", "go", "kb"} {
		target, _ := filepath.Abs(filepath.Join(data, "tools", tool))
		if err := os.Symlink(target, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	l := &lab{t, root, bin}
	l.put("Experiments.md", "# Experiments\n\n## Tools\n")
	l.put("license.txt", "LICENSE TEXT\n")
	doc, _ := json.Marshal(map[string]any{
		"modulePrefix":    "example.com/me/",
		"copyrightHolder": "A. Author",
		"author":          []map[string]string{{"type": "Person", "givenName": "A.", "familyName": "Author"}},
		"license":         "https://example.org/license.txt",
		"licenseFile":     "license.txt",
		"section":         "Tools",
	})
	l.put("wk.json", string(doc))
	return l
}

func (l *lab) put(path, text string) {
	l.t.Helper()
	write(l.t, l.root, map[string]string{path: text})
}

func (l *lab) read(path string) string {
	l.t.Helper()
	b, err := os.ReadFile(filepath.Join(l.root, path))
	if err != nil {
		l.t.Fatal(err)
	}
	return string(b)
}

// wk runs wk, under the file size limit when limited, and returns its exit code.
func (l *lab) wk(limited bool, args ...string) int {
	l.t.Helper()
	script := `exec "$@"`
	if limited {
		script = "ulimit -f " + "4096" + `; exec "$@"`
	}
	abs, _ := filepath.Abs(wkBin)
	cmd := exec.Command("/bin/sh", append([]string{"-c", script, "sh", abs}, args...)...)
	cmd.Dir = l.root
	cmd.Env = []string{
		"PATH=" + l.bin + ":" + os.Getenv("PATH"),
		"WK_CALLS=" + filepath.Join(l.bin, "calls"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"USER=t",
	}
	err := cmd.Run()
	if err == nil {
		return 0
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		l.t.Fatal(err)
	}
	return exit.ExitCode()
}

// nested makes the workspace a repository holding another.
func (l *lab) nested() {
	l.t.Helper()
	for _, dir := range []string{".", "inner"} {
		path := filepath.Join(l.root, dir)
		os.MkdirAll(path, 0o755)
		if out, err := exec.Command("git", "-C", path, "init", "-q").CombinedOutput(); err != nil {
			l.t.Fatalf("git init: %v %s", err, out)
		}
	}
}

// unchanged runs wk under the limit and checks that a file too large to be
// rewritten within it is as it was.
func (l *lab) unchanged(path string, args ...string) {
	l.t.Helper()
	before := l.read(path)
	// A signal that killed wk would give -1: it must fail with an error of its own.
	if code := l.wk(true, args...); code <= 0 {
		l.t.Errorf("wk should have failed with an error, exit code %d", code)
	}
	if after := l.read(path); after != before {
		l.t.Errorf("%s changed (length %d, was %d)", path, len(after), len(before))
	}
}

var create = []string{"project", "create", "frob", "go", "module", "--description", "Frobs."}

func skipUnless(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if !ported[k] {
			t.Skipf("%s is not ported yet", k)
		}
	}
}

func TestNewFileCutShortIsNotLeft(t *testing.T) {
	skipUnless(t, "project create")
	l := workspace(t)
	l.put("license.txt", big)
	if l.wk(true, create...) == 0 {
		t.Error("wk should have failed")
	}
	if _, err := os.Lstat(filepath.Join(l.root, "frob/LICENSE")); err == nil {
		t.Error("frob/LICENSE is there")
	}
	if code := l.wk(false, create...); code != 0 {
		t.Fatalf("rerun exited %d", code)
	}
	if l.read("frob/LICENSE") != big {
		t.Error("frob/LICENSE is not whole")
	}
}

func TestProjectListSurvivesACutShortWrite(t *testing.T) {
	skipUnless(t, "project create")
	l := workspace(t)
	l.put("Experiments.md", "# Experiments\n\n"+big+"\n\n## Tools\n")
	l.unchanged("Experiments.md", create...)
}

func TestRecordsIndexSurvivesACutShortWrite(t *testing.T) {
	skipUnless(t, "project create")
	l := workspace(t)
	l.put("agents/projects/index.md", "# Index\n\n"+big+"\n")
	l.unchanged("agents/projects/index.md", create...)
}

func TestGitignoreSurvivesACutShortWrite(t *testing.T) {
	skipUnless(t, "repo ignore")
	l := workspace(t)
	l.nested()
	l.put(".gitignore", "# "+big+"\n")
	l.unchanged(".gitignore", "repo", "ignore", "--write")
}

func TestCodemetaSurvivesACutShortWrite(t *testing.T) {
	skipUnless(t, "codemeta sync")
	l := workspace(t)
	l.put("Experiments.md", "# Experiments\n\n## Tools\n\nfrob\n: F.\n")
	l.put("frob/go.mod", "module example.com/me/frob\n\ngo 1.24\n")
	doc, _ := json.Marshal(map[string]any{
		"name":                 "frob",
		"description":          big,
		"programmingLanguage":  []string{"Go >= 1.20"},
		"softwareRequirements": []string{"Go >= 1.20"},
	})
	l.put("frob/codemeta.json", string(doc))
	l.unchanged("frob/codemeta.json", "codemeta", "sync", "--write")
}

func TestHandoffCutShortIsNotLeft(t *testing.T) {
	skipUnless(t, "handoff new")
	l := workspace(t)
	dir := "agents/hand-off"
	l.put(dir+"/old.md", "---\n---\n\n## State Recap\n\n"+big+"\n")
	if err := os.Symlink("hand-off/old.md", filepath.Join(l.root, "agents/STATE.md")); err != nil {
		t.Fatal(err)
	}
	if l.wk(true, "handoff", "new", "next", "workspace") == 0 {
		t.Error("wk should have failed")
	}
	entries, _ := os.ReadDir(filepath.Join(l.root, dir))
	var left []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") {
			left = append(left, e.Name())
		}
	}
	if len(left) != 1 || left[0] != "old.md" {
		t.Errorf("left = %v", left)
	}
}

func TestReplacedFileKeepsItsLinkAndMode(t *testing.T) {
	skipUnless(t, "repo ignore")
	l := workspace(t)
	l.nested()
	l.put("settings/ignore", "# kept\n")
	os.Chmod(filepath.Join(l.root, "settings/ignore"), 0o600)
	if err := os.Symlink("settings/ignore", filepath.Join(l.root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if code := l.wk(false, "repo", "ignore", "--write"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if target, _ := os.Readlink(filepath.Join(l.root, ".gitignore")); target != "settings/ignore" {
		t.Errorf("link points at %q", target)
	}
	if !strings.Contains(l.read("settings/ignore"), "/inner\n") {
		t.Error("the target lacks /inner")
	}
	if info, _ := os.Stat(filepath.Join(l.root, "settings/ignore")); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
}

func TestReadOnlyFileIsNotReplaced(t *testing.T) {
	skipUnless(t, "repo ignore")
	l := workspace(t)
	l.nested()
	l.put(".gitignore", "# kept\n")
	os.Chmod(filepath.Join(l.root, ".gitignore"), 0o400)
	if code := l.wk(false, "repo", "ignore", "--write"); code != 77 {
		t.Errorf("exit %d, want 77", code)
	}
	if l.read(".gitignore") != "# kept\n" {
		t.Error(".gitignore changed")
	}
}

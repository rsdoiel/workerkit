// create_test.go builds and tests a project made by wk with the real go and
// cmt, so that a template cannot rot unnoticed. kb is a stand-in.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// realTools runs a program of the real toolchain and returns its output.
func realTools(t *testing.T, cwd string, env []string, program string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); ok {
		return string(out), exit.ExitCode()
	}
	if err != nil {
		t.Fatalf("%s: %v", program, err)
	}
	return string(out), 0
}

func mustRun(t *testing.T, cwd string, env []string, program string, args ...string) string {
	t.Helper()
	out, code := realTools(t, cwd, env, program, args...)
	if code != 0 {
		t.Fatalf("%s %s: exit %d\n%s", program, strings.Join(args, " "), code, out)
	}
	return out
}

// created makes a project with wk and the real tools, then hands over.
func created(t *testing.T, kind string, then func(project string, goEnv []string)) {
	t.Helper()
	for _, tool := range []string{"go", "cmt", "gofmt"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	l := workspace(t)
	kb, _ := filepath.Abs(filepath.Join(data, "tools", "kb"))
	bin := t.TempDir()
	if err := os.Symlink(kb, filepath.Join(bin, "kb")); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(wkBin)
	env := []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "WK_CALLS=" + filepath.Join(bin, "calls"), "USER=t"}
	mustRun(t, l.root, env, abs, "project", "create", "frob", "go", kind,
		"--description", `Frobs "things" {fast}.`)
	then(filepath.Join(l.root, "frob"), []string{"GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOWORK=off"})
}

// checked vets, tests and format-checks a created project.
func checked(t *testing.T, project string, goEnv []string, files ...string) {
	t.Helper()
	mustRun(t, project, goEnv, "go", "vet", "./...")
	mustRun(t, project, goEnv, "go", "test", "./...")
	// version.go is written by cmt, which does not format it.
	if out := mustRun(t, project, nil, "gofmt", append([]string{"-l"}, files...)...); out != "" {
		t.Errorf("gofmt -l:\n%s", out)
	}
}

func TestCreatedModuleVetsTestsAndIsFormatted(t *testing.T) {
	created(t, "module", func(project string, goEnv []string) {
		checked(t, project, goEnv, "frob.go", "frob_test.go")
	})
}

func TestCreatedProgramBuildsRunsAndPassesItsTests(t *testing.T) {
	created(t, "cli", func(project string, goEnv []string) {
		checked(t, project, goEnv, "frob.go", "frob_test.go", "cmd", "internal")
		mustRun(t, project, goEnv, "go", "build", "-o", "bin/frob", "./cmd/frob")
		frob := filepath.Join(project, "bin", "frob")
		if out := mustRun(t, project, nil, frob, "--version"); !strings.Contains(out, "frob 0.0.0") {
			t.Errorf("--version: %q", out)
		}
		if out := mustRun(t, project, nil, frob, "--help"); !strings.Contains(out, `Frobs "things" {fast}.`) {
			t.Errorf("--help: %q", out)
		}
		if out := mustRun(t, project, nil, frob, "-l"); !strings.Contains(out, "LICENSE TEXT") {
			t.Errorf("-l: %q", out)
		}
		cmd := exec.Command(frob, "--bogus")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		err := cmd.Run()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 2 {
			t.Errorf("--bogus: %v", err)
		}
		if stderr.String() != "frob: unknown option --bogus\n" {
			t.Errorf("--bogus stderr: %q", stderr.String())
		}
	})
}

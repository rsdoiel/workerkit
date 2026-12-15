// wk_test.go runs the command line cases in testdata/cases.json against a
// built wk. The cases are data, shared with the TypeScript prototype this
// program replaces. Set WK_BIN to test another executable.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type testCase struct {
	Name           string             `json:"name"`
	Workspace      string             `json:"workspace"`
	Cwd            string             `json:"cwd"`
	Args           []string           `json:"args"`
	Exit           int                `json:"exit"`
	Stdout         string             `json:"stdout"`
	JSON           string             `json:"json"`
	StdoutIncludes []string           `json:"stdoutIncludes"`
	StderrIncludes []string           `json:"stderrIncludes"`
	StderrExcludes []string           `json:"stderrExcludes"`
	Commit         map[string]*string `json:"commit"`
	Git            [][]string         `json:"git"`
	Failing        []string           `json:"failing"`
	Changed        map[string]string  `json:"changed"`
	Setup          map[string]string  `json:"setup"`
	SetupLinks     map[string]string  `json:"setupLinks"`
	Env            map[string]string  `json:"env"`
	Links          map[string]string  `json:"links"`
	Absent         []string           `json:"absent"`
	First          *firstRun          `json:"first"`
	Origins        map[string]string  `json:"origins"`
	Tools          []string           `json:"tools"`
	Created        string             `json:"created"`
	Calls          []string           `json:"calls"`
	Branches       map[string]string  `json:"branches"`
}

type firstRun struct {
	Exit           int               `json:"exit"`
	Stdout         string            `json:"stdout"`
	StderrIncludes []string          `json:"stderrIncludes"`
	Remove         []string          `json:"remove"`
	Write          map[string]string `json:"write"`
}

type repo struct {
	Dir    string            `json:"dir"`
	Steps  [][]string        `json:"steps"`
	Before map[string]string `json:"before"`
	After  map[string]string `json:"after"`
}

// ported lists the commands the Go program carries out so far, as "noun verb".
// A case that uses another command is skipped until its phase of the port is
// done.
var ported = map[string]bool{
	"project list": true, "project show": true,
	"repo status": true, "repo clone": true, "repo pull": true, "repo ignore": true,
	"deps check": true, "codemeta sync": true, "release order": true, "release check": true,
}

// plain lists the first words of the cases that need no workspace command: ""
// stands for a case that names none, such as --version.
var plain = map[string]bool{"": true, "help": true, "version": true, "license": true}

var wkBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "wk-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	wkBin = os.Getenv("WK_BIN")
	if wkBin == "" {
		wkBin = filepath.Join(dir, "wk")
		out, err := exec.Command("go", "build", "-o", wkBin, ".").CombinedOutput()
		if err != nil {
			fmt.Fprintf(os.Stderr, "build failed: %v\n%s", err, out)
			os.RemoveAll(dir)
			os.Exit(1)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var data = filepath.Join("..", "..", "testdata")

func readData(t *testing.T, name string, into any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(data, name))
	if err != nil {
		t.Fatal(err)
	}
	if into == nil {
		return
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func readText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(data, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var gitEnv = []string{
	"GIT_CONFIG_GLOBAL=/dev/null",
	"GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=t",
	"GIT_AUTHOR_EMAIL=t@example.org",
	"GIT_COMMITTER_NAME=t",
	"GIT_COMMITTER_EMAIL=t@example.org",
}

/** gitHosts sends the URLs of the hosting services to bare repositories under
 * .remotes in the test workspace. Only local transport is allowed, so a test
 * can never reach the network. */
func gitHosts(root string) []string {
	hosts := []string{"git@github.com:", "git@codeberg.org:", "https://github.com/"}
	env := []string{
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_SSH_COMMAND=false",
		fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(hosts)),
	}
	for i, host := range hosts {
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=url.%s/.insteadOf", i, filepath.Join(root, ".remotes")),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, host))
	}
	return env
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func link(t *testing.T, dir string, links map[string]string) {
	t.Helper()
	for name, target := range links {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		dest := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, b, info.Mode().Perm())
	})
	if err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), gitEnv...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

/** fill replaces the values in expected files that depend on the day. */
func fill(text string) string {
	now := time.Now()
	today := now.Format("2006-01-02")
	return strings.NewReplacer(
		"{today}", today,
		"{ymd}", now.Format("20060102"),
		"{year}", now.Format("2006"),
	).Replace(text)
}

func filled(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[fill(k)] = fill(v)
	}
	return out
}

func inGit(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".git" {
			return true
		}
	}
	return false
}

// snapshot maps every file outside .git directories to its contents.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if inGit(path) || d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		files[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// linksIn maps every symbolic link outside .git directories to its target.
func linksIn(t *testing.T, root string) map[string]string {
	t.Helper()
	links := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if inGit(path) || d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		links[rel] = target
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return links
}

func expectedFiles(t *testing.T, c testCase) map[string]string {
	t.Helper()
	files := filled(c.Changed)
	if c.Created != "" {
		tree := filepath.Join(data, "expected", c.Created)
		err := filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(tree, path)
			if strings.HasSuffix(rel, "_gitignore") {
				rel = strings.TrimSuffix(rel, "_gitignore") + ".gitignore"
			}
			b, err := os.ReadFile(path)
			files[rel] = fill(string(b))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// onPath builds a directory holding only the named programs.
func onPath(t *testing.T, dir string, tools []string) string {
	t.Helper()
	for _, tool := range tools {
		target := filepath.Join(data, "tools", tool)
		if tool == "git" {
			p, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			target = p
		}
		abs, err := filepath.Abs(target)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(abs, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func merge(maps ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func setUp(t *testing.T, root, workspace string, linked map[string]map[string]string, repos map[string][]repo) {
	t.Helper()
	copyTree(t, filepath.Join(data, workspace), root)
	link(t, root, linked[workspace])
	for _, r := range repos[workspace] {
		dir := filepath.Join(root, r.Dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, filled(r.Before))
		for _, args := range r.Steps {
			git(t, dir, args...)
		}
		write(t, dir, filled(r.After))
	}
}

// commit changes files in the workspace's repositories, then commits and
// pushes each repository touched. The first part of a path is the repository.
func commit(t *testing.T, root string, files map[string]*string) {
	t.Helper()
	touched := map[string]bool{}
	for name, text := range files {
		if text == nil {
			if err := os.Remove(filepath.Join(root, name)); err != nil {
				t.Fatal(err)
			}
		} else {
			write(t, root, filled(map[string]string{name: *text}))
		}
		touched[strings.SplitN(name, "/", 2)[0]] = true
	}
	for repo := range touched {
		dir := filepath.Join(root, repo)
		git(t, dir, "add", "-A")
		git(t, dir, "commit", "-q", "-m", "case")
		git(t, dir, "push", "-q", "origin", "main")
	}
}

// commandOf names the command a case runs: its first two words that are not
// options, joined by a space.
func commandOf(args []string) string {
	var words []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			words = append(words, a)
		}
	}
	if len(words) > 2 {
		words = words[:2]
	}
	return strings.Join(words, " ")
}

type outcome struct {
	code           int
	stdout, stderr string
}

func TestCases(t *testing.T) {
	var cases []testCase
	readData(t, "cases.json", &cases)
	var repos map[string][]repo
	readData(t, "git.json", &repos)
	var linked map[string]map[string]string
	readData(t, "links.json", &linked)

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			command := commandOf(c.Args)
			noun, _, _ := strings.Cut(command, " ")
			// WK_ALL runs every case, to check this harness against the
			// TypeScript prototype's executable.
			if os.Getenv("WK_ALL") == "" && !plain[noun] && !ported[command] {
				t.Skipf("%q is not ported yet", command)
			}
			runCase(t, c, repos, linked)
		})
	}
}

func runCase(t *testing.T, c testCase, repos map[string][]repo, linked map[string]map[string]string) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	aside := t.TempDir()
	log := filepath.Join(aside, "calls")

	setUp(t, root, c.Workspace, linked, repos)
	commit(t, root, c.Commit)
	for _, args := range c.Git {
		git(t, filepath.Join(root, args[0]), args[1:]...)
	}
	write(t, root, filled(c.Setup))
	link(t, root, filled(c.SetupLinks))
	before := snapshot(t, root)
	linksBefore := linksIn(t, root)

	env := append(os.Environ(), gitEnv...)
	env = append(env, gitHosts(root)...)
	env = append(env, "WK_CALLS="+log, "USER=t")
	for k, v := range c.Env {
		env = append(env, k+"="+v)
	}
	if c.Tools != nil {
		bin := filepath.Join(aside, "bin")
		if err := os.Mkdir(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		env = append(env, "PATH="+onPath(t, bin, c.Tools))
	}
	bin, err := filepath.Abs(wkBin)
	if err != nil {
		t.Fatal(err)
	}
	run := func() outcome {
		cmd := exec.Command(bin, c.Args...)
		cmd.Dir = filepath.Join(root, c.Cwd)
		cmd.Env = env
		var out, errs bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errs
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		return outcome{code, out.String(), errs.String()}
	}

	if c.First != nil {
		failed := run()
		if failed.code != c.First.Exit {
			t.Fatalf("first exit code = %d, want %d; stderr: %s", failed.code, c.First.Exit, failed.stderr)
		}
		if want := fill(readText(t, filepath.Join("expected", c.First.Stdout))); failed.stdout != want {
			t.Errorf("first stdout:\n%s\nwant:\n%s", failed.stdout, want)
		}
		for _, s := range c.First.StderrIncludes {
			if !strings.Contains(failed.stderr, s) {
				t.Errorf("first stderr lacks %q: %s", s, failed.stderr)
			}
		}
		for _, path := range c.First.Remove {
			if err := os.Remove(filepath.Join(root, path)); err != nil {
				t.Fatal(err)
			}
			delete(before, path)
			delete(linksBefore, path)
		}
		write(t, root, c.First.Write)
	}

	got := run()
	if got.code != c.Exit {
		t.Fatalf("exit code = %d, want %d; stderr: %s", got.code, c.Exit, got.stderr)
	}
	if c.Stdout != "" {
		if want := fill(readText(t, filepath.Join("expected", c.Stdout))); got.stdout != want {
			t.Errorf("stdout:\n%s\nwant:\n%s", got.stdout, want)
		}
	}
	if c.JSON != "" {
		var have, want any
		if err := json.Unmarshal([]byte(got.stdout), &have); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, got.stdout)
		}
		if err := json.Unmarshal([]byte(fill(readText(t, filepath.Join("expected", c.JSON)))), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(have, want) {
			t.Errorf("JSON:\n%s\nwant:\n%v", got.stdout, want)
		}
	}
	for _, s := range c.StdoutIncludes {
		if !strings.Contains(got.stdout, s) {
			t.Errorf("stdout lacks %q: %s", s, got.stdout)
		}
	}
	for _, s := range c.StderrIncludes {
		if !strings.Contains(got.stderr, s) {
			t.Errorf("stderr lacks %q: %s", s, got.stderr)
		}
	}
	for _, s := range c.StderrExcludes {
		if strings.Contains(got.stderr, s) {
			t.Errorf("stderr has %q: %s", s, got.stderr)
		}
	}
	if c.Failing != nil {
		first := []string{}
		for _, l := range strings.Split(got.stdout, "\n") {
			if l != "" {
				first = append(first, strings.SplitN(l, "\t", 2)[0])
			}
		}
		if !reflect.DeepEqual(first, c.Failing) {
			t.Errorf("failing checks = %v, want %v; stderr: %s", first, c.Failing, got.stderr)
		}
	}
	var firstWrite map[string]string
	if c.First != nil {
		firstWrite = c.First.Write
	}
	if want := merge(before, expectedFiles(t, c), firstWrite); !reflect.DeepEqual(snapshot(t, root), want) {
		t.Errorf("files after wk differ:\n%s", diffMaps(want, snapshot(t, root)))
	}
	if want := merge(linksBefore, filled(c.Links)); !reflect.DeepEqual(linksIn(t, root), want) {
		t.Errorf("links after wk = %v, want %v", linksIn(t, root), want)
	}
	for _, path := range c.Absent {
		if _, err := os.Lstat(filepath.Join(root, fill(path))); err == nil {
			t.Errorf("%s exists", path)
		}
	}
	for dir, url := range c.Origins {
		cmd := exec.Command("git", "config", "--local", "remote.origin.url")
		cmd.Dir = filepath.Join(root, dir)
		cmd.Env = append(os.Environ(), gitEnv...)
		out, _ := cmd.Output()
		if strings.TrimSpace(string(out)) != url {
			t.Errorf("origin of %s = %q, want %q", dir, out, url)
		}
	}
	if c.Calls != nil {
		made, _ := os.ReadFile(log)
		calls := []string{}
		for _, l := range strings.Split(string(made), "\n") {
			if l != "" {
				calls = append(calls, strings.Replace(l, root, ".", 1))
			}
		}
		if !reflect.DeepEqual(calls, c.Calls) {
			t.Errorf("programs run = %v, want %v", calls, c.Calls)
		}
	}
	for dir, branch := range c.Branches {
		cmd := exec.Command("git", "symbolic-ref", "--short", "HEAD")
		cmd.Dir = filepath.Join(root, dir)
		cmd.Env = append(os.Environ(), gitEnv...)
		out, _ := cmd.Output()
		if strings.TrimSpace(string(out)) != branch {
			t.Errorf("branch of %s = %q, want %q", dir, out, branch)
		}
	}
}

func diffMaps(want, got map[string]string) string {
	var b strings.Builder
	for k, w := range want {
		if g, ok := got[k]; !ok {
			fmt.Fprintf(&b, "missing %s\n", k)
		} else if g != w {
			fmt.Fprintf(&b, "%s:\n--- got\n%s\n--- want\n%s\n", k, g, w)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			fmt.Fprintf(&b, "unexpected %s\n", k)
		}
	}
	return b.String()
}

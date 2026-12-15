package workerkit

// These tests check the files a release is built and installed from. No test
// reaches the network: curl and gh are stand-ins, and origin is a bare
// repository on disk. installer.ps1 and release.ps1 are not tested here.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var scriptGitEnv = []string{
	"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org",
	"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org",
}

// runIn runs a program and returns its exit code and its output, both streams.
func runIn(t *testing.T, program string, args []string, cwd string, env []string, input string) (int, string) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = cwd
	cmd.Env = append(append(os.Environ(), scriptGitEnv...), env...)
	cmd.Stdin = strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	code := 0
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	return code, out.String()
}

func must(t *testing.T, program string, args []string, cwd string) string {
	t.Helper()
	code, out := runIn(t, program, args, cwd, nil, "")
	if code != 0 {
		t.Fatalf("%s %v: %s", program, args, out)
	}
	return strings.TrimSpace(out)
}

func put(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func there(path string) bool { _, err := os.Stat(path); return err == nil }

func needTools(t *testing.T, tools ...string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell scripts")
	}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

func projectVersion(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("codemeta.json")
	if err != nil {
		t.Fatal(err)
	}
	var meta struct{ Version string }
	if err := json.Unmarshal(b, &meta); err != nil {
		t.Fatal(err)
	}
	return meta.Version
}

// curlStandIn serves the files of $SERVED by name, and fails as "curl -f"
// does for the others. Without -f it writes what a server says of a missing
// file.
const curlStandIn = `#!/bin/sh
fail=no out= url=
while [ $# -gt 0 ]; do
  case "$1" in
  -o) out=$2; shift ;;
  -*o) case "$1" in *f*) fail=yes ;; esac; out=$2; shift ;;
  -*) case "$1" in *f*) fail=yes ;; esac ;;
  *) url=$1 ;;
  esac
  shift
done
file="$SERVED/${url##*/}"
if [ -f "$file" ]; then cp "$file" "$out"; exit 0; fi
[ $fail = yes ] && exit 22
echo "Not Found" >"$out"
`

type install struct {
	t                 *testing.T
	home, served, zip string
	sums              string
	run               func() (int, string)
}

// installing sets up a home, an archive of a pretend wk and its checksums.
func installing(t *testing.T) *install {
	needTools(t, "zip", "sha256sum", "uname")
	dir := t.TempDir()
	home, served, content := filepath.Join(dir, "home"), filepath.Join(dir, "served"), filepath.Join(dir, "content")
	put(t, filepath.Join(dir, "bin", "curl"), curlStandIn, 0o755)
	put(t, filepath.Join(content, "bin", "wk"), "#!/bin/sh\necho wk\n", 0o755)
	put(t, filepath.Join(content, "man", "man1", "wk.1"), ".TH wk 1\n", 0o644)
	put(t, filepath.Join(content, "README.md"), "# wk\n", 0o644)
	os.Mkdir(home, 0o755)
	os.Mkdir(served, 0o755)
	osName := "Linux"
	if runtime.GOOS == "darwin" {
		osName = "macOS"
	}
	version := projectVersion(t)
	zip := "workerkit-v" + version + "-" + osName + "-" + must(t, "uname", []string{"-m"}, dir) + ".zip"
	must(t, "zip", []string{"-qr", filepath.Join(served, zip), "."}, content)
	sums := "workerkit-v" + version + "-checksums.txt"
	put(t, filepath.Join(served, sums), must(t, "sha256sum", []string{zip}, served)+"\n", 0o644)
	abs, _ := filepath.Abs("installer.sh")
	i := &install{t: t, home: home, served: served, zip: zip, sums: sums}
	i.run = func() (int, string) {
		return runIn(t, "/bin/sh", []string{abs}, dir,
			[]string{"HOME=" + home, "SERVED=" + served, "PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}, "")
	}
	return i
}

func TestInstallerInstallsTheProgramAndItsPages(t *testing.T) {
	i := installing(t)
	code, out := i.run()
	if code != 0 || !strings.Contains(out, "Checksum verified") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !there(filepath.Join(i.home, "bin", "wk")) || !there(filepath.Join(i.home, "man", "man1", "wk.1")) {
		t.Error("the program or its page is not there")
	}
}

func TestInstallerRunsAgainOverAnInstallation(t *testing.T) {
	i := installing(t)
	i.run()
	if code, out := i.run(); code != 0 {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestInstallerKeepsAnArchiveItCannotDownload(t *testing.T) {
	i := installing(t)
	downloads := filepath.Join(i.home, "Downloads")
	os.Mkdir(downloads, 0o755)
	os.Rename(filepath.Join(i.served, i.zip), filepath.Join(downloads, i.zip))
	if code, out := i.run(); code != 0 || !there(filepath.Join(i.home, "bin", "wk")) {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestInstallerFailsWhenThereIsNoArchive(t *testing.T) {
	i := installing(t)
	os.Remove(filepath.Join(i.served, i.zip))
	code, out := i.run()
	if code == 0 {
		t.Errorf("should fail: %s", out)
	}
	if there(filepath.Join(i.home, "Downloads", i.zip)) || there(filepath.Join(i.home, "bin", "wk")) {
		t.Error("left a download or installed something")
	}
}

func TestInstallerRefusesAWrongChecksum(t *testing.T) {
	i := installing(t)
	put(t, filepath.Join(i.served, i.sums), strings.Repeat("0", 64)+"  "+i.zip+"\n", 0o644)
	code, out := i.run()
	if code == 0 || there(filepath.Join(i.home, "bin", "wk")) {
		t.Errorf("installed anyway (exit %d): %s", code, out)
	}
}

func TestMakeInstallersPutsTheVersionInBothInstallers(t *testing.T) {
	needTools(t, "make", "sed")
	dir := t.TempDir()
	for _, f := range []string{"Makefile", "installer.sh", "installer.ps1"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(dir, f), string(b), 0o644)
	}
	put(t, filepath.Join(dir, "codemeta.json"), "{\n  \"version\": \"9.8.7\"\n}\n", 0o644)
	must(t, "make", []string{"installers"}, dir)
	// The expression wk release check reads an installer's version with.
	re := regexp.MustCompile(`VERSION *= *"([^"]*)"`)
	for _, f := range []string{"installer.sh", "installer.ps1"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		if m := re.FindSubmatch(b); m == nil || string(m[1]) != "9.8.7" {
			t.Errorf("%s: version not set: %v", f, m)
		}
		if n := strings.Count(string(b), "9.8.7"); n != 1 {
			t.Errorf("%s: version in %d places, want one", f, n)
		}
	}
}

func TestNothingInTheMakefileCommitsTagsOrPushes(t *testing.T) {
	b, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`git +(commit|push|tag|add)|gh +release`).Match(b) {
		t.Error("it does")
	}
}

const ghStandIn = `#!/bin/sh
echo "gh $*" >>"$CALLS"
[ "$1 $2" = "release view" ] && exit 1
exit 0
`

type releasing struct {
	t       *testing.T
	repo    string
	log     string
	release func(args []string, answer string) (int, string)
}

func (r *releasing) head() string { return must(r.t, "git", []string{"rev-parse", "HEAD"}, r.repo) }
func (r *releasing) calls() string {
	b, _ := os.ReadFile(r.log)
	return string(b)
}

// releasing sets up a pushed repository with two archives in dist.
func releasingIn(t *testing.T) *releasing {
	needTools(t, "bash", "git")
	dir := t.TempDir()
	repo, origin := filepath.Join(dir, "workerkit"), filepath.Join(dir, "origin.git")
	put(t, filepath.Join(dir, "bin", "gh"), ghStandIn, 0o755)
	put(t, filepath.Join(repo, "codemeta.json"), "{ \"version\": \"0.0.1\", \"releaseNotes\": \"Notes.\" }\n", 0o644)
	put(t, filepath.Join(repo, ".gitignore"), "/dist\n*.tmp\n", 0o644)
	script, err := os.ReadFile("release.bash")
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(repo, "release.bash"), string(script), 0o755)
	must(t, "git", []string{"init", "-q", "--bare", "-b", "main", origin}, dir)
	must(t, "git", []string{"init", "-q", "-b", "main"}, repo)
	must(t, "git", []string{"add", "-A"}, repo)
	must(t, "git", []string{"commit", "-q", "-m", "one"}, repo)
	must(t, "git", []string{"remote", "add", "origin", origin}, repo)
	must(t, "git", []string{"push", "-q", "origin", "main"}, repo)
	for _, name := range []string{"a", "b"} {
		put(t, filepath.Join(repo, "dist", "workerkit-v0.0.1-"+name+".zip"), name, 0o644)
	}
	r := &releasing{t: t, repo: repo, log: filepath.Join(dir, "calls")}
	r.release = func(args []string, answer string) (int, string) {
		return runIn(t, "bash", append([]string{"release.bash"}, args...), repo,
			[]string{"CALLS=" + r.log, "PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}, answer)
	}
	return r
}

var changedByGh = regexp.MustCompile(`gh release (create|upload|edit)`)

func TestReleaseBashDraftsAReleaseOfHead(t *testing.T) {
	r := releasingIn(t)
	head := r.head()
	if code, out := r.release(nil, "y\n"); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	calls := r.calls()
	for _, want := range []string{"gh release create v0.0.1 --draft", "--target " + head,
		"dist/workerkit-v0.0.1-a.zip", "dist/workerkit-v0.0.1-b.zip", "dist/workerkit-v0.0.1-checksums.txt"} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls lack %q:\n%s", want, calls)
		}
	}
	if r.head() != head {
		t.Error("it committed")
	}
}

func TestReleaseBashDoesNothingUnlessToldY(t *testing.T) {
	r := releasingIn(t)
	if code, out := r.release(nil, "\n"); code != 0 || changedByGh.MatchString(r.calls()) {
		t.Errorf("exit %d: %s\n%s", code, out, r.calls())
	}
}

func TestReleaseBashDryRunChangesNothing(t *testing.T) {
	r := releasingIn(t)
	if code, out := r.release([]string{"--dry-run"}, "y\n"); code != 0 || changedByGh.MatchString(r.calls()) {
		t.Errorf("exit %d: %s\n%s", code, out, r.calls())
	}
}

func TestReleaseBashRefusesACommitThatIsNotPushed(t *testing.T) {
	r := releasingIn(t)
	must(t, "git", []string{"commit", "-q", "--allow-empty", "-m", "two"}, r.repo)
	if code, out := r.release(nil, "y\n"); code == 0 || changedByGh.MatchString(r.calls()) {
		t.Errorf("exit %d: %s\n%s", code, out, r.calls())
	}
}

func TestReleaseBashRefusesUncommittedChanges(t *testing.T) {
	r := releasingIn(t)
	put(t, filepath.Join(r.repo, ".gitignore"), "/dist\n*.tmp\n/x\n", 0o644)
	if code, out := r.release(nil, "y\n"); code == 0 || changedByGh.MatchString(r.calls()) {
		t.Errorf("exit %d: %s\n%s", code, out, r.calls())
	}
}

func TestReleaseBashFailsWhenGhDoes(t *testing.T) {
	r := releasingIn(t)
	put(t, filepath.Join(filepath.Dir(r.repo), "bin", "gh"), "#!/bin/sh\nexit 1\n", 0o755)
	if code, out := r.release(nil, "y\n"); code == 0 {
		t.Errorf("should fail: %s", out)
	}
}

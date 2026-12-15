package workerkit

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

/** Exists reports whether anything, even a dangling link, is at path.
 *
 * Parameters:
 *   path (string) — the path to test
 *
 * Returns:
 *   bool — true when something is there
 *   error — anything but "not there"
 *
 * Example:
 *   ok, err := workerkit.Exists("/tmp") // true, nil
 */
func Exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

/** GitResult is how a git command ended.
 *
 * Fields:
 *   Success (bool) — git exited with 0
 *   Code (int) — its exit code
 *   Stdout (string) — what it printed
 *   Reason (string) — the line of standard error that best explains a failure
 *
 * Example:
 *   r := workerkit.GitResult{Success: false, Code: 128, Reason: "fatal: no"}
 */
type GitResult struct {
	Success bool
	Code    int
	Stdout  string
	Reason  string
}

var gitReason = regexp.MustCompile(`^(fatal|error):`)

/** Git runs a git command in a directory. Git answers only for that
 * directory's repository, speaks English and never prompts on the terminal.
 *
 * Parameters:
 *   dir (string) — the directory to run in
 *   args ([]string) — the arguments to git
 *   input (string) — what to give git on standard input; empty for nothing
 *
 * Returns:
 *   GitResult — how git ended
 *   error — an unavailable Failure when there is no git; other errors when
 *   git could not be started
 *
 * Example:
 *   out, err := workerkit.Git(root, []string{"fetch", "-q"}, "")
 */
func Git(dir string, args []string, input string) (GitResult, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return GitResult{}, err
	}
	// Variables set by a calling Git hook must not redirect us, and a damaged
	// .git must not let Git answer for the repository above.
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CEILING_DIRECTORIES",
			"GIT_TERMINAL_PROMPT", "LC_ALL":
		default:
			env = append(env, kv)
		}
	}
	env = append(env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(real), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			code = exit.ExitCode()
		case errors.Is(err, exec.ErrNotFound):
			return GitResult{}, Unavailable("git was not found")
		default:
			return GitResult{}, err
		}
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	reason := lines[0]
	for _, l := range lines {
		if gitReason.MatchString(l) {
			reason = l
			break
		}
	}
	return GitResult{code == 0, code, stdout.String(), reason}, nil
}

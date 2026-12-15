package workerkit

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// sshHosts are the hosts whose https links are cloned over SSH.
var sshHosts = map[string]bool{
	"github.com": true, "codeberg.org": true, "gitlab.com": true, "bitbucket.org": true,
}

var (
	webURL       = regexp.MustCompile(`^https://([^/]+)/(.+?)/*$`)
	sshURL       = regexp.MustCompile(`^git@[A-Za-z0-9.-]+:`)
	blockedReply = regexp.MustCompile(`overwritten|unmerged|unfinished|not concluded`)
)

/** Outcome is what happened to one project, and the failure if it is one.
 *
 * Fields:
 *   Result (string) — a word such as "cloned" or "updated"
 *   Failure (*Failure) — nil unless the result counts as a failure
 *
 * Example:
 *   o := workerkit.Outcome{Result: "cloned"}
 */
type Outcome struct {
	Result  string
	Failure *Failure
}

/** CloneURL turns a listed URL into the one to clone. Only forms that cannot
 * make git run another program are accepted.
 *
 * Parameters:
 *   url (string) — the link in the project list
 *
 * Returns:
 *   string — the SSH form for the known hosts, otherwise url itself
 *   error — a data Failure for an unsupported form
 *
 * Example:
 *   u, err := workerkit.CloneURL("https://github.com/o/r.git") // "git@github.com:o/r"
 */
func CloneURL(url string) (string, error) {
	if m := webURL.FindStringSubmatch(url); m != nil && sshHosts[m[1]] {
		return fmt.Sprintf("git@%s:%s", m[1], strings.TrimSuffix(m[2], ".git")), nil
	}
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "ssh://") {
		return url, nil
	}
	if loc := sshURL.FindStringIndex(url); loc != nil && !strings.HasPrefix(url[loc[1]:], ":") {
		return url, nil
	}
	return "", BadData("unsupported URL " + url)
}

/** Clone clones one listed project unless something is already there.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   e (Entry) — the project
 *   named (bool) — whether the caller asked for it by name
 *
 * Returns:
 *   Outcome — cloned, present, no-url or failed
 *   error — a data Failure for an unsupported URL, or a path that is taken by
 *   something that is not a directory
 *
 * Example:
 *   o, err := workerkit.Clone(w, w.Entries[0], true) // o.Result == "cloned"
 */
func Clone(w *Workspace, e Entry, named bool) (Outcome, error) {
	dir := filepath.Join(w.Root, e.Name)
	if ok, err := IsDirectory(dir); err != nil || ok {
		return Outcome{Result: "present"}, err
	}
	if e.URL == nil {
		o := Outcome{Result: "no-url"}
		if named {
			o.Failure = Negative("no URL is listed")
		}
		return o, nil
	}
	url, err := CloneURL(*e.URL)
	if err != nil {
		return Outcome{}, err
	}
	// Git would remove nothing it did not make, but say plainly what is wrong.
	if taken, err := Exists(dir); err != nil {
		return Outcome{}, err
	} else if taken {
		return Outcome{}, BadData("exists and is not a directory")
	}
	out, err := Git(w.Root, []string{"clone", "-q", "--", url, e.Name}, "")
	if err != nil {
		return Outcome{}, err
	}
	if out.Success {
		return Outcome{Result: "cloned"}, nil
	}
	return Outcome{"failed", Unavailable(out.Reason)}, nil
}

/** Pull fetches one clone and fast-forwards its branch to the upstream. It
 * never merges, rebases or discards local changes.
 *
 * Parameters:
 *   t (Target) — a directory holding .git
 *
 * Returns:
 *   Outcome — updated, current, no-upstream, diverged, blocked or failed
 *   error — a data Failure when git cannot read the repository
 *
 * Example:
 *   o, err := workerkit.Pull(workerkit.Target{Name: ".", Path: root, Kind: "workspace"})
 */
func Pull(t Target) (Outcome, error) {
	if _, err := ReadState(t.Path); err != nil {
		return Outcome{}, err
	}
	fetched, err := Git(t.Path, []string{"fetch", "-q"}, "")
	if err != nil {
		return Outcome{}, err
	}
	if !fetched.Success {
		return Outcome{"failed", Unavailable(fetched.Reason)}, nil
	}
	s, err := ReadState(t.Path)
	if err != nil {
		return Outcome{}, err
	}
	if s.Ahead == nil || s.Behind == nil {
		return Outcome{Result: "no-upstream"}, nil
	}
	ahead, behind := *s.Ahead, *s.Behind
	if behind == 0 {
		return Outcome{Result: "current"}, nil
	}
	if ahead > 0 {
		return Outcome{"diverged", Negative(fmt.Sprintf("diverged from upstream, %d ahead, %d behind", ahead, behind))}, nil
	}
	merged, err := Git(t.Path, []string{"merge", "-q", "--ff-only", "--no-autostash", "--no-overwrite-ignore", "@{upstream}"}, "")
	if err != nil {
		return Outcome{}, err
	}
	if merged.Success {
		return Outcome{Result: "updated"}, nil
	}
	if blockedReply.MatchString(merged.Reason) {
		return Outcome{"blocked", Negative("local changes are in the way: " + merged.Reason)}, nil
	}
	return Outcome{"failed", BadData(merged.Reason)}, nil
}

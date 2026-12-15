package workerkit

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
)

// skipped are the directories not searched for unlisted repositories; hidden
// ones are skipped too.
var skipped = map[string]bool{
	"Reference": true, "tmp": true, "node_modules": true, "vendor": true, "testdata": true,
}

// searchDepth is how many directory levels below the root are searched.
const searchDepth = 3

/** Target is a repository, or listed project, to report on.
 *
 * Fields:
 *   Name (string) — "." for the workspace, else the path below the root
 *   Path (string) — the directory
 *   Kind (string) — "workspace", "project" or "unlisted"
 *
 * Example:
 *   t := workerkit.Target{Name: ".", Path: "/home/me/lab", Kind: "workspace"}
 */
type Target struct {
	Name string
	Path string
	Kind string
}

/** RepoStatus is the state of one repository.
 *
 * Fields:
 *   Name (string) — as in Target
 *   State (string) — "clean", "dirty", "not-git" or "missing"
 *   Branch (*string) — nil when detached or not a repository
 *   Ahead, Behind (*int) — nil without an upstream
 *   Kind (string) — as in Target
 *
 * Example:
 *   s, err := workerkit.StatusOf(t) // s.State == "clean"
 */
type RepoStatus struct {
	Name   string  `json:"name"`
	State  string  `json:"state"`
	Branch *string `json:"branch"`
	Ahead  *int    `json:"ahead"`
	Behind *int    `json:"behind"`
	Kind   string  `json:"kind"`
}

func search(root, prefix string, level int, found *[]string, warn func(error)) {
	entries, err := os.ReadDir(filepath.Join(root, prefix))
	if err != nil {
		warn(err)
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || name[0] == '.' || skipped[name] {
			continue
		}
		path := name
		if prefix != "" {
			path = prefix + "/" + name
		}
		has, err := Exists(filepath.Join(root, path, ".git"))
		if err != nil {
			warn(err)
			return
		}
		if has {
			*found = append(*found, path)
		}
		if level < searchDepth {
			search(root, path, level+1, found, warn)
		}
	}
}

/** Targets lists the workspace repository, the listed projects, then the
 * unlisted repositories sorted by path.
 *
 * Parameters:
 *   w (*Workspace) — the workspace
 *   warn (func(error)) — told of each directory that could not be searched
 *
 * Returns:
 *   []Target — in that order
 *   error — if a listed directory cannot be tested
 *
 * Example:
 *   all, err := workerkit.Targets(w, func(error) {})
 */
func Targets(w *Workspace, warn func(error)) ([]Target, error) {
	result := []Target{}
	has, err := Exists(filepath.Join(w.Root, ".git"))
	if err != nil {
		return nil, err
	}
	if has {
		result = append(result, Target{".", w.Root, "workspace"})
	}
	listed := map[string]bool{}
	for _, e := range w.Entries {
		if !listed[e.Name] {
			listed[e.Name] = true
			result = append(result, Target{e.Name, filepath.Join(w.Root, e.Name), "project"})
		}
	}
	var found []string
	search(w.Root, "", 1, &found, warn)
	sort.Strings(found)
	for _, name := range found {
		if !listed[name] {
			result = append(result, Target{name, filepath.Join(w.Root, name), "unlisted"})
		}
	}
	return result, nil
}

var (
	branchHead = regexp.MustCompile(`(?m)^# branch\.head (.+)$`)
	branchAB   = regexp.MustCompile(`(?m)^# branch\.ab \+(\d+) -(\d+)$`)
)

/** ParseStatus reads `git status --porcelain=v2 --branch` output.
 *
 * Parameters:
 *   text (string) — the command's standard output
 *
 * Returns:
 *   RepoStatus — State, Branch, Ahead and Behind; the other fields are empty
 *
 * Example:
 *   workerkit.ParseStatus("# branch.head main\n").State // "clean"
 */
func ParseStatus(text string) RepoStatus {
	s := RepoStatus{State: "clean"}
	for _, l := range lineBreak.Split(text, -1) {
		if l != "" && l[0] != '#' {
			s.State = "dirty"
			break
		}
	}
	if m := branchHead.FindStringSubmatch(text); m != nil && m[1] != "(detached)" {
		s.Branch = &m[1]
	}
	if m := branchAB.FindStringSubmatch(text); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		s.Ahead, s.Behind = &a, &b
	}
	return s
}

/** ReadState asks git for the state of the repository in a directory.
 *
 * Parameters:
 *   dir (string) — a directory holding .git
 *
 * Returns:
 *   RepoStatus — as ParseStatus
 *   error — a data Failure when git cannot read the repository
 *
 * Example:
 *   s, err := workerkit.ReadState(root) // *s.Branch == "main"
 */
func ReadState(dir string) (RepoStatus, error) {
	out, err := Git(dir, []string{"--no-optional-locks", "status", "--porcelain=v2", "--branch"}, "")
	if err != nil {
		return RepoStatus{}, err
	}
	if !out.Success {
		return RepoStatus{}, BadData(out.Reason)
	}
	return ParseStatus(out.Stdout), nil
}

/** StatusOf reads the state of one target.
 *
 * Parameters:
 *   t (Target) — the repository or listed project
 *
 * Returns:
 *   RepoStatus — complete
 *   error — a Failure when git cannot read the repository
 *
 * Example:
 *   s, err := workerkit.StatusOf(workerkit.Target{Name: ".", Path: root, Kind: "workspace"})
 */
func StatusOf(t Target) (RepoStatus, error) {
	named := func(s RepoStatus) RepoStatus {
		s.Name, s.Kind = t.Name, t.Kind
		return s
	}
	if ok, err := IsDirectory(t.Path); err != nil {
		return RepoStatus{}, err
	} else if !ok {
		return named(RepoStatus{State: "missing"}), nil
	}
	if ok, err := Exists(filepath.Join(t.Path, ".git")); err != nil {
		return RepoStatus{}, err
	} else if !ok {
		return named(RepoStatus{State: "not-git"}), nil
	}
	s, err := ReadState(t.Path)
	return named(s), err
}

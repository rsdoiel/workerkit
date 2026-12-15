package workerkit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const ignoreComment = "# added by wk repo ignore"

/** Found is a directory that is not ignored, and why it should be.
 *
 * Fields:
 *   Path (string) — relative to the workspace root, with "/" separators
 *   Marker (string) — ".git" or ".ignore_this"
 *
 * Example:
 *   f := workerkit.Found{Path: "tools/x", Marker: ".git"}
 */
type Found struct {
	Path   string `json:"path"`
	Marker string `json:"marker"`
}

/** Ignored asks git which of some directories its ignore patterns match. A
 * personal exclude file is not counted.
 *
 * Parameters:
 *   root (string) — the root of the repository
 *   paths ([]string) — directories relative to it
 *
 * Returns:
 *   map[string]bool — the set of those that are ignored
 *   error — a data Failure when git cannot answer
 *
 * Example:
 *   set, err := workerkit.Ignored(w.Root, []string{"tmp"}) // set["tmp"]
 */
func Ignored(root string, paths []string) (map[string]bool, error) {
	set := map[string]bool{}
	if len(paths) == 0 {
		return set, nil
	}
	var input strings.Builder
	for _, p := range paths {
		// "./" keeps a name starting with ":" from being read as pathspec magic.
		input.WriteString("./" + p + "/\x00")
	}
	out, err := Git(root, []string{"-c", "core.excludesFile=/dev/null", "check-ignore", "--no-index", "--stdin", "-z"}, input.String())
	if err != nil {
		return nil, err
	}
	// 1 means that none of them is ignored.
	if out.Code > 1 {
		return nil, BadData(out.Reason)
	}
	for _, p := range strings.Split(out.Stdout, "\x00") {
		if len(p) >= 3 {
			set[p[2:len(p)-1]] = true
		}
	}
	return set, nil
}

func submodules(root string) (map[string]bool, error) {
	out, err := Git(root, []string{"ls-files", "--stage", "-z"}, "")
	if err != nil {
		return nil, err
	}
	if !out.Success {
		return nil, BadData(out.Reason)
	}
	set := map[string]bool{}
	for _, l := range strings.Split(out.Stdout, "\x00") {
		if strings.HasPrefix(l, "160000 ") {
			_, path, _ := strings.Cut(l, "\t")
			set[path] = true
		}
	}
	return set, nil
}

func markerOf(dir string) (string, error) {
	for _, m := range []string{".git", ".ignore_this"} {
		ok, err := Exists(filepath.Join(dir, m))
		if err != nil {
			return "", err
		}
		if ok {
			return m, nil
		}
	}
	return "", nil
}

/** Unignored lists the directories below a workspace root that hold .git or
 * .ignore_this and that git does not ignore. It looks inside neither those,
 * nor ignored directories, nor symbolic links. Submodules are left out.
 *
 * Parameters:
 *   root (string) — the workspace root
 *   warn (func(error)) — told of each directory that could not be searched
 *
 * Returns:
 *   []Found — sorted by path
 *   error — a no_input Failure when root is not a Git repository
 *
 * Example:
 *   found, err := workerkit.Unignored(w.Root, func(error) {})
 */
func Unignored(root string, warn func(error)) ([]Found, error) {
	if ok, err := Exists(filepath.Join(root, ".git")); err != nil {
		return nil, err
	} else if !ok {
		return nil, NoInput(root + " is not a Git repository")
	}
	tracked, err := submodules(root)
	if err != nil {
		return nil, err
	}
	found := []Found{}
	// One level at a time, so each level costs one question to git.
	level := []string{""}
	for len(level) > 0 {
		var below []string
		for _, parent := range level {
			entries, err := os.ReadDir(filepath.Join(root, parent))
			if err != nil {
				warn(err)
				continue
			}
			for _, e := range entries {
				if !e.IsDir() || e.Name() == ".git" {
					continue
				}
				if parent == "" {
					below = append(below, e.Name())
				} else {
					below = append(below, parent+"/"+e.Name())
				}
			}
		}
		skip, err := Ignored(root, below)
		if err != nil {
			return nil, err
		}
		level = nil
		for _, path := range below {
			if skip[path] || tracked[path] {
				continue
			}
			why, err := markerOf(filepath.Join(root, path))
			switch {
			case err != nil:
				warn(err)
			case why != "":
				found = append(found, Found{path, why})
			default:
				level = append(level, path)
			}
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Path < found[j].Path })
	return found, nil
}

var ignoreSpecial = regexp.MustCompile(`[\\*?[]`)

/** IgnoreEntry writes the .gitignore line that matches one directory and no
 * other.
 *
 * Parameters:
 *   path (string) — relative to the root, with "/" separators
 *
 * Returns:
 *   string — anchored, with wildcards escaped
 *   error — a data Failure for a name holding a line break
 *
 * Example:
 *   line, err := workerkit.IgnoreEntry("w[1]") // `/w\[1]`
 */
func IgnoreEntry(path string) (string, error) {
	if strings.ContainsAny(path, "\r\n") {
		return "", BadData("cannot write " + quote(path) + " to .gitignore")
	}
	line := "/" + ignoreSpecial.ReplaceAllString(path, `\$0`)
	if strings.HasSuffix(line, " ") {
		line = line[:len(line)-1] + `\ `
	}
	return line, nil
}

// quote writes a name as a JSON string would.
func quote(s string) string {
	b, _ := marshalString(s)
	return b
}

/** AddEntries appends entries to the .gitignore at a root, keeping its text.
 *
 * Parameters:
 *   root (string) — the workspace root
 *   entries ([]string) — lines to add; none leaves the file alone
 *
 * Returns:
 *   error — an io Failure when the file cannot be written, or the system's
 *   refusal when it may not be
 *
 * Example:
 *   err := workerkit.AddEntries(w.Root, []string{"/tools/x"})
 */
func AddEntries(root string, entries []string) error {
	if len(entries) == 0 {
		return nil
	}
	path := filepath.Join(root, ".gitignore")
	text, _, err := ReadIfPresent(path)
	if err != nil {
		return err
	}
	if text != "" {
		if strings.HasSuffix(text, "\n") {
			text += "\n"
		} else {
			text += "\n\n"
		}
	}
	for _, l := range append([]string{ignoreComment}, entries...) {
		text += l + "\n"
	}
	if err := ReplaceFile(path, text); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return err
		}
		return IOFailure(err.Error())
	}
	return nil
}

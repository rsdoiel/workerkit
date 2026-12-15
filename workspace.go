package workerkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

/** ListFiles are the project list files a workspace may hold, in order of
 * preference.
 *
 * Example:
 *   for _, f := range workerkit.ListFiles { ... }
 */
var ListFiles = []string{"Experiments.md", "Projects.md"}

/** Entry is one project as listed.
 *
 * Fields:
 *   Name (string) — the project's name, also its directory
 *   Section (string) — the heading it is listed under
 *   URL (*string) — its link, nil for a bare name
 *   Description (string) — the line after the ": "
 *
 * Example:
 *   e := workerkit.Entry{Name: "a", Section: "Tools", Description: "A."}
 */
type Entry struct {
	Name        string  `json:"name"`
	Section     string  `json:"section"`
	URL         *string `json:"url"`
	Description string  `json:"description"`
}

/** Workspace is a root directory and its listed projects.
 *
 * Fields:
 *   Root (string) — the directory holding the project list
 *   Entries ([]Entry) — the projects, in file order
 *
 * Example:
 *   w := &workerkit.Workspace{Root: "/home/me/lab"}
 */
type Workspace struct {
	Root    string
	Entries []Entry
}

/** CodeMeta holds the fields of codemeta.json that wk reports.
 *
 * Fields:
 *   Version, DevelopmentStatus (*string) — nil when absent or not text
 *   ProgrammingLanguage ([]string) — never nil
 *
 * Example:
 *   m, err := workerkit.ParseCodeMeta(`{"version":"1.0.0"}`, "codemeta.json")
 */
type CodeMeta struct {
	Version             *string  `json:"version"`
	DevelopmentStatus   *string  `json:"developmentStatus"`
	ProgrammingLanguage []string `json:"programmingLanguage"`
}

var (
	projectName = regexp.MustCompile(`^(?:\[([A-Za-z0-9][\w.-]*)\]\((\S+)\)|([A-Za-z0-9][\w.-]*))\s*$`)
	definition  = regexp.MustCompile(`^:\s+(.*?)\s*$`)
	headingLine = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*$`)
	fenceLine   = regexp.MustCompile("^(```|~~~)")
	lineBreak   = regexp.MustCompile(`\r?\n`)
)

/** ParseList reads the projects from a Markdown definition list. A project is
 * a link or a bare one-word name on its own line, followed by a ": " line.
 * Fenced code is skipped.
 *
 * Parameters:
 *   text (string) — the contents of Experiments.md or Projects.md
 *
 * Returns:
 *   []Entry — the projects in file order
 *
 * Example:
 *   workerkit.ParseList("# T\n\nalpha\n: First.\n")[0].Name // "alpha"
 */
func ParseList(text string) []Entry {
	lines := lineBreak.Split(text, -1)
	entries := []Entry{}
	section, fence := "", ""
	for i, line := range lines {
		mark := fenceLine.FindString(line)
		if fence != "" {
			if mark == fence {
				fence = ""
			}
			continue
		}
		if mark != "" {
			fence = mark
			continue
		}
		if h := headingLine.FindStringSubmatch(line); h != nil {
			section = h[1]
			continue
		}
		name := projectName.FindStringSubmatch(line)
		if name == nil || i+1 >= len(lines) {
			continue
		}
		def := definition.FindStringSubmatch(lines[i+1])
		if def == nil {
			continue
		}
		e := Entry{Name: name[1], Section: section, Description: def[1]}
		if name[3] != "" {
			e.Name = name[3]
		}
		if name[2] != "" {
			url := name[2]
			e.URL = &url
		}
		entries = append(entries, e)
	}
	return entries
}

/** IsDirectory reports whether path is a directory; a missing path is not.
 *
 * Parameters:
 *   path (string) — the path to test
 *
 * Returns:
 *   bool — true for a directory, or a link to one
 *   error — anything but "not there"
 *
 * Example:
 *   ok, err := workerkit.IsDirectory("/tmp") // true, nil
 */
func IsDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

/** ReadIfPresent reads a text file; a missing one is not an error.
 *
 * Parameters:
 *   path (string) — the file
 *
 * Returns:
 *   string — the contents
 *   bool — false when the file is missing
 *   error — anything but "not there"
 *
 * Example:
 *   text, ok, err := workerkit.ReadIfPresent("/no/such/file") // "", false, nil
 */
func ReadIfPresent(path string) (string, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
}

/** AddEntry puts a project at the end of a section of a project list.
 *
 * Parameters:
 *   text (string) — the contents of the list
 *   section (string) — the text of the heading to put it under
 *   name (string) — the project
 *   description (string) — one line
 *
 * Returns:
 *   string — the new list
 *   bool — false without such a heading
 *
 * Example:
 *   got, ok := workerkit.AddEntry("## Tools\n", "Tools", "a", "A.")
 *   // "## Tools\n\na\n: A.\n", true
 */
func AddEntry(text, section, name, description string) (string, bool) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	lines := lineBreak.Split(text, -1)
	fence, start, end := "", -1, len(lines)
	for i, line := range lines {
		mark := fenceLine.FindString(line)
		if fence != "" {
			if mark == fence {
				fence = ""
			}
			continue
		}
		if mark != "" {
			fence = mark
			continue
		}
		h := headingLine.FindStringSubmatch(line)
		if h == nil {
			continue
		}
		if start >= 0 {
			end = i
			break
		}
		if h[1] == section {
			start = i
		}
	}
	if start < 0 {
		return "", false
	}
	last := end - 1
	for strings.TrimSpace(lines[last]) == "" {
		last--
	}
	out := append([]string{}, lines[:last+1]...)
	out = append(out, "", name, ": "+description)
	if rest := lines[end:]; len(rest) > 0 {
		out = append(out, "")
		out = append(out, rest...)
	} else {
		out = append(out, "")
	}
	return strings.Join(out, eol), true
}

/** FindWorkspace reads the nearest project list at or above a directory.
 *
 * Parameters:
 *   from (string) — the directory to start in
 *
 * Returns:
 *   *Workspace — the workspace
 *   error — a no_input Failure when there is none
 *
 * Example:
 *   w, err := workerkit.FindWorkspace(cwd)
 */
func FindWorkspace(from string) (*Workspace, error) {
	for dir := from; ; dir = filepath.Dir(dir) {
		for _, file := range ListFiles {
			text, ok, err := ReadIfPresent(filepath.Join(dir, file))
			if err != nil {
				return nil, err
			}
			if ok {
				return &Workspace{Root: dir, Entries: ParseList(text)}, nil
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return nil, NoInput(fmt.Sprintf("no %s in %s or above it", strings.Join(ListFiles, " or "), from))
}

/** CurrentProject returns the listed project containing a directory.
 *
 * Parameters:
 *   dir (string) — a directory inside the workspace
 *
 * Returns:
 *   Entry — the project
 *   bool — false when dir is in no listed project
 *
 * Example:
 *   e, ok := w.CurrentProject(filepath.Join(w.Root, "alpha", "sub")) // alpha
 */
func (w *Workspace) CurrentProject(dir string) (Entry, bool) {
	rel, err := filepath.Rel(w.Root, dir)
	if err != nil {
		return Entry{}, false
	}
	first := strings.Split(rel, string(filepath.Separator))[0]
	for _, e := range w.Entries {
		if e.Name == first {
			return e, true
		}
	}
	return Entry{}, false
}

/** ParseCodeMeta reads the reported fields from the text of codemeta.json.
 * programmingLanguage may be a string, an object with a name, or a list.
 *
 * Parameters:
 *   text (string) — the file contents
 *   path (string) — the file name, for the error message
 *
 * Returns:
 *   CodeMeta — the fields
 *   error — a data Failure when text is not a JSON object
 *
 * Example:
 *   m, err := workerkit.ParseCodeMeta(`{"version":"1.0.0"}`, "codemeta.json")
 */
func ParseCodeMeta(text, path string) (CodeMeta, error) {
	var doc any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return CodeMeta{}, BadData(fmt.Sprintf("%s: %s", path, jsonError(err)))
	}
	obj, ok := doc.(map[string]any)
	if !ok {
		return CodeMeta{}, BadData(path + ": not a JSON object")
	}
	asText := func(v any) *string {
		if s, ok := v.(string); ok {
			return &s
		}
		return nil
	}
	languages := []string{}
	var items []any
	switch v := obj["programmingLanguage"].(type) {
	case nil:
	case []any:
		items = v
	default:
		items = []any{v}
	}
	for _, item := range items {
		l := asText(item)
		if m, ok := item.(map[string]any); ok && l == nil {
			l = asText(m["name"])
		}
		if l != nil {
			languages = append(languages, *l)
		}
	}
	return CodeMeta{asText(obj["version"]), asText(obj["developmentStatus"]), languages}, nil
}

/** Description is everything project show reports.
 *
 * Fields:
 *   Entry — as listed
 *   Directory (*string) — the project's directory, nil when not cloned
 *   CodeMeta (*CodeMeta) — nil without a codemeta.json
 *   Records (*string) — the project's records directory, nil when absent
 *
 * Example:
 *   d, err := w.Describe(w.Entries[0])
 */
type Description struct {
	Entry
	Directory *string   `json:"directory"`
	CodeMeta  *CodeMeta `json:"codemeta"`
	Records   *string   `json:"records"`
}

/** Describe joins a list entry with what is on disk.
 *
 * Parameters:
 *   e (Entry) — the project
 *
 * Returns:
 *   Description — paths are relative to the workspace root
 *   error — a data Failure for a malformed codemeta.json
 *
 * Example:
 *   d, err := w.Describe(w.Entries[0]) // *d.Records == "agents/projects/alpha"
 */
func (w *Workspace) Describe(e Entry) (Description, error) {
	dir := filepath.Join(w.Root, e.Name)
	present, err := IsDirectory(dir)
	if err != nil {
		return Description{}, err
	}
	d := Description{Entry: e}
	if present {
		d.Directory = &e.Name
		path := filepath.Join(dir, "codemeta.json")
		text, found, err := ReadIfPresent(path)
		if err != nil {
			return d, err
		}
		if found {
			m, err := ParseCodeMeta(text, path)
			if err != nil {
				return d, err
			}
			d.CodeMeta = &m
		}
	}
	records := "agents/projects/" + e.Name
	if has, err := IsDirectory(filepath.Join(w.Root, records)); err != nil {
		return d, err
	} else if has {
		d.Records = &records
	}
	return d, nil
}

// marshalString writes s as a JSON string without escaping markup.
func marshalString(s string) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(s)
	return strings.TrimSpace(b.String()), err
}
